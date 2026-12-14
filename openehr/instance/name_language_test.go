package instance_test

import (
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/instance"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/templatecompile"
	"github.com/cadasto/openehr-sdk-go/testkit/fixtures"
)

// TestREQ111_GeneratedNameReadsOptionsLanguage is the REQ-107 check that a
// locatable's name is its node's term in Options.Language, with the
// language fallback of REQ-111: language_test is written in German and its
// ontologies translate the blood pressure archetype into English and
// Finnish, so the OBSERVATION is named in either, and in German for the
// document language, an empty Language and a language with no translation.
func TestREQ111_GeneratedNameReadsOptionsLanguage(t *testing.T) {
	opt, err := readOPTFile(fixtures.WebTemplateOpt("language_test"))
	if err != nil {
		t.Fatalf("readOPTFile language_test: %v", err)
	}
	c, err := templatecompile.Compile(opt)
	if err != nil {
		t.Fatalf("Compile language_test: %v", err)
	}
	tests := []struct{ lang, want string }{
		{lang: "en", want: "Blood pressure"},
		{lang: "fi", want: "Verenpaine"},
		{lang: "de", want: "Blutdruck"},
		{lang: "", want: "Blutdruck"},
		{lang: "fr", want: "Blutdruck"},
	}
	for _, tc := range tests {
		t.Run("lang="+tc.lang, func(t *testing.T) {
			opts := fixedOptions(instance.Medium)
			opts.Language = tc.lang
			comp := generateComposition(t, c, opts)
			var got []string
			for _, item := range comp.Content {
				if nodeID(item) != "openEHR-EHR-OBSERVATION.blood_pressure.v2" {
					continue
				}
				if loc, ok := item.(rm.Locatable); ok {
					got = append(got, loc.GetName().GetValue())
				}
			}
			if len(got) != 1 || got[0] != tc.want {
				t.Errorf("Generate(Language %q): blood pressure names = %q, want [%q]", tc.lang, got, tc.want)
			}
		})
	}
}

// TestREQ107_GeneratedCodedTextReadsOptionsLanguage is the REQ-107 check
// that a coded value with a local code takes its code's term in
// Options.Language, with the language fallback of REQ-111: the blood
// pressure cuff size of language_test, whose ontologies translate the
// archetype into English and Finnish, reads its term in either, and the
// German document-language term for an empty Language and a language with no
// translation.
func TestREQ107_GeneratedCodedTextReadsOptionsLanguage(t *testing.T) {
	opt, err := readOPTFile(fixtures.WebTemplateOpt("language_test"))
	if err != nil {
		t.Fatalf("readOPTFile language_test: %v", err)
	}
	c, err := templatecompile.Compile(opt)
	if err != nil {
		t.Fatalf("Compile language_test: %v", err)
	}
	const cuffSize = "at0013"
	tests := []struct{ lang, want string }{
		{lang: "en", want: "Adult Thigh"},
		{lang: "fi", want: "Aikuisen reisi"},
		{lang: "de", want: "Oberschenkel eines Erwachsenen"},
		{lang: "", want: "Oberschenkel eines Erwachsenen"},
		{lang: "fr", want: "Oberschenkel eines Erwachsenen"},
	}
	for _, tc := range tests {
		t.Run("lang="+tc.lang, func(t *testing.T) {
			opts := fixedOptions(instance.Medium)
			opts.Language = tc.lang
			_, doc := generateWithJSON(t, c, opts)
			value := elementValue(t, doc, cuffSize)
			definingCode, _ := value["defining_code"].(map[string]any)
			if code := definingCode["code_string"]; code != "at0015" {
				t.Fatalf("Generate(Language %q): cuff size code = %v, want at0015", tc.lang, code)
			}
			if got := value["value"]; got != tc.want {
				t.Errorf("Generate(Language %q): cuff size text = %v, want %q", tc.lang, got, tc.want)
			}
		})
	}
}
