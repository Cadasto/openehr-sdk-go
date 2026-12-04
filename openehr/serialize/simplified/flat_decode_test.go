package simplified

// REQ-053 — FLAT decode: parsing the FLAT key grammar (inverse of the path
// build). Segment ids, zero-based :index, and the trailing |suffix.
import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/template/webtemplate"
	"github.com/cadasto/openehr-sdk-go/openehr/terminology"
)

func TestDvFromSuffixes(t *testing.T) {
	tests := []struct {
		rmType string
		sfx    map[string]any
		want   map[string]any
	}{
		{
			rmType: "DV_TEXT",
			sfx:    map[string]any{"": "hello"},
			want:   map[string]any{"_type": "DV_TEXT", "value": "hello"},
		},
		{
			rmType: "DV_QUANTITY",
			sfx:    map[string]any{"magnitude": float64(120), "unit": "mm[Hg]"},
			want:   map[string]any{"_type": "DV_QUANTITY", "magnitude": float64(120), "units": "mm[Hg]"},
		},
		{
			// STABLE RM mappings: DV_COUNT magnitude is the bare value.
			rmType: "DV_COUNT",
			sfx:    map[string]any{"": float64(5)},
			want:   map[string]any{"_type": "DV_COUNT", "magnitude": float64(5)},
		},
		{
			// STABLE RM mappings: DV_BOOLEAN value is the bare value.
			rmType: "DV_BOOLEAN",
			sfx:    map[string]any{"": true},
			want:   map[string]any{"_type": "DV_BOOLEAN", "value": true},
		},
	}
	for _, tc := range tests {
		t.Run(tc.rmType, func(t *testing.T) {
			got, err := dvFromSuffixes(tc.rmType, false, tc.sfx, nil)
			if err != nil {
				t.Fatalf("dvFromSuffixes(%s): %v", tc.rmType, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("dvFromSuffixes(%s) = %#v, want %#v", tc.rmType, got, tc.want)
			}
		})
	}
}

// TestDvFromSuffixesErrors covers the strict-decode guarantees: an unmapped
// datatype and a missing required suffix are errors, not silent zero values.
func TestDvFromSuffixesErrors(t *testing.T) {
	if _, err := dvFromSuffixes("DV_MULTIMEDIA", false, map[string]any{"": "x"}, nil); !errors.Is(err, ErrUnsupportedDatatype) {
		t.Errorf("unmapped datatype err = %v, want ErrUnsupportedDatatype", err)
	}
	if _, err := dvFromSuffixes("DV_COUNT", false, map[string]any{}, nil); err == nil {
		t.Error("DV_COUNT with no bare value = nil error, want missing-suffix error")
	}
	if _, err := dvFromSuffixes("DV_QUANTITY", false, map[string]any{"magnitude": float64(1)}, nil); err == nil {
		t.Error("DV_QUANTITY without |unit = nil error, want missing-suffix error")
	}
}

// TestDvFromSuffixesStrict covers the suffix allowlist, |raw strictness, and the
// |other listOpen precondition.
func TestDvFromSuffixesStrict(t *testing.T) {
	// D4 — unknown suffix (typo) is rejected, not silently dropped.
	if _, err := dvFromSuffixes("DV_QUANTITY", false, map[string]any{"magnitude": float64(1), "unit": "mm", "unitt": "x"}, nil); !errors.Is(err, ErrUnsupportedDatatype) {
		t.Error("unknown |unitt suffix should be rejected")
	}
	// D3 — |raw is mutually exclusive with other suffixes and needs a string _type.
	if _, err := dvFromSuffixes("DV_TEXT", false, map[string]any{"raw": map[string]any{"_type": "DV_TEXT", "value": "x"}, "": "y"}, nil); err == nil {
		t.Error("|raw combined with another suffix should be rejected")
	}
	if _, err := dvFromSuffixes("DV_TEXT", false, map[string]any{"raw": map[string]any{"value": "x"}}, nil); err == nil {
		t.Error("|raw fragment without string _type should be rejected")
	}
	// D5 — |other requires an open value-set.
	// Away from a Web Template leaf no template closes the value set, so the
	// refusal is the format's (REQ-053).
	if _, err := dvFromSuffixes("DV_CODED_TEXT", false, map[string]any{"other": "free"}, nil); !errors.Is(err, ErrUnsupportedDatatype) || errors.Is(err, ErrTemplateConstraint) {
		t.Errorf("|other on a closed list: err = %v, want ErrUnsupportedDatatype and not ErrTemplateConstraint", err)
	}
	if _, err := dvFromSuffixes("DV_CODED_TEXT", true, map[string]any{"other": "free"}, nil); err != nil {
		t.Errorf("|other on an open list should be accepted: %v", err)
	}
}

// TestCheckSuffixAllowlistNamesTheFirstSuffix — REQ-170: a leaf carrying more
// than one suffix its datatype does not read is refused naming the first in
// sorted order, the same one on every run, never one chosen by Go's map order.
func TestCheckSuffixAllowlistNamesTheFirstSuffix(t *testing.T) {
	sfx := map[string]any{"": "text", "value": "x", "terminology": "local"}
	for range 64 {
		err := checkSuffixAllowlist("DV_TEXT", sfx)
		if !errors.Is(err, ErrUnsupportedDatatype) || !strings.Contains(err.Error(), "unexpected |terminology for DV_TEXT") {
			t.Fatalf("checkSuffixAllowlist(DV_TEXT, %v) = %v, want |terminology, the first unexpected suffix, named", sfx, err)
		}
	}
}

func TestParseFlatKey(t *testing.T) {
	tests := []struct {
		key        string
		wantSegs   []flatSeg
		wantSuffix string
	}{
		{
			key:      "minimal/minimal:0/cualquier_evento/text",
			wantSegs: []flatSeg{{"minimal", -1}, {"minimal", 0}, {"cualquier_evento", -1}, {"text", -1}},
		},
		{
			key:        "vs/blood_pressure:1/systolic|magnitude",
			wantSegs:   []flatSeg{{"vs", -1}, {"blood_pressure", 1}, {"systolic", -1}},
			wantSuffix: "magnitude",
		},
		{
			key:        "root/category|terminology",
			wantSegs:   []flatSeg{{"root", -1}, {"category", -1}},
			wantSuffix: "terminology",
		},
	}
	for _, tc := range tests {
		t.Run(tc.key, func(t *testing.T) {
			got, err := parseFlatKey(tc.key)
			if err != nil {
				t.Fatalf("parseFlatKey: %v", err)
			}
			if !slices.Equal(got.segs, tc.wantSegs) {
				t.Errorf("segs = %+v, want %+v", got.segs, tc.wantSegs)
			}
			if got.suffix != tc.wantSuffix {
				t.Errorf("suffix = %q, want %q", got.suffix, tc.wantSuffix)
			}
		})
	}
}

// TestResolveLeafPositionalPredicates pins that predIndex/predType are keyed by
// the ancestor's unique AQLPath, not its bare node id: the same at-code
// appearing twice along one chain (two archetypes reusing an id, or a
// self-nested archetype) must keep separate :index and rmType entries —
// otherwise one segment's index is silently applied at another depth and
// values land in the wrong repeat instance.
func TestResolveLeafPositionalPredicates(t *testing.T) {
	leaf := &webtemplate.Node{
		ID: "val", RMType: "DV_TEXT",
		AQLPath: "/content[at0001]/data[at0002]/events[at0001]/data[at0003]/items[at0004]/value",
	}
	// Both the OBSERVATION and the EVENT deliberately carry NodeID "at0001".
	ev := &webtemplate.Node{
		ID: "ev", NodeID: "at0001", RMType: "POINT_EVENT",
		AQLPath:  "/content[at0001]/data[at0002]/events[at0001]",
		Children: []*webtemplate.Node{leaf},
	}
	obs := &webtemplate.Node{
		ID: "obs", NodeID: "at0001", RMType: "OBSERVATION",
		AQLPath:  "/content[at0001]",
		Children: []*webtemplate.Node{ev},
	}
	wt := &webtemplate.WebTemplate{Tree: &webtemplate.Node{ID: "root", Children: []*webtemplate.Node{obs}}}

	segs := []flatSeg{{"root", -1}, {"obs", 2}, {"ev", 5}, {"val", -1}}
	node, predIndex, predType, err := resolveLeaf(wt, segs, reusedSiblingsOf(wt), nil)
	if err != nil || node != leaf {
		t.Fatalf("resolveLeaf: err=%v node=%v", err, node)
	}
	if got := predIndex["/content[at0001]"]; got != 2 {
		t.Errorf("obs index = %d, want 2 (keyed by its own AQLPath)", got)
	}
	if got := predIndex["/content[at0001]/data[at0002]/events[at0001]"]; got != 5 {
		t.Errorf("event index = %d, want 5 (must not be conflated with the obs entry)", got)
	}
	if got := predType["/content[at0001]"]; got != "OBSERVATION" {
		t.Errorf("obs type = %q, want OBSERVATION", got)
	}
	if got := predType["/content[at0001]/data[at0002]/events[at0001]"]; got != "POINT_EVENT" {
		t.Errorf("event type = %q, want POINT_EVENT", got)
	}
}

// TestParseFlatKeyRejectsBadIndex pins the strict :index spelling: a negative
// index collides with the "no index" sentinel and non-canonical spellings make
// distinct keys resolve to the same slot — both must error, not coerce.
func TestParseFlatKeyRejectsBadIndex(t *testing.T) {
	for _, key := range []string{"a/b:-1/c", "a/b:+0/c", "a/b:00/c", "a/b:01/c"} {
		if _, err := parseFlatKey(key); !errors.Is(err, ErrUnknownPath) {
			t.Errorf("parseFlatKey(%q) err = %v, want ErrUnknownPath", key, err)
		}
	}
	// A non-numeric tail after ":" is not an index — it stays part of the id
	// (and later fails Web Template resolution, loudly).
	pk, err := parseFlatKey("a/b:notanumber/c")
	if err != nil {
		t.Fatalf("parseFlatKey(non-numeric): %v", err)
	}
	if pk.segs[1].id != "b:notanumber" || pk.segs[1].idx != -1 {
		t.Errorf("non-numeric segment parsed as %+v, want id kept verbatim", pk.segs[1])
	}
}

// TestCtxDefaultsAreGroupMembersWithPinnedRubrics — REQ-034: every openehr-coded
// default the ctx/ completion synthesises is a member of its group and carries the
// pin's rubric as its value. Would have caught the 146|actual pair (146 is `mean`).
//
// It lives in this internal test file rather than context_test.go, which is
// `package simplified_test` and so cannot reach [defaultAttr].
func TestCtxDefaultsAreGroupMembersWithPinnedRubrics(t *testing.T) {
	for _, tc := range []struct {
		attr  string
		group *terminology.Group
		code  string
	}{
		{"setting", terminology.Setting, "238"},
		{"category", terminology.CompositionCategory, "433"},
		{"math_function", terminology.EventMathFunction, "640"},
	} {
		t.Run(tc.attr, func(t *testing.T) {
			rubric, member := tc.group.Rubric(tc.code)
			if !member {
				t.Fatalf("code %q is not a member of the %q group, so it cannot be defaulted to", tc.code, tc.group.Name())
			}
			v := defaultAttr(tc.attr, ctxInfo{})
			if v == nil {
				t.Fatalf("defaultAttr(%q) = nil, want a DV_CODED_TEXT default", tc.attr)
			}
			dc, ok := v["defining_code"].(map[string]any)
			if !ok {
				t.Fatalf("defaultAttr(%q) defining_code = %T, want a CODE_PHRASE object", tc.attr, v["defining_code"])
			}
			if dc["code_string"] != tc.code {
				t.Errorf("defaultAttr(%q) code_string = %v, want %q", tc.attr, dc["code_string"], tc.code)
			}
			tid, _ := dc["terminology_id"].(map[string]any)
			if term, _ := tid["value"].(string); term != terminology.ID {
				t.Errorf("defaultAttr(%q) terminology = %q, want %q", tc.attr, term, terminology.ID)
			}
			if v["value"] != rubric {
				t.Errorf("defaultAttr(%q) value = %v, want the pin's rubric for %s (%q)", tc.attr, v["value"], tc.code, rubric)
			}
		})
	}
}

// TestWalkAQLRefusesScalarSlot — REQ-053. A second placement that walks
// through an attribute already holding a scalar reaches two Web Template nodes
// for one single-valued RM attribute: it is refused with ErrUnknownPath, and
// the scalar already placed stays. An absent slot still gets its fresh object.
func TestWalkAQLRefusesScalarSlot(t *testing.T) {
	t.Run("scalar slot refused and kept", func(t *testing.T) {
		comp := map[string]any{"language": "en"}
		_, _, err := walkAQL(comp, "/language/code_string", "/language/code_string", nil, nil, nil, nil, nil)
		if !errors.Is(err, ErrUnknownPath) {
			t.Fatalf("walkAQL through a scalar slot = %v, want ErrUnknownPath", err)
		}
		if got := comp["language"]; got != "en" {
			t.Errorf("walkAQL replaced the scalar: language = %#v, want %q", got, "en")
		}
	})
	t.Run("absent slot gets an object", func(t *testing.T) {
		comp := map[string]any{}
		cur, attr, err := walkAQL(comp, "/language/code_string", "/language/code_string", nil, nil, nil, nil, nil)
		if err != nil {
			t.Fatalf("walkAQL through an absent slot: %v", err)
		}
		lang, ok := comp["language"].(map[string]any)
		if !ok || attr != "code_string" || lang["_type"] != "CODE_PHRASE" {
			t.Errorf("walkAQL = (%#v, %q), language = %#v, want a CODE_PHRASE object holding code_string", cur, attr, comp["language"])
		}
	})
}

// TestUnmarshalFlatRefusesSecondKeyThroughScalarSlot — REQ-053, end to end.
// Two Web Template nodes reach one single-valued RM attribute, INSTRUCTION
// `narrative`: the first is a STRING leaf, which places a bare string there,
// and the second a leaf whose path runs beneath the attribute. Decode refuses
// the second key with ErrUnknownPath, naming the slot that already holds a
// scalar, instead of replacing the string with an object and dropping the first
// value. The Web Template is the hand-built shape the other FLAT tests use.
func TestUnmarshalFlatRefusesSecondKeyThroughScalarSlot(t *testing.T) {
	const ins = "/content[openEHR-EHR-INSTRUCTION.test.v1]"
	wt := &webtemplate.WebTemplate{Tree: &webtemplate.Node{
		ID: "root", RMType: "COMPOSITION", NodeID: "openEHR-EHR-COMPOSITION.t.v1",
		Children: []*webtemplate.Node{{
			ID: "ins", RMType: "INSTRUCTION", NodeID: "openEHR-EHR-INSTRUCTION.test.v1", Max: 1,
			AQLPath: ins,
			Children: []*webtemplate.Node{
				{
					ID: "a_narrative", RMType: "STRING", Max: 1,
					AQLPath: ins + "/narrative",
					Inputs:  []webtemplate.Input{{Type: "TEXT"}},
				},
				{
					ID: "b_narrative_value", RMType: "STRING", Max: 1,
					AQLPath: ins + "/narrative/value",
					Inputs:  []webtemplate.Input{{Type: "TEXT"}},
				},
			},
		}},
	}}
	body := func(keys ...string) []byte {
		m := map[string]any{"ctx/language": "en", "ctx/territory": "NL"}
		for _, k := range keys {
			m[k] = "text"
		}
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	t.Run("the second key alone decodes", func(t *testing.T) {
		if _, err := UnmarshalFlat(body("root/ins/b_narrative_value"), wt); err != nil {
			t.Fatalf("UnmarshalFlat with the key beneath the attribute alone: %v", err)
		}
	})
	t.Run("a second key beneath the scalar is refused", func(t *testing.T) {
		_, err := UnmarshalFlat(body("root/ins/a_narrative", "root/ins/b_narrative_value"), wt)
		if !errors.Is(err, ErrUnknownPath) {
			t.Fatalf("UnmarshalFlat with two keys reaching INSTRUCTION.narrative = %v, want ErrUnknownPath", err)
		}
		if want := "already holds a string"; !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not carry %q: the refusal came from another arm", err, want)
		}
	})
}
