package simplified_test

// REQ-053 — the ctx/ entry defaults (issue 539): ctx/provider_name and
// ctx/provider_id, ctx/work_flow_id|id, |id_scheme, |namespace and |type with
// ctx/namespace, ctx/action_time, ctx/action_ism_transition_current_state,
// ctx/activity_timing, ctx/history_origin, ctx/instruction_narrative and
// ctx/link:N each give their value to every target the body leaves without
// one, in FLAT and STRUCTURED, with and without the template. REQ-170 covers
// the spellings of these keys the decode does not read.

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cadasto/openehr-sdk-go/openehr/serialize/simplified"
	"github.com/cadasto/openehr-sdk-go/openehr/template/webtemplate"
	"github.com/cadasto/openehr-sdk-go/openehr/templatecompile"
)

// The conformance template's root and the three entries the cases fill.
const (
	edRoot        = "conformance-ehrbase.de.v0"
	edObservation = edRoot + "/conformance_section/conformance_observation"
	edInstruction = edRoot + "/conformance_section/conformance_instruction"
	edAction      = edRoot + "/conformance_section/conformance_action"
	edStartTime   = "2021-12-21T14:19:31+01:00"
	edEventTime   = "2021-12-21T16:02:58+01:00"
)

// edTemplate builds the conformance template's Web Template and compiled
// template, which hold an OBSERVATION, an INSTRUCTION with an ACTIVITY and an
// ACTION.
func edTemplate(t *testing.T) (*webtemplate.WebTemplate, *templatecompile.Compiled) {
	t.Helper()
	opt, err := readOPTFile(corpusFlatOPT)
	if err != nil {
		t.Fatalf("readOPTFile(%s): %v", corpusFlatOPT, err)
	}
	return compileTemplate(t, edRoot, opt)
}

// edBody is a body over the conformance template with the mandatory context,
// a start time, and one leaf in each of its OBSERVATION, ACTIVITY and ACTION,
// the event with a time, with extra merged over it.
func edBody(extra map[string]any) map[string]any {
	body := map[string]any{
		"ctx/language":      "en",
		"ctx/territory":     "US",
		"ctx/composer_name": "Silvia Blake",
		"ctx/time":          edStartTime,
		edObservation + "/any_event:0/dv_quantity|magnitude": 65.9,
		edObservation + "/any_event:0/dv_quantity|unit":      "unit",
		edObservation + "/any_event:0/time":                  edEventTime,
		edInstruction + "/current_activity/dv_text":          "DV_TEXT 45",
		edAction + "/dv_text":                                "dv_text in description",
	}
	maps.Copy(body, extra)
	return body
}

// nodesOf returns every object in the canonical JSON doc, at any depth, whose
// _type is typ.
func nodesOf(doc any, typ string) []map[string]any {
	var out []map[string]any
	var walk func(any)
	walk = func(n any) {
		switch v := n.(type) {
		case []any:
			for _, e := range v {
				walk(e)
			}
		case map[string]any:
			if v["_type"] == typ {
				out = append(out, v)
			}
			for _, k := range slices.Sorted(maps.Keys(v)) {
				walk(v[k])
			}
		}
	}
	walk(doc)
	return out
}

// memberAt returns the member of obj at the member path members, or nil.
func memberAt(obj map[string]any, members ...string) any {
	var node any = obj
	for _, m := range members {
		o, _ := node.(map[string]any)
		node = o[m]
	}
	return node
}

// dateTimeJSON is the canonical DV_DATE_TIME holding v.
func dateTimeJSON(v string) map[string]any {
	return map[string]any{"_type": "DV_DATE_TIME", "value": v}
}

// stateJSON is the canonical DV_CODED_TEXT of the openEHR instruction state
// code with rubric.
func stateJSON(code, rubric string) map[string]any {
	return map[string]any{
		"_type": "DV_CODED_TEXT", "value": rubric,
		"defining_code": map[string]any{
			"_type": "CODE_PHRASE", "code_string": code,
			"terminology_id": map[string]any{"_type": "TERMINOLOGY_ID", "value": "openehr"},
		},
	}
}

// linkJSON is the canonical LINK with meaning, type and target.
func linkJSON(meaning, typ, target string) map[string]any {
	return map[string]any{
		"_type":   "LINK",
		"meaning": map[string]any{"_type": "DV_TEXT", "value": meaning},
		"type":    map[string]any{"_type": "DV_TEXT", "value": typ},
		"target":  map[string]any{"_type": "DV_EHR_URI", "value": target},
	}
}

// edTarget is one place an entry default lands: each object of RM type typ,
// at the member path members.
type edTarget struct {
	typ     string
	members []string
}

func (tg edTarget) String() string { return tg.typ + "." + strings.Join(tg.members, ".") }

// TestREQ053CtxEntryDefaultsFillEveryTarget — REQ-053: each ctx/ entry
// default gives its value to every target the body leaves without one, in
// FLAT and STRUCTURED, with and without the template, and a target the body
// gives keeps the body's value.
func TestREQ053CtxEntryDefaultsFillEveryTarget(t *testing.T) {
	wt, compiled := edTemplate(t)
	entries := []string{"OBSERVATION", "INSTRUCTION", "ACTION"}
	ownWorkflow := map[string]any{
		"_type": "OBJECT_REF", "id": map[string]any{"_type": "GENERIC_ID", "value": "335645", "scheme": "OWN-SCHEME"},
		"namespace": "OWN-NS", "type": "WORKFLOW",
	}
	cases := []struct {
		name    string
		ctx     map[string]any
		targets []edTarget
		want    any
		// own spells the target in the body at ownAt, the targets it covers,
		// which keep ownWant.
		own     map[string]any
		ownAt   []edTarget
		ownWant any
	}{
		{
			name: "provider",
			ctx:  map[string]any{"ctx/provider_name": "Dr. Provider", "ctx/provider_id": "123", "ctx/id_namespace": refNamespace},
			targets: func() []edTarget {
				var out []edTarget
				for _, e := range entries {
					out = append(out, edTarget{e, []string{"provider"}})
				}
				return out
			}(),
			want:    map[string]any{"_type": "PARTY_IDENTIFIED", "name": "Dr. Provider", "external_ref": partyRefJSON("123", refNamespace, refNamespace)},
			own:     map[string]any{edObservation + "/_provider|name": "Own Provider"},
			ownAt:   []edTarget{{"OBSERVATION", []string{"provider"}}},
			ownWant: map[string]any{"_type": "PARTY_IDENTIFIED", "name": "Own Provider"},
		},
		{
			name: "work_flow_id",
			ctx: map[string]any{
				"ctx/work_flow_id|id": "567", "ctx/work_flow_id|id_scheme": "WF-SCHEME",
				"ctx/work_flow_id|namespace": "WF-NS", "ctx/work_flow_id|type": "ORGANISATION",
			},
			targets: func() []edTarget {
				var out []edTarget
				for _, e := range entries {
					out = append(out, edTarget{e, []string{"workflow_id"}})
				}
				return out
			}(),
			want: map[string]any{
				"_type": "OBJECT_REF", "id": map[string]any{"_type": "GENERIC_ID", "value": "567", "scheme": "WF-SCHEME"},
				"namespace": "WF-NS", "type": "ORGANISATION",
			},
			own: map[string]any{
				edAction + "/_work_flow_id|id": "335645", edAction + "/_work_flow_id|id_scheme": "OWN-SCHEME",
				edAction + "/_work_flow_id|namespace": "OWN-NS", edAction + "/_work_flow_id|type": "WORKFLOW",
			},
			ownAt:   []edTarget{{"ACTION", []string{"workflow_id"}}},
			ownWant: ownWorkflow,
		},
		{
			name:    "action_time",
			ctx:     map[string]any{"ctx/action_time": "2022-01-31T10:33:28+01:00"},
			targets: []edTarget{{"ACTION", []string{"time"}}},
			want:    dateTimeJSON("2022-01-31T10:33:28+01:00"),
			own:     map[string]any{edAction + "/time": "2022-02-01T08:00:00+01:00"},
			ownAt:   []edTarget{{"ACTION", []string{"time"}}},
			ownWant: dateTimeJSON("2022-02-01T08:00:00+01:00"),
		},
		{
			name:    "current state by rubric",
			ctx:     map[string]any{"ctx/action_ism_transition_current_state": "completed"},
			targets: []edTarget{{"ACTION", []string{"ism_transition", "current_state"}}},
			want:    stateJSON("532", "completed"),
			own: map[string]any{
				edAction + "/ism_transition/current_state|code": "245", edAction + "/ism_transition/current_state|value": "active",
				edAction + "/ism_transition/current_state|terminology": "openehr",
			},
			ownAt:   []edTarget{{"ACTION", []string{"ism_transition", "current_state"}}},
			ownWant: stateJSON("245", "active"),
		},
		{
			name: "current state by code, beside a body transition with none",
			ctx:  map[string]any{"ctx/action_ism_transition_current_state": "532"},
			own: map[string]any{
				edAction + "/ism_transition/transition|code": "548", edAction + "/ism_transition/transition|value": "finish",
				edAction + "/ism_transition/transition|terminology": "openehr",
			},
			targets: []edTarget{{"ACTION", []string{"ism_transition", "current_state"}}},
			want:    stateJSON("532", "completed"),
		},
		{
			name:    "activity_timing",
			ctx:     map[string]any{"ctx/activity_timing": "R4/2022-01-31T10:00:00+01:00/P3M"},
			targets: []edTarget{{"ACTIVITY", []string{"timing"}}},
			want:    map[string]any{"_type": "DV_PARSABLE", "value": "R4/2022-01-31T10:00:00+01:00/P3M", "formalism": "timing"},
			own: map[string]any{
				edInstruction + "/current_activity/timing": "R1", edInstruction + "/current_activity/timing|formalism": "timing",
			},
			ownAt:   []edTarget{{"ACTIVITY", []string{"timing"}}},
			ownWant: map[string]any{"_type": "DV_PARSABLE", "value": "R1", "formalism": "timing"},
		},
		{
			name:    "history_origin",
			ctx:     map[string]any{"ctx/history_origin": "2021-12-20T15:02:58+01:00"},
			targets: []edTarget{{"OBSERVATION", []string{"data", "origin"}}},
			want:    dateTimeJSON("2021-12-20T15:02:58+01:00"),
			own:     map[string]any{edObservation + "/history_origin": "2021-12-19T15:02:58+01:00"},
			ownAt:   []edTarget{{"OBSERVATION", []string{"data", "origin"}}},
			ownWant: dateTimeJSON("2021-12-19T15:02:58+01:00"),
		},
		{
			name:    "instruction_narrative",
			ctx:     map[string]any{"ctx/instruction_narrative": "Human readable instruction narrative"},
			targets: []edTarget{{"INSTRUCTION", []string{"narrative"}}},
			want:    map[string]any{"_type": "DV_TEXT", "value": "Human readable instruction narrative"},
			own:     map[string]any{edInstruction + "/narrative": "Own narrative"},
			ownAt:   []edTarget{{"INSTRUCTION", []string{"narrative"}}},
			ownWant: map[string]any{"_type": "DV_TEXT", "value": "Own narrative"},
		},
		{
			name: "link",
			ctx: map[string]any{
				"ctx/link:0|type": "problem", "ctx/link:0|meaning": "problem related note",
				"ctx/link:0|target": "ehr://ehr.network/347a5490-55ee-4da9-b91a-9bba710f730e",
				"ctx/link:1|type":   "issue", "ctx/link:1|meaning": "follow-up to", "ctx/link:1|target": "ehr://ehr.network/2",
			},
			targets: []edTarget{{"COMPOSITION", []string{"links"}}},
			want: []any{
				linkJSON("problem related note", "problem", "ehr://ehr.network/347a5490-55ee-4da9-b91a-9bba710f730e"),
				linkJSON("follow-up to", "issue", "ehr://ehr.network/2"),
			},
			own: map[string]any{
				edRoot + "/_link:0|type": "own", edRoot + "/_link:0|meaning": "own link", edRoot + "/_link:0|target": "ehr://own",
			},
			ownAt:   []edTarget{{"COMPOSITION", []string{"links"}}},
			ownWant: []any{linkJSON("own link", "own", "ehr://own")},
		},
	}
	for _, tc := range cases {
		bodies := []struct {
			name  string
			extra map[string]any
			ownAt []edTarget
		}{{"body gives none", tc.ctx, nil}}
		if tc.own != nil {
			extra := maps.Clone(tc.ctx)
			maps.Copy(extra, tc.own)
			bodies = append(bodies, struct {
				name  string
				extra map[string]any
				ownAt []edTarget
			}{"body gives the target", extra, tc.ownAt})
		}
		for _, b := range bodies {
			for _, mode := range strictModes(compiled) {
				for _, format := range cdrFormats {
					t.Run(tc.name+"/"+b.name+"/"+format+"/"+mode.name, func(t *testing.T) {
						comp, err := decodeFormat(t, format, wt, edBody(b.extra), mode.opts...)
						if err != nil {
							t.Fatalf("decode: %v", err)
						}
						doc := canonicalDoc(t, comp)
						for _, tg := range tc.targets {
							objs := nodesOf(doc, tg.typ)
							if tg.typ == "COMPOSITION" {
								objs = []map[string]any{doc}
							}
							if len(objs) == 0 {
								t.Fatalf("no %s in the decoded composition", tg.typ)
							}
							want := tc.want
							if slices.ContainsFunc(b.ownAt, func(o edTarget) bool { return o.String() == tg.String() }) {
								want = tc.ownWant
							}
							for _, obj := range objs {
								if got := memberAt(obj, tg.members...); !jsonEqual(t, got, want) {
									t.Errorf("%s = %s, want %s", tg, mustJSON(t, got), mustJSON(t, want))
								}
							}
						}
					})
				}
			}
		}
	}
}

// TestREQ053CtxCurrentStateBuildsTransition — REQ-053: an ACTION the body
// spells no ISM transition takes one built around the
// ctx/action_ism_transition_current_state, holding that state alone.
func TestREQ053CtxCurrentStateBuildsTransition(t *testing.T) {
	wt, compiled := edTemplate(t)
	want := map[string]any{"_type": "ISM_TRANSITION", "current_state": stateJSON("245", "active")}
	for _, mode := range strictModes(compiled) {
		for _, format := range cdrFormats {
			t.Run(format+"/"+mode.name, func(t *testing.T) {
				comp, err := decodeFormat(t, format, wt, edBody(map[string]any{"ctx/action_ism_transition_current_state": "active"}), mode.opts...)
				if err != nil {
					t.Fatalf("decode: %v", err)
				}
				for _, action := range nodesOf(canonicalDoc(t, comp), "ACTION") {
					if got := action["ism_transition"]; !jsonEqual(t, got, want) {
						t.Errorf("ACTION.ism_transition = %s, want %s", mustJSON(t, got), mustJSON(t, want))
					}
				}
			})
		}
	}
}

// TestREQ053CtxEntryDefaultsAbsentGiveNone — REQ-053: an ACTION, an ACTIVITY
// or an INSTRUCTION that neither the body nor a ctx/ key gives a current
// state, a timing or a narrative gets none, and no ENTRY gets a provider or a
// work flow id.
func TestREQ053CtxEntryDefaultsAbsentGiveNone(t *testing.T) {
	wt, compiled := edTemplate(t)
	for _, mode := range strictModes(compiled) {
		for _, format := range cdrFormats {
			t.Run(format+"/"+mode.name, func(t *testing.T) {
				comp, err := decodeFormat(t, format, wt, edBody(nil), mode.opts...)
				if err != nil {
					t.Fatalf("decode: %v", err)
				}
				doc := canonicalDoc(t, comp)
				for _, tg := range []edTarget{
					{"ACTION", []string{"ism_transition"}},
					{"ACTIVITY", []string{"timing"}},
					{"INSTRUCTION", []string{"narrative"}},
					{"OBSERVATION", []string{"provider"}},
					{"ACTION", []string{"workflow_id"}},
				} {
					for _, obj := range nodesOf(doc, tg.typ) {
						if got := memberAt(obj, tg.members...); got != nil {
							t.Errorf("%s = %s, want none", tg, mustJSON(t, got))
						}
					}
				}
				if got := doc["links"]; got != nil {
					t.Errorf("COMPOSITION.links = %s, want none", mustJSON(t, got))
				}
			})
		}
	}
}

// TestREQ053CtxWorkflowIDFallbacks — REQ-053: a ctx/work_flow_id that spells
// no |id_scheme takes ctx/id_scheme, else ctx/id_namespace, and one that
// spells no |namespace takes ctx/namespace, else ctx/id_namespace; its id is
// always a GENERIC_ID.
func TestREQ053CtxWorkflowIDFallbacks(t *testing.T) {
	wt, compiled := edTemplate(t)
	wf := func(extra map[string]any) map[string]any {
		keys := map[string]any{"ctx/work_flow_id|id": "567", "ctx/work_flow_id|type": "ORGANISATION"}
		maps.Copy(keys, extra)
		return keys
	}
	ref := func(scheme, namespace string) map[string]any {
		return map[string]any{
			"_type": "OBJECT_REF", "id": map[string]any{"_type": "GENERIC_ID", "value": "567", "scheme": scheme},
			"namespace": namespace, "type": "ORGANISATION",
		}
	}
	cases := []struct {
		name string
		keys map[string]any
		want map[string]any
	}{
		{
			"scheme from ctx/id_scheme, namespace from ctx/namespace",
			wf(map[string]any{"ctx/id_scheme": refScheme, "ctx/id_namespace": refNamespace, "ctx/namespace": "WF-NS"}),
			ref(refScheme, "WF-NS"),
		},
		{
			"both from ctx/id_namespace",
			wf(map[string]any{"ctx/id_namespace": refNamespace}),
			ref(refNamespace, refNamespace),
		},
		{
			"scheme from ctx/id_scheme, namespace spelled",
			wf(map[string]any{"ctx/id_scheme": refScheme, "ctx/work_flow_id|namespace": "WF-NS"}),
			ref(refScheme, "WF-NS"),
		},
		{
			"suffixes ahead of the ctx/ keys",
			wf(map[string]any{
				"ctx/work_flow_id|id_scheme": "WF-SCHEME", "ctx/work_flow_id|namespace": "WF-NS",
				"ctx/id_scheme": refScheme, "ctx/id_namespace": refNamespace, "ctx/namespace": "OTHER-NS",
			}),
			ref("WF-SCHEME", "WF-NS"),
		},
	}
	for _, tc := range cases {
		for _, mode := range strictModes(compiled) {
			for _, format := range cdrFormats {
				t.Run(tc.name+"/"+format+"/"+mode.name, func(t *testing.T) {
					comp, err := decodeFormat(t, format, wt, edBody(tc.keys), mode.opts...)
					if err != nil {
						t.Fatalf("decode: %v", err)
					}
					for _, e := range []string{"OBSERVATION", "INSTRUCTION", "ACTION"} {
						for _, obj := range nodesOf(canonicalDoc(t, comp), e) {
							if got := obj["workflow_id"]; !jsonEqual(t, got, tc.want) {
								t.Errorf("%s.workflow_id = %s, want %s", e, mustJSON(t, got), mustJSON(t, tc.want))
							}
						}
					}
				})
			}
		}
	}
}

// TestREQ053CtxActionTimeOrder — REQ-053: an ACTION the body gives no time
// takes ctx/action_time, ahead of ctx/time and WithDefaultTime; the two times
// behind it reach the ACTION only in a decode given the template.
func TestREQ053CtxActionTimeOrder(t *testing.T) {
	wt, compiled := edTemplate(t)
	const actionTime = "2022-01-31T10:33:28+01:00"
	withoutStart := func(extra map[string]any) map[string]any {
		body := edBody(extra)
		delete(body, "ctx/time")
		return body
	}
	clock := simplified.WithDefaultTime(callerClock)
	defaulted := callerClock.UTC().Truncate(time.Second).Format(time.RFC3339)
	cases := []struct {
		name string
		body map[string]any
		opts []simplified.Option
		want any
	}{
		{
			"action_time over ctx/time and the default", edBody(map[string]any{"ctx/action_time": actionTime}),
			[]simplified.Option{simplified.WithTemplate(compiled), clock},
			dateTimeJSON(actionTime),
		},
		{
			"action_time over the default", withoutStart(map[string]any{"ctx/action_time": actionTime}),
			[]simplified.Option{simplified.WithTemplate(compiled), clock},
			dateTimeJSON(actionTime),
		},
		{
			"action_time without the template", edBody(map[string]any{"ctx/action_time": actionTime}),
			nil, dateTimeJSON(actionTime),
		},
		{
			"ctx/time over the default", edBody(nil),
			[]simplified.Option{simplified.WithTemplate(compiled), clock},
			dateTimeJSON(edStartTime),
		},
		{
			"the default", withoutStart(nil),
			[]simplified.Option{simplified.WithTemplate(compiled), clock},
			dateTimeJSON(defaulted),
		},
		{"ctx/time without the template", edBody(nil), []simplified.Option{clock}, nil},
	}
	for _, tc := range cases {
		for _, format := range cdrFormats {
			t.Run(tc.name+"/"+format, func(t *testing.T) {
				comp, err := decodeFormat(t, format, wt, tc.body, append([]simplified.Option{simplified.WithStrict()}, tc.opts...)...)
				if err != nil {
					t.Fatalf("decode: %v", err)
				}
				for _, action := range nodesOf(canonicalDoc(t, comp), "ACTION") {
					if got := action["time"]; !jsonEqual(t, got, tc.want) {
						t.Errorf("ACTION.time = %s, want %s", mustJSON(t, got), mustJSON(t, tc.want))
					}
				}
			})
		}
	}
}

// TestREQ053CtxHistoryOriginOrder — REQ-053: a HISTORY the body gives no
// origin takes ctx/history_origin ahead of the earliest event time, and an
// event the body gives no time takes that origin in a decode given the
// template; without the template the earliest event time reaches no HISTORY.
func TestREQ053CtxHistoryOriginOrder(t *testing.T) {
	wt, compiled := edTemplate(t)
	const origin = "2021-12-20T15:02:58+01:00"
	noEventTime := edBody(map[string]any{"ctx/history_origin": origin})
	delete(noEventTime, edObservation+"/any_event:0/time")
	cases := []struct {
		name             string
		body             map[string]any
		opts             []simplified.Option
		wantOrigin, want any
	}{
		{
			"over the earliest event time", edBody(map[string]any{"ctx/history_origin": origin}),
			[]simplified.Option{simplified.WithTemplate(compiled)},
			dateTimeJSON(origin), dateTimeJSON(edEventTime),
		},
		{
			"an event with no time takes it", noEventTime,
			[]simplified.Option{simplified.WithTemplate(compiled)},
			dateTimeJSON(origin), dateTimeJSON(origin),
		},
		{"without the template", noEventTime, nil, dateTimeJSON(origin), nil},
		{
			"the earliest event time with the template", edBody(nil),
			[]simplified.Option{simplified.WithTemplate(compiled)},
			dateTimeJSON(edEventTime), dateTimeJSON(edEventTime),
		},
		{"none without the template", edBody(nil), nil, nil, dateTimeJSON(edEventTime)},
	}
	for _, tc := range cases {
		for _, format := range cdrFormats {
			t.Run(tc.name+"/"+format, func(t *testing.T) {
				comp, err := decodeFormat(t, format, wt, tc.body, append([]simplified.Option{simplified.WithStrict()}, tc.opts...)...)
				if err != nil {
					t.Fatalf("decode: %v", err)
				}
				for _, obs := range nodesOf(canonicalDoc(t, comp), "OBSERVATION") {
					if got := memberAt(obs, "data", "origin"); !jsonEqual(t, got, tc.wantOrigin) {
						t.Errorf("OBSERVATION.data.origin = %s, want %s", mustJSON(t, got), mustJSON(t, tc.wantOrigin))
					}
					events, _ := memberAt(obs, "data", "events").([]any)
					for _, e := range events {
						event, _ := e.(map[string]any)
						if got := event["time"]; !jsonEqual(t, got, tc.want) {
							t.Errorf("EVENT.time = %s, want %s", mustJSON(t, got), mustJSON(t, tc.want))
						}
					}
				}
			})
		}
	}
}

// TestREQ053CtxEntryDefaultRefusals — REQ-053: decode refuses, naming the key
// and wrapping ErrUnsupportedDatatype, a current state that is neither a code
// nor a rubric of the instruction states group, an empty provider name or
// instruction narrative, a work flow id that nothing gives a scheme, and a
// provider id with no ctx/id_namespace; a work flow id or a link missing a
// suffix the grammar requires is refused naming that suffix's key, and a link
// index with a gap is refused with ErrUnknownPath.
func TestREQ053CtxEntryDefaultRefusals(t *testing.T) {
	wt, compiled := edTemplate(t)
	cases := []struct {
		name string
		keys map[string]any
		want error
		key  string
	}{
		{
			"current state outside the group",
			map[string]any{"ctx/action_ism_transition_current_state": "finished"},
			simplified.ErrUnsupportedDatatype, "ctx/action_ism_transition_current_state",
		},
		{
			"current state of another group",
			map[string]any{"ctx/action_ism_transition_current_state": "548"},
			simplified.ErrUnsupportedDatatype, "ctx/action_ism_transition_current_state",
		},
		{
			"empty current state",
			map[string]any{"ctx/action_ism_transition_current_state": ""},
			simplified.ErrUnsupportedDatatype, "ctx/action_ism_transition_current_state",
		},
		{
			"empty provider name",
			map[string]any{"ctx/provider_name": ""},
			simplified.ErrUnsupportedDatatype, "ctx/provider_name",
		},
		{
			"empty instruction narrative",
			map[string]any{"ctx/instruction_narrative": ""},
			simplified.ErrUnsupportedDatatype, "ctx/instruction_narrative",
		},
		{"work flow id with no scheme", map[string]any{
			"ctx/work_flow_id|id": "567", "ctx/work_flow_id|namespace": "WF-NS", "ctx/work_flow_id|type": "ORGANISATION",
		}, simplified.ErrUnsupportedDatatype, "ctx/work_flow_id|id"},
		{"work flow id with no namespace", map[string]any{
			"ctx/work_flow_id|id": "567", "ctx/work_flow_id|id_scheme": "WF-SCHEME", "ctx/work_flow_id|type": "ORGANISATION",
		}, simplified.ErrUnsupportedDatatype, "ctx/work_flow_id|namespace"},
		{"work flow id with no type", map[string]any{
			"ctx/work_flow_id|id": "567", "ctx/id_namespace": refNamespace,
		}, simplified.ErrUnsupportedDatatype, "ctx/work_flow_id|type"},
		{"work flow id with no id", map[string]any{
			"ctx/work_flow_id|type": "ORGANISATION", "ctx/id_namespace": refNamespace,
		}, simplified.ErrUnsupportedDatatype, "ctx/work_flow_id|id"},
		{
			"provider id with no namespace",
			map[string]any{"ctx/provider_id": "123", "ctx/id_scheme": refScheme},
			simplified.ErrUnsupportedDatatype, "ctx/provider_id",
		},
		{
			"action time not a string",
			map[string]any{"ctx/action_time": 5},
			simplified.ErrUnsupportedDatatype, "ctx/action_time",
		},
		{
			"link with no target",
			map[string]any{"ctx/link:0|type": "problem", "ctx/link:0|meaning": "note"},
			simplified.ErrUnsupportedDatatype, "ctx/link:0",
		},
		{"link index gap", map[string]any{
			"ctx/link:0|type": "a", "ctx/link:0|meaning": "a", "ctx/link:0|target": "ehr://a",
			"ctx/link:2|type": "c", "ctx/link:2|meaning": "c", "ctx/link:2|target": "ehr://c",
		}, simplified.ErrUnknownPath, "ctx/link:2"},
		{"link bad index", map[string]any{"ctx/link:x|type": "a"}, simplified.ErrUnknownPath, "ctx/link:x|type"},
		{"link with and without an index", map[string]any{
			"ctx/link|type": "a", "ctx/link|meaning": "a", "ctx/link|target": "ehr://a",
			"ctx/link:0|type": "a", "ctx/link:0|meaning": "a", "ctx/link:0|target": "ehr://a",
		}, simplified.ErrUnknownPath, "ctx/link:0"},
	}
	for _, tc := range cases {
		for _, mode := range shorthandModes(compiled) {
			t.Run(tc.name+"/"+mode.name, func(t *testing.T) {
				for _, format := range cdrFormats {
					_, err := decodeFormat(t, format, wt, edBody(tc.keys), mode.opts...)
					if !errors.Is(err, tc.want) {
						t.Fatalf("%s decode(%v) = %v, want %v", format, tc.keys, err, tc.want)
					}
					if !strings.Contains(err.Error(), tc.key) {
						t.Errorf("%s decode error %q does not name %q", format, err, tc.key)
					}
				}
			})
		}
	}
}

// TestREQ170CtxEntryDefaultSpellingsUnread — REQ-170: an entry default's key
// with a suffix or an index the table does not give it is unmatched content:
// ignored by default, reported by WithUnmatched and refused under WithStrict.
func TestREQ170CtxEntryDefaultSpellingsUnread(t *testing.T) {
	wt, compiled := edTemplate(t)
	keys := []string{
		"ctx/provider_name:0", "ctx/provider_name|value", "ctx/provider_id|id",
		"ctx/work_flow_id", "ctx/work_flow_id|id_namespace", "ctx/work_flow_id:0|id",
		"ctx/namespace|value", "ctx/action_time:0", "ctx/action_time|value",
		"ctx/action_ism_transition_current_state|code", "ctx/activity_timing|formalism",
		"ctx/history_origin|value", "ctx/instruction_narrative:1",
		"ctx/link:0", "ctx/link:0|preferred_term", "ctx/link_type",
	}
	for _, key := range keys {
		for _, mode := range shorthandModes(compiled) {
			for _, format := range cdrFormats {
				t.Run(key+"/"+format+"/"+mode.name, func(t *testing.T) {
					body := edBody(map[string]any{key: "x"})
					var reported []string
					opts := append([]simplified.Option{simplified.WithUnmatched(func(p string) { reported = append(reported, p) })}, mode.opts...)
					if _, err := decodeFormat(t, format, wt, body, opts...); err != nil {
						t.Fatalf("decode: %v", err)
					}
					// STRUCTURED reports the member path, a suffix as a
					// member of its field.
					want := key
					if format == "STRUCTURED" {
						want = strings.Replace(key, "|", "/|", 1)
					}
					if !slices.Contains(reported, want) {
						t.Errorf("WithUnmatched reported %q, want %q among them", reported, want)
					}
					strict := append([]simplified.Option{simplified.WithStrict()}, mode.opts...)
					if _, err := decodeFormat(t, format, wt, body, strict...); !errors.Is(err, simplified.ErrUnknownPath) {
						t.Errorf("decode under WithStrict = %v, want ErrUnknownPath", err)
					}
				})
			}
		}
	}
}

// TestREQ053CtxContextChapterExampleDecodes — REQ-053: the context chapter's
// full example, with the keys of its other sections added, decodes under
// WithStrict and WithTemplate against the conformance template, in FLAT and
// STRUCTURED, and each entry default reaches its target.
func TestREQ053CtxContextChapterExampleDecodes(t *testing.T) {
	wt, compiled := edTemplate(t)
	chapter := map[string]any{
		"ctx/language":                               "de",
		"ctx/territory":                              "US",
		"ctx/time":                                   "2021-04-01T12:40:31.418954+02:00",
		"ctx/composer_name":                          "Silvia Blake",
		"ctx/composer_id":                            "123",
		"ctx/id_namespace":                           "HOSPITAL-NS",
		"ctx/id_scheme":                              "HOSPITAL-NS",
		"ctx/work_flow_id|id":                        "567",
		"ctx/work_flow_id|id_scheme":                 "HOSPITAL-NS",
		"ctx/work_flow_id|namespace":                 "HOSPITAL-NS",
		"ctx/work_flow_id|type":                      "ORGANISATION",
		"ctx/participation_name:0":                   "Dr. Marcus Johnson",
		"ctx/participation_function:0":               "requester",
		"ctx/participation_mode:0":                   "face-to-face communication",
		"ctx/participation_id:0":                     "199",
		"ctx/participation_identifiers:0":            "issuer1::assigner1::id1::PERSON;issuer2::assigner2::id2::PERSON",
		"ctx/participation_name:1":                   "Lara Markham",
		"ctx/participation_function:1":               "performer",
		"ctx/participation_id:1":                     "198",
		"ctx/participation_identifiers:1|issuer:0":   "issuer3",
		"ctx/participation_identifiers:1|assigner:0": "assigner3",
		"ctx/participation_identifiers:1|id:0":       "id3",
		"ctx/participation_identifiers:1|type:0":     "PERSON",
		"ctx/participation_identifiers:1|issuer:1":   "issuer4",
		"ctx/participation_identifiers:1|assigner:1": "assigner4",
		"ctx/participation_identifiers:1|id:1":       "id4",
		"ctx/participation_identifiers:1|type:1":     "PERSON",
		"ctx/health_care_facility|name":              "Hospital",
		"ctx/health_care_facility|id":                "9091",
		// The chapter's other sections.
		"ctx/end_time":                            "2021-05-01T12:40:31.418954+02:00",
		"ctx/history_origin":                      "2021-05-01T12:40:31.418954+02:00",
		"ctx/action_time":                         "2021-05-01T12:40:31.418954+02:00",
		"ctx/activity_timing":                     "R4/2022-01-31T10:00:00+01:00/P3M",
		"ctx/provider_name":                       "Silvia Blake",
		"ctx/provider_id":                         "123",
		"ctx/action_ism_transition_current_state": "completed",
		"ctx/instruction_narrative":               "Human readable instruction narrative",
		"ctx/location":                            "Lab B2",
		"ctx/setting":                             "other care",
		"ctx/link:0|type":                         "problem",
		"ctx/link:0|meaning":                      "problem related note",
		"ctx/link:0|target":                       "ehr://ehr.network/347a5490-55ee-4da9-b91a-9bba710f730e",
	}
	body := edBody(nil)
	maps.Copy(body, chapter)
	checks := []struct {
		target edTarget
		want   any
	}{
		{edTarget{"ACTION", []string{"provider", "external_ref"}}, partyRefJSON("123", "HOSPITAL-NS", "HOSPITAL-NS")},
		{edTarget{"OBSERVATION", []string{"workflow_id", "type"}}, "ORGANISATION"},
		{edTarget{"ACTION", []string{"time"}}, dateTimeJSON("2021-05-01T12:40:31.418954+02:00")},
		{edTarget{"ACTION", []string{"ism_transition", "current_state"}}, stateJSON("532", "completed")},
		{edTarget{"ACTIVITY", []string{"timing", "formalism"}}, "timing"},
		{edTarget{"OBSERVATION", []string{"data", "origin"}}, dateTimeJSON("2021-05-01T12:40:31.418954+02:00")},
		{edTarget{"INSTRUCTION", []string{"narrative", "value"}}, "Human readable instruction narrative"},
	}
	for _, format := range cdrFormats {
		t.Run(format, func(t *testing.T) {
			comp, err := decodeFormat(t, format, wt, body,
				simplified.WithStrict(), simplified.WithTemplate(compiled), simplified.WithDefaultTime(callerClock))
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			doc := canonicalDoc(t, comp)
			for _, c := range checks {
				for _, obj := range nodesOf(doc, c.target.typ) {
					if got := memberAt(obj, c.target.members...); !jsonEqual(t, got, c.want) {
						t.Errorf("%s = %s, want %s", c.target, mustJSON(t, got), mustJSON(t, c.want))
					}
				}
			}
			links, _ := doc["links"].([]any)
			if len(links) != 1 {
				t.Errorf("COMPOSITION.links = %s, want one LINK", mustJSON(t, doc["links"]))
			}
		})
	}
}

// TestREQ053CtxEntryDefaultsEncodeNothing — REQ-053: a composition decoded
// through the ctx/ entry defaults encodes every value at its own key, and
// writes none of those keys.
func TestREQ053CtxEntryDefaultsEncodeNothing(t *testing.T) {
	wt, _ := edTemplate(t)
	body := edBody(map[string]any{
		"ctx/provider_name": "Dr. Provider", "ctx/action_time": "2022-01-31T10:33:28+01:00",
		"ctx/work_flow_id|id": "567", "ctx/work_flow_id|id_scheme": "WF-SCHEME",
		"ctx/namespace": "WF-NS", "ctx/work_flow_id|type": "ORGANISATION",
		"ctx/action_ism_transition_current_state": "completed",
		"ctx/activity_timing":                     "R1",
		"ctx/history_origin":                      "2021-12-20T15:02:58+01:00",
		"ctx/instruction_narrative":               "narrative",
		"ctx/link:0|type":                         "problem", "ctx/link:0|meaning": "note", "ctx/link:0|target": "ehr://a",
	})
	comp, err := simplified.UnmarshalFlat(mustJSON(t, body), wt, simplified.WithStrict())
	if err != nil {
		t.Fatalf("UnmarshalFlat: %v", err)
	}
	out, err := simplified.MarshalFlat(comp, wt)
	if err != nil {
		t.Fatalf("MarshalFlat: %v", err)
	}
	flat := unmarshalFlatKeys(t, out)
	for _, k := range slices.Sorted(maps.Keys(flat)) {
		for _, read := range []string{
			"ctx/provider", "ctx/work_flow_id", "ctx/namespace", "ctx/action", "ctx/activity",
			"ctx/history", "ctx/instruction", "ctx/link",
		} {
			if strings.HasPrefix(k, read) {
				t.Errorf("MarshalFlat() wrote %q", k)
			}
		}
	}
	for key, want := range map[string]any{
		edObservation + "/_provider|name":               "Dr. Provider",
		edAction + "/time":                              "2022-01-31T10:33:28+01:00",
		edAction + "/_work_flow_id|namespace":           "WF-NS",
		edAction + "/ism_transition/current_state|code": "532",
		edInstruction + "/current_activity/timing":      "R1",
		edObservation + "/history_origin":               "2021-12-20T15:02:58+01:00",
		edInstruction + "/narrative":                    "narrative",
		edRoot + "/_link:0|target":                      "ehr://a",
	} {
		if flat[key] != want {
			t.Errorf("MarshalFlat()[%q] = %#v, want %#v", key, flat[key], want)
		}
	}
}

// unmarshalFlatKeys reads a FLAT document into its keys.
func unmarshalFlatKeys(t *testing.T, data []byte) map[string]any {
	t.Helper()
	comp := map[string]any{}
	if err := json.Unmarshal(data, &comp); err != nil {
		t.Fatalf("unmarshal FLAT: %v", err)
	}
	return comp
}
