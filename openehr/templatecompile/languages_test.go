package templatecompile_test

// languages_test.go: a template in several languages. language_test (EHRbase
// openEHR_SDK test data) is written in German and carries English, Finnish
// and Syrian Arabic in its ontologies and its description's details.

import (
	"slices"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/templatecompile"
	"github.com/cadasto/openehr-sdk-go/testkit/fixtures"
)

const bloodPressureV2 = "openEHR-EHR-OBSERVATION.blood_pressure.v2"

// compileLanguageTest compiles the language_test fixture.
func compileLanguageTest(t *testing.T) *templatecompile.Compiled {
	t.Helper()
	c, err := templatecompile.Compile(mustReadModelFile(t, fixtures.WebTemplateOpt("language_test")))
	if err != nil {
		t.Fatalf("Compile(language_test): %v", err)
	}
	return c
}

// REQ-111: Term reads a translation an OPT's ontologies carry for the
// archetype root that defines the code, and the document-language term for
// the document language, an empty language and a language with no
// translation.
func TestREQ111_TermReadsTheOntologyTranslation(t *testing.T) {
	c := compileLanguageTest(t)
	roots := c.AllByArchetypeID(bloodPressureV2)
	if len(roots) != 1 {
		t.Fatalf("AllByArchetypeID(%s) = %d roots, want 1", bloodPressureV2, len(roots))
	}
	bp := roots[0]
	var systolic *templatecompile.CompiledNode
	for _, n := range c.AllByNodeID("at0004") {
		if n.RMTypeName() == "ELEMENT" {
			systolic = n
		}
	}
	if systolic == nil {
		t.Fatal("no ELEMENT at0004 (Systolic) in language_test")
	}
	tests := []struct {
		name string
		node *templatecompile.CompiledNode
		code string
		lang string
		want string
	}{
		{name: "root en", node: bp, code: "at0000", lang: "en", want: "Blood pressure"},
		{name: "root fi", node: bp, code: "at0000", lang: "fi", want: "Verenpaine"},
		{name: "root ar-sy", node: bp, code: "at0000", lang: "ar-sy", want: "ضغط الدم"},
		{name: "root document language", node: bp, code: "at0000", lang: "de", want: "Blutdruck"},
		{name: "root empty language", node: bp, code: "at0000", lang: "", want: "Blutdruck"},
		{name: "root missing language", node: bp, code: "at0000", lang: "fr", want: "Blutdruck"},
		{name: "descendant en", node: systolic, code: "at0004", lang: "en", want: "Systolic"},
		{name: "descendant fi", node: systolic, code: "at0004", lang: "fi", want: "Systolinen"},
		{name: "descendant missing language", node: systolic, code: "at0004", lang: "zz", want: "Systolisch"},
		// The composition root's at0002 is defined on the root archetype,
		// whose translations the template's ontology carries.
		{name: "ancestor root en", node: systolic, code: "at0002", lang: "en", want: "Extension"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			term, ok := tc.node.Term(tc.code, tc.lang)
			if !ok || term.Items["text"] != tc.want {
				t.Errorf("Term(%q, %q) = (%q, %t), want (%q, true)", tc.code, tc.lang, term.Items["text"], ok, tc.want)
			}
		})
	}
}

// REQ-111: Compiled.TermLang reads the composition root archetype's
// translation from the template's ontology, matched by its archetype id.
func TestREQ111_TermLangReadsTheRootOntology(t *testing.T) {
	c := compileLanguageTest(t)
	for _, tc := range []struct{ lang, want string }{
		{lang: "en", want: "Extension"},
		{lang: "fi", want: "Laajennus"},
		{lang: "de", want: "Erweiterung"},
		{lang: "", want: "Erweiterung"},
		{lang: "fr", want: "Erweiterung"},
	} {
		term, ok := c.TermLang("at0002", tc.lang)
		if !ok || term.Items["text"] != tc.want {
			t.Errorf("TermLang(at0002, %q) = (%q, %t), want (%q, true)", tc.lang, term.Items["text"], ok, tc.want)
		}
	}
	if _, ok := c.TermLang("at9999", "en"); ok {
		t.Error("TermLang(at9999, en) found a term the template does not define")
	}
}

// REQ-111: Languages lists the document language first, then the other
// languages of the description's details in ascending order, in a slice of
// the caller's own.
func TestREQ111_Languages(t *testing.T) {
	c := compileLanguageTest(t)
	want := []string{"de", "ar-sy", "en", "fi"}
	got := c.Languages()
	if !slices.Equal(got, want) {
		t.Fatalf("Languages() = %q, want %q", got, want)
	}
	got[0] = "xx"
	if again := c.Languages(); !slices.Equal(again, want) {
		t.Errorf("Languages() after a change to an earlier answer = %q, want %q", again, want)
	}

	single, err := templatecompile.Compile(mustReadModelFile(t, fixtures.TemplateOptForName("vital_signs")))
	if err != nil {
		t.Fatalf("Compile(vital_signs): %v", err)
	}
	if got, want := single.Languages(), []string{single.Language()}; !slices.Equal(got, want) {
		t.Errorf("vital_signs Languages() = %q, want %q", got, want)
	}
}
