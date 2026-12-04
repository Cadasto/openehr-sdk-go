package simplified_test

// REQ-053 — issue 538. Decode refuses a value the format admits and the
// template at its position does not with an error that matches
// simplified.ErrTemplateConstraint and simplified.ErrUnsupportedDatatype, so
// a caller can tell it from a body the format refuses. A refusal the format
// alone decides, the format rule first where one leaf breaks both, and every
// encode refusal match ErrUnsupportedDatatype and not ErrTemplateConstraint.
// Each refusal names its key and none of its values.

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/rm/rmpath"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/simplified"
	"github.com/cadasto/openehr-sdk-go/openehr/template/webtemplate"
)

// The corpus template's leaves the cases write.
const (
	// constraintCoded is a DV_CODED_TEXT leaf whose one input is closed and
	// lists the local codes at0006 "term1" and at0007 "term2".
	constraintCoded = eventAt + "/dv_coded_text"
	// constraintOrdinal is a DV_ORDINAL leaf whose pairs give the local code
	// at0015 the value 1 and at0016 the value 2.
	constraintOrdinal = eventAt + "/dv_ordinal"
	// constraintText is a DV_TEXT leaf, at which |code selects a
	// DV_CODED_TEXT: the template lists no code there.
	constraintText = eventAt + "/dv_text"
	// constraintAction is the corpus template's ACTION; its in-context
	// ism_transition node merges the per-step nodes transition (at0005)
	// and transition_1 (at0006).
	constraintAction = "conformance-ehrbase.de.v0/conformance_section/conformance_action"
	// constraintElementPath is the canonical path of constraintCoded's
	// ELEMENT.
	constraintElementPath = "/content[openEHR-EHR-SECTION.conformance_section.v0]/items[openEHR-EHR-OBSERVATION.conformance_observation.v0]" +
		"/data[at0001]/events[at0002]/data[at0003]/items[at0005]"
)

// constraintSecret is a value no refusal may carry.
const constraintSecret = "secret-free-text-0538"

// constraintCase is a body the decode refuses: leaves merged over eventBody,
// the key the refusal names, the values it does not carry, and whether it is
// a value the template refuses. Where node is set, the refusal names key as
// the Web Template node's FLAT path, with no index, in both formats: an ISM
// transition is checked once every key is placed.
type constraintCase struct {
	name     string
	leaves   map[string]any
	key      string
	values   []string
	template bool
	node     bool
}

// structuredKeyName is the FLAT form STRUCTURED decode names a FLAT key by:
// an index on every segment below the root.
func structuredKeyName(key string) string {
	path, suffix, suffixed := strings.Cut(key, "|")
	segs := strings.Split(path, "/")
	for i := 1; i < len(segs); i++ {
		if !strings.Contains(segs[i], ":") {
			segs[i] += ":0"
		}
	}
	if path = strings.Join(segs, "/"); suffixed {
		path += "|" + suffix
	}
	return path
}

// checkConstraintRefusals decodes each case as FLAT and as STRUCTURED under
// opts and checks the refusal matches the sentinels the case asks for, names
// its key and carries none of its values.
func checkConstraintRefusals(t *testing.T, wt *webtemplate.WebTemplate, cases []constraintCase, opts ...simplified.Option) {
	t.Helper()
	for _, tc := range cases {
		body := mustJSON(t, eventBody(tc.leaves))
		for _, format := range []string{"FLAT", "STRUCTURED"} {
			t.Run(tc.name+"/"+format, func(t *testing.T) {
				err := decodeErr(t, format, body, wt, opts...)
				if !errors.Is(err, simplified.ErrUnsupportedDatatype) {
					t.Fatalf("err = %v, want it to match ErrUnsupportedDatatype", err)
				}
				if got := errors.Is(err, simplified.ErrTemplateConstraint); got != tc.template {
					t.Fatalf("errors.Is(err, ErrTemplateConstraint) = %v, want %v; err = %v", got, tc.template, err)
				}
				msg, key := err.Error(), `"`+tc.key
				switch {
				case tc.node:
					key = tc.key
				case format == "STRUCTURED":
					key = `"` + structuredKeyName(tc.key)
				}
				if !strings.Contains(msg, key) {
					t.Errorf("err = %q, want it to name the key %q", msg, key)
				}
				for _, v := range tc.values {
					if strings.Contains(msg, v) {
						t.Errorf("err = %q carries the value %q", msg, v)
					}
				}
			})
		}
	}
}

// TestREQ053TemplateConstraintOther — REQ-053: `|other` in place of `|code`,
// `|value` and `|terminology` at a closed DV_CODED_TEXT leaf is a value the
// template refuses, with and without the compiled template. `|other` beside
// another suffix there is a misused suffix whatever the leaf's listOpen.
func TestREQ053TemplateConstraintOther(t *testing.T) {
	wt, compiled := conformanceTarget(t)
	cases := []constraintCase{
		{
			name:     "|other alone",
			leaves:   map[string]any{constraintCoded + "|other": constraintSecret},
			key:      constraintCoded,
			values:   []string{constraintSecret},
			template: true,
		},
		{
			name: "|other beside |code and |value",
			leaves: map[string]any{
				constraintCoded + "|other": constraintSecret, constraintCoded + "|code": "at0006", constraintCoded + "|value": "term1",
			},
			key:    constraintCoded,
			values: []string{constraintSecret},
		},
		{
			name:   "|other beside |terminology",
			leaves: map[string]any{constraintCoded + "|other": constraintSecret, constraintCoded + "|terminology": "local"},
			key:    constraintCoded,
			values: []string{constraintSecret},
		},
	}
	for name, opts := range map[string][]simplified.Option{
		"strict":               {simplified.WithStrict()},
		"strict with template": {simplified.WithStrict(), simplified.WithTemplate(compiled)},
	} {
		t.Run(name, func(t *testing.T) {
			checkConstraintRefusals(t, wt, cases, opts...)
		})
	}
}

// TestREQ053TemplateConstraintCompletion — REQ-053: with the compiled
// template, a coded value that leaves out its |value or |ordinal where the
// template lists codes there and not the body's code in the body's
// terminology, and an ordinal |terminology the template's pairs contradict,
// are values the template refuses: a pair that holds the code in another
// terminology completes nothing. A |code that is not a string or is empty,
// and a |code with no |value where the template lists no code, are format
// refusals.
func TestREQ053TemplateConstraintCompletion(t *testing.T) {
	wt, compiled := conformanceTarget(t)
	cases := []constraintCase{
		{
			name:     "an unlisted local code with no |value",
			leaves:   map[string]any{constraintCoded + "|code": "at0099"},
			key:      constraintCoded,
			values:   []string{"at0099"},
			template: true,
		},
		{
			name:     "an unlisted code in local with no |value",
			leaves:   map[string]any{constraintCoded + "|code": "at0099", constraintCoded + "|terminology": "local"},
			key:      constraintCoded,
			values:   []string{"at0099"},
			template: true,
		},
		{
			name:     "a listed code in another terminology with no |value",
			leaves:   map[string]any{constraintCoded + "|code": "at0006", constraintCoded + "|terminology": "SNOMED-CT"},
			key:      constraintCoded,
			values:   []string{"SNOMED-CT"},
			template: true,
		},
		{
			name:     "an unlisted ordinal code alone",
			leaves:   map[string]any{constraintOrdinal + "|code": "at0099"},
			key:      constraintOrdinal,
			values:   []string{"at0099"},
			template: true,
		},
		{
			name:     "an unlisted ordinal code with its |value",
			leaves:   map[string]any{constraintOrdinal + "|code": "at0099", constraintOrdinal + "|value": constraintSecret},
			key:      constraintOrdinal,
			values:   []string{"at0099", constraintSecret},
			template: true,
		},
		{
			name: "an ordinal |terminology the pairs contradict",
			leaves: map[string]any{
				constraintOrdinal + "|code": "at0015", constraintOrdinal + "|value": constraintSecret,
				constraintOrdinal + "|ordinal": 1, constraintOrdinal + "|terminology": "SNOMED-CT",
			},
			key:      constraintOrdinal + "|terminology",
			values:   []string{"SNOMED-CT", constraintSecret},
			template: true,
		},
		{
			name: "a listed ordinal code in another terminology, its ordinal unlisted, with no |value",
			leaves: map[string]any{
				constraintOrdinal + "|code": "at0015", constraintOrdinal + "|ordinal": 50, constraintOrdinal + "|terminology": "SNOMED-CT",
			},
			key:      constraintOrdinal,
			values:   []string{"SNOMED-CT"},
			template: true,
		},
		{
			name: "a listed ordinal code and ordinal in another terminology, with no |value",
			leaves: map[string]any{
				constraintOrdinal + "|code": "at0015", constraintOrdinal + "|ordinal": 1, constraintOrdinal + "|terminology": "SNOMED-CT",
			},
			key:      constraintOrdinal,
			values:   []string{"SNOMED-CT"},
			template: true,
		},
		{
			name:   "an empty |code, with no |value",
			leaves: map[string]any{constraintCoded + "|code": ""},
			key:    constraintCoded,
		},
		{
			name:   "an empty ordinal |code alone",
			leaves: map[string]any{constraintOrdinal + "|code": ""},
			key:    constraintOrdinal,
		},
		{
			name:   "a |code that is not a string, with no |value",
			leaves: map[string]any{constraintCoded + "|code": 538},
			key:    constraintCoded,
			values: []string{"538"},
		},
		{
			name:   "a |code with no |value where the template lists no code",
			leaves: map[string]any{constraintText + "|code": "21794005", constraintText + "|terminology": "SNOMED-CT"},
			key:    constraintText,
			values: []string{"21794005", "SNOMED-CT"},
		},
	}
	checkConstraintRefusals(t, wt, cases, simplified.WithStrict(), simplified.WithTemplate(compiled))
}

// TestREQ053TemplateConstraintCareflowStep — REQ-053: a careflow step at an
// archetyped ism_transition node coded with a code other than the node's id,
// and one at the merging node with no |value whose code the node does not
// list, are values the template refuses. The node's id, or another node's, in
// a terminology other than local is a format refusal, which wins.
func TestREQ053TemplateConstraintCareflowStep(t *testing.T) {
	wt, compiled := conformanceTarget(t)
	step := func(node, code, terminology string, valued bool) map[string]any {
		base := constraintAction + "/" + node
		keys := map[string]any{
			base + "/current_state|code":        "524",
			base + "/current_state|value":       "planned",
			base + "/current_state|terminology": "openehr",
			base + "/careflow_step|code":        code,
			base + "/careflow_step|terminology": terminology,
		}
		if valued {
			keys[base+"/careflow_step|value"] = constraintSecret
		}
		return keys
	}
	cases := []constraintCase{
		{
			name:     "another node's id at an archetyped node",
			leaves:   step("transition", "at0006", "local", true),
			key:      constraintAction + "/transition/careflow_step",
			values:   []string{constraintSecret},
			template: true,
			node:     true,
		},
		{
			name:     "no node's id at an archetyped node",
			leaves:   step("transition", "at0099", "local", true),
			key:      constraintAction + "/transition/careflow_step",
			values:   []string{"at0099", constraintSecret},
			template: true,
			node:     true,
		},
		{
			name:   "the node's id in another terminology at an archetyped node",
			leaves: step("transition", "at0005", "SNOMED-CT", true),
			key:    constraintAction + "/transition/careflow_step",
			values: []string{"SNOMED-CT", constraintSecret},
			node:   true,
		},
		{
			name:   "another node's id in another terminology at an archetyped node",
			leaves: step("transition", "at0006", "SNOMED-CT", true),
			key:    constraintAction + "/transition/careflow_step",
			values: []string{"SNOMED-CT", constraintSecret},
			node:   true,
		},
		{
			name:     "an unlisted code with no |value at the merging node",
			leaves:   step("ism_transition", "at0099", "local", false),
			key:      constraintAction + "/ism_transition/careflow_step",
			values:   []string{"at0099"},
			template: true,
			node:     true,
		},
		{
			name:   "an empty code at an archetyped node",
			leaves: step("transition", "", "local", true),
			key:    constraintAction + "/transition/careflow_step",
			values: []string{constraintSecret},
			node:   true,
		},
		{
			name:   "an empty code with no |value at the merging node",
			leaves: step("ism_transition", "", "local", false),
			key:    constraintAction + "/ism_transition/careflow_step",
			node:   true,
		},
		{
			name:     "a listed code in another terminology with no |value at the merging node",
			leaves:   step("ism_transition", "at0005", "SNOMED-CT", false),
			key:      constraintAction + "/ism_transition/careflow_step",
			values:   []string{"SNOMED-CT"},
			template: true,
			node:     true,
		},
	}
	for name, opts := range map[string][]simplified.Option{
		"strict":               {simplified.WithStrict()},
		"strict with template": {simplified.WithStrict(), simplified.WithTemplate(compiled)},
	} {
		t.Run(name, func(t *testing.T) {
			checkConstraintRefusals(t, wt, cases, opts...)
		})
	}
}

// TestREQ053TemplateConstraintIsDecodeOnly — REQ-053: encoding a
// composition that holds a DV_TEXT at the closed DV_CODED_TEXT leaf, as FLAT
// and as STRUCTURED, is refused matching ErrUnsupportedDatatype and not
// ErrTemplateConstraint.
func TestREQ053TemplateConstraintIsDecodeOnly(t *testing.T) {
	wt, compiled := conformanceTarget(t)
	leaves := map[string]any{constraintCoded + "|code": "at0006"}
	comp, err := simplified.UnmarshalFlat(mustJSON(t, eventBody(leaves)), wt, simplified.WithTemplate(compiled))
	if err != nil {
		t.Fatalf("UnmarshalFlat: %v", err)
	}
	items, err := rmpath.ItemsAtPath(comp, constraintElementPath)
	if err != nil || len(items) != 1 {
		t.Fatalf("ItemsAtPath(%s) = %d items, %v; want one ELEMENT", constraintElementPath, len(items), err)
	}
	element, ok := items[0].(*rm.Element)
	if !ok {
		t.Fatalf("ItemsAtPath(%s) = %T, want *rm.Element", constraintElementPath, items[0])
	}
	element.Value = &rm.DVText{Value: constraintSecret}
	for format, encode := range map[string]func(*rm.Composition, *webtemplate.WebTemplate) ([]byte, error){
		"FLAT":       simplified.MarshalFlat,
		"STRUCTURED": simplified.MarshalStructured,
	} {
		t.Run(format, func(t *testing.T) {
			_, err := encode(comp, wt)
			if !errors.Is(err, simplified.ErrUnsupportedDatatype) || errors.Is(err, simplified.ErrTemplateConstraint) {
				t.Fatalf("encode err = %v, want ErrUnsupportedDatatype and not ErrTemplateConstraint", err)
			}
		})
	}
}

// TestREQ053TemplateConstraintSentinel — REQ-053: the sentinel matches
// ErrUnsupportedDatatype, ErrUnsupportedDatatype does not match it, and its
// text is its own.
func TestREQ053TemplateConstraintSentinel(t *testing.T) {
	if !errors.Is(simplified.ErrTemplateConstraint, simplified.ErrUnsupportedDatatype) {
		t.Error("ErrTemplateConstraint does not match ErrUnsupportedDatatype")
	}
	if errors.Is(simplified.ErrUnsupportedDatatype, simplified.ErrTemplateConstraint) {
		t.Error("ErrUnsupportedDatatype matches ErrTemplateConstraint")
	}
	if got := simplified.ErrTemplateConstraint.Error(); got == simplified.ErrUnsupportedDatatype.Error() || !strings.HasPrefix(got, "simplified: ") {
		t.Errorf("ErrTemplateConstraint text = %q, want a text of its own in the package's form", got)
	}
}

// TestREQ053TemplateConstraintOpenAlternative — REQ-053: where an
// alternative at a coded value's path admits any code, a coded text in the
// same terminology whose defining_code lists no code or an ordinal whose
// C_DV_ORDINAL lists no pair, a code the other alternative does not list,
// with no |value, is a missing required suffix and not a value the template
// refuses.
func TestREQ053TemplateConstraintOpenAlternative(t *testing.T) {
	t.Run("coded text", func(t *testing.T) {
		opt := allTypesOPT(t)
		const lastCode = "<code_list>at0008</code_list>"
		listAt := strings.Index(opt, lastCode)
		start := strings.LastIndex(opt[:listAt], `<children xsi:type="C_COMPLEX_OBJECT">`)
		closing := regexp.MustCompile(`^` + lastCode + `\s*</children>\s*</attributes>\s*</children>`).FindStringIndex(opt[listAt:])
		if listAt < 0 || start < 0 || closing == nil {
			t.Fatal("the test_all_types OPT no longer holds contextCoded's DV_CODED_TEXT as expected — fixture changed?")
		}
		alternative := opt[start : listAt+closing[1]]
		open := regexp.MustCompile(`\s*<code_list>[^<]*</code_list>`).ReplaceAllString(alternative, "")
		if open == alternative {
			t.Fatal("contextCoded's DV_CODED_TEXT lists no code — fixture changed?")
		}
		wt, compiled := editedAllTypes(t, replaceExactlyOnce(t, opt, alternative, alternative+open))
		wantMissingSuffix(t, wt, refusalCase{
			leaves: map[string]any{contextCoded + "|code": "at0099", contextCoded + "|terminology": "local"},
			key:    contextCoded, reason: "DV_CODED_TEXT missing required |value",
		}, simplified.WithTemplate(compiled))
	})
	t.Run("ordinal", func(t *testing.T) {
		opt := allTypesOPT(t)
		codeAt := strings.Index(opt, "<code_string>at0015</code_string>")
		start := strings.LastIndex(opt[:max(codeAt, 0)], `<children xsi:type="C_DV_ORDINAL">`)
		end := strings.Index(opt[max(start, 0):], "</children>")
		if codeAt < 0 || start < 0 || end < 0 {
			t.Fatal("the test_all_types OPT no longer holds obsOrdinal's C_DV_ORDINAL as expected — fixture changed?")
		}
		closed := opt[start : start+end+len("</children>")]
		open := regexp.MustCompile(`(?s)\s*<list>.*?</list>`).ReplaceAllString(closed, "")
		for order, pair := range map[string]string{"closed first": closed + open, "open first": open + closed} {
			t.Run(order, func(t *testing.T) {
				wt, compiled := editedAllTypes(t, replaceExactlyOnce(t, opt, closed, pair))
				wantMissingSuffix(t, wt, refusalCase{
					leaves: map[string]any{obsOrdinal + "|code": "at0099", obsOrdinal + "|ordinal": 1},
					key:    obsOrdinal, reason: "DV_ORDINAL missing required |value",
				}, simplified.WithTemplate(compiled))
			})
		}
	})
}
