package templatecompile

// codeterm.go: the term text of a code a template lists, as a coded name or
// value reads it. The compile step names a node by it, the FLAT and
// STRUCTURED decode gives a coded name and completes a coded value with it,
// and the generator gives a coded text the text of its code with it, an
// openehr code's rubric on a node's name included, so that decode rebuilds
// the name the generator writes and the rule has this one home. The
// generator reads it in the language it writes (CodeTermTextLang); the
// compile step and the decode read the document language.

import (
	"strings"

	"github.com/cadasto/openehr-sdk-go/openehr/terminology"
)

// localTerminology is the terminology id of the codes an archetype defines
// for itself.
const localTerminology = "local"

// CodeTermText returns the term text of code in terminologyID, as a coded
// name or value under the node n reads it. A code of the openEHR terminology
// takes its rubric, where every group that holds the code gives it the same
// one. Any other takes the text of the term that n's own archetype, its
// nearest enclosing archetype root, defines for it ([RootTermItem]): under
// the code for a local code, else under "<terminology>::<code>", or under the
// code alone where that is no at-code, the key some OPTs give such a term. ok
// is false where none gives a text. It is a function rather than a method so
// that the public alias of [CompiledNode] gains no method.
func CodeTermText(n *CompiledNode, terminologyID, code string) (string, bool) {
	return codeTermText(rootTermText(n), terminologyID, code)
}

// CodeTermTextLang is [CodeTermText] in the language lang of c, the compiled
// template that holds n. A term that n's own archetype defines takes its
// text in lang where the OPT's ontologies give that archetype one
// ([RootTermItemLang]), and its document-language text otherwise, so a
// language the template does not translate reads as CodeTermText does. A
// code of the openEHR terminology takes its rubric in either case: the
// SDK's openEHR terminology is not translated.
func CodeTermTextLang(c *Compiled, n *CompiledNode, terminologyID, code, lang string) (string, bool) {
	return codeTermText(rootTermTextLang(c, n, lang), terminologyID, code)
}

// rootTermTextLang returns the term-text reader of [CodeTermTextLang] for the
// node n: the text of the term n's nearest enclosing archetype root defines
// under a key in lang, else in the document language, or "".
func rootTermTextLang(c *Compiled, n *CompiledNode, lang string) func(key string) string {
	docText := rootTermText(n)
	return func(key string) string {
		if text, _ := RootTermItemLang(c, n, key, lang, "text"); text != "" {
			return text
		}
		return docText(key)
	}
}

// rootTermText returns the term-text reader of [CodeTermText] for the node n:
// the text of the term n's nearest enclosing archetype root defines under a
// key, or "".
func rootTermText(n *CompiledNode) func(key string) string {
	return func(key string) string {
		text, _ := RootTermItem(n, key, "text")
		return text
	}
}

// codeTermText is [CodeTermText] over termText, which returns the text of the
// term the code's own archetype defines under a key, or "" where it defines
// none or one with no text.
func codeTermText(termText func(key string) string, terminologyID, code string) (string, bool) {
	if terminologyID == terminology.ID {
		return openehrRubric(code)
	}
	_, text := codeTermKey(termText, terminologyID, code)
	return text, text != ""
}

// codeTermKey returns the key under which termText gives the text of code in
// terminologyID, a terminology other than openEHR's, as [codeTermText] reads
// it, and that text; both are "" where termText gives none.
func codeTermKey(termText func(key string) string, terminologyID, code string) (key, text string) {
	if terminologyID == localTerminology {
		if text := termText(code); text != "" {
			return code, text
		}
		return "", ""
	}
	if key := terminologyID + "::" + code; termText(key) != "" {
		return key, termText(key)
	}
	if isAtCode(code) {
		return "", ""
	}
	if text := termText(code); text != "" {
		return code, text
	}
	return "", ""
}

// openehrRubric returns the rubric the openEHR terminology gives code. A
// rubric belongs to a code within a group, and the RM ties a node's name to
// no group, so code has a rubric only where every group that holds it gives
// it the same one: 532 is "complete" in one group and "completed" in another,
// and has none.
func openehrRubric(code string) (string, bool) {
	rubric := ""
	for g := range terminology.Groups() {
		r, ok := g.Rubric(code)
		if !ok {
			continue
		}
		if rubric != "" && r != rubric {
			return "", false
		}
		rubric = r
	}
	return rubric, rubric != ""
}

// isAtCode reports whether code is an archetype term code: "at" followed by
// digits, with any dot extensions of digits for a specialisation, such as
// at0010 or at0010.2 (ADL 1.4, Node Identification).
func isAtCode(code string) bool {
	rest, ok := strings.CutPrefix(code, "at")
	if !ok {
		return false
	}
	for part := range strings.SplitSeq(rest, ".") {
		if part == "" || strings.Trim(part, "0123456789") != "" {
			return false
		}
	}
	return true
}
