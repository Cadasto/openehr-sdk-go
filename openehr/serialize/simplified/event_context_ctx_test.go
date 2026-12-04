package simplified_test

// REQ-053, REQ-140 — the EVENT_CONTEXT optionals in the ctx/ short forms the
// reference CDRs read (issue 532). Encode writes end_time, location and a
// facility that is a name alone as ctx/end_time, ctx/location and
// ctx/health_care_facility|name, and keeps every other facility and every
// participation under `<root>/context`. Decode reads the ctx/ forms beside the
// underscore spellings, which must agree with them. The ctx/ participations
// are defaults, as in the reference: they fill the context's participations
// and the other_participations of every ENTRY that has none of its own.

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/canjson"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/simplified"
	"github.com/cadasto/openehr-sdk-go/testkit/fixtures"
)

// The corpus template the cases run on: it constrains no EVENT_CONTEXT
// attribute, and holds one EVALUATION.
const (
	ecTemplateID = "minimal_evaluation.en.v1"
	ecRoot       = "minimal"
	ecEntry      = "minimal/minimal:0"
	ecEndTime    = "2021-09-21T22:00:00Z"
	ecLocation   = "Ward 3"
	ecFacility   = "Hospital"
)

// ecBody is a body over the template with the mandatory context, a start time
// and the EVALUATION's one leaf, with extra merged over it.
func ecBody(extra map[string]any) map[string]any {
	body := map[string]any{
		"ctx/language":                  "en",
		"ctx/territory":                 "NL",
		"ctx/composer_name":             "Composer",
		"ctx/time":                      "2021-09-21T21:00:00Z",
		ecEntry + "/quantity|magnitude": 78.5,
		ecEntry + "/quantity|unit":      "kg",
	}
	maps.Copy(body, extra)
	return body
}

// ecComposition is the corpus composition of the template, whose context
// carries one participation, with end_time, location and a facility that is
// a name alone added.
func ecComposition(t *testing.T) *rm.Composition {
	t.Helper()
	raw, err := os.ReadFile(fixtures.CompositionJSON(ecTemplateID))
	if err != nil {
		t.Fatalf("read %s: %v", ecTemplateID, err)
	}
	var comp rm.Composition
	if err := canjson.Unmarshal(raw, &comp); err != nil {
		t.Fatalf("canjson.Unmarshal(%s): %v", ecTemplateID, err)
	}
	if comp.Context == nil || len(comp.Context.Participations) != 1 {
		t.Fatalf("fixture: %s's context = %+v, want one with one participation", ecTemplateID, comp.Context)
	}
	comp.Context.EndTime = &rm.DVDateTime{Value: ecEndTime}
	comp.Context.Location = new(ecLocation)
	comp.Context.HealthCareFacility = &rm.PartyIdentified{Name: new(ecFacility)}
	return &comp
}

// marshalFlatMap encodes comp as FLAT and returns its keys.
func marshalFlatMap(t *testing.T, comp *rm.Composition) map[string]any {
	t.Helper()
	wt, _ := templateOf(t, ecTemplateID)
	out, err := simplified.MarshalFlat(comp, wt)
	if err != nil {
		t.Fatalf("MarshalFlat: %v", err)
	}
	var flat map[string]any
	if err := json.Unmarshal(out, &flat); err != nil {
		t.Fatal(err)
	}
	return flat
}

// TestREQ053EventContextEncodesCtxSpellings — REQ-053, REQ-140: encode writes
// end_time, location and a facility that is a name alone in the ctx/ forms,
// and none of them under `<root>/context`. A participation keeps its
// underscore spelling, and no ctx/ participation key is written.
func TestREQ053EventContextEncodesCtxSpellings(t *testing.T) {
	flat := marshalFlatMap(t, ecComposition(t))
	for key, want := range map[string]any{
		"ctx/end_time":                                ecEndTime,
		"ctx/location":                                ecLocation,
		"ctx/health_care_facility|name":               ecFacility,
		ecRoot + "/context/_participation:0|function": "legal guardian consent author",
		ecRoot + "/context/_participation:0|name":     "Alexandra Alamo",
	} {
		if flat[key] != want {
			t.Errorf("MarshalFlat()[%q] = %#v, want %#v", key, flat[key], want)
		}
	}
	for key := range flat {
		for _, old := range []string{"/context/_end_time", "/context/_location", "/context/_health_care_facility"} {
			if strings.Contains(key, old) {
				t.Errorf("MarshalFlat() wrote %q; the field travels in its ctx/ form", key)
			}
		}
		if strings.HasPrefix(key, "ctx/participation") {
			t.Errorf("MarshalFlat() wrote %q; a participation keeps its underscore spelling", key)
		}
	}
}

// TestREQ053EventContextFacilityFallsBackToUnderscore — REQ-053, REQ-140: a
// facility the name alone does not hold is written whole under
// `<root>/context/_health_care_facility`, and no ctx/ facility key is written.
func TestREQ053EventContextFacilityFallsBackToUnderscore(t *testing.T) {
	facility := ecRoot + "/context/_health_care_facility"
	cases := []struct {
		name     string
		facility rm.PartyIdentifiedLike
		want     map[string]any
	}{
		{
			name: "a reference beside the name",
			facility: &rm.PartyIdentified{Name: new(ecFacility), ExternalRef: &rm.PartyRef{
				ID: &rm.HierObjectID{Value: "9091"}, Namespace: "HOSPITAL-NS", Type: "PARTY",
			}},
			want: map[string]any{facility + "|name": ecFacility, facility + "|id": "9091"},
		},
		{
			name:     "an identifier beside the name",
			facility: &rm.PartyIdentified{Name: new(ecFacility), Identifiers: []rm.DVIdentifier{{ID: "122"}}},
			want:     map[string]any{facility + "|name": ecFacility, facility + "/_identifier:0|id": "122"},
		},
		{
			name: "a related party",
			facility: &rm.PartyRelated{
				Name: new(ecFacility),
				Relationship: rm.DVCodedText{DVText: rm.DVText{Value: "mother"}, DefiningCode: rm.CodePhrase{
					TerminologyID: rm.TerminologyID{Value: "openehr"}, CodeString: "10",
				}},
			},
			want: map[string]any{facility + "|name": ecFacility, facility + "/relationship|code": "10"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			comp := ecComposition(t)
			comp.Context.HealthCareFacility = tc.facility
			flat := marshalFlatMap(t, comp)
			for key, want := range tc.want {
				if flat[key] != want {
					t.Errorf("MarshalFlat()[%q] = %#v, want %#v", key, flat[key], want)
				}
			}
			if v, has := flat["ctx/health_care_facility|name"]; has {
				t.Errorf("MarshalFlat() wrote ctx/health_care_facility|name = %#v for a facility the name alone does not hold", v)
			}
		})
	}
}

// TestREQ053EventContextStructuredEncodesCtx — REQ-053: STRUCTURED encode
// writes the three fields in the ctx object.
func TestREQ053EventContextStructuredEncodesCtx(t *testing.T) {
	wt, _ := templateOf(t, ecTemplateID)
	out, err := simplified.MarshalStructured(ecComposition(t), wt)
	if err != nil {
		t.Fatalf("MarshalStructured: %v", err)
	}
	var doc struct {
		Ctx map[string]any `json:"ctx"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Ctx["end_time"] != ecEndTime || doc.Ctx["location"] != ecLocation {
		t.Errorf("MarshalStructured() ctx = %v, want end_time %q and location %q", doc.Ctx, ecEndTime, ecLocation)
	}
	facility, _ := doc.Ctx["health_care_facility"].(map[string]any)
	if facility["|name"] != ecFacility {
		t.Errorf("MarshalStructured() ctx.health_care_facility = %#v, want {\"|name\": %q}", doc.Ctx["health_care_facility"], ecFacility)
	}
}

// TestREQ053EventContextRoundTrips — REQ-053, REQ-140: a composition whose
// context carries end_time, location, a facility that is a name alone and a
// participation decodes from its own FLAT and STRUCTURED to itself, with the
// template and without it.
func TestREQ053EventContextRoundTrips(t *testing.T) {
	wt, compiled := templateOf(t, ecTemplateID)
	comp := ecComposition(t)
	want := canonicalDoc(t, comp)["context"]
	flat, err := simplified.MarshalFlat(comp, wt)
	if err != nil {
		t.Fatalf("MarshalFlat: %v", err)
	}
	structured, err := simplified.MarshalStructured(comp, wt)
	if err != nil {
		t.Fatalf("MarshalStructured: %v", err)
	}
	for _, mode := range strictModes(compiled) {
		for name, decode := range map[string]func() (*rm.Composition, error){
			"FLAT":       func() (*rm.Composition, error) { return simplified.UnmarshalFlat(flat, wt, mode.opts...) },
			"STRUCTURED": func() (*rm.Composition, error) { return simplified.UnmarshalStructured(structured, wt, mode.opts...) },
		} {
			t.Run(name+"/"+mode.name, func(t *testing.T) {
				got, err := decode()
				if err != nil {
					t.Fatalf("decode: %v", err)
				}
				if ctx := canonicalDoc(t, got)["context"]; !jsonEqual(t, ctx, want) {
					t.Errorf("decoded context = %s, want %s", mustJSON(t, ctx), mustJSON(t, want))
				}
			})
		}
	}
}

// TestREQ053EventContextCtxKeysDecode — REQ-053: decode reads ctx/end_time,
// ctx/location and ctx/health_care_facility|name onto the context, in FLAT
// and STRUCTURED, under strict, with the template and without it.
func TestREQ053EventContextCtxKeysDecode(t *testing.T) {
	wt, compiled := templateOf(t, ecTemplateID)
	body := ecBody(map[string]any{
		"ctx/end_time":                  ecEndTime,
		"ctx/location":                  ecLocation,
		"ctx/health_care_facility|name": ecFacility,
	})
	for _, mode := range strictModes(compiled) {
		for _, format := range cdrFormats {
			t.Run(format+"/"+mode.name, func(t *testing.T) {
				comp, err := decodeFormat(t, format, wt, body, mode.opts...)
				if err != nil {
					t.Fatalf("decode: %v", err)
				}
				ec := comp.Context
				if ec == nil {
					t.Fatal("decoded no context")
				}
				if ec.EndTime == nil || ec.EndTime.Value != ecEndTime {
					t.Errorf("end_time = %+v, want %s", ec.EndTime, ecEndTime)
				}
				if ec.Location == nil || *ec.Location != ecLocation {
					t.Errorf("location = %v, want %s", ec.Location, ecLocation)
				}
				p, ok := ec.HealthCareFacility.(*rm.PartyIdentified)
				if !ok || p.Name == nil || *p.Name != ecFacility || p.ExternalRef != nil || len(p.Identifiers) != 0 {
					t.Errorf("health_care_facility = %#v, want a PARTY_IDENTIFIED named %s alone", ec.HealthCareFacility, ecFacility)
				}
			})
		}
	}
}

// TestREQ053EventContextEmptyCtxEndTimeIsAbsent — REQ-053: ctx/end_time
// spells a DV_DATE_TIME, so an empty one is absent, as an empty ctx/time is.
func TestREQ053EventContextEmptyCtxEndTimeIsAbsent(t *testing.T) {
	wt, _ := templateOf(t, ecTemplateID)
	for _, format := range cdrFormats {
		comp, err := decodeFormat(t, format, wt, ecBody(map[string]any{"ctx/end_time": ""}), simplified.WithStrict())
		if err != nil {
			t.Fatalf("%s decode: %v", format, err)
		}
		if comp.Context == nil || comp.Context.EndTime != nil {
			t.Errorf("%s: context = %+v, want one with no end_time", format, comp.Context)
		}
	}
}

// TestREQ053EventContextSpellingsMustAgree — REQ-053: a field given in its
// ctx/ form and under `<root>/context` is read once where the two agree, and
// refused with ErrUnknownPath naming both keys where they differ. A facility
// name in the ctx/ form must be the name of the underscore facility, which is
// then kept whole.
func TestREQ053EventContextSpellingsMustAgree(t *testing.T) {
	wt, compiled := templateOf(t, ecTemplateID)
	endTime, location := ecRoot+"/context/_end_time", ecRoot+"/context/_location"
	facility := ecRoot + "/context/_health_care_facility"
	refused := []struct {
		name   string
		extra  map[string]any
		keys   []string
		absent string // a null key the error must not name
	}{
		{"end_time", map[string]any{"ctx/end_time": ecEndTime, endTime: "2020-01-01T00:00:00Z"}, []string{"ctx/end_time", endTime}, ""},
		{"location", map[string]any{"ctx/location": ecLocation, location: "Ward 4"}, []string{"ctx/location", location}, ""},
		{"facility name", map[string]any{"ctx/health_care_facility|name": ecFacility, facility + "|name": "Clinic"}, []string{"ctx/health_care_facility|name", facility + "|name"}, ""},
		{"facility without a name", map[string]any{"ctx/health_care_facility|name": ecFacility, facility + "|id": "9091", facility + "|id_namespace": "HOSPITAL-NS"}, []string{"ctx/health_care_facility|name", facility + "|id"}, ""},
		{"facility with a null name", map[string]any{"ctx/health_care_facility|name": ecFacility, facility + "|name": nil, facility + "|id": "9091", facility + "|id_namespace": "HOSPITAL-NS"}, []string{"ctx/health_care_facility|name", facility + "|id"}, facility + "|name"},
	}
	for _, tc := range refused {
		for _, mode := range shorthandModes(compiled) {
			t.Run("refused/"+tc.name+"/"+mode.name, func(t *testing.T) {
				_, err := simplified.UnmarshalFlat(mustJSON(t, ecBody(tc.extra)), wt, mode.opts...)
				if !errors.Is(err, simplified.ErrUnknownPath) {
					t.Fatalf("UnmarshalFlat(%v) = %v, want ErrUnknownPath", tc.extra, err)
				}
				for _, k := range tc.keys {
					if !strings.Contains(err.Error(), strconv.Quote(k)) {
						t.Errorf("UnmarshalFlat error %q does not name %q", err, k)
					}
				}
				if tc.absent != "" && strings.Contains(err.Error(), strconv.Quote(tc.absent)) {
					t.Errorf("UnmarshalFlat error %q names %q, which holds null", err, tc.absent)
				}
				// STRUCTURED reaches decode with every segment indexed, so the
				// underscore key is named in that spelling, under the root.
				_, err = decodeFormat(t, "STRUCTURED", wt, ecBody(tc.extra), mode.opts...)
				if !errors.Is(err, simplified.ErrUnknownPath) {
					t.Fatalf("STRUCTURED decode = %v, want ErrUnknownPath", err)
				}
				if !strings.Contains(err.Error(), strconv.Quote(tc.keys[0])) || !strings.Contains(err.Error(), `"`+ecRoot) {
					t.Errorf("STRUCTURED decode error %q does not name %q and the body key under %q", err, tc.keys[0], ecRoot)
				}
			})
		}
	}

	agree := ecBody(map[string]any{
		"ctx/end_time": ecEndTime, endTime: ecEndTime,
		"ctx/location": ecLocation, location: ecLocation,
		"ctx/health_care_facility|name": ecFacility, facility + "|name": ecFacility, facility + "|id": "9091", facility + "|id_namespace": "HOSPITAL-NS",
	})
	for _, format := range cdrFormats {
		t.Run("agree/"+format, func(t *testing.T) {
			comp, err := decodeFormat(t, format, wt, agree, simplified.WithStrict())
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			ec := comp.Context
			if ec == nil || ec.EndTime == nil || ec.EndTime.Value != ecEndTime || ec.Location == nil || *ec.Location != ecLocation {
				t.Fatalf("context = %+v, want end_time %s and location %s", ec, ecEndTime, ecLocation)
			}
			p, ok := ec.HealthCareFacility.(*rm.PartyIdentified)
			if !ok || p.Name == nil || *p.Name != ecFacility || p.ExternalRef == nil {
				t.Errorf("health_care_facility = %#v, want the underscore facility, named %s with its reference", ec.HealthCareFacility, ecFacility)
			}
		})
	}
}

// ctxParticipation is the PARTICIPATION the ctx/ participation keys of the
// cases spell, in canonical JSON.
func ctxParticipation(name string) map[string]any {
	p := map[string]any{
		"_type":    "PARTICIPATION",
		"function": map[string]any{"_type": "DV_TEXT", "value": "requester"},
		"mode": map[string]any{
			"_type": "DV_CODED_TEXT", "value": "face-to-face communication",
			"defining_code": map[string]any{
				"_type":          "CODE_PHRASE",
				"terminology_id": map[string]any{"_type": "TERMINOLOGY_ID", "value": "openehr"},
				"code_string":    "216",
			},
		},
		"performer": map[string]any{"_type": "PARTY_SELF"},
	}
	if name != "" {
		p["performer"] = map[string]any{"_type": "PARTY_IDENTIFIED", "name": name}
	}
	return p
}

// participationsOf returns the canonical JSON of attr on the composition's
// context and of its EVALUATION's other_participations.
func participationsOf(t *testing.T, comp *rm.Composition) (context, entry any) {
	t.Helper()
	doc := canonicalDoc(t, comp)
	ec, _ := doc["context"].(map[string]any)
	content, _ := doc["content"].([]any)
	if len(content) != 1 {
		t.Fatalf("content = %v, want one EVALUATION", content)
	}
	evaluation, _ := content[0].(map[string]any)
	return ec["participations"], evaluation["other_participations"]
}

// TestREQ053CtxParticipationsFanOut — REQ-053: the ctx/ participation keys
// spell one PARTICIPATION per index, which fills the context's participations
// and every ENTRY's other_participations where the body gives none, and
// leaves alone a list the body gives.
func TestREQ053CtxParticipationsFanOut(t *testing.T) {
	wt, compiled := templateOf(t, ecTemplateID)
	ctxKeys := map[string]any{
		"ctx/participation_name:0":     "Dr. Marcus Johnson",
		"ctx/participation_function:0": "requester",
		"ctx/participation_mode:0":     "face-to-face communication",
	}
	fromCtx := []any{ctxParticipation("Dr. Marcus Johnson")}
	own := []any{map[string]any{
		"_type":     "PARTICIPATION",
		"function":  map[string]any{"_type": "DV_TEXT", "value": "own"},
		"performer": map[string]any{"_type": "PARTY_IDENTIFIED", "name": "Own"},
	}}
	cases := []struct {
		name                   string
		extra                  map[string]any
		wantContext, wantEntry any
	}{
		{"into both", nil, fromCtx, fromCtx},
		{
			"not over the entry's own",
			map[string]any{ecEntry + "/_other_participation:0|function": "own", ecEntry + "/_other_participation:0|name": "Own"},
			fromCtx, own,
		},
		{
			"not over the context's own",
			map[string]any{ecRoot + "/context/_participation:0|function": "own", ecRoot + "/context/_participation:0|name": "Own"},
			own, fromCtx,
		},
	}
	for _, tc := range cases {
		body := ecBody(ctxKeys)
		maps.Copy(body, tc.extra)
		for _, mode := range strictModes(compiled) {
			for _, format := range cdrFormats {
				t.Run(tc.name+"/"+format+"/"+mode.name, func(t *testing.T) {
					comp, err := decodeFormat(t, format, wt, body, mode.opts...)
					if err != nil {
						t.Fatalf("decode: %v", err)
					}
					gotContext, gotEntry := participationsOf(t, comp)
					if !jsonEqual(t, gotContext, tc.wantContext) {
						t.Errorf("context participations = %s, want %s", mustJSON(t, gotContext), mustJSON(t, tc.wantContext))
					}
					if !jsonEqual(t, gotEntry, tc.wantEntry) {
						t.Errorf("EVALUATION other_participations = %s, want %s", mustJSON(t, gotEntry), mustJSON(t, tc.wantEntry))
					}
				})
			}
		}
	}
}

// TestREQ053CtxParticipationSpellings — REQ-053: a ctx/ participation key
// with no index is the :0 one; the mode is named by its code or its rubric;
// a participation with no name has the record subject as its performer; each
// index is one PARTICIPATION.
func TestREQ053CtxParticipationSpellings(t *testing.T) {
	wt, _ := templateOf(t, ecTemplateID)
	cases := []struct {
		name string
		keys map[string]any
		want []any
	}{
		{
			"unindexed",
			map[string]any{"ctx/participation_name": "Dr. Marcus Johnson", "ctx/participation_function": "requester", "ctx/participation_mode": "face-to-face communication"},
			[]any{ctxParticipation("Dr. Marcus Johnson")},
		},
		{
			"unindexed beside an equal :0",
			map[string]any{"ctx/participation_name": "Dr. Marcus Johnson", "ctx/participation_name:0": "Dr. Marcus Johnson", "ctx/participation_function": "requester", "ctx/participation_mode": "216"},
			[]any{ctxParticipation("Dr. Marcus Johnson")},
		},
		{
			"mode by code beside its rubric at :0",
			map[string]any{"ctx/participation_name": "Dr. Marcus Johnson", "ctx/participation_function": "requester", "ctx/participation_mode": "216", "ctx/participation_mode:0": "face-to-face communication"},
			[]any{ctxParticipation("Dr. Marcus Johnson")},
		},
		{
			"mode by code",
			map[string]any{"ctx/participation_name:0": "Dr. Marcus Johnson", "ctx/participation_function:0": "requester", "ctx/participation_mode:0": "216"},
			[]any{ctxParticipation("Dr. Marcus Johnson")},
		},
		{
			"no name",
			map[string]any{"ctx/participation_function:0": "requester", "ctx/participation_mode:0": "face-to-face communication"},
			[]any{ctxParticipation("")},
		},
		{
			"two indexes",
			map[string]any{
				"ctx/participation_name": "Dr. Marcus Johnson", "ctx/participation_function": "requester", "ctx/participation_mode": "216",
				"ctx/participation_function:1": "requester", "ctx/participation_mode:1": "face-to-face communication",
			},
			[]any{ctxParticipation("Dr. Marcus Johnson"), ctxParticipation("")},
		},
	}
	for _, tc := range cases {
		for _, format := range cdrFormats {
			t.Run(tc.name+"/"+format, func(t *testing.T) {
				comp, err := decodeFormat(t, format, wt, ecBody(tc.keys), simplified.WithStrict())
				if err != nil {
					t.Fatalf("decode: %v", err)
				}
				gotContext, gotEntry := participationsOf(t, comp)
				if !jsonEqual(t, gotContext, tc.want) || !jsonEqual(t, gotEntry, tc.want) {
					t.Errorf("participations: context %s, EVALUATION %s, want %s in both", mustJSON(t, gotContext), mustJSON(t, gotEntry), mustJSON(t, tc.want))
				}
			})
		}
	}
}

// TestREQ053CtxParticipationRefusals — REQ-053: a ctx/ participation the RM
// cannot hold is refused naming the key: one with no function, a mode outside
// the openEHR participation mode group, an empty name, a sparse index run, and
// an unindexed key that disagrees with its :0 spelling.
func TestREQ053CtxParticipationRefusals(t *testing.T) {
	wt, _ := templateOf(t, ecTemplateID)
	cases := []struct {
		name string
		keys map[string]any
		want error
		key  string
	}{
		{"no function", map[string]any{"ctx/participation_name:0": "Dr. Marcus Johnson"}, simplified.ErrUnsupportedDatatype, "ctx/participation_name:0"},
		{"unknown mode", map[string]any{"ctx/participation_function:0": "requester", "ctx/participation_mode:0": "telepathy"}, simplified.ErrUnsupportedDatatype, "ctx/participation_mode:0"},
		{"empty name", map[string]any{"ctx/participation_function:0": "requester", "ctx/participation_name:0": ""}, simplified.ErrUnsupportedDatatype, "ctx/participation_name:0"},
		{"sparse index", map[string]any{"ctx/participation_function:1": "requester"}, simplified.ErrUnknownPath, "ctx/participation_function:1"},
		{"disagreeing :0", map[string]any{"ctx/participation_function": "requester", "ctx/participation_function:0": "performer"}, simplified.ErrUnknownPath, "ctx/participation_function:0"},
		{"empty facility name", map[string]any{"ctx/health_care_facility|name": ""}, simplified.ErrUnsupportedDatatype, "ctx/health_care_facility|name"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := simplified.UnmarshalFlat(mustJSON(t, ecBody(tc.keys)), wt)
			if !errors.Is(err, tc.want) {
				t.Fatalf("UnmarshalFlat(%v) = %v, want %v", tc.keys, err, tc.want)
			}
			if !strings.Contains(err.Error(), tc.key) {
				t.Errorf("UnmarshalFlat error %q does not name %q", err, tc.key)
			}
			if _, err := decodeFormat(t, "STRUCTURED", wt, ecBody(tc.keys)); !errors.Is(err, tc.want) {
				t.Errorf("STRUCTURED decode = %v, want %v", err, tc.want)
			}
		})
	}
}

// TestREQ170CtxContextKeysNotReadAreUnmatched — REQ-170: a ctx/ participation
// key other than the name, function, mode, id and identifiers, an identifier
// key with no index or with a suffix outside DV_IDENTIFIER's, and a facility
// suffix other than |name and |id, are unmatched content, reported and not
// read.
func TestREQ170CtxContextKeysNotReadAreUnmatched(t *testing.T) {
	wt, _ := templateOf(t, ecTemplateID)
	unread := []string{
		"ctx/participation_id_namespace:0", "ctx/participation_identifiers|id",
		"ctx/participation_identifiers:0|note:0", "ctx/health_care_facility|id_scheme",
	}
	body := ecBody(map[string]any{"ctx/participation_function": "requester"})
	for _, k := range unread {
		body[k] = "x"
	}
	for _, format := range cdrFormats {
		t.Run(format, func(t *testing.T) {
			comp, reported := unmatchedOf(t, format, wt, body)
			for _, k := range unread {
				// STRUCTURED names a member by its member path, and a
				// suffix is a member of its field's object there.
				if format == "STRUCTURED" {
					k = strings.Replace(k, "|", "/|", 1)
				}
				if !slices.Contains(reported, k) {
					t.Errorf("reported %v, want %q among them", reported, k)
				}
			}
			gotContext, _ := participationsOf(t, comp)
			if want := []any{map[string]any{
				"_type":     "PARTICIPATION",
				"function":  map[string]any{"_type": "DV_TEXT", "value": "requester"},
				"performer": map[string]any{"_type": "PARTY_SELF"},
			}}; !jsonEqual(t, gotContext, want) {
				t.Errorf("context participations = %s, want %s", mustJSON(t, gotContext), mustJSON(t, want))
			}
			if comp.Context.HealthCareFacility != nil {
				t.Errorf("health_care_facility = %#v, want none", comp.Context.HealthCareFacility)
			}
		})
	}
}

// ecStructured is the STRUCTURED body FLAT → STRUCTURED conversion gives
// ecBody(nil), with members merged over its ctx object.
func ecStructured(t *testing.T, members map[string]any) []byte {
	t.Helper()
	data, err := simplified.FlatToStructured(mustJSON(t, ecBody(nil)))
	if err != nil {
		t.Fatalf("FlatToStructured: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("unmarshal STRUCTURED: %v", err)
	}
	ctx, ok := body["ctx"].(map[string]any)
	if !ok {
		t.Fatalf("STRUCTURED body %s has no ctx object", data)
	}
	maps.Copy(ctx, members)
	return mustJSON(t, body)
}

// TestREQ170CtxStructuredUnreadSuffixObjectIsUnmatched — REQ-170: a piped
// ctx member the decode does not read is unmatched content whatever it holds,
// an empty object too, as its FLAT keys would be.
func TestREQ170CtxStructuredUnreadSuffixObjectIsUnmatched(t *testing.T) {
	wt, _ := templateOf(t, ecTemplateID)
	const member = "participation_name|x_note"
	var reported []string
	_, err := simplified.UnmarshalStructured(ecStructured(t, map[string]any{member: map[string]any{}}), wt,
		simplified.WithUnmatched(func(p string) { reported = append(reported, p) }))
	if err != nil {
		t.Fatalf("UnmarshalStructured: %v", err)
	}
	if !slices.Contains(reported, "ctx/"+member) {
		t.Errorf("reported %v, want %q among them", reported, "ctx/"+member)
	}
}

// TestREQ053CtxStructuredMembersMustAgree — REQ-053: a ctx field's |suffix
// member and the piped member spell one FLAT key, so they must give it one
// value; a null one is absent.
func TestREQ053CtxStructuredMembersMustAgree(t *testing.T) {
	wt, _ := templateOf(t, ecTemplateID)
	nested := func(name any) map[string]any {
		return map[string]any{"health_care_facility": map[string]any{"|name": name}}
	}
	refused := nested("Hospital")
	refused["health_care_facility|name"] = "Clinic"
	_, err := simplified.UnmarshalStructured(ecStructured(t, refused), wt)
	if !errors.Is(err, simplified.ErrUnknownPath) {
		t.Fatalf("UnmarshalStructured(%v) = %v, want ErrUnknownPath", refused, err)
	}
	for _, m := range []string{"health_care_facility/|name", "health_care_facility|name"} {
		if !strings.Contains(err.Error(), strconv.Quote(m)) {
			t.Errorf("error %q does not name member %q", err, m)
		}
	}
	for _, name := range []any{"Clinic", nil} {
		agree := nested(name)
		agree["health_care_facility|name"] = "Clinic"
		comp, err := simplified.UnmarshalStructured(ecStructured(t, agree), wt)
		if err != nil {
			t.Fatalf("UnmarshalStructured(%v): %v", agree, err)
		}
		p, ok := comp.Context.HealthCareFacility.(*rm.PartyIdentified)
		if !ok || p.Name == nil || *p.Name != "Clinic" {
			t.Errorf("UnmarshalStructured(%v) health_care_facility = %#v, want one named Clinic", agree, comp.Context.HealthCareFacility)
		}
	}
}

// TestREQ053CtxContextFieldsBuildTheContext — REQ-053: a ctx/ context field
// builds the EVENT_CONTEXT as ctx/time and ctx/setting do, on a persistent
// composition too, where the default start time builds none but is the start
// time of the context these fields build.
func TestREQ053CtxContextFieldsBuildTheContext(t *testing.T) {
	wt, compiled := templateOf(t, persistentMinimalID)
	for name, extra := range map[string]map[string]any{
		"ctx/location":      {"ctx/location": ecLocation},
		"ctx/participation": {"ctx/participation_function": "requester"},
	} {
		body := defaultsBody("persistent_minimal", extra)
		without := decodeBothFormats(t, wt, defaultsBody("persistent_minimal", nil), simplified.WithTemplate(compiled), simplified.WithDefaultTime(callerClock))
		for format, comp := range decodeBothFormats(t, wt, body, simplified.WithTemplate(compiled), simplified.WithDefaultTime(callerClock)) {
			if without[format].Context != nil {
				t.Fatalf("%s: fixture: the body without %s builds a context", format, name)
			}
			if comp.Context == nil || comp.Context.StartTime.Value != callerClockText {
				t.Errorf("%s with %s: context = %+v, want one starting at %s", format, name, comp.Context, callerClockText)
			}
		}
	}
}
