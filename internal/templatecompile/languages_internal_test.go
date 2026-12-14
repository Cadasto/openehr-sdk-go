package templatecompile

// languages_internal_test.go: the translations the compile step keeps of an
// OPT's other languages, read inside the package so the test can see where
// they are kept.

import (
	"os"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/aom/aom14"
	"github.com/cadasto/openehr-sdk-go/testkit/fixtures"
)

const bloodPressureV2 = "openEHR-EHR-OBSERVATION.blood_pressure.v2"

// compileLanguageTestModel compiles the language_test fixture after edit,
// if any, has changed its model.
func compileLanguageTestModel(t *testing.T, edit func(*aom14.OperationalTemplate)) *Compiled {
	t.Helper()
	path := fixtures.WebTemplateOpt("language_test")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	opt, err := fixtures.ReadOperationalTemplate(b)
	if err != nil {
		t.Fatalf("ReadOperationalTemplate(%s): %v", path, err)
	}
	if edit != nil {
		edit(opt)
	}
	c, err := Compile(opt)
	if err != nil {
		t.Fatalf("Compile(%s): %v", path, err)
	}
	return c
}

// bloodPressureRoot returns the one blood pressure root of c.
func bloodPressureRoot(t *testing.T, c *Compiled) *CompiledNode {
	t.Helper()
	roots := c.AllByArchetypeID(bloodPressureV2)
	if len(roots) != 1 {
		t.Fatalf("AllByArchetypeID(%s) = %d roots, want 1", bloodPressureV2, len(roots))
	}
	return roots[0]
}

// REQ-111: RootTermItemLang reads the nearest archetype root's term in a
// language, the definition's term in the document language, and finds
// nothing where that language has no term for the code.
func TestREQ111_RootTermItemLang(t *testing.T) {
	c := compileLanguageTestModel(t, nil)
	bp := bloodPressureRoot(t, c)
	tests := []struct {
		name   string
		code   string
		lang   string
		want   string
		wantOK bool
	}{
		{name: "document language", code: "at0000", lang: "de", want: "Blutdruck", wantOK: true},
		{name: "empty language", code: "at0000", lang: "", want: "Blutdruck", wantOK: true},
		{name: "translation", code: "at0000", lang: "fi", want: "Verenpaine", wantOK: true},
		{name: "missing language", code: "at0000", lang: "fr"},
		{name: "code the root does not define", code: "at9999", lang: "en"},
		// at0002 belongs to the composition root, not to the nearest root.
		{name: "code of a root further up", code: "at0002", lang: "en"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := RootTermItemLang(c, bp, tc.code, tc.lang, "text")
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("RootTermItemLang(%q, %q) = (%q, %t), want (%q, %t)", tc.code, tc.lang, got, ok, tc.want, tc.wantOK)
			}
		})
	}
	// The document-language case is RootTermItem.
	if got, ok := RootTermItem(bp, "at0000", "text"); got != "Blutdruck" || !ok {
		t.Errorf(`RootTermItem(at0000) = (%q, %t), want ("Blutdruck", true)`, got, ok)
	}
}

// REQ-111: an ontology group in the document language does not replace the
// definition's own terms, and a component ontology answers only the roots
// of its own archetype id.
func TestREQ111_OntologyMatchedByArchetypeID(t *testing.T) {
	c := compileLanguageTestModel(t, func(opt *aom14.OperationalTemplate) {
		for i := range opt.ComponentOntologies {
			o := &opt.ComponentOntologies[i]
			if o.ArchetypeID != bloodPressureV2 {
				continue
			}
			o.TermDefinitions = append(o.TermDefinitions, aom14.CodeDefinitionSet{
				Language: "de",
				Items:    []aom14.ArchetypeTerm{{Code: "at0000", Items: map[string]string{"text": "aus der Ontologie"}}},
			})
		}
		// An ontology of an archetype the template does not use, in a
		// language of its own.
		opt.ComponentOntologies = append(opt.ComponentOntologies, aom14.FlatArchetypeOntology{
			ArchetypeID: "openEHR-EHR-OBSERVATION.other.v1",
			TermDefinitions: []aom14.CodeDefinitionSet{{
				Language: "sv",
				Items:    []aom14.ArchetypeTerm{{Code: "at0000", Items: map[string]string{"text": "Blodtryck"}}},
			}},
		})
	})
	bp := bloodPressureRoot(t, c)
	if term, ok := bp.Term("at0000", "de"); !ok || term.Items["text"] != "Blutdruck" {
		t.Errorf(`Term(at0000, de) = (%q, %t), want ("Blutdruck", true), the definition's own term`, term.Items["text"], ok)
	}
	if got, ok := RootTermItemLang(c, bp, "at0000", "sv", "text"); ok {
		t.Errorf("RootTermItemLang(at0000, sv) = (%q, true), want nothing: the sv ontology names another archetype", got)
	}
}

// REQ-111: a language the template carries whose ontology has no term for a
// code the definition defines gives the document-language term, with ok
// true, while the no-fallback lookup finds nothing.
func TestREQ111_CarriedLanguageWithoutTheCodeFallsBack(t *testing.T) {
	c := compileLanguageTestModel(t, func(opt *aom14.OperationalTemplate) {
		for i := range opt.ComponentOntologies {
			o := &opt.ComponentOntologies[i]
			if o.ArchetypeID != bloodPressureV2 {
				continue
			}
			for j := range o.TermDefinitions {
				set := &o.TermDefinitions[j]
				if set.Language != "en" {
					continue
				}
				kept := set.Items[:0]
				for _, term := range set.Items {
					if term.Code != "at0000" {
						kept = append(kept, term)
					}
				}
				set.Items = kept
			}
		}
	})
	bp := bloodPressureRoot(t, c)
	if term, ok := bp.Term("at0000", "en"); !ok || term.Items["text"] != "Blutdruck" {
		t.Errorf(`Term(at0000, en) = (%q, %t), want ("Blutdruck", true), the document-language term`, term.Items["text"], ok)
	}
	if got, ok := RootTermItemLang(c, bp, "at0000", "en", "text"); ok {
		t.Errorf("RootTermItemLang(at0000, en) = (%q, true), want nothing: the en ontology lacks the code", got)
	}
	if got, ok := RootTermItemLang(c, bp, "at0004", "en", "text"); !ok || got != "Systolic" {
		t.Errorf(`RootTermItemLang(at0004, en) = (%q, %t), want ("Systolic", true): the edit removed at0000 alone`, got, ok)
	}
}

// REQ-111: a template whose ontologies hold no language but the document
// language keeps no translation on any node.
func TestREQ111_SingleLanguageKeepsNoTranslations(t *testing.T) {
	for _, slug := range []string{"vital_signs", "nested.en.v1"} {
		c := compileModelFile(t, fixtures.TemplateOptForName(slug))
		var walk func(n *CompiledNode)
		walk = func(n *CompiledNode) {
			if n.translations != nil {
				t.Errorf("%s %s keeps translations %v, want none", slug, n.aqlPath, n.translations)
			}
			for _, a := range n.attributes {
				for _, ch := range a.children {
					walk(ch)
				}
			}
		}
		walk(c.root)
	}
	// language_test keeps them on its two archetype roots.
	c := compileLanguageTestModel(t, nil)
	if c.root.translations == nil || bloodPressureRoot(t, c).translations == nil {
		t.Error("language_test keeps no translations on its archetype roots")
	}
}
