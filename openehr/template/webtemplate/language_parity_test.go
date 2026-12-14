package webtemplate_test

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/template/webtemplate"
)

// languageStem is the vendored reference written in several languages: the
// template of the reference's own OPTParserTest.parseLanguageTest, in German,
// its document language, and in English, Finnish and Syrian Arabic.
const languageStem = "language_test"

// The categories of documented difference TestREQ106LanguageParity
// tolerates in the localized maps (see deviations.md).
const (
	// openehrLabelsCategory: the reference labels an openEHR terminology
	// code in each language its terminology gives a rubric in, and with ""
	// in the others; the builder gives such a code no localized labels.
	openehrLabelsCategory = "openEHR terminology labels"
	// unitLabelsCategory: the reference labels a DV_QUANTITY unit in each
	// language with its display symbol, "mmHg" for mm[Hg] and "°" for deg;
	// the builder gives a unit no localized labels.
	unitLabelsCategory = "unit labels"
)

// languageDeltas are the list items whose localizedLabels may differ from
// the reference's, by category, each named by its node's id and its value.
// The lists are pinned whole, so a category can neither widen nor shift to
// another item unnoticed. The reference's own test accepts the first two
// (OPTParserTest.parseLanguageTest).
var languageDeltas = map[string][]string{
	openehrLabelsCategory: {"category 433", "math_function 146"},
	unitLabelsCategory: {
		"diastolisch mm[Hg]", "diastolisch mm[Hg]",
		"mittlerer_arterieller_druck mm[Hg]", "mittlerer_arterieller_druck mm[Hg]",
		"neigung deg", "neigung deg",
		"pulsdruck mm[Hg]", "pulsdruck mm[Hg]",
		"systolisch mm[Hg]", "systolisch mm[Hg]",
	},
}

// localizedDiffs compares the localized maps of the reference node ref and
// our node at the aqlPath path. It returns, sorted, one line for each map
// and language in which they differ, "<map> <path> <lang>: ref=… ours=…",
// a list item's map named "localizedLabels <suffix>|<value>", with a
// language one side leaves out read as absent; and, for each list item whose
// labels differ in a documented way, its category and name. A difference
// that fits no category is in lines only.
func localizedDiffs(path string, ref map[string]any, ours *webtemplate.Node) (lines []string, documented map[string][]string) {
	cmpMap := func(what string, r map[string]any, o map[string]string) []string {
		var out []string
		for _, l := range slices.Sorted(maps.Keys(langSet(r, o))) {
			rv, rok := r[l].(string)
			ov, ook := o[l]
			if rok != ook || rv != ov {
				out = append(out, fmt.Sprintf("%s %s %s: ref=%s ours=%s", what, path, l, present(rv, rok), present(ov, ook)))
			}
		}
		return out
	}
	lines = append(lines, cmpMap("localizedNames", refMap(ref, "localizedNames"), ours.LocalizedNames)...)
	lines = append(lines, cmpMap("localizedDescriptions", refMap(ref, "localizedDescriptions"), ours.LocalizedDescriptions)...)

	ourItems := map[string]map[string]string{}
	for _, in := range ours.Inputs {
		for _, it := range in.List {
			ourItems[in.Suffix+"|"+it.Value] = it.LocalizedLabels
		}
	}
	documented = map[string][]string{}
	refInputs, _ := ref["inputs"].([]any)
	for _, raw := range refInputs {
		in, _ := raw.(map[string]any)
		suffix := refStr(in, "suffix")
		list, _ := in["list"].([]any)
		for _, rawItem := range list {
			it, _ := rawItem.(map[string]any)
			key := suffix + "|" + refStr(it, "value")
			ours := ourItems[key]
			diff := cmpMap("localizedLabels "+key, refMap(it, "localizedLabels"), ours)
			if len(diff) == 0 {
				continue
			}
			name := refStr(ref, "id") + " " + refStr(it, "value")
			switch {
			case refStr(in, "terminology") == "openehr" && len(ours) == 0:
				documented[openehrLabelsCategory] = append(documented[openehrLabelsCategory], name)
			case suffix == "unit" && len(ours) == 0:
				documented[unitLabelsCategory] = append(documented[unitLabelsCategory], name)
			default:
				lines = append(lines, diff...)
			}
		}
	}
	return lines, documented
}

// langSet returns the languages either map has an entry for.
func langSet(r map[string]any, o map[string]string) map[string]bool {
	langs := map[string]bool{}
	for l := range r {
		langs[l] = true
	}
	for l := range o {
		langs[l] = true
	}
	return langs
}

// refMap returns the object under key k of the reference object m, or nil.
func refMap(m map[string]any, k string) map[string]any {
	v, _ := m[k].(map[string]any)
	return v
}

// present spells a map entry for a difference: quoted where present, else
// "absent".
func present(v string, ok bool) string {
	if !ok {
		return "absent"
	}
	return fmt.Sprintf("%q", v)
}

// TestREQ106LanguageParity — REQ-106, PROBE-075. Built from a template
// written in several languages, the Web Template lists the reference's
// default language and the same set of languages, and every node's
// localizedNames and localizedDescriptions and every list item's
// localizedLabels match the reference's in each language, but for the list
// items languageDeltas names. TestStructuralParity and TestInputParity
// compare the rest of the tree.
func TestREQ106LanguageParity(t *testing.T) {
	ref := loadReferenceStem(t, languageStem)
	c := compileFixture(t, referenceDir+"/"+languageStem+".opt")
	wt, err := webtemplate.Build(c)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	if got, want := wt.DefaultLanguage, refStr(ref, "defaultLanguage"); got != want {
		t.Errorf("defaultLanguage = %q, want %q", got, want)
	}
	var refLangs []string
	if raw, ok := ref["languages"].([]any); ok {
		for _, l := range raw {
			s, _ := l.(string)
			refLangs = append(refLangs, s)
		}
	}
	slices.Sort(refLangs)
	if got := slices.Sorted(slices.Values(wt.Languages)); !slices.Equal(got, refLangs) {
		t.Errorf("languages = %v, want the set %v", wt.Languages, refLangs)
	}

	ourByPath := map[string]*webtemplate.Node{}
	walkOurTree(wt.Tree, func(n *webtemplate.Node) { ourByPath[n.AQLPath] = n })
	var lines []string
	documented := map[string][]string{}
	compared := 0
	walkRefTree(refTree(t, ref), func(m map[string]any) {
		p := refStr(m, "aqlPath")
		n, ok := ourByPath[p]
		if !ok {
			return // node-set parity is TestStructuralParity's
		}
		compared++
		l, d := localizedDiffs(p, m, n)
		lines = append(lines, l...)
		for cat, names := range d {
			documented[cat] = append(documented[cat], names...)
		}
	})
	if compared == 0 {
		t.Fatal("no reference node matched a built node by aqlPath")
	}
	slices.Sort(lines)
	for _, l := range lines {
		t.Errorf("undocumented difference: %s", l)
	}
	for cat := range documented {
		slices.Sort(documented[cat])
	}
	if !maps.EqualFunc(documented, languageDeltas, slices.Equal) {
		t.Errorf("documented differences = %q, want %q (see deviations.md)", documented, languageDeltas)
	}
}

// pinNameOnObservation returns the language_test OPT with nameChild, a child
// of a name attribute, pinning the name of its OBSERVATION archetype root.
func pinNameOnObservation(t *testing.T, nameChild string) []byte {
	t.Helper()
	raw := readFile(t, referenceDir+"/"+languageStem+".opt")
	const anchor = "<rm_type_name>OBSERVATION</rm_type_name>"
	const nodeID = "<node_id>at0000</node_id>"
	if bytes.Count(raw, []byte(anchor)) != 1 {
		t.Fatalf("the %s OPT does not hold %q once", languageStem, anchor)
	}
	at := bytes.Index(raw, []byte(anchor))
	rel := bytes.Index(raw[at:], []byte(nodeID))
	if rel < 0 {
		t.Fatalf("the %s OPT's OBSERVATION has no %q", languageStem, nodeID)
	}
	cut := at + rel + len(nodeID)
	attr := `<attributes xsi:type="C_SINGLE_ATTRIBUTE"><rm_attribute_name>name</rm_attribute_name>` +
		`<existence><lower_included>true</lower_included><upper_included>true</upper_included>` +
		`<lower_unbounded>false</lower_unbounded><upper_unbounded>false</upper_unbounded>` +
		`<lower>1</lower><upper>1</upper></existence>` + nameChild + `</attributes>`
	return slices.Concat(raw[:cut], []byte(attr), raw[cut:])
}

// codedNameChild is a DV_CODED_TEXT name child whose defining_code lists
// code of terminologyID.
func codedNameChild(terminologyID, code string) string {
	return `<children xsi:type="C_COMPLEX_OBJECT"><rm_type_name>DV_CODED_TEXT</rm_type_name><node_id/>` +
		`<attributes xsi:type="C_SINGLE_ATTRIBUTE"><rm_attribute_name>defining_code</rm_attribute_name>` +
		`<children xsi:type="C_CODE_PHRASE"><rm_type_name>CODE_PHRASE</rm_type_name><node_id/>` +
		`<terminology_id><value>` + terminologyID + `</value></terminology_id><code_list>` + code + `</code_list>` +
		`</children></attributes></children>`
}

// textNameChild is a DV_TEXT name child whose value is the one string name.
func textNameChild(name string) string {
	return `<children xsi:type="C_COMPLEX_OBJECT"><rm_type_name>DV_TEXT</rm_type_name><node_id/>` +
		`<attributes xsi:type="C_SINGLE_ATTRIBUTE"><rm_attribute_name>value</rm_attribute_name>` +
		`<children xsi:type="C_PRIMITIVE_OBJECT"><rm_type_name>STRING</rm_type_name><node_id/>` +
		`<item xsi:type="C_STRING"><list>` + name + `</list></item></children></attributes></children>`
}

// TestREQ106PinnedNameInOtherLanguages — REQ-106. A node whose template pins
// its name is named by the pinned name in the document language. In each
// other language of the template, a name pinned by a local code takes that
// code's term in the language, as the reference takes the code's labels;
// a name pinned as text, or by an openEHR terminology code, has no entry.
// The node's descriptions stay its own term's in every language.
func TestREQ106PinnedNameInOtherLanguages(t *testing.T) {
	const observation = "openEHR-EHR-OBSERVATION.blood_pressure.v2"
	tests := []struct {
		name      string
		nameChild string
		want      map[string]string
	}{
		{
			name:      "local code",
			nameChild: codedNameChild("local", "at1042"),
			want:      map[string]string{"de": "24 Stunden Durchschnitt", "en": "24 hour average", "fi": "24 tunnin keskiarvo", "ar-sy": "المتوسط خلال 24 ساعة"},
		},
		{name: "text", nameChild: textNameChild("Gemessener Blutdruck"), want: map[string]string{"de": "Gemessener Blutdruck"}},
		{name: "openEHR code", nameChild: codedNameChild("openehr", "433"), want: map[string]string{"de": "event"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			wt := buildOPT(t, pinNameOnObservation(t, tc.nameChild))
			var obs *webtemplate.Node
			walkOurTree(wt.Tree, func(n *webtemplate.Node) {
				if n.NodeID == observation {
					obs = n
				}
			})
			if obs == nil {
				t.Fatalf("no node with nodeId %s", observation)
			}
			if obs.Name != tc.want["de"] || obs.LocalizedName != tc.want["de"] {
				t.Errorf("name, localizedName = %q, %q, want %q", obs.Name, obs.LocalizedName, tc.want["de"])
			}
			if !maps.Equal(obs.LocalizedNames, tc.want) {
				t.Errorf("localizedNames = %q, want %q", obs.LocalizedNames, tc.want)
			}
			if got := slices.Sorted(maps.Keys(obs.LocalizedDescriptions)); !slices.Equal(got, []string{"ar-sy", "de", "en", "fi"}) {
				t.Errorf("localizedDescriptions languages = %q, want all four", got)
			}
		})
	}
}

// TestREQ106MissingTranslationHasNoEntry — REQ-106. A language whose
// ontology gives no term for a node's code gets no localized name or
// description for the node, rather than the document language's text; the
// other languages keep theirs. The language_test OPT is changed so that its
// Finnish ontology no longer defines the comment ELEMENT's at0033.
func TestREQ106MissingTranslationHasNoEntry(t *testing.T) {
	raw := readFile(t, referenceDir+"/"+languageStem+".opt")
	const fiTerm = `<items code="at0033">
                <items id="text">Kommentti</items>
                <items id="description">Mittauksen kertomusmuodossa olevat lisätiedot, joita ei voida ilmoittaa muissa kentissä.</items>
            </items>`
	if bytes.Count(raw, []byte(fiTerm)) != 1 {
		t.Fatalf("the %s OPT does not hold the Finnish at0033 term once", languageStem)
	}
	wt := buildOPT(t, bytes.Replace(raw, []byte(fiTerm), nil, 1))
	seen := 0
	walkOurTree(wt.Tree, func(n *webtemplate.Node) {
		if n.NodeID != "at0033" {
			return
		}
		seen++
		if got := slices.Sorted(maps.Keys(n.LocalizedNames)); !slices.Equal(got, []string{"ar-sy", "de", "en"}) {
			t.Errorf("%s localizedNames languages = %q, want ar-sy, de, en", n.AQLPath, got)
		}
		if got := slices.Sorted(maps.Keys(n.LocalizedDescriptions)); !slices.Equal(got, []string{"ar-sy", "de", "en"}) {
			t.Errorf("%s localizedDescriptions languages = %q, want ar-sy, de, en", n.AQLPath, got)
		}
	})
	if seen == 0 {
		t.Fatal("no node with nodeId at0033")
	}
}

// TestREQ106ExternalOrdinalSymbolHasNoLocalizedLabels — REQ-106. Only a list
// item of a local code carries localizedLabels. The constrain_test OPT is
// given a second language, so its local ordinal symbols carry them, and
// the first ordinal's first symbol, the local at0010, is moved to the
// openEHR terminology: that item carries none, although the archetype
// still defines a term at0010.
func TestREQ106ExternalOrdinalSymbolHasNoLocalizedLabels(t *testing.T) {
	raw := readFile(t, referenceDir+"/constrain_test.opt")
	const details = `        <details>
            <language>
                <terminology_id>
                    <value>ISO_639-1</value>
                </terminology_id>
                <code_string>en</code_string>
            </language>
            <purpose>Not Specified</purpose>
        </details>
`
	if bytes.Count(raw, []byte(details)) != 1 {
		t.Fatal("the constrain_test OPT does not hold its en details item once")
	}
	raw = bytes.Replace(raw, []byte(details), []byte(details+strings.Replace(details, ">en<", ">de<", 1)), 1)
	ordinal := bytes.Index(raw, []byte(`<children xsi:type="C_DV_ORDINAL">`))
	if ordinal < 0 {
		t.Fatal("the constrain_test OPT holds no C_DV_ORDINAL")
	}
	symbol := `<value>local</value>
                                                                    </terminology_id>
                                                                    <code_string>at0010</code_string>`
	at := bytes.Index(raw[ordinal:], []byte(symbol))
	if at < 0 {
		t.Fatal("the constrain_test OPT holds no C_DV_ORDINAL with the local symbol at0010")
	}
	at += ordinal
	raw = slices.Concat(raw[:at], []byte(strings.Replace(symbol, "local", "openehr", 1)), raw[at+len(symbol):])

	wt := buildOPT(t, raw)
	var external, local int
	walkOurTree(wt.Tree, func(n *webtemplate.Node) {
		for _, in := range n.Inputs {
			for _, item := range in.List {
				if item.Ordinal == nil {
					continue
				}
				if item.LocalizedLabels == nil {
					external++
					if item.Value != "at0010" {
						t.Errorf("%s: ordinal item %s has no localizedLabels, want them on every local symbol", n.AQLPath, item.Value)
					}
					continue
				}
				local++
			}
		}
	})
	if external != 1 {
		t.Errorf("%d ordinal items without localizedLabels, want 1, the openEHR symbol at0010", external)
	}
	if local == 0 {
		t.Error("no ordinal item carries localizedLabels; the second language did not take")
	}
}
