package instance

import (
	"slices"

	tcimpl "github.com/cadasto/openehr-sdk-go/internal/templatecompile"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/template/constraints"
	"github.com/cadasto/openehr-sdk-go/openehr/terminology"
)

// classAttribute names an attribute of an RM class.
type classAttribute struct {
	class, attr string
}

// attributeGroups pairs each coded-text attribute an invariant of its RM
// class ties to a group of the openEHR terminology with that group. It is
// the rows of codedRules that name a group, so the table the generator
// keeps a coded attribute to and the one it reads a rubric by are one; the
// rows are the pairs the template-less RM validator checks, which a test
// holds codedRules to.
var attributeGroups = func() map[classAttribute]*terminology.Group {
	groups := make(map[classAttribute]*terminology.Group)
	for _, r := range codedRules {
		if r.group != nil {
			groups[classAttribute{class: r.class, attr: r.attr}] = r.group
		}
	}
	return groups
}()

// termLang is the language the walk reads a coded text's term text in: lang
// of compiled, the template it walks, where that template translates the
// term, else the template's document language. The zero value reads the
// document language.
type termLang struct {
	compiled *tcimpl.Compiled
	lang     string
}

// termLang returns the language g reads a coded text's term text in:
// Options.Language of the template it walks.
func (g *generator) termLang() termLang {
	return termLang{compiled: g.compiled, lang: g.opts.Language}
}

// useCodedText is [termLang.useCodedText] in the template's document
// language.
func useCodedText(node *tcimpl.CompiledNode, v *rm.DVCodedText) {
	termLang{}.useCodedText(node, v)
}

// useCodedText sets the text of v, a coded text the walk built under node,
// to the text its code has, where node admits the coded text with that
// text (takeText). An openehr code takes its rubric in the group the RM
// ties v's attribute to (nodeGroup); the rubric is the group's, since one
// code can have another rubric in another group. On an attribute the RM
// ties to no group, such as a locatable's name, it takes the rubric every
// group that holds it agrees on, as tcimpl.CodeTermText reads it, the rule
// the FLAT and STRUCTURED decode names a node by. A code of any other
// terminology takes the text of the term node's own archetype defines for
// it in tl (useTermText). A code the group has no rubric for, a code the
// groups disagree on, and a code the archetype defines no term for keep the
// text the walk wrote. A nil node leaves v alone.
func (tl termLang) useCodedText(node *tcimpl.CompiledNode, v *rm.DVCodedText) {
	if node == nil {
		return
	}
	if v.DefiningCode.TerminologyID.Value != terminology.ID {
		tl.useTermText(node, v)
		return
	}
	code := v.DefiningCode.CodeString
	var rubric string
	var ok bool
	if group := nodeGroup(node); group != nil {
		rubric, ok = group.Rubric(code)
	} else {
		rubric, ok = tcimpl.CodeTermText(node, terminology.ID, code)
	}
	if ok {
		takeText(node, v, rubric)
	}
}

// nodeGroup returns the group of the openEHR terminology the RM ties to
// the attribute that holds node (attributeGroups), the attribute of
// node's parent read under the class the walk builds that parent as. It
// returns nil when node has no parent or the RM ties that attribute to no
// group.
func nodeGroup(node *tcimpl.CompiledNode) *terminology.Group {
	parent := node.Parent()
	if parent == nil {
		return nil
	}
	class := nodeClass(parent)
	for _, attr := range tcimpl.NodeAttributes(parent) {
		if slices.Contains(tcimpl.ChildNodes(attr), node) {
			return attributeGroups[classAttribute{class: class, attr: attr.Name()}]
		}
	}
	return nil
}

// useTermText is [termLang.useTermText] in the template's document language,
// for a walk that reads no language.
func useTermText(node *tcimpl.CompiledNode, v *rm.DVCodedText) {
	termLang{}.useTermText(node, v)
}

// useTermText sets the text of v, a coded text the walk built under node,
// to the text of the term that node's own archetype, its nearest enclosing
// archetype root, defines for its code in tl (termText), where node admits
// that text (takeText): the term in tl's language where the template
// translates it, else the document-language term. A code its own archetype
// defines no term for keeps its text, even where an enclosing archetype
// defines the same code, since that term names another concept; so does
// an openehr code, whose text is its rubric. A locatable's name whose
// code's term text node rejects takes another code node lists instead
// (useListedCode). A locatable's name whose OPT node pins it (pinnedName)
// reads the document language whatever tl asks for. For an ordinal's symbol
// node is the C_DV_ORDINAL, which constrains the symbol's code and not its
// text. A nil node leaves v alone.
func (tl termLang) useTermText(node *tcimpl.CompiledNode, v *rm.DVCodedText) {
	if node == nil {
		return
	}
	if pinnedName(node) {
		tl = termLang{}
	}
	text, ok := tl.termText(node, v.DefiningCode)
	if !ok {
		return
	}
	takeText(node, v, text)
	if v.Value != text && holdingAttribute(node) == "name" {
		tl.useListedCode(node, v)
	}
}

// pinnedName reports whether node is the coded text a locatable's name holds
// where the locatable's OPT node pins that name (NodeName). The pinned name
// is the template-level node name, read in the document language, which the
// node's AQL path and its FLAT and STRUCTURED paths carry, so the name the
// walk writes is that one in every language.
func pinnedName(node *tcimpl.CompiledNode) bool {
	return holdingAttribute(node) == "name" && node.Parent().NodeName() != ""
}

// useListedCode gives v, a locatable's name the walk built under node, the
// first code that the C_CODE_PHRASE on node's defining_code, or the one a
// C_CODE_REFERENCE there carries, lists whose term text in tl (termText) node
// admits, with that text, so that the name's text is its code's term. v
// keeps the code and the text the walk wrote where node lists no such code.
func (tl termLang) useListedCode(node *tcimpl.CompiledNode, v *rm.DVCodedText) {
	cp, ok := constraints.CodePhraseOf(primitiveOf(bindingChild(node, "defining_code")))
	if !ok {
		return
	}
	for _, code := range cp.CodeList {
		listed := *v
		listed.DefiningCode.CodeString = code
		text, ok := tl.termText(node, listed.DefiningCode)
		if !ok {
			continue
		}
		listed.Value = text
		if codedTextAdmits(node, listed) {
			*v = listed
			return
		}
	}
}

// termText returns the text of the term that node's own archetype, its
// nearest enclosing archetype root, defines for code in tl, as
// tcimpl.CodeTermTextLang reads it for a coded name or value: under the code
// string for a local code, else under "<terminology id>::<code string>", or
// under the code string alone where that is no at-code. ok is false for an
// openehr code, whose text is its rubric (useCodedText), a code with no
// terminology, a code that is no real code (placeholderCode), and where no
// term gives a text.
func (tl termLang) termText(node *tcimpl.CompiledNode, code rm.CodePhrase) (string, bool) {
	tid := code.TerminologyID.Value
	if tid == "" || tid == terminology.ID || placeholderCode(node, code.CodeString) {
		return "", false
	}
	return tcimpl.CodeTermTextLang(tl.compiled, node, tid, code.CodeString, tl.lang)
}

// placeholderCode reports whether code, the code string of a coded text the
// walk built under node, is no real code (noCode): empty, or the placeholder
// at0000 the walk writes where the OPT lists no code. An at0000 the OPT's
// own code list names is the archetype's concept code, a real code
// (listsCode).
func placeholderCode(node *tcimpl.CompiledNode, code string) bool {
	return noCode(code) && !listsCode(node, code)
}

// listsCode reports whether the constraint node puts on a coded text lists
// code: a C_CODE_PHRASE, or the one a C_CODE_REFERENCE carries, on node
// itself, or on its defining_code as the walk builds it (bindingChild), or,
// for an ordinal's symbol, the C_DV_ORDINAL node, whose list gives each
// symbol's code.
func listsCode(node *tcimpl.CompiledNode, code string) bool {
	if node == nil {
		return false
	}
	pc := node.PrimitiveConstraint()
	if ordinal, ok := pc.(constraints.CDvOrdinal); ok {
		return slices.ContainsFunc(ordinal.Values, func(o constraints.OrdinalSymbol) bool { return o.Symbol.CodeString == code })
	}
	if cp, ok := constraints.CodePhraseOf(pc); ok {
		return slices.Contains(cp.CodeList, code)
	}
	return listsCode(bindingChild(node, "defining_code"), code)
}
