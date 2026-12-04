package simplified_test

// REQ-053 — the ctx/ reference keys (issue 539): ctx/composer_id,
// ctx/participation_id and ctx/health_care_facility|id each build a PARTY_REF
// whose namespace is ctx/id_namespace and whose GENERIC_ID scheme is
// ctx/id_scheme, else ctx/id_namespace; ctx/participation_identifiers gives a
// ctx/ participation's performer its identifiers, compact or expanded; and
// ctx/id_namespace fills the namespace of every reference the body spells
// without one, where ctx/id_scheme fills nothing the body spells. REQ-170
// covers the ctx/ keys that stay unread.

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
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/simplified"
)

const (
	refNamespace = "HOSPITAL-NS"
	refScheme    = "LOCAL-SCHEME"
)

// partyRefJSON is the canonical PARTY_REF a ctx/ id key builds: a GENERIC_ID
// with id and scheme, in namespace, of type PARTY.
func partyRefJSON(id, scheme, namespace string) map[string]any {
	return map[string]any{
		"_type":     "PARTY_REF",
		"id":        map[string]any{"_type": "GENERIC_ID", "value": id, "scheme": scheme},
		"namespace": namespace,
		"type":      "PARTY",
	}
}

// docAt returns the canonical JSON of comp at the member path members.
func docAt(t *testing.T, comp *rm.Composition, members ...string) any {
	t.Helper()
	var node any = canonicalDoc(t, comp)
	for _, m := range members {
		obj, _ := node.(map[string]any)
		if i, err := strconv.Atoi(m); err == nil {
			list, _ := node.([]any)
			if i >= len(list) {
				return nil
			}
			node = list[i]
			continue
		}
		node = obj[m]
	}
	return node
}

// TestREQ053CtxComposerIDIssueReproduction — REQ-053: issue 539's body, the
// PROBE-086 corpus composition with ctx/composer_id and ctx/id_namespace
// added, decodes with the template, strictly, in FLAT and STRUCTURED: its
// composer, named at the real path, takes the reference the two keys build.
func TestREQ053CtxComposerIDIssueReproduction(t *testing.T) {
	opt, err := readOPTFile(corpusFlatOPT)
	if err != nil {
		t.Fatalf("readOPTFile(%s): %v", corpusFlatOPT, err)
	}
	wt, compiled := compileTemplate(t, "conformance-ehrbase.de.v0", opt)
	raw, err := os.ReadFile("../../../testkit/corpus/flat-conformance/compositions/ehrbase_conformance_data_types_dv_coded_text.json")
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	body["ctx/composer_id"] = "123"
	body["ctx/id_namespace"] = refNamespace
	want := map[string]any{
		"_type":        "PARTY_IDENTIFIED",
		"name":         "Silvia Blake",
		"external_ref": partyRefJSON("123", refNamespace, refNamespace),
	}
	for _, format := range cdrFormats {
		t.Run(format, func(t *testing.T) {
			comp, err := decodeFormat(t, format, wt, body,
				simplified.WithTemplate(compiled), simplified.WithStrict(), simplified.WithDefaultTime(callerClock))
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if got := docAt(t, comp, "composer"); !jsonEqual(t, got, want) {
				t.Errorf("composer = %s, want %s", mustJSON(t, got), mustJSON(t, want))
			}
		})
	}
}

// TestREQ053CtxComposerIDBuildsReference — REQ-053: ctx/composer_id gives the
// composer an external_ref, a GENERIC_ID whose scheme is ctx/id_scheme, else
// ctx/id_namespace: on a PARTY_SELF where ctx/composer_self is true, on a
// PARTY_IDENTIFIED with the ctx/ name otherwise, and on a real-path composer
// that spells no |id. Beside a real-path |id that agrees, the real path's
// reference is kept.
func TestREQ053CtxComposerIDBuildsReference(t *testing.T) {
	wt, compiled := templateOf(t, ecTemplateID)
	composer := ecRoot + "/composer"
	withoutName := func(extra map[string]any) map[string]any {
		body := ecBody(extra)
		delete(body, "ctx/composer_name")
		return body
	}
	cases := []struct {
		name string
		body map[string]any
		want map[string]any
	}{
		{
			"beside ctx/composer_name, scheme from ctx/id_namespace",
			ecBody(map[string]any{"ctx/composer_id": "123", "ctx/id_namespace": refNamespace}),
			map[string]any{"_type": "PARTY_IDENTIFIED", "name": "Composer", "external_ref": partyRefJSON("123", refNamespace, refNamespace)},
		},
		{
			"scheme from ctx/id_scheme",
			ecBody(map[string]any{"ctx/composer_id": "123", "ctx/id_namespace": refNamespace, "ctx/id_scheme": refScheme}),
			map[string]any{"_type": "PARTY_IDENTIFIED", "name": "Composer", "external_ref": partyRefJSON("123", refScheme, refNamespace)},
		},
		{
			"alone",
			withoutName(map[string]any{"ctx/composer_id": "123", "ctx/id_namespace": refNamespace}),
			map[string]any{"_type": "PARTY_IDENTIFIED", "external_ref": partyRefJSON("123", refNamespace, refNamespace)},
		},
		{
			"beside ctx/composer_self",
			withoutName(map[string]any{"ctx/composer_self": true, "ctx/composer_id": "123", "ctx/id_namespace": refNamespace}),
			map[string]any{"_type": "PARTY_SELF", "external_ref": partyRefJSON("123", refNamespace, refNamespace)},
		},
		{
			"beside a real-path composer with no |id",
			ecBody(map[string]any{"ctx/composer_id": "123", "ctx/id_namespace": refNamespace, composer + "/_identifier:0|id": "77"}),
			map[string]any{
				"_type": "PARTY_IDENTIFIED", "name": "Composer",
				"identifiers":  []any{map[string]any{"_type": "DV_IDENTIFIER", "id": "77"}},
				"external_ref": partyRefJSON("123", refNamespace, refNamespace),
			},
		},
		{
			"beside a real-path relationship, the reference its only identity",
			withoutName(map[string]any{
				"ctx/composer_id": "123", "ctx/id_namespace": refNamespace,
				composer + "/relationship|code": "10", composer + "/relationship|value": "mother", composer + "/relationship|terminology": "openehr",
			}),
			map[string]any{
				"_type":        "PARTY_RELATED",
				"external_ref": partyRefJSON("123", refNamespace, refNamespace),
				"relationship": map[string]any{
					"_type": "DV_CODED_TEXT", "value": "mother",
					"defining_code": map[string]any{
						"_type": "CODE_PHRASE", "code_string": "10",
						"terminology_id": map[string]any{"_type": "TERMINOLOGY_ID", "value": "openehr"},
					},
				},
			},
		},
		{
			"beside an agreeing real-path |id",
			ecBody(map[string]any{
				"ctx/composer_id": "123", "ctx/id_namespace": refNamespace, "ctx/id_scheme": refScheme,
				composer + "|id": "123", composer + "|id_namespace": "OTHER-NS",
			}),
			map[string]any{
				"_type": "PARTY_IDENTIFIED", "name": "Composer",
				"external_ref": map[string]any{
					"_type": "PARTY_REF", "id": map[string]any{"_type": "HIER_OBJECT_ID", "value": "123"},
					"namespace": "OTHER-NS", "type": "PARTY",
				},
			},
		},
	}
	for _, tc := range cases {
		for _, mode := range strictModes(compiled) {
			for _, format := range cdrFormats {
				t.Run(tc.name+"/"+format+"/"+mode.name, func(t *testing.T) {
					comp, err := decodeFormat(t, format, wt, tc.body, mode.opts...)
					if err != nil {
						t.Fatalf("decode: %v", err)
					}
					if got := docAt(t, comp, "composer"); !jsonEqual(t, got, tc.want) {
						t.Errorf("composer = %s, want %s", mustJSON(t, got), mustJSON(t, tc.want))
					}
				})
			}
		}
	}
}

// TestREQ053CtxFacilityIDBuildsReference — REQ-053:
// ctx/health_care_facility|id is the id of the facility's external_ref,
// beside the ctx/ name or alone, and builds the context; beside the
// underscore facility it is checked against that facility's reference id,
// and the underscore facility is kept whole.
func TestREQ053CtxFacilityIDBuildsReference(t *testing.T) {
	wt, compiled := templateOf(t, ecTemplateID)
	facility := ecRoot + "/context/_health_care_facility"
	cases := []struct {
		name  string
		extra map[string]any
		want  map[string]any
	}{
		{
			"beside the name",
			map[string]any{"ctx/health_care_facility|name": ecFacility, "ctx/health_care_facility|id": "9091", "ctx/id_namespace": refNamespace},
			map[string]any{"_type": "PARTY_IDENTIFIED", "name": ecFacility, "external_ref": partyRefJSON("9091", refNamespace, refNamespace)},
		},
		{
			"alone",
			map[string]any{"ctx/health_care_facility|id": "9091", "ctx/id_namespace": refNamespace, "ctx/id_scheme": refScheme},
			map[string]any{"_type": "PARTY_IDENTIFIED", "external_ref": partyRefJSON("9091", refScheme, refNamespace)},
		},
		{
			"beside an agreeing underscore facility",
			map[string]any{
				"ctx/health_care_facility|id": "9091", "ctx/id_namespace": refNamespace,
				facility + "|name": "Clinic", facility + "|id": "9091", facility + "|id_namespace": "OTHER-NS",
			},
			map[string]any{
				"_type": "PARTY_IDENTIFIED", "name": "Clinic",
				"external_ref": map[string]any{
					"_type": "PARTY_REF", "id": map[string]any{"_type": "HIER_OBJECT_ID", "value": "9091"},
					"namespace": "OTHER-NS", "type": "PARTY",
				},
			},
		},
	}
	for _, tc := range cases {
		body := ecBody(tc.extra)
		for _, mode := range strictModes(compiled) {
			for _, format := range cdrFormats {
				t.Run(tc.name+"/"+format+"/"+mode.name, func(t *testing.T) {
					comp, err := decodeFormat(t, format, wt, body, mode.opts...)
					if err != nil {
						t.Fatalf("decode: %v", err)
					}
					if got := docAt(t, comp, "context", "health_care_facility"); !jsonEqual(t, got, tc.want) {
						t.Errorf("health_care_facility = %s, want %s", mustJSON(t, got), mustJSON(t, tc.want))
					}
				})
			}
		}
	}
}

// TestREQ053CtxReferenceSpellingsMustAgree — REQ-053: ctx/composer_id beside
// a real-path |id, and ctx/health_care_facility|id beside the underscore
// facility, must give the same reference id, or decode refuses with
// ErrUnknownPath naming both keys.
func TestREQ053CtxReferenceSpellingsMustAgree(t *testing.T) {
	wt, compiled := templateOf(t, ecTemplateID)
	composer, facility := ecRoot+"/composer", ecRoot+"/context/_health_care_facility"
	cases := []struct {
		name  string
		extra map[string]any
		keys  []string
	}{
		{
			"composer",
			map[string]any{"ctx/composer_id": "123", composer + "|id": "456", composer + "|id_namespace": refNamespace},
			[]string{"ctx/composer_id", composer + "|id"},
		},
		{
			"facility",
			map[string]any{"ctx/health_care_facility|id": "9091", facility + "|id": "9092", facility + "|id_namespace": refNamespace},
			[]string{"ctx/health_care_facility|id", facility + "|id"},
		},
		{
			"facility with no reference",
			map[string]any{"ctx/health_care_facility|id": "9091", facility + "|name": "Clinic"},
			[]string{"ctx/health_care_facility|id", facility + "|name"},
		},
	}
	for _, tc := range cases {
		body := ecBody(tc.extra)
		body["ctx/id_namespace"] = refNamespace
		for _, mode := range shorthandModes(compiled) {
			t.Run(tc.name+"/"+mode.name, func(t *testing.T) {
				_, err := simplified.UnmarshalFlat(mustJSON(t, body), wt, mode.opts...)
				if !errors.Is(err, simplified.ErrUnknownPath) {
					t.Fatalf("UnmarshalFlat(%v) = %v, want ErrUnknownPath", tc.extra, err)
				}
				for _, k := range tc.keys {
					if !strings.Contains(err.Error(), strconv.Quote(k)) {
						t.Errorf("UnmarshalFlat error %q does not name %q", err, k)
					}
				}
				if _, err := decodeFormat(t, "STRUCTURED", wt, body, mode.opts...); !errors.Is(err, simplified.ErrUnknownPath) {
					t.Errorf("STRUCTURED decode = %v, want ErrUnknownPath", err)
				}
			})
		}
	}
}

// TestREQ053CtxReferenceIDNeedsNamespace — REQ-053: a ctx/ key that gives a
// reference id with no ctx/id_namespace is refused, naming the key and
// wrapping ErrUnsupportedDatatype, as the party grammar refuses |id without
// |id_namespace; ctx/id_scheme gives no namespace.
func TestREQ053CtxReferenceIDNeedsNamespace(t *testing.T) {
	wt, _ := templateOf(t, ecTemplateID)
	for key, extra := range map[string]map[string]any{
		"ctx/composer_id":             {"ctx/composer_id": "123", "ctx/id_scheme": refScheme},
		"ctx/participation_id:0":      {"ctx/participation_function:0": "requester", "ctx/participation_id:0": "199"},
		"ctx/health_care_facility|id": {"ctx/health_care_facility|id": "9091"},
	} {
		t.Run(key, func(t *testing.T) {
			for _, format := range cdrFormats {
				_, err := decodeFormat(t, format, wt, ecBody(extra))
				if !errors.Is(err, simplified.ErrUnsupportedDatatype) {
					t.Fatalf("%s decode(%v) = %v, want ErrUnsupportedDatatype", format, extra, err)
				}
				if !strings.Contains(err.Error(), key) {
					t.Errorf("%s decode error %q does not name %q", format, err, key)
				}
			}
		})
	}
}

// identifierJSON is the canonical DV_IDENTIFIER with id and, where not empty,
// issuer, assigner and type.
func identifierJSON(issuer, assigner, id, typ string) map[string]any {
	dv := map[string]any{"_type": "DV_IDENTIFIER", "id": id}
	for k, v := range map[string]string{"issuer": issuer, "assigner": assigner, "type": typ} {
		if v != "" {
			dv[k] = v
		}
	}
	return dv
}

// performerParticipation is the PARTICIPATION with function requester and
// performer.
func performerParticipation(performer map[string]any) map[string]any {
	return map[string]any{
		"_type":     "PARTICIPATION",
		"function":  map[string]any{"_type": "DV_TEXT", "value": "requester"},
		"performer": performer,
	}
}

// TestREQ053CtxParticipationReferenceAndIdentifiers — REQ-053:
// ctx/participation_id gives a ctx/ participation's performer an
// external_ref, and ctx/participation_identifiers its identifiers, in the
// compact form (an empty part absent) or the expanded one; either makes the
// performer a PARTY_IDENTIFIED. The chapter's own example decodes.
func TestREQ053CtxParticipationReferenceAndIdentifiers(t *testing.T) {
	wt, compiled := templateOf(t, ecTemplateID)
	cases := []struct {
		name string
		keys map[string]any
		want []any
	}{
		{
			"id alone",
			map[string]any{"ctx/participation_function": "requester", "ctx/participation_id": "199", "ctx/id_namespace": refNamespace},
			[]any{performerParticipation(map[string]any{"_type": "PARTY_IDENTIFIED", "external_ref": partyRefJSON("199", refNamespace, refNamespace)})},
		},
		{
			"compact identifiers, empty parts absent",
			map[string]any{"ctx/participation_function:0": "requester", "ctx/participation_identifiers:0": "issuer1::assigner1::id1::PERSON;::::id2::"},
			[]any{performerParticipation(map[string]any{"_type": "PARTY_IDENTIFIED", "identifiers": []any{
				identifierJSON("issuer1", "assigner1", "id1", "PERSON"), identifierJSON("", "", "id2", ""),
			}})},
		},
		{
			"expanded identifiers, unindexed participation",
			map[string]any{
				"ctx/participation_function": "requester", "ctx/participation_name": "Dr. Marcus Johnson",
				"ctx/participation_identifiers|id:0": "id3", "ctx/participation_identifiers|issuer:0": "issuer3",
				"ctx/participation_identifiers:0|id:1": "id4", "ctx/participation_identifiers:0|type:1": "PERSON",
			},
			[]any{performerParticipation(map[string]any{"_type": "PARTY_IDENTIFIED", "name": "Dr. Marcus Johnson", "identifiers": []any{
				identifierJSON("issuer3", "", "id3", ""), identifierJSON("", "", "id4", "PERSON"),
			}})},
		},
		{
			"the chapter's example",
			map[string]any{
				"ctx/id_namespace": refNamespace, "ctx/id_scheme": refNamespace,
				"ctx/participation_name:0": "Dr. Marcus Johnson", "ctx/participation_function:0": "requester",
				"ctx/participation_id:0": "199", "ctx/participation_identifiers:0": "issuer1::assigner1::id1::PERSON;issuer2::assigner2::id2::PERSON",
				"ctx/participation_name:1": "Lara Markham", "ctx/participation_function:1": "requester",
				"ctx/participation_id:1":                     "198",
				"ctx/participation_identifiers:1|issuer:0":   "issuer3",
				"ctx/participation_identifiers:1|assigner:0": "assigner3",
				"ctx/participation_identifiers:1|id:0":       "id3",
				"ctx/participation_identifiers:1|type:0":     "PERSON",
				"ctx/participation_identifiers:1|issuer:1":   "issuer4",
				"ctx/participation_identifiers:1|assigner:1": "assigner4",
				"ctx/participation_identifiers:1|id:1":       "id4",
				"ctx/participation_identifiers:1|type:1":     "PERSON",
			},
			[]any{
				performerParticipation(map[string]any{
					"_type": "PARTY_IDENTIFIED", "name": "Dr. Marcus Johnson",
					"identifiers": []any{
						identifierJSON("issuer1", "assigner1", "id1", "PERSON"), identifierJSON("issuer2", "assigner2", "id2", "PERSON"),
					},
					"external_ref": partyRefJSON("199", refNamespace, refNamespace),
				}),
				performerParticipation(map[string]any{
					"_type": "PARTY_IDENTIFIED", "name": "Lara Markham",
					"identifiers": []any{
						identifierJSON("issuer3", "assigner3", "id3", "PERSON"), identifierJSON("issuer4", "assigner4", "id4", "PERSON"),
					},
					"external_ref": partyRefJSON("198", refNamespace, refNamespace),
				}),
			},
		},
	}
	for _, tc := range cases {
		for _, mode := range strictModes(compiled) {
			for _, format := range cdrFormats {
				t.Run(tc.name+"/"+format+"/"+mode.name, func(t *testing.T) {
					comp, err := decodeFormat(t, format, wt, ecBody(tc.keys), mode.opts...)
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
}

// TestREQ053CtxParticipationIdentifiersStructured — REQ-053: a STRUCTURED
// body spells the expanded identifiers as |suffix members of the
// participation_identifiers member, or as piped members, and decode reads
// both as the FLAT keys they flatten to.
func TestREQ053CtxParticipationIdentifiersStructured(t *testing.T) {
	wt, _ := templateOf(t, ecTemplateID)
	want := []any{performerParticipation(map[string]any{"_type": "PARTY_IDENTIFIED", "identifiers": []any{
		identifierJSON("issuer3", "", "id3", ""), identifierJSON("", "", "id4", ""),
	}})}
	for name, members := range map[string]map[string]any{
		"suffix members": {
			"participation_function:0":    "requester",
			"participation_identifiers:0": map[string]any{"|issuer:0": "issuer3", "|id:0": "id3", "|id:1": "id4"},
		},
		"piped members": {
			"participation_function":             "requester",
			"participation_identifiers|issuer:0": "issuer3",
			"participation_identifiers|id:0":     "id3",
			"participation_identifiers:0|id:1":   "id4",
		},
	} {
		t.Run(name, func(t *testing.T) {
			comp, err := simplified.UnmarshalStructured(ecStructured(t, members), wt, simplified.WithStrict())
			if err != nil {
				t.Fatalf("UnmarshalStructured: %v", err)
			}
			gotContext, _ := participationsOf(t, comp)
			if !jsonEqual(t, gotContext, want) {
				t.Errorf("context participations = %s, want %s", mustJSON(t, gotContext), mustJSON(t, want))
			}
		})
	}
}

// TestREQ053CtxParticipationIdentifierRefusals — REQ-053: decode refuses,
// naming the key and wrapping ErrUnsupportedDatatype, a compact item that
// does not have four parts, an identifier with no id in either form, and
// both forms for one participation; an expanded index run with a gap is
// refused naming the key, as a sparse participation index is.
func TestREQ053CtxParticipationIdentifierRefusals(t *testing.T) {
	wt, _ := templateOf(t, ecTemplateID)
	cases := []struct {
		name string
		keys map[string]any
		want error
		key  string
	}{
		{"three parts", map[string]any{"ctx/participation_identifiers:0": "issuer1::assigner1::id1"}, simplified.ErrUnsupportedDatatype, "ctx/participation_identifiers:0"},
		{"five parts", map[string]any{"ctx/participation_identifiers": "a::b::c::d::e"}, simplified.ErrUnsupportedDatatype, "ctx/participation_identifiers"},
		{"empty compact", map[string]any{"ctx/participation_identifiers:0": ""}, simplified.ErrUnsupportedDatatype, "ctx/participation_identifiers:0"},
		{"compact with no id", map[string]any{"ctx/participation_identifiers:0": "a::b::c::d;issuer::assigner::::PERSON"}, simplified.ErrUnsupportedDatatype, "ctx/participation_identifiers:0"},
		{"expanded with no id", map[string]any{"ctx/participation_identifiers:0|issuer:0": "issuer3"}, simplified.ErrUnsupportedDatatype, "ctx/participation_identifiers:0|issuer:0"},
		{"expanded with an empty id", map[string]any{"ctx/participation_identifiers:0|id:0": ""}, simplified.ErrUnsupportedDatatype, "ctx/participation_identifiers:0|id:0"},
		{"both forms", map[string]any{"ctx/participation_identifiers:0": "a::b::c::d", "ctx/participation_identifiers:0|id:0": "id3"}, simplified.ErrUnsupportedDatatype, "ctx/participation_identifiers:0"},
		{"both forms, the expanded one with a gap", map[string]any{"ctx/participation_identifiers:0": "a::b::c::d", "ctx/participation_identifiers:0|id:2": "id5"}, simplified.ErrUnsupportedDatatype, "ctx/participation_identifiers:0"},
		{"expanded gap", map[string]any{"ctx/participation_identifiers:0|id:0": "id3", "ctx/participation_identifiers:0|id:2": "id5"}, simplified.ErrUnknownPath, "ctx/participation_identifiers:0|id:2"},
		{"expanded bad index", map[string]any{"ctx/participation_identifiers:0|id:x": "id3"}, simplified.ErrUnknownPath, "ctx/participation_identifiers:0|id:x"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			keys := maps.Clone(tc.keys)
			keys["ctx/participation_function"] = "requester"
			for _, format := range cdrFormats {
				_, err := decodeFormat(t, format, wt, ecBody(keys))
				if !errors.Is(err, tc.want) {
					t.Fatalf("%s decode(%v) = %v, want %v", format, tc.keys, err, tc.want)
				}
				if format == "FLAT" && !strings.Contains(err.Error(), tc.key) {
					t.Errorf("FLAT decode error %q does not name %q", err, tc.key)
				}
			}
		})
	}
}

// TestREQ053CtxParticipationIdentifierRefusalKeepsTheValue — REQ-053: a
// compact identifier item refused for its parts is named by its key and
// position, and its value, which can hold a person's identifier, stays out
// of the error.
func TestREQ053CtxParticipationIdentifierRefusalKeepsTheValue(t *testing.T) {
	wt, _ := templateOf(t, ecTemplateID)
	const secret = "9434765919"
	keys := map[string]any{
		"ctx/participation_function":      "requester",
		"ctx/participation_identifiers:0": "NHS::Trust::" + secret,
	}
	for _, format := range cdrFormats {
		_, err := decodeFormat(t, format, wt, ecBody(keys))
		if !errors.Is(err, simplified.ErrUnsupportedDatatype) {
			t.Fatalf("%s decode = %v, want ErrUnsupportedDatatype", format, err)
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("%s decode error %q carries the identifier value", format, err)
		}
	}
}

// TestREQ053CtxIDNamespaceFillsBodyReferences — REQ-053: ctx/id_namespace
// fills the namespace of a party reference, a _work_flow_id and a
// _guideline_id the body spells without one, which the grammar refuses
// without it; a body namespace is kept as spelled, and ctx/id_scheme leaves
// a reference spelled with no |id_scheme a HIER_OBJECT_ID.
func TestREQ053CtxIDNamespaceFillsBodyReferences(t *testing.T) {
	wt, compiled := templateOf(t, ecTemplateID)
	participation := ecEntry + "/_other_participation:0"
	refs := map[string]any{
		participation + "|function":     "requester",
		participation + "|id":           "77",
		ecEntry + "/_work_flow_id|id":   "wf-1",
		ecEntry + "/_work_flow_id|type": "WORKFLOW",
		ecEntry + "/_guideline_id|id":   "gl-1",
		ecEntry + "/_guideline_id|type": "GUIDELINE",
		ecRoot + "/composer|id":         "c-1",
	}
	hier := func(id, namespace, typ, class string) map[string]any {
		return map[string]any{
			"_type": class, "id": map[string]any{"_type": "HIER_OBJECT_ID", "value": id},
			"namespace": namespace, "type": typ,
		}
	}
	t.Run("refused without ctx/id_namespace", func(t *testing.T) {
		for _, k := range []string{participation + "|id", ecEntry + "/_work_flow_id|id", ecEntry + "/_guideline_id|id", ecRoot + "/composer|id"} {
			body := ecBody(map[string]any{k: refs[k], "ctx/id_scheme": refScheme})
			switch k {
			case participation + "|id":
				body[participation+"|function"] = "requester"
			case ecEntry + "/_work_flow_id|id":
				body[ecEntry+"/_work_flow_id|type"] = "WORKFLOW"
			case ecEntry + "/_guideline_id|id":
				body[ecEntry+"/_guideline_id|type"] = "GUIDELINE"
			}
			if _, err := simplified.UnmarshalFlat(mustJSON(t, body), wt); !errors.Is(err, simplified.ErrUnsupportedDatatype) {
				t.Errorf("UnmarshalFlat(%s with no namespace) = %v, want ErrUnsupportedDatatype", k, err)
			}
		}
	})
	filled := ecBody(refs)
	filled["ctx/id_namespace"] = refNamespace
	filled["ctx/id_scheme"] = refScheme
	kept := maps.Clone(filled)
	kept[participation+"|id_namespace"] = "OWN-NS"
	kept[ecEntry+"/_work_flow_id|namespace"] = "OWN-NS"
	kept[ecRoot+"/composer|id_namespace"] = "OWN-NS"
	for _, tc := range []struct {
		name                             string
		body                             map[string]any
		participationNS, workflowNS, cNS string
	}{
		{"filled", filled, refNamespace, refNamespace, refNamespace},
		{"kept as spelled", kept, "OWN-NS", "OWN-NS", "OWN-NS"},
	} {
		for _, mode := range strictModes(compiled) {
			for _, format := range cdrFormats {
				t.Run(tc.name+"/"+format+"/"+mode.name, func(t *testing.T) {
					comp, err := decodeFormat(t, format, wt, tc.body, mode.opts...)
					if err != nil {
						t.Fatalf("decode: %v", err)
					}
					for _, check := range []struct {
						members []string
						want    map[string]any
					}{
						{[]string{"content", "0", "other_participations", "0", "performer", "external_ref"}, hier("77", tc.participationNS, "PARTY", "PARTY_REF")},
						{[]string{"content", "0", "workflow_id"}, hier("wf-1", tc.workflowNS, "WORKFLOW", "OBJECT_REF")},
						{[]string{"content", "0", "guideline_id"}, hier("gl-1", refNamespace, "GUIDELINE", "OBJECT_REF")},
						{[]string{"composer", "external_ref"}, hier("c-1", tc.cNS, "PARTY", "PARTY_REF")},
					} {
						if got := docAt(t, comp, check.members...); !jsonEqual(t, got, check.want) {
							t.Errorf("%s = %s, want %s", strings.Join(check.members, "."), mustJSON(t, got), mustJSON(t, check.want))
						}
					}
				})
			}
		}
	}
}

// TestREQ053CtxReferenceKeysEncodeNothing — REQ-053: a composition decoded
// through the ctx/ reference keys encodes every value at its own key, and
// writes none of those keys.
func TestREQ053CtxReferenceKeysEncodeNothing(t *testing.T) {
	wt, _ := templateOf(t, ecTemplateID)
	body := ecBody(map[string]any{
		"ctx/composer_id": "123", "ctx/id_namespace": refNamespace, "ctx/id_scheme": refScheme,
		"ctx/health_care_facility|id": "9091", "ctx/participation_function": "requester",
		"ctx/participation_id": "199", "ctx/participation_identifiers": "i::a::id1::PERSON",
	})
	comp, err := simplified.UnmarshalFlat(mustJSON(t, body), wt, simplified.WithStrict())
	if err != nil {
		t.Fatalf("UnmarshalFlat: %v", err)
	}
	flat := marshalFlatMap(t, comp)
	for _, k := range slices.Sorted(maps.Keys(flat)) {
		for _, read := range []string{"ctx/composer_id", "ctx/id_", "ctx/health_care_facility|id", "ctx/participation"} {
			if strings.HasPrefix(k, read) {
				t.Errorf("MarshalFlat() wrote %q", k)
			}
		}
	}
	for key, want := range map[string]any{
		ecRoot + "/composer|id":                              "123",
		ecRoot + "/composer|id_scheme":                       refScheme,
		ecRoot + "/composer|id_namespace":                    refNamespace,
		ecRoot + "/context/_health_care_facility|id":         "9091",
		ecRoot + "/context/_participation:0|id":              "199",
		ecEntry + "/_other_participation:0|identifiers_id:0": "id1",
	} {
		if flat[key] != want {
			t.Errorf("MarshalFlat()[%q] = %#v, want %#v", key, flat[key], want)
		}
	}
}
