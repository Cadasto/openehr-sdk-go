package templatecompile

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/cadasto/openehr-sdk-go/openehr/template"
)

// Compiled is a pre-processed, walker-friendly representation of an
// OPT. Each node carries its AQL path (computed once at compile
// time), implicit RM attributes injected from rminfo, and a back
// pointer to its parent. Construct via [Compile]; the zero value is
// not useful.
type Compiled struct {
	templateID string
	concept    string
	uid        string
	language   string
	root       *CompiledNode

	// otherLanguages are the languages of the description's details other
	// than language, in ascending order, nil where there are none
	// ([Compiled.Languages]).
	otherLanguages []string

	// Indexes built once during compile. byPath maps each canonical
	// AQL path string to the first node walked with that path; byNodeID
	// groups nodes by archetype node id (at-code); byRMType groups
	// nodes by RM type name; byArchetypeID groups archetype roots by
	// archetype id. All four are non-nil after a successful compile.
	byPath        map[string]*CompiledNode
	byNodeID      map[string][]*CompiledNode
	byRMType      map[string][]*CompiledNode
	byArchetypeID map[string][]*CompiledNode

	// Flat list of every term-binding record reached during compile,
	// in depth-first OPT order. Per-archetype-root term *definitions*
	// stay attached to their CompiledNode (see [CompiledNode.Term])
	// because at-codes are scoped to the enclosing archetype root —
	// flattening to a single map would collide (e.g. at0004 means
	// "Systolic" inside blood_pressure but "Rate" inside heart_rate).
	termBindings []template.TermBinding
}

// TemplateID returns the OPT's template id (e.g. "vital_signs").
func (c *Compiled) TemplateID() string { return c.templateID }

// Concept returns the OPT's concept (machine-readable concept slug).
func (c *Compiled) Concept() string { return c.concept }

// UID returns the OPT's uid value, or "" when absent.
func (c *Compiled) UID() string { return c.uid }

// Language returns the OPT's primary language code (ISO 639-1).
func (c *Compiled) Language() string { return c.language }

// Languages returns the languages the OPT is written in: its document
// language ([Compiled.Language]) first, then the other languages of its
// description's details, in ascending order and each once. Each call returns
// a new slice, which the caller may change. A term in one of the other
// languages comes from the OPT's ontologies, where they carry it
// ([CompiledNode.Term]).
func (c *Compiled) Languages() []string {
	out := make([]string, 0, 1+len(c.otherLanguages))
	if c.language != "" {
		out = append(out, c.language)
	}
	return append(out, c.otherLanguages...)
}

// Root returns the root compiled node. Never nil after a successful
// Compile.
func (c *Compiled) Root() *CompiledNode { return c.root }

// NodeAt resolves a path string by exact lookup in the pre-built
// byPath index (O(1)). Keys are fully qualified AQL paths computed
// at compile time, e.g. "/content[openEHR-EHR-OBSERVATION.blood_pressure.v1]",
// not predicate-less prefixes like "/content".
//
// This differs from [Compiled.Resolve], which walks the tree along a
// parsed path and takes the first child for a segment without a
// predicate. Use Resolve when you need tree-walk semantics; use NodeAt
// when you already hold a canonical path, such as one
// [CompiledNode.AQLPath] returns. Where several nodes share a path
// (alternatives under one attribute), NodeAt returns the first walked.
// The nodes below a later alternative, and below a later sibling with the
// same node id, share their paths with the nodes below the first, so NodeAt
// returns a node below the first alternative or sibling there too. Resolve,
// with a later alternative's node id or archetype id as the predicate of its
// segment, reaches that alternative and the nodes below it where the id
// differs from the earlier alternatives' ids, as the steps of an
// ISM_TRANSITION do. A later sibling with the same node id, and an
// alternative with no id of its own, is reached by neither NodeAt nor
// Resolve.
//
// Returns [ErrPathNotFound] when the path string is not indexed.
func (c *Compiled) NodeAt(path string) (*CompiledNode, error) {
	n, ok := c.byPath[path]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrPathNotFound, path)
	}
	return n, nil
}

// AllByRMType returns every compiled node whose RMTypeName equals
// rm. Returned slice is a defensive copy; safe to mutate by caller.
// Iteration order is OPT document order (depth-first).
func (c *Compiled) AllByRMType(rm string) []*CompiledNode {
	return slices.Clone(c.byRMType[rm])
}

// AllByNodeID returns every compiled node whose NodeID equals
// nodeID (an at-code). Same iteration / copy semantics as
// AllByRMType.
func (c *Compiled) AllByNodeID(nodeID string) []*CompiledNode {
	return slices.Clone(c.byNodeID[nodeID])
}

// AllByArchetypeID returns the archetype root node(s) whose
// archetype id equals hrid. Only ArchetypeRoot-derived nodes carry an
// archetype id (descendants do not), so this indexes roots: typically
// one per hrid, but more when the same archetype fills several slots.
// Same iteration / copy semantics as AllByRMType. An unknown hrid
// yields a nil slice (len 0).
//
// AQL lint uses this for two checks: membership
// (aql_archetype_not_in_template: does the template contain the
// archetype the query names?) and archetype-scoped path resolution
// (aql_path_not_in_template, which walks the returned root's subtree to
// confirm the query's path structure exists).
func (c *Compiled) AllByArchetypeID(hrid string) []*CompiledNode {
	return slices.Clone(c.byArchetypeID[hrid])
}

// NumNodes returns the number of distinct AQL paths in the compiled
// tree: the paths [Compiled.NodeAt] resolves. Nodes that share a path,
// such as alternatives under one single-valued attribute or siblings
// with the same node id, count once, so a template with such nodes has
// more nodes reachable from [Compiled.Root] than NumNodes reports. When
// every node has a path of its own, the two counts are equal.
func (c *Compiled) NumNodes() int { return len(c.byPath) }

// Term looks up the at-code's term definition under the root
// archetype's terminology, a convenience for callers operating at the
// COMPOSITION level. Returns (zero, false) when the code is not
// defined on the root archetype.
//
// For lookup scoped to an arbitrary node, use [CompiledNode.Term].
func (c *Compiled) Term(code string) (template.ArchetypeTerm, bool) {
	return c.TermLang(code, c.language)
}

// TermLang resolves an at-code's term definition scoped to the
// composition root archetype, in the language lang, as
// [CompiledNode.Term] reads it: the document-language term where lang is
// empty, is the document language, or has no translation of the term.
func (c *Compiled) TermLang(nodeID, lang string) (template.ArchetypeTerm, bool) {
	if c.root == nil {
		return template.ArchetypeTerm{}, false
	}
	return c.root.Term(nodeID, lang)
}

// TermBindings returns a defensive copy of every term-binding
// record reachable in the OPT, flattened across archetype roots.
// Order matches the depth-first walk of archetype roots.
func (c *Compiled) TermBindings() []template.TermBinding {
	return slices.Clone(c.termBindings)
}

// TermBindingsForNode returns every flattened term-binding whose
// NodeOrPath equals nodeID, contains the AQL-like at-code predicate
// [nodeID], or ends with /nodeID.
func (c *Compiled) TermBindingsForNode(nodeID string) []template.TermBinding {
	if nodeID == "" {
		return nil
	}
	// The result is built here, so it is the caller's own without a copy.
	var out []template.TermBinding
	predicate := "[" + nodeID + "]"
	for _, b := range c.termBindings {
		if termBindingMatchesNode(b, nodeID, predicate) {
			out = append(out, b)
		}
	}
	return out
}

// termBindingMatchesNode reports whether the binding b locates nodeID:
// its NodeOrPath is nodeID, contains predicate (nodeID in brackets), or
// ends with /nodeID.
func termBindingMatchesNode(b template.TermBinding, nodeID, predicate string) bool {
	if b.NodeOrPath == nodeID {
		return true
	}
	// Path-shaped locators: .../events[at0006]/...
	if strings.Contains(b.NodeOrPath, predicate) {
		return true
	}
	rest, ok := strings.CutSuffix(b.NodeOrPath, nodeID)
	return ok && strings.HasSuffix(rest, "/")
}

// ErrPathNotFound is returned, wrapped, by [Compiled.NodeAt] when the
// path string does not resolve to a compiled node, and by
// [Compiled.Resolve] and [Compiled.ValidatePath] when a path reaches no
// node. It is a sentinel of its own, distinct from
// [template.ErrPathNotFound]; an error of Resolve and ValidatePath
// matches both.
var ErrPathNotFound = errors.New("templatecompile: path not found in compiled template")
