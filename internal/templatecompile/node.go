package templatecompile

import (
	"maps"
	"slices"
	"sync"

	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/rm/typereg"
	"github.com/cadasto/openehr-sdk-go/openehr/template"
	"github.com/cadasto/openehr-sdk-go/openehr/template/constraints"
)

// IsAOMPrimitiveShortName reports whether s is an AOM 1.4 primitive
// short name (BOOLEAN, DATE, TIME, DATE_TIME, DURATION, INTEGER, REAL,
// STRING). These appear as the rm_type_name of C_PRIMITIVE_OBJECT
// children pinned under BMM-typed primitive attributes (e.g.
// DV_DURATION.value, DV_TEXT.value). Shared by the validator and the
// instance synthesiser so both agree on which leaves carry a primitive
// constraint rather than an RM wrapper. It is a closed switch and
// uses no reflection.
func IsAOMPrimitiveShortName(s string) bool {
	switch s {
	case "BOOLEAN", "DATE", "TIME", "DATE_TIME", "DURATION", "INTEGER", "REAL", "STRING":
		return true
	default:
		return false
	}
}

// CompiledNode is one node in the compiled OPT tree: one constraint object
// of the operational template model, whichever its kind (complex object,
// archetype root, slot, or a primitive or domain-type leaf), collapsed into a
// single struct because walker code rarely cares about the kind; it asks
// "what's the AQL path of this thing, what does it constrain, and
// can I descend".
//
// IsSlot distinguishes leaf slot-fill points from descendable
// objects; ArchetypeID is non-empty exactly when the OPT pinned an
// archetype id on this node (i.e. it was a C_ARCHETYPE_ROOT).
type CompiledNode struct {
	aqlPath    string
	rmTypeName string
	// readAs is the RM type the compile reads the node's attributes on
	// ([ReadAsRMType]): rmTypeName, or, for a node that names none, the
	// type of the attribute that holds it.
	readAs      string
	nodeID      string
	nodeName    string
	nodeNameKey string // [NodeNameKey]
	archetypeID string // empty unless this node is a C_ARCHETYPE_ROOT
	occurrences *template.Multiplicity
	attributes  []*CompiledAttribute
	parent      *CompiledNode

	// slot holds what only a slot carries; nil exactly when the node is
	// not a slot.
	slot *slotInfo

	// primitive carries the typed REQ-103 constraint value when the
	// constraint object is a primitive or domain-type leaf. Nil for
	// non-primitive nodes (composition root, archetype roots, slots, plain
	// complex objects).
	primitive constraints.PrimitiveConstraint

	// defaultValue is the canonical JSON of the default value the
	// template's <constraints> give the node, which Compile has decoded
	// once; nil when they give none ([placeDefaultValues]). The node keeps
	// the encoding rather than the value so that each call of
	// [CompiledNode.DefaultValue] decodes a value of the caller's own.
	defaultValue []byte

	// terms is populated only on archetype-root nodes. At-codes
	// are scoped to their enclosing archetype root; the same at-code
	// can have different meanings under sibling roots. See [Term] for
	// the parent-walk lookup that respects scope.
	terms map[string]template.ArchetypeTerm

	// translations holds, on an archetype-root node, the terms the OPT's
	// ontologies give the root's archetype in each language other than the
	// document language, by language and then by code ([translationsOf]).
	// It is nil on every other node, and on a root where the ontologies
	// give no other language.
	translations termsByLanguage

	// conforming and conformingResolved hold what a validation walk asks
	// of the node's type, set by [Compile] once its attributes are
	// compiled and never changed after (walkfacts.go): the classes that
	// conform to rmTypeName, nil when the class hierarchy does not know
	// it.
	conforming         classBits
	conformingResolved bool

	// built is the RM type the instance generator builds for the node,
	// and its bare class, kept the first time the generator asks
	// ([BuiltType]).
	built builtType
}

// builtType is the slot [BuiltType] fills once per node.
type builtType struct {
	once   sync.Once
	rmType string
	class  string
}

// slotInfo is what a slot node carries beyond the fields every node has:
// the archetype-id pattern of each include and exclude assertion and its
// parsed rules. It
// sits behind a pointer so that the many nodes that are not slots do not
// carry room for it.
type slotInfo struct {
	includes []string
	excludes []string
	rules    constraints.SlotRules
}

// AQLPath returns the canonical openEHR path string of this node.
// Computed once at compile time; stable across calls.
func (n *CompiledNode) AQLPath() string { return n.aqlPath }

// RMTypeName returns the BMM RM class name this node constrains
// (e.g. "COMPOSITION", "DV_QUANTITY").
func (n *CompiledNode) RMTypeName() string { return n.rmTypeName }

// NodeID returns the archetype node id (at-code) of this node, or
// "" when the template sets none.
func (n *CompiledNode) NodeID() string { return n.nodeID }

// NodeName returns the template-level node name (the fixed name the
// OPT pins on this node's name attribute), or "" when the node
// pins no fixed name. The archetype concept term is never
// substituted: distinct sibling names are what disambiguate a reused
// archetype under one slot, and the reference WebTemplate derives its
// node ids and name-predicated paths from this value. A node pins a name
// in one of two ways:
//
//   - its name attribute holds a DV_TEXT or DV_CODED_TEXT whose value is a
//     C_STRING listing exactly one entry, not blank, in a list that is not
//     open; the name is that entry, trimmed. Where the name attribute has
//     alternatives, the first that pins a name gives it;
//   - failing that, its name attribute holds one child, a DV_CODED_TEXT
//     whose defining_code holds one code phrase that names a terminology and
//     lists exactly one code with a term text; the name is that text,
//     trimmed, unless a C_STRING on the child's value rejects it. A code of
//     the openehr terminology takes its rubric, and any other the text the
//     node's own archetype defines for it.
//
// A slot pins none.
func (n *CompiledNode) NodeName() string { return n.nodeName }

// NodeNameKey returns the key of the term whose text is the name the
// template pins on n ([CompiledNode.NodeName]), where it pins the name by a
// code of a terminology other than openEHR's whose term the terms of n's own
// archetype give: the code, or "<terminology>::<code>" where the term is
// defined under that key. It is "" where the template pins no name, pins it
// as text, or pins it by an openEHR terminology code. [RootTermItemLang]
// reads the key's text in another language. It is a function rather than a
// method so that the public alias of [CompiledNode] gains no method.
func NodeNameKey(n *CompiledNode) string { return n.nodeNameKey }

// ArchetypeID returns the slot-fill archetype id when this node is a
// C_ARCHETYPE_ROOT; otherwise "".
func (n *CompiledNode) ArchetypeID() string { return n.archetypeID }

// Occurrences returns the occurrences interval, closed on each bounded
// side, or nil when the OPT did not declare one for this node, and for a
// slot, whose occurrences the compiled node does not carry.
func (n *CompiledNode) Occurrences() *template.Multiplicity {
	return n.occurrences
}

// Attributes returns a defensive copy of the compiled attributes
// (OPT-declared + implicit-RM-injected) in stable order. See
// [CompiledAttribute.Implicit] to distinguish the two sources.
func (n *CompiledNode) Attributes() []*CompiledAttribute {
	return slices.Clone(n.attributes)
}

// Attribute returns the named child attribute (OPT-declared or
// implicit), or nil when no attribute by that name exists on this
// node.
func (n *CompiledNode) Attribute(name string) *CompiledAttribute {
	for _, a := range n.attributes {
		if a.name == name {
			return a
		}
	}
	return nil
}

// Parent returns the immediate parent node, or nil for the root.
func (n *CompiledNode) Parent() *CompiledNode { return n.parent }

// IsSlot reports whether the node is an ARCHETYPE_SLOT (i.e. an opaque
// slot-fill point with no descendable structure).
func (n *CompiledNode) IsSlot() bool { return n.slot != nil }

// SlotIncludes returns the archetype-id pattern of each of the slot's
// include assertions, in order, as its slot rules read it: the pattern of
// its `archetype_id/value matches {…}` text form, else of its expression
// tree, trimmed and without its enclosing slashes. An assertion that gives
// no pattern is left out. The slice is the caller's own; it is empty for
// non-slot nodes.
func (n *CompiledNode) SlotIncludes() []string {
	if n.slot == nil {
		return nil
	}
	return slices.Clone(n.slot.includes)
}

// SlotExcludes returns the archetype-id pattern of each of the slot's
// exclude assertions, as [CompiledNode.SlotIncludes] does for its includes.
// The slice is the caller's own; it is empty for non-slot nodes.
func (n *CompiledNode) SlotExcludes() []string {
	if n.slot == nil {
		return nil
	}
	return slices.Clone(n.slot.excludes)
}

// SlotRules returns the parsed archetype-slot assertion rules for this
// slot. Zero value for non-slot nodes. The returned rule slices are
// defensive copies.
func (n *CompiledNode) SlotRules() constraints.SlotRules {
	if n.slot == nil {
		return constraints.SlotRules{}
	}
	return n.slot.rules.Clone()
}

// AllowsArchetypeID reports whether archetypeID satisfies this
// slot's include / exclude rules, including the
// RM-type-prefix fallback when no includes were parsed. False for
// non-slot nodes.
func (n *CompiledNode) AllowsArchetypeID(archetypeID string) bool {
	if n.slot == nil {
		return false
	}
	return n.slot.rules.AllowsArchetypeID(archetypeID)
}

// ExampleSlotFillArchetypeID returns a synthetic archetype id for
// instance generation when one can be derived from this slot's rules.
// Returns "" for non-slot nodes, or when parsed includes are too
// complex to synthesize safely.
func (n *CompiledNode) ExampleSlotFillArchetypeID() string {
	if n.slot == nil {
		return ""
	}
	return n.slot.rules.ExampleArchetypeID()
}

// PrimitiveConstraint returns the typed primitive constraint value for
// this node, or nil when the node is not a primitive in the closed set: the
// constraint a C_PRIMITIVE_OBJECT's item, a C_CODE_PHRASE, a
// C_CODE_REFERENCE, a C_DV_QUANTITY, a C_DV_ORDINAL or a CONSTRAINT_REF
// states. A C_PRIMITIVE_OBJECT with no item, which allows any value, has
// none.
func (n *CompiledNode) PrimitiveConstraint() constraints.PrimitiveConstraint {
	return n.primitive
}

// DefaultValue returns the default value that the template's <constraints>
// give this node, or nil when they give it none. A default value is the
// default_value of a T_COMPLEX_OBJECT, and it is placed on the first child,
// of that object's RM type, or of the value's own where the object names
// none, of the attribute that its T_ATTRIBUTE names on the node that the
// T_ATTRIBUTE's differential_path addresses ([Compile]). A child's generic
// parameters are set aside when its RM type is matched, so DV_INTERVAL
// matches a child of RM type DV_INTERVAL<DV_COUNT>. Each call returns a new
// value, which the caller may change.
func (n *CompiledNode) DefaultValue() rm.DataValue {
	if n.defaultValue == nil {
		return nil
	}
	v, err := typereg.DecodeAs[rm.DataValue](n.defaultValue)
	if err != nil {
		// Compile decoded the same bytes before it kept them, so the
		// decode does not fail here.
		return nil
	}
	return v
}

// Term returns the term definition for an at-code from the nearest
// enclosing archetype root of n that defines it, n itself included. It
// walks the parent chain, so a descendant of
// `/content[openEHR-EHR-OBSERVATION.blood_pressure.v1]` sees that root's
// terminology rather than a sibling root's; where that root does not
// define the code, the walk goes on to the roots further up, and the
// first one that defines it answers. Returns (zero, false) when no
// enclosing root defines the code.
//
// The term is in the language lang. Where lang is empty or the document
// language ([Compiled.Language]), it is the term the template's definition
// gives. In another language, it is the term the OPT's ontologies give the
// answering root's archetype in lang, and the document-language term where
// they give none, so a language with no translation still finds the term.
//
// The returned [template.ArchetypeTerm.Items] map is a defensive copy.
func (n *CompiledNode) Term(code, lang string) (template.ArchetypeTerm, bool) {
	for cur := n; cur != nil; cur = cur.parent {
		t, ok := cur.terms[code]
		if !ok {
			continue
		}
		// The translations hold no document-language term, so the
		// document language and an empty lang keep the definition's.
		if other, ok := cur.translations[lang][code]; ok {
			t = other
		}
		return template.ArchetypeTerm{Code: t.Code, Items: maps.Clone(t.Items)}, true
	}
	return template.ArchetypeTerm{}, false
}

// RootTermItem returns the value of the item key (such as "text") in the
// term for code that the nearest enclosing archetype root of n defines, n
// itself included: the first node up the parent chain that has an
// archetype id. Unlike [CompiledNode.Term] and [TermItem], it asks that
// root alone, so a code the root does not define finds nothing, even where
// a root further up defines the same code: a local code means what its own
// archetype says. It reads the term without copying its items. The second
// result is false when n has no enclosing archetype root, when that root
// does not define code, and when its term has no item key. The term is the
// one the template's definition gives, in the document language;
// [RootTermItemLang] reads another language. It is a function rather than a
// method so that the public alias of [CompiledNode] gains no method.
func RootTermItem(n *CompiledNode, code, key string) (string, bool) {
	return rootTermItem(n, code, "", key)
}

// RootTermItemLang is [RootTermItem] in the language lang of c, the compiled
// template that holds n. Where lang is empty or c's document language
// ([Compiled.Language]), it is RootTermItem. In another language it reads the
// term the OPT's ontologies give the nearest enclosing archetype root's
// archetype in lang, and the second result is false where they give that
// archetype no term for code in lang: unlike [CompiledNode.Term], it does not
// fall back to the document language.
func RootTermItemLang(c *Compiled, n *CompiledNode, code, lang, key string) (string, bool) {
	if c != nil && lang == c.language {
		lang = ""
	}
	return rootTermItem(n, code, lang, key)
}

// rootTermItem is [RootTermItem] in lang, "" for the document language.
func rootTermItem(n *CompiledNode, code, lang, key string) (string, bool) {
	for cur := n; cur != nil; cur = cur.parent {
		if cur.archetypeID == "" {
			continue
		}
		terms := cur.terms
		if lang != "" {
			terms = cur.translations[lang]
		}
		t, ok := terms[code]
		if !ok {
			return "", false
		}
		v, ok := t.Items[key]
		return v, ok
	}
	return "", false
}

// ReadAsRMType returns the RM type the compile reads the attributes of n
// on, as [CompiledAttribute] says: the type n names, or, for a node that
// names none, the type of the attribute that holds it, or the type the BMM
// constrains that attribute's open generic parameter to, so an untyped
// child of a HISTORY's events is read as an EVENT. It is "" for a template
// root that names no type. It is a function rather than a method so that
// the public alias of [CompiledNode] gains no method.
func ReadAsRMType(n *CompiledNode) string { return n.readAs }

// BuiltType returns the RM type the instance generator builds for n, and
// that type's bare class. The first call for n runs resolve and keeps its
// answer; every later call returns the kept answer and does not run
// resolve. The generator is the one caller. Its answer depends only on n
// and the pinned RM, so callers that share one compiled template, at once
// or in turn, get the same answer. resolve may ask BuiltType of the
// ancestors of n, as the generator's does, but not of n itself, which
// would wait on its own call. It is a function rather than a method so
// that the public alias of [CompiledNode] gains no method.
func BuiltType(n *CompiledNode, resolve func(*CompiledNode) (rmType, class string)) (rmType, class string) {
	n.built.once.Do(func() {
		n.built.rmType, n.built.class = resolve(n)
	})
	return n.built.rmType, n.built.class
}

// CompiledAttribute is one attribute on a CompiledNode. Carries the
// OPT-declared cardinality + existence when the OPT had an
// <attributes> entry for it, and the RM-derived type when implicit.
//
// What the compile reads on the parent's RM type (RMTypeName, Required,
// NotInRM, and which attributes are injected as Implicit) it reads, for a
// parent that names no RM type, on the type of the attribute that holds
// the parent (that attribute's RMTypeName), or, where that is a formal
// generic parameter the holding node's type leaves open, on the type the
// parameter must conform to: an untyped child of a HISTORY's events is
// read as an EVENT, and one of a POINT_EVENT's data as an ITEM_STRUCTURE.
// The parent's own RMTypeName stays empty. A template root that names no
// type has no holding attribute, so its attributes are read on no type.
type CompiledAttribute struct {
	name              string
	cardinality       template.Cardinality
	existence         *template.Multiplicity
	childMultiplicity *template.Multiplicity
	rmTypeName        string // RM type from rminfo; empty when not resolved
	implicit          bool   // true when injected from rminfo, not declared by OPT
	required          bool   // BMM is_mandatory (true even when OPT silent)
	notInRM           bool   // OPT-declared, and the parent's RM class does not have it
	children          []*CompiledNode

	// allowed and prohibited hold what a validation walk asks of the
	// attribute, set by [Compile] and never changed after (walkfacts.go):
	// the children the template allows, and whether the template
	// prohibits it.
	allowed    []*CompiledNode
	prohibited bool
}

// Name returns the RM attribute name (e.g. "content", "data").
func (a *CompiledAttribute) Name() string { return a.name }

// Cardinality returns Single or Multiple. For implicit attributes
// the value is derived from the RM (containers → Multiple,
// otherwise Single).
func (a *CompiledAttribute) Cardinality() template.Cardinality { return a.cardinality }

// Existence returns the OPT-declared existence interval, or nil
// when the OPT was silent (and for implicit attributes). Existence
// answers "must this attribute carry at least one value?". For the
// min/max child count on a multi-valued attribute see
// [CompiledAttribute.ChildMultiplicity].
func (a *CompiledAttribute) Existence() *template.Multiplicity { return a.existence }

// ChildMultiplicity returns the AOM 1.4 CARDINALITY interval, the
// min/max number of child objects under a C_MULTIPLE_ATTRIBUTE.
// Returns nil for single attributes (no such block) and for
// multi-valued attributes whose OPT omitted <cardinality>. Walkers
// that need to flag too-few / too-many children should consult this
// alongside [CompiledAttribute.Existence].
func (a *CompiledAttribute) ChildMultiplicity() *template.Multiplicity {
	return a.childMultiplicity
}

// RMTypeName returns the RM type the BMM declares for this attribute
// on its parent (the element type for containers). When the BMM types
// the attribute with a formal generic parameter and the parent's RM
// type name supplies the actual one, the actual type is returned: the
// lower attribute of a DV_INTERVAL<DV_QUANTITY> node gives
// "DV_QUANTITY". On a parent named by its bare generic class no actual
// type is known, so the formal name comes back as the BMM writes it
// ("T" for the data attribute of an EVENT). Empty when the parent's
// class is outside the known RM universe or does not declare the
// attribute.
func (a *CompiledAttribute) RMTypeName() string { return a.rmTypeName }

// Implicit reports whether this attribute was injected by the
// compile step because the BMM declares it mandatory and the OPT
// omitted it. Implicit attributes carry no children; downstream
// composition builders fill them with RM defaults. One implicit
// attribute value is shared by every node of the same RM type that
// lacks it, so its pointer does not identify a node.
func (a *CompiledAttribute) Implicit() bool { return a.implicit }

// Required reports whether the BMM declares this attribute as
// mandatory on the parent type, read as [CompiledAttribute] says for a
// parent that names no RM type. True implies the composition
// builder must emit a value at this attribute's RM path.
func (a *CompiledAttribute) Required() bool { return a.required }

// NotInRM reports whether the template declares this attribute on a node
// whose Reference Model class cannot have it: the name is neither a
// property nor a function of the class, read without generic parameters,
// of any of its ancestors, or of any of its descendants. The properties
// and the class hierarchy are those of the RM information the compile
// used; the functions, which a template may constrain as if they were
// attributes, are those rminfo.IsNonStorableAttr names. ISM_TRANSITION.name
// is one; EVENT.offset, a function, and ITEM_STRUCTURE.items, a property
// of ITEM_TREE, are not. No instance of the class can carry such an
// attribute, so the validators in openehr/validation do not visit it and
// list its path in their result's coverage instead. It is false for an
// attribute the compile injects, for every attribute of a node whose class
// the RM information does not know, and for every attribute when that
// information gives no class hierarchy.
func (a *CompiledAttribute) NotInRM() bool { return a.notInRM }

// Children returns a defensive copy of the child nodes. Empty for
// implicit attributes (no OPT-declared children) and for the
// trivial-leaf case where the OPT named the attribute but pinned no
// value.
func (a *CompiledAttribute) Children() []*CompiledNode { return slices.Clone(a.children) }
