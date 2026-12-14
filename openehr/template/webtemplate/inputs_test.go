package webtemplate_test

// REQ-106 / PROBE-075 — per-node input (suffix, type) parity against the
// vendored EHRbase reference.

import (
	"bytes"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/aom/aom14"
	"github.com/cadasto/openehr-sdk-go/openehr/template/webtemplate"
	"github.com/cadasto/openehr-sdk-go/openehr/templatecompile"
)

// inputSig is the comparable signature of a node's inputs: per input the
// "suffix:type" pair extended with the deep contents PROBE-075 pins —
// ordinal/coded list entries (value@ordinal, and a careflow step's current
// states as >state+state), listOpen, terminology, temporal validation
// patterns, and numeric validation ranges. List
// labels and the remaining validation payloads (duration fields, quantity
// precision, per-unit ranges) stay outside the signature as documented
// deviations.
func inputSig(inputs []webtemplate.Input) string {
	parts := make([]string, 0, len(inputs))
	for _, in := range inputs {
		var p strings.Builder
		p.WriteString(in.Suffix + ":" + in.Type)
		for _, it := range in.List {
			p.WriteString("|" + it.Value)
			if it.Ordinal != nil {
				fmt.Fprintf(&p, "@%d", *it.Ordinal)
			}
			p.WriteString(statesSig(it.CurrentStates))
		}
		p.WriteString(openSig(in.ListOpen) + termSig(in.Terminology))
		if v := in.Validation; v != nil && !isDurationField(in.Suffix) {
			p.WriteString(patternSig(v.Pattern) + rangeSig(v.Range))
		}
		parts = append(parts, p.String())
	}
	return strings.Join(parts, ",")
}

// isDurationField reports whether an input suffix is a DV_DURATION
// component — their per-field ranges are a documented deviation
// (deviations.md) and stay outside the parity signature.
func isDurationField(suffix string) bool {
	switch suffix {
	case "year", "month", "week", "day", "hour", "minute", "second":
		return true
	}
	return false
}

func refInputSig(m map[string]any) string {
	raw, ok := m["inputs"].([]any)
	if !ok {
		return ""
	}
	parts := make([]string, 0, len(raw))
	for _, entry := range raw {
		im, _ := entry.(map[string]any)
		suffix, _ := im["suffix"].(string)
		typ, _ := im["type"].(string)
		var p strings.Builder
		p.WriteString(suffix + ":" + typ)
		if list, ok := im["list"].([]any); ok {
			for _, e := range list {
				em, _ := e.(map[string]any)
				val, _ := em["value"].(string)
				p.WriteString("|" + val)
				if ord, ok := em["ordinal"].(float64); ok {
					fmt.Fprintf(&p, "@%d", int(ord))
				}
				var states []string
				if raw, ok := em["currentStates"].([]any); ok {
					for _, st := range raw {
						s, _ := st.(string)
						states = append(states, s)
					}
				}
				p.WriteString(statesSig(states))
			}
		}
		open, _ := im["listOpen"].(bool)
		term, _ := im["terminology"].(string)
		p.WriteString(openSig(open) + termSig(term))
		if v, ok := im["validation"].(map[string]any); ok && !isDurationField(suffix) {
			pat, _ := v["pattern"].(string)
			p.WriteString(patternSig(pat))
			if rng, ok := v["range"].(map[string]any); ok {
				r := &webtemplate.Range{}
				if f, ok := rng["min"].(float64); ok {
					r.Min = &f
				}
				if f, ok := rng["max"].(float64); ok {
					r.Max = &f
				}
				r.MinOp, _ = rng["minOp"].(string)
				r.MaxOp, _ = rng["maxOp"].(string)
				p.WriteString(rangeSig(r))
			}
		}
		parts = append(parts, p.String())
	}
	return strings.Join(parts, ",")
}

func statesSig(states []string) string {
	if len(states) == 0 {
		return ""
	}
	return ">" + strings.Join(states, "+")
}

func openSig(open bool) string {
	if open {
		return "!open"
	}
	return ""
}

func termSig(terminology string) string {
	if terminology == "" {
		return ""
	}
	return "%" + terminology
}

func patternSig(pattern string) string {
	if pattern == "" {
		return ""
	}
	return "~" + pattern
}

func rangeSig(r *webtemplate.Range) string {
	if r == nil {
		return ""
	}
	sig := "#"
	if r.Min != nil {
		sig += fmt.Sprintf("%s%g", r.MinOp, *r.Min)
	}
	if r.Max != nil {
		sig += fmt.Sprintf("%s%g", r.MaxOp, *r.Max)
	}
	return sig
}

func TestInputParity(t *testing.T) {
	for _, stem := range parityFixtures {
		t.Run(stem, func(t *testing.T) { assertInputParity(t, stem) })
	}
}

func assertInputParity(t *testing.T, stem string) {
	t.Helper()
	refInputs := map[string]string{}
	walkRefTree(refTree(t, loadReferenceStem(t, stem)), func(m map[string]any) {
		refInputs[refStr(m, "aqlPath")] = refInputSig(m)
	})

	c := compileFixture(t, referenceDir+"/"+stem+".opt")
	wt, err := webtemplate.Build(c)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	ourInputs := map[string]string{}
	walkOurTree(wt.Tree, func(n *webtemplate.Node) {
		ourInputs[n.AQLPath] = inputSig(n.Inputs)
	})

	var mismatch []string
	matched := 0
	for p, rs := range refInputs {
		os, ok := ourInputs[p]
		if !ok {
			continue // node-set parity is covered by TestStructuralParity
		}
		if os == rs {
			matched++
			continue
		}
		mismatch = append(mismatch, fmt.Sprintf("%s\n    ref:  [%s]\n    ours: [%s]", p, rs, os))
	}
	slices.Sort(mismatch)

	t.Logf("INPUT PARITY: compared=%d matched=%d mismatch=%d", len(refInputs), matched, len(mismatch))
	if len(mismatch) > 0 {
		n := min(len(mismatch), 20)
		for _, m := range mismatch[:n] {
			t.Logf("  %s", m)
		}
	}
	// The REQ-111 oracles carry known input deltas (see deviations.md
	// § Input-level). A constrained DV_TEXT's C_STRING list now reaches its
	// TEXT input (REQ-106, REQ-103 list_open), so what is left is one node
	// in each oracle whose input shape differs from the reference's.
	// Structural parity is exact for both, so the count is pinned rather
	// than waived — it must shrink deliberately, never grow silently.
	if want := inputDeviationCounts[stem]; len(mismatch) != want {
		t.Errorf("input (suffix,type) parity: %d mismatches, want %d documented (see deviations.md)", len(mismatch), want)
	}
}

// inputDeviationCounts is the pinned number of documented input-signature
// deltas per parity fixture.
var inputDeviationCounts = map[string]int{
	referenceStem:     0,
	"Corona_Anamnese": 1,
	"GECCO_Diagnose":  1,
	languageStem:      0,
}

// REQ-106, REQ-103 — a DV_TEXT whose value C_STRING carries a list emits
// that list on its TEXT input, each entry's label the list string, and
// listOpen read from the C_STRING list_open flag, with a list or without
// one. A pattern that is not blank becomes the input's validation pattern,
// as the reference's InputHandler sets it, beside a list or in its place; a
// blank one sets no validation. The vendored fixture sets no list_open and
// no pattern, so its list is closed and its input has no validation; the
// other cases add the element to the same C_STRING, some in place of its
// list.
func TestTextInput_REQ106_REQ103_CStringList(t *testing.T) {
	t.Parallel()
	const fixture = "../../../testkit/corpus/templates/Test_dv_text_list_constraint.v0.opt"
	raw, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	const (
		lastEntry  = "<list>OPQ</list>"
		allEntries = "<list>XYZ</list>\n    " + lastEntry
		openFlag   = "<list_open>true</list_open>"
		pattern    = "<pattern>[A-Z]{3}</pattern>"
	)
	for _, s := range []string{lastEntry, allEntries} {
		if bytes.Count(raw, []byte(s)) != 1 {
			t.Fatalf("fixture %s does not hold %q exactly once", fixture, s)
		}
	}
	open := bytes.Replace(raw, []byte(lastEntry), []byte(lastEntry+openFlag), 1)
	openNoList := bytes.Replace(raw, []byte(allEntries), []byte(openFlag), 1)
	patterned := bytes.Replace(raw, []byte(allEntries), []byte(pattern+allEntries), 1)
	patternNoList := bytes.Replace(raw, []byte(allEntries), []byte(pattern), 1)
	blankPattern := bytes.Replace(raw, []byte(allEntries), []byte("<pattern> </pattern>"), 1)
	list := []webtemplate.InputListItem{{Value: "XYZ", Label: "XYZ"}, {Value: "OPQ", Label: "OPQ"}}
	threeCapitals := &webtemplate.Validation{Pattern: "[A-Z]{3}"}
	tests := []struct {
		name string
		opt  []byte
		want []webtemplate.Input
	}{
		{name: "closed", opt: raw, want: []webtemplate.Input{{Type: "TEXT", List: list}}},
		{name: "open", opt: open, want: []webtemplate.Input{{Type: "TEXT", List: list, ListOpen: true}}},
		{name: "open, no list", opt: openNoList, want: []webtemplate.Input{{Type: "TEXT", ListOpen: true}}},
		{name: "pattern", opt: patterned, want: []webtemplate.Input{{Type: "TEXT", List: list, Validation: threeCapitals}}},
		{name: "pattern, no list", opt: patternNoList, want: []webtemplate.Input{{Type: "TEXT", Validation: threeCapitals}}},
		{name: "blank pattern, no list", opt: blankPattern, want: []webtemplate.Input{{Type: "TEXT"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			opt, err := aom14.ReadOperationalTemplate(bytes.NewReader(tc.opt))
			if err != nil {
				t.Fatalf("ReadOperationalTemplate: %v", err)
			}
			c, err := templatecompile.Compile(opt)
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			wt, err := webtemplate.Build(c)
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			var got *webtemplate.Node
			walkOurTree(wt.Tree, func(n *webtemplate.Node) {
				if n.NodeID == "at0031" && n.RMType == "DV_TEXT" {
					got = n
				}
			})
			if got == nil {
				t.Fatal("no DV_TEXT leaf at0031 in the built tree")
			}
			if !reflect.DeepEqual(got.Inputs, tc.want) {
				t.Errorf("DV_TEXT at0031 inputs = [%s] %+v, want [%s] %+v", inputSig(got.Inputs), got.Inputs, inputSig(tc.want), tc.want)
			}
		})
	}
}

// REQ-106, REQ-103 — a DV_CODED_TEXT whose defining_code is a
// C_CODE_REFERENCE emits the CODED_TEXT input of the code phrase constraint
// it carries: the same input a C_CODE_PHRASE listing those codes emits. The
// case edits the vendored fixture's local C_CODE_PHRASE on at0034 into a
// C_CODE_REFERENCE with the same codes and a reference set URI.
func TestCodedTextInput_REQ106_REQ103_CodeReference(t *testing.T) {
	t.Parallel()
	const fixture = "../../../testkit/corpus/templates/Test_dv_coded_text_with_local_codes.v0.opt"
	raw, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	const (
		phrase   = `<children xsi:type="C_CODE_PHRASE">`
		lastCode = "<code_list>at0036</code_list>"
	)
	if bytes.Count(raw, []byte(lastCode)) != 1 {
		t.Fatalf("fixture %s does not hold %q exactly once", fixture, lastCode)
	}
	at := bytes.LastIndex(raw[:bytes.Index(raw, []byte(lastCode))], []byte(phrase))
	if at < 0 {
		t.Fatalf("fixture %s holds no C_CODE_PHRASE before %q", fixture, lastCode)
	}
	edited := bytes.Clone(raw[:at])
	edited = append(edited, `<children xsi:type="C_CODE_REFERENCE">`...)
	rest := bytes.Replace(raw[at+len(phrase):], []byte(lastCode),
		[]byte(lastCode+"<referenceSetUri>terminology:local?subset=options</referenceSetUri>"), 1)
	edited = append(edited, rest...)

	inputsOf := func(t *testing.T, opt []byte) []webtemplate.Input {
		t.Helper()
		model, err := aom14.ReadOperationalTemplate(bytes.NewReader(opt))
		if err != nil {
			t.Fatalf("ReadOperationalTemplate: %v", err)
		}
		c, err := templatecompile.Compile(model)
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		wt, err := webtemplate.Build(c)
		if err != nil {
			t.Fatalf("Build: %v", err)
		}
		var got *webtemplate.Node
		walkOurTree(wt.Tree, func(n *webtemplate.Node) {
			if n.NodeID == "at0034" && n.RMType == "DV_CODED_TEXT" {
				got = n
			}
		})
		if got == nil {
			t.Fatal("no DV_CODED_TEXT leaf at0034 in the built tree")
		}
		return got.Inputs
	}
	want := inputsOf(t, raw)
	if len(want) != 1 || len(want[0].List) != 2 || want[0].ListOpen {
		t.Fatalf("C_CODE_PHRASE inputs = %+v, want one closed list of two codes — fixture changed?", want)
	}
	if got := inputsOf(t, edited); !reflect.DeepEqual(got, want) {
		t.Errorf("C_CODE_REFERENCE inputs = %+v, want the C_CODE_PHRASE's %+v", got, want)
	}
}

// REQ-106, REQ-103 — a DV_CODED_TEXT whose C_CODE_REFERENCE names no
// terminology in its code phrase gives its code input the terminology its
// terminology: URI names, spelled as a TERMINOLOGY_ID: the name, with the
// version in parentheses where the URI gives one. A terminology the code
// phrase names is kept over the URI's, local still left out, and a URI of
// another scheme names none. The vendored test_all_types OPT's
// coded_text_terminology node has the URI terminology:SNOMED-CT and no
// terminology_id, as the reference's Web Template, which writes SNOMED-CT
// there, reads it; the other cases edit that one reference set.
func TestCodedTextInput_REQ106_REQ103_ReferenceSetTerminology(t *testing.T) {
	t.Parallel()
	const fixture = "../../../testkit/corpus/crossformat/test_all_types/template.opt"
	raw, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	const uri = "<referenceSetUri>terminology:SNOMED-CT</referenceSetUri>"
	if n := bytes.Count(raw, []byte(uri)); n != 1 {
		t.Fatalf("fixture %s holds %q %d times, want once", fixture, uri, n)
	}
	// edited is the fixture with the reference set's URI replaced by
	// with, after a terminology_id of terminology where that is not "".
	edited := func(with, terminology string) []byte {
		repl := "<referenceSetUri>" + with + "</referenceSetUri>"
		if terminology != "" {
			repl = "<terminology_id><value>" + terminology + "</value></terminology_id>" + repl
		}
		return bytes.Replace(raw, []byte(uri), []byte(repl), 1)
	}
	tests := []struct {
		name string
		opt  []byte
		want string
	}{
		{name: "the URI's name", opt: raw, want: "SNOMED-CT"},
		{name: "the URI's name and version", opt: edited("terminology:LOINC/2.73", ""), want: "LOINC(2.73)"},
		{name: "the code phrase's terminology", opt: edited("terminology:SNOMED-CT", "LOINC"), want: "LOINC"},
		{name: "the code phrase's local terminology", opt: edited("terminology:SNOMED-CT", "local"), want: ""},
		{name: "a URI of another scheme", opt: edited("http://snomed.info/sct", ""), want: ""},
		{name: "a terminology URI that names none", opt: edited("terminology:", ""), want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			model, err := aom14.ReadOperationalTemplate(bytes.NewReader(tc.opt))
			if err != nil {
				t.Fatalf("ReadOperationalTemplate: %v", err)
			}
			c, err := templatecompile.Compile(model)
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			wt, err := webtemplate.Build(c)
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			var got *webtemplate.Node
			walkOurTree(wt.Tree, func(n *webtemplate.Node) {
				if n.ID == "coded_text_terminology" {
					got = n
				}
			})
			if got == nil {
				t.Fatal("no node coded_text_terminology in the built tree")
			}
			want := []webtemplate.Input{{Suffix: "code", Type: "CODED_TEXT", ListOpen: true, Terminology: tc.want}}
			if !reflect.DeepEqual(got.Inputs, want) {
				t.Errorf("coded_text_terminology inputs = %+v, want %+v", got.Inputs, want)
			}
		})
	}
}

// TestQuantityInput_REQ106_PropertyOnly — REQ-106. A C_DV_QUANTITY that names a
// property and lists no units gives a unit input with no list, as the
// reference does: its OPTParser builds the unit list from the C_DV_QUANTITY
// list alone and never reads the property (the ips template's golden at the
// pinned openEHR_SDK commit spells such a node so). The units the property
// admits are the validator's, not the Web Template's.
func TestQuantityInput_REQ106_PropertyOnly(t *testing.T) {
	c := compileFixture(t, "../../../testkit/corpus/templates/sdk_crosscheck_values.v1.opt")
	wt, err := webtemplate.Build(c)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	const path = "/content[openEHR-EHR-OBSERVATION.sdk_values.v1]/data[at0001]/events[at0002]/data[at0003]/items[at0005]/value"
	var got []webtemplate.Input
	found := false
	walkOurTree(wt.Tree, func(n *webtemplate.Node) {
		if n.AQLPath == path {
			got, found = n.Inputs, true
		}
	})
	if !found {
		t.Fatalf("Build gave no node at %s", path)
	}
	want := []webtemplate.Input{{Suffix: "magnitude", Type: "DECIMAL"}, {Suffix: "unit", Type: "CODED_TEXT"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("property-only quantity %s inputs = %+v, want %+v", path, got, want)
	}
}
