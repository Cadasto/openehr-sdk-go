package instance

import (
	"strings"
	"testing"

	tcimpl "github.com/cadasto/openehr-sdk-go/internal/templatecompile"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/templatecompile"
	"github.com/cadasto/openehr-sdk-go/testkit/fixtures"
)

// translatedOrdinalIntervalOPT is the vendored DV_INTERVAL<DV_COUNT> OPT
// retargeted to DV_INTERVAL<DV_ORDINAL>, whose lower side pairs 1 with
// at0001 and 2 with at0002 and whose upper side pairs 1 with at0003 and 2
// with at0009, codes its English archetype test123 defines, with a German
// component ontology for that archetype.
func translatedOrdinalIntervalOPT(t *testing.T) string {
	t.Helper()
	opt := RetargetInterval(t, ReadVendoredOPT(t, CountIntervalOPT), "DV_ORDINAL",
		ordinalPairBound("1/at0001", "2/at0002"), ordinalPairBound("1/at0003", "2/at0009"))
	term := func(code, text string) string {
		return `<items code="` + code + `"><items id="text">` + text + `</items></items>`
	}
	ontology := `<component_ontologies archetype_id="openEHR-EHR-OBSERVATION.test123.v0"><term_definitions language="de">` +
		term("at0001", "Verlauf") + term("at0002", "Beliebiges Ereignis") +
		term("at0003", "Baum") + term("at0009", "Elementbaum") +
		`</term_definitions></component_ontologies>`
	if strings.Count(opt, "</definition>") != 1 {
		t.Fatal("OPT has no single </definition>")
	}
	return strings.Replace(opt, "</definition>", "</definition>"+ontology, 1)
}

// TestREQ107_OrderedOrdinalBoundReadsOptionsLanguage is the REQ-107 check,
// with the language fallback of REQ-111, that an ordinal bound the
// ordering of a DV_INTERVAL<DV_ORDINAL> replaces takes its symbol's term in
// Options.Language where the template translates it, as every other
// symbol the walk writes does, and the document-language term otherwise.
// The inverted pair 2/at0002 and 1/at0003 is replaced by each side's
// extreme, 1/at0001 and 2/at0009.
func TestREQ107_OrderedOrdinalBoundReadsOptionsLanguage(t *testing.T) {
	parsed, err := fixtures.ReadOperationalTemplate([]byte(translatedOrdinalIntervalOPT(t)))
	if err != nil {
		t.Fatalf("ReadOperationalTemplate: %v", err)
	}
	c, err := templatecompile.Compile(parsed)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	var find func(n *tcimpl.CompiledNode) *tcimpl.CompiledNode
	find = func(n *tcimpl.CompiledNode) *tcimpl.CompiledNode {
		if n.RMTypeName() == "DV_INTERVAL<DV_ORDINAL>" {
			return n
		}
		for _, attr := range n.Attributes() {
			for _, child := range attr.Children() {
				if found := find(child); found != nil {
					return found
				}
			}
		}
		return nil
	}
	node := find(c.Root())
	if node == nil {
		t.Fatal("compiled template has no DV_INTERVAL<DV_ORDINAL> node")
	}
	symbol := func(code string) rm.DVCodedText {
		return rm.DVCodedText{Value: code, DefiningCode: rm.CodePhrase{CodeString: code, TerminologyID: rm.TerminologyID{Value: "local"}}}
	}
	tests := []struct{ lang, lower, upper string }{
		{lang: "de", lower: "Verlauf", upper: "Elementbaum"},
		{lang: "en", lower: "History", upper: "Item tree"},
		{lang: "", lower: "History", upper: "Item tree"},
		{lang: "fr", lower: "History", upper: "Item tree"},
	}
	for _, tc := range tests {
		t.Run("lang="+tc.lang, func(t *testing.T) {
			iv := &rm.DVInterval[rm.DVOrdinal]{}
			iv.Lower = rm.DVOrdinal{Value: 2, Symbol: symbol("at0002")}
			iv.Upper = rm.DVOrdinal{Value: 1, Symbol: symbol("at0003")}
			termLang{compiled: c, lang: tc.lang}.orderIntervalBounds(node, iv)
			got := [2]string{iv.Lower.Symbol.DefiningCode.CodeString + " " + iv.Lower.Symbol.Value, iv.Upper.Symbol.DefiningCode.CodeString + " " + iv.Upper.Symbol.Value}
			want := [2]string{"at0001 " + tc.lower, "at0009 " + tc.upper}
			if got != want {
				t.Errorf("orderIntervalBounds(Language %q) symbols = %q, want %q", tc.lang, got, want)
			}
		})
	}
}
