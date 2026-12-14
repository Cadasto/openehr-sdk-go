package templatecompile

// codeterm_internal_test.go: the term text of a code in a language other
// than the document language, read over the language_test fixture's
// translations.

import (
	"slices"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/aom/aom14"
)

// REQ-107, REQ-111: CodeTermTextLang reads a code's term in the language
// asked for where the code's own archetype has one, the document-language
// term where it has none, and an openehr code's rubric in any language;
// CodeTermText keeps reading the document language.
func TestREQ107_CodeTermTextLang(t *testing.T) {
	// The fi ontology of the blood pressure archetype loses its at0016, so
	// that code has a term in en but none in fi.
	removed := 0
	c := compileLanguageTestModel(t, func(opt *aom14.OperationalTemplate) {
		for i := range opt.ComponentOntologies {
			o := &opt.ComponentOntologies[i]
			if o.ArchetypeID != bloodPressureV2 {
				continue
			}
			for j := range o.TermDefinitions {
				set := &o.TermDefinitions[j]
				if set.Language != "fi" {
					continue
				}
				n := len(set.Items)
				set.Items = slices.DeleteFunc(set.Items, func(term aom14.ArchetypeTerm) bool { return term.Code == "at0016" })
				removed += n - len(set.Items)
			}
		}
	})
	if removed != 1 {
		t.Fatalf("removed %d fi terms for at0016 from the blood pressure ontology, want 1", removed)
	}
	bp := bloodPressureRoot(t, c)
	tests := []struct {
		name, terminology, code, lang string
		want                          string
		wantOK                        bool
	}{
		{name: "en translation", terminology: "local", code: "at0015", lang: "en", want: "Adult Thigh", wantOK: true},
		{name: "fi translation", terminology: "local", code: "at0015", lang: "fi", want: "Aikuisen reisi", wantOK: true},
		{name: "document language", terminology: "local", code: "at0015", lang: "de", want: "Oberschenkel eines Erwachsenen", wantOK: true},
		{name: "empty language", terminology: "local", code: "at0015", lang: "", want: "Oberschenkel eines Erwachsenen", wantOK: true},
		{name: "language the template lacks", terminology: "local", code: "at0015", lang: "fr", want: "Oberschenkel eines Erwachsenen", wantOK: true},
		{name: "translation lacking the code", terminology: "local", code: "at0016", lang: "fi", want: "Großer Erwachsener", wantOK: true},
		{name: "translation with the code", terminology: "local", code: "at0016", lang: "en", want: "Large Adult", wantOK: true},
		{name: "code the root does not define", terminology: "local", code: "at9999", lang: "en"},
		{name: "openehr rubric", terminology: "openehr", code: "433", lang: "fi", want: "event", wantOK: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := CodeTermTextLang(c, bp, tc.terminology, tc.code, tc.lang)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("CodeTermTextLang(%s::%s, %q) = (%q, %t), want (%q, %t)", tc.terminology, tc.code, tc.lang, got, ok, tc.want, tc.wantOK)
			}
		})
	}
	if got, ok := CodeTermText(bp, "local", "at0015"); got != "Oberschenkel eines Erwachsenen" || !ok {
		t.Errorf(`CodeTermText(local::at0015) = (%q, %t), want ("Oberschenkel eines Erwachsenen", true), the document language`, got, ok)
	}
}
