package validation

// engine.go: the one walk, which every entry point runs. The walk over the
// instance visits each node once per place that holds it. At a node it knows
// the RM class of the value and, where a template reaches, the compiled node
// the value binds to. At the node it checks identity and type against that
// node, runs the RM rules of the class and the template's value constraint
// at a leaf; then, at each of the node's attributes, those the template
// declares first and in its order, it applies in order admission, presence,
// counts, and for each admitted item the same steps one level down. The
// template rules are the bodies in walk_composition.go and the RM rules those
// in rmfloor.go and rmfloor_coded.go, dispatched through the inventory; the
// engine is the driver only.

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/cadasto/openehr-sdk-go/internal/bmmtype"
	"github.com/cadasto/openehr-sdk-go/internal/rmaccess"
	tcimpl "github.com/cadasto/openehr-sdk-go/internal/templatecompile"
	"github.com/cadasto/openehr-sdk-go/openehr/internal/rmbind"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/rm/rminfo"
	"github.com/cadasto/openehr-sdk-go/openehr/template"
	"github.com/cadasto/openehr-sdk-go/openehr/template/constraints"
	"github.com/cadasto/openehr-sdk-go/openehr/templatecompile"
)

// runEngine validates root in one walk, with the compiled template c when it
// is not nil, within lim, each zero or negative field of which stands for its
// default, and with what opts give the call: the members a decode reported
// the document leaves out ([WithMissing]).
//
// With a nil c the walk applies the Reference Model rules alone, every
// attribute unconstrained, under the guards [ValidateRM] describes: a nil
// root is `nil_root`, and a root outside the closed RM set `rm_type_unknown`
// at "/".
//
// With a compiled template the root binds to the template's root node, under
// the guards [Validator.Validate] applies (a nil root, a template with no
// root), and the walk applies at every node the template rules and the
// Reference Model rules together. Content the template does not admit, an
// attribute it prohibits, a value that binds to no child or an item bound to
// a child it does not allow, is reported once and not entered; content it
// does not constrain is walked with the Reference Model rules alone. A root outside the closed RM set is checked
// against the template's root node and then reported as `rm_type_unknown`
// at "/", as [Validate] reports it.
func runEngine(root any, c *templatecompile.Compiled, lim Limits, opts ...ValidateOption) Result {
	r, _ := engineWalk(root, c, lim, opts...)
	return r
}

// engineWalk runs the walk [runEngine] describes and returns its result with
// the engine's final state, or a nil engine when a guard refused the call.
func engineWalk(root any, c *templatecompile.Compiled, lim Limits, opts ...ValidateOption) (Result, *engine) {
	missing := newCallConfig(opts).missing
	if c == nil {
		rmType, guard, ok := rmRootGuard("ValidateRM", root)
		if !ok {
			return guard, nil
		}
		e := newEngine(lim)
		e.walk(engineNode{value: root, rmType: rmType, missing: missing})
		return e.result(), e
	}
	if root == nil || rmaccess.IsTypedNilPointer(root) {
		return nilRootResult(), nil
	}
	if c.Root() == nil {
		return resultFromIssues([]Issue{{
			Path:     "",
			Code:     "nil_template",
			Detail:   "compiled template has no root node",
			Severity: Error,
		}}), nil
	}
	e := newEngine(lim)
	rmType, _, known := rmTypeInfo(root)
	e.walk(engineNode{value: root, rmType: rmType, bound: c.Root(), missing: missing})
	if !known {
		e.found.emit(Issue{
			Path:     "/",
			Code:     "rm_type_unknown",
			Detail:   fmt.Sprintf("root Go type %T is outside the closed RM set; the RM rules cannot descend", root),
			Severity: Error,
		})
	}
	return e.result(), e
}

// engine is the state of one walk. It keeps no record of the values it has
// finished: a value with an identity is checked against the values the walk
// is inside, and only them, so a value two places hold is validated at each.
type engine struct {
	// found is what the walk found: the issues, in walk order, and the
	// classes whose Reference Model rules ran. The engine runs the rules
	// through it and reports the template's issues into it too, so they
	// keep walk order.
	found findings
	// maxDepth and maxNodes are the [Limits] of the call, defaults filled in.
	maxDepth, maxNodes int
	// stoppedAt holds the path of the max_depth issue and of the max_nodes
	// issue, in the order the walk reported them; depthStopped is set once
	// the first depth stop is reported, so later ones are silent. depthCuts
	// counts every place the depth limit stopped the walk, reported or not,
	// so that a trial the limit stopped fails though it reports nothing
	// ([engine.validatesSince]).
	stoppedAt    []string
	depthStopped bool
	depthCuts    int
	// external holds, in walk order, the path of each node bound to a
	// constraint whose value set is outside the SDK ([boundOutside],
	// [Coverage.External]). Nil until one is met.
	external []string
	// notInRM holds, in walk order, the path of each attribute a bound
	// template node declares that the node's RM class does not have, which
	// the walk left out ([Coverage.NotInRM]). Nil until one is met.
	notInRM []string
	// refused holds, in walk order, the path of each attribute, value or
	// item the template did not admit, which the walk reported once and did
	// not enter; an item bound to a child the template does not allow is
	// reported by that child's occurrences.
	refused []string
	// absent holds, in walk order, the path of each attribute a decode's
	// report names ([WithMissing]) that the walk read as absent and reported
	// as a missing mandatory attribute: the string the issue that reports it
	// holds, written once ([issuePath.String]). A node's rules may read
	// below the node, so the findings of the rules of the node the attribute
	// is on, and of every node above it, at or below such a path are
	// withdrawn once that node's attributes are visited, as a finding inside
	// refused content is: the absence is the one report for the member
	// ([engine.withdrawInside]). Nil until one is met, so a call with no
	// report records none.
	//
	// Both refused and absent are read only by the end of the visit of a
	// node whose rules found something they may withdraw. Under a cap on the
	// issues a call keeps, the walk records a path in either only where a
	// finding of such a visit still open lies at or below it, and drops it
	// once no such finding does ([engine.records], [engine.dropUnread]).
	absent []string
	// pathReaders holds, outermost first, the findings of the open visits
	// whose node's rules found something the end of the visit may withdraw
	// by its path ([rulesRange].byPath), under a cap on the issues alone:
	// with none, the walk records every path, and reads none of them.
	pathReaders []pathReader
	// readers holds, outermost first, the open visits of the nodes whose
	// rules found a list empty that the template may report too
	// ([engine.withdrawGivenWay]): inside that list's attribute, the
	// template's issues are read by their path, so the cap leaves none of
	// them out ([findings].readTemplate).
	readers []rulesRange
	// ancestry holds the values with an identity ([hasIdentity]) the walk is
	// inside, outermost first: the one record a cycle is detected against.
	ancestry []any
	// visits counts the values the walk has visited, and the list items
	// holding none it has reported, up to maxNodes; stopped is set once it
	// reaches that limit, and ends the walk.
	visits  int
	stopped bool
	// path holds the steps of the issue path of the node the walk is at,
	// which the handle of each node's path reads ([issuePath]).
	path pathStack
	// preds holds the predicates of the items of each list the walk is
	// inside, outermost first, a run per list: the walk appends a list's run
	// when it enters the list and drops it when it leaves, so a list of any
	// length holds its predicates without a slice of its own.
	preds []predicate
	// items holds the items of each list the walk is inside, outermost
	// first, a run per list: [engine.readAttribute] appends a list's items
	// when it reads the list, and [engine.visitAttribute] drops them when
	// it leaves the attribute, so reading a list allocates nothing once the
	// stack has room for it. Each reading holds its run capped at the run's
	// end, so an append to the run copies it rather than writing over the
	// runs read above it. An append that grows the stack while an outer run
	// is held moves the stack to a new array: the outer run goes on reading
	// the old one, which nothing writes to again.
	items []any
	// bindings, byNodeID and admitted hold, for each list the walk is
	// inside whose items the template binds, the child each item binds to,
	// whether it binds by its archetype_node_id and whether the template
	// admits it; counts holds, for each list whose items
	// [engine.bindRanked] rebinds by trial, the items bound to each child so
	// far. Each is a stack as items is, outermost first, a run per list
	// ([pushRun]), so binding a list allocates nothing once the stacks have
	// room for it. The visit that pushes a run drops it on every path it
	// returns by ([engine.visitDeclaredItems], [engine.bindRanked]). A run
	// is capped at its end, so an append to it copies it rather than
	// writing over the runs pushed above it. A push that grows a stack while
	// an outer run is held moves the stack to a new array: the outer run's
	// holder goes on reading and writing it on the old one, as bindRanked
	// writes the binding a trial that walked below it decided, and nothing
	// else reads the old array.
	bindings []*tcimpl.CompiledNode
	byNodeID []bool
	admitted []bool
	counts   []int
	// verdicts holds, for each node the walk tried a value at, whether the
	// value validates under the child tried, so that no value is tried
	// twice under one child at one depth ([engine.verdict]). Nil until a
	// trial decides one.
	verdicts map[trialKey]bool
	// withdrawn counts the trials the walk is inside whose findings are
	// all withdrawn, those of a list item ([engine.bindAmong]): inside one,
	// only whether the trial validates is read, so a value whose verdict is
	// decided is not walked again ([engine.walk]). refuted counts the values
	// not walked again because their verdict is that they do not validate,
	// so that the trial they are in fails as their walk would have made it
	// fail ([engine.validatesSince]).
	withdrawn, refuted int
}

// newEngine returns the state of a walk within lim, each zero or negative
// field of which stands for its default.
func newEngine(lim Limits) *engine {
	lim = lim.withDefaults()
	return &engine{
		found:    findings{cap: lim.Issues},
		maxDepth: lim.Depth,
		maxNodes: lim.Nodes,
		ancestry: make([]any, 0, 16),
		path:     pathStack{steps: make([]pathStep, 0, 16)},
		preds:    make([]predicate, 0, 16),
		items:    make([]any, 0, 16),
	}
}

// result returns what the walk found: its issues, in walk order, the first
// [Limits.Issues] of them where the call caps them, with the count of the
// others, and its coverage. Every issue the walk reports is an [Error], so
// the call is OK only where it found none, kept or not.
func (e *engine) result() Result {
	issues, omitted := e.found.issues, e.found.omitted
	if c := e.found.cap; c > 0 && len(issues) > c {
		omitted += len(issues) - c
		issues = slices.Clone(issues[:c])
	}
	r := resultFromIssues(issues)
	r.OK = r.OK && omitted == 0
	r.Omitted = omitted
	r.Coverage = Coverage{
		Stopped:     e.stoppedAt,
		External:    e.external,
		NotInRM:     e.notInRM,
		Unevaluated: unevaluatedIn(e.found.visited),
	}
	return r
}

// engineNode is one node of the walk: a value held at one place.
type engineNode struct {
	// value is the node's value.
	value any
	// rmType is the RM type the value is read as: its runtime type where the
	// closed RM set knows it, otherwise the type its attribute declares. It
	// may carry a generic bound (DV_INTERVAL<DV_QUANTITY>).
	rmType string
	// path is the node's issue path, a handle valid while the node is
	// visited ([issuePath]).
	path issuePath
	// role is what the node's place tells of it beyond its type.
	role floorRole
	// depth is the node's nesting depth, the root's 0.
	depth int
	// bound is the compiled template node the value binds to, nil where the
	// template does not reach, and so on every node of a walk with no
	// template.
	bound *tcimpl.CompiledNode
	// missing is the node of the call's report of missing members
	// ([WithMissing]) that stands for this node, nil where the report names
	// nothing at or below it, and so on every node of a call with no report.
	// An attribute's node is the child by the attribute's name, a list
	// item's the child by its position, a Hash entry's the child by its key.
	missing *missingNode
}

// engineAttr is one attribute the walk visits at a node.
type engineAttr struct {
	name string
	// rmType is the attribute's declared RM type, or its items' for a list.
	rmType string
	// shape is how the walk reads the attribute from the value.
	shape attrShape
	// mandatory is set when the RM marks the attribute mandatory for the
	// class, no rule of the class reports its absence itself
	// ([classRules.leavesOut]) and, for a single-valued one, the node's role
	// does not let it be blank ([mayBeBlank]): the walk then applies the
	// mandatory-presence rule to it. In a class's table
	// ([classAttributeTable]) it holds the class's part alone; the walk
	// applies the role's part at each node ([engineAttr.inRole]).
	mandatory bool
	// noRules is set, in a class's table, when no RM rules run on a value
	// read as rmType ([rulesFor]), so that a value of a Go primitive type
	// the attribute holds is a primitive leaf ([primitiveLeaf]). Unset, the
	// walk visits such a value as it visits any other.
	noRules bool
	// decl is the bound template node's declaration of the attribute, nil
	// where the template does not constrain it: the attribute is then
	// visited with the RM rules alone.
	decl *tcimpl.CompiledAttribute
}

// attrShape is how the walk reads an attribute from a value.
type attrShape uint8

const (
	// shapeSingle is a single-valued attribute: one value or none.
	shapeSingle attrShape = iota
	// shapeList is a list of RM values, read item by item.
	shapeList
	// shapeCounted is a list whose items the class metadata knows as a
	// primitive type ([attributeFacts].PrimitiveItems), such as
	// DV_MULTIMEDIA data, an Array of Octet: nothing is below its items, so
	// it is counted and never read item by item.
	shapeCounted
	// shapeHash is a Hash attribute, read entry by entry in ascending key
	// order.
	shapeHash
)

// multiValued reports whether an attribute of the shape holds items: a list,
// counted or not. A Hash is no list: present and empty, it breaks no
// mandatory rule.
func (s attrShape) multiValued() bool {
	return s == shapeList || s == shapeCounted
}

// attrReading is an attribute as the walk reads it from a value, once.
type attrReading struct {
	// present is the attribute's presence, as the generated access decides
	// it; a single value that is nil or a typed-nil pointer is absent.
	present bool
	// count is the number of items of a list, counted or not, or of entries
	// of a Hash.
	count int
	// items holds the items of a list or the entries of a Hash, in key
	// order; nil for a list that holds no item, a counted list and a
	// single-valued attribute. A list's items are its run on the engine's
	// items stack ([engine].items), which holds them until the walk leaves
	// the attribute ([engine.visitAttribute]); a Hash's entries are a slice
	// of their own.
	items []any
	// keys holds the keys of the entries of a Hash, in the order of items,
	// as the generated access returns them beside the entries; nil for every
	// other shape.
	keys []string
	// value is the value of a present single-valued attribute, nil for a
	// leaf.
	value any
	// leaf is set for a present single-valued attribute read as a primitive
	// leaf without its value ([rmaccess.Peek]): a field of a Go primitive
	// type, which [primitiveLeaf] would report a leaf, at an attribute the
	// template does not constrain and no RM rules run on.
	leaf bool
	// missing is the node of the call's report of missing members that
	// stands for the attribute ([engineNode].missing): what the report names
	// below the attribute, nil where it names nothing there. It is set by
	// the walk, not read from the value.
	missing *missingNode
}

// readAttribute reads the attribute a of value, by its shape. The items of
// a list are appended to the engine's items stack ([engine].items) and read
// as their run there, which the caller drops once it is done with the
// reading ([engine.visitAttribute]).
func (e *engine) readAttribute(value any, a *engineAttr) attrReading {
	switch a.shape {
	case shapeList:
		from := len(e.items)
		var present bool
		e.items, present = rmaccess.AppendMultiple(e.items, value, a.name)
		r := attrReading{present: present, count: len(e.items) - from}
		if end := len(e.items); end > from {
			r.items = e.items[from:end:end]
		}
		return r
	case shapeCounted:
		n, present := rmaccess.Len(value, a.name)
		return attrReading{present: present, count: n}
	case shapeHash:
		keys, entries, present := rmaccess.Hash(value, a.name)
		return attrReading{present: present, count: len(entries), items: entries, keys: keys}
	case shapeSingle:
		var v any
		var present bool
		if a.decl == nil && a.noRules {
			// The value of a primitive leaf here is only counted
			// ([engine.visitAttribute]), so it is not read.
			var leaf bool
			if v, present, leaf = rmaccess.Peek(value, a.name); leaf {
				return attrReading{present: present, leaf: present}
			}
		} else {
			v, present = rmaccess.Single(value, a.name)
		}
		if present && v != nil && !rmaccess.IsTypedNilPointer(v) {
			return attrReading{present: true, value: v}
		}
	}
	return attrReading{}
}

// itemMissing returns the node of the call's report that stands for the item
// at index i of the items of r: an entry of a Hash by its key, an item of a
// list by its position. Nil, at no cost, where the report names nothing
// below the attribute.
func (r *attrReading) itemMissing(i int) *missingNode {
	if r.missing == nil {
		return nil
	}
	if r.keys != nil {
		return r.missing.child(r.keys[i])
	}
	return r.missing.child(strconv.Itoa(i))
}

// visitedAt reports whether the walk visits a at node n, which it reads as
// present or not: the attributes the walk visits at a node are the union of
// those the bound template node declares, those present on the value, and
// those the RM marks mandatory for the class. Where the template does not
// constrain it, an attribute in that union is visited with the RM rules
// alone; one outside it has nothing to check. An absent part of a reference
// that the template does not declare is outside it too: the reference's own
// rule reports it, when it checks the node.
func visitedAt(a *engineAttr, present bool) bool {
	return present || a.mandatory || a.decl != nil
}

// walk visits n unless the walk has stopped or n holds a nil or typed-nil
// value. A value with an identity that the walk is inside is a cycle: walk
// reports `cyclic_value` at n's path and does not enter it again. Every
// other value is visited, however many places hold it, so a value two places
// share is validated at each, against each place's template node. Inside a
// trial withdrawn whole ([engine].withdrawn), only whether the trial
// validates is read, so a node whose value's verdict under its bound child a
// trial has decided ([engine.verdict]) is not visited again: a value that
// validates would add nothing that is read, and one that does not is counted
// as refuted, which fails the trial as its walk would have.
func (e *engine) walk(n engineNode) {
	if e.stopped || n.value == nil || rmaccess.IsTypedNilPointer(n.value) {
		return
	}
	if e.withdrawn > 0 && n.bound != nil {
		if validates, decided := e.verdict(n); decided {
			if !validates {
				e.refuted++
			}
			return
		}
	}
	if !hasIdentity(n.value) {
		e.visit(n)
		return
	}
	if slices.Contains(e.ancestry, n.value) {
		if !e.found.omits(LayerNone) {
			e.found.emit(Issue{
				Path:   n.path.String(),
				Code:   "cyclic_value",
				Detail: fmt.Sprintf("the walk reached this %s again inside itself; it is not entered again", n.rmType),
			})
		}
		return
	}
	e.ancestry = append(e.ancestry, n.value)
	e.visit(n)
	e.ancestry = e.ancestry[:len(e.ancestry)-1]
}

// spendVisit counts one visit, to a value of RM type rmType or to a list
// item holding none whose declared type is rmType, at path, and reports
// whether the walk may go on with it. Past the visit limit it counts
// nothing: it reports `max_nodes` at path, records path in the stops of
// [Coverage.Stopped], ends the walk and returns false.
func (e *engine) spendVisit(path issuePath, rmType string) bool {
	if e.visits == e.maxNodes {
		at := path.String()
		e.found.emit(Issue{
			Path:   at,
			Code:   "max_nodes",
			Detail: fmt.Sprintf("the walk stopped at %s after visiting %d values, its limit per call", rmType, e.maxNodes),
		})
		e.stoppedAt = append(e.stoppedAt, at)
		e.stopped = true
		return false
	}
	e.visits++
	return true
}

// spendLeafVisit counts one visit to a primitive leaf ([primitiveLeaf]) of
// declared RM type rmType at path, as [engine.spendVisit] counts it, unless
// the walk has stopped: once the visit limit has ended the walk, a leaf is
// neither counted nor reported, as no other value is.
func (e *engine) spendLeafVisit(path issuePath, rmType string) {
	if !e.stopped {
		e.spendVisit(path, rmType)
	}
}

// primitiveLeaf reports whether value, the value of the single-valued
// attribute a, is a primitive leaf: a value read under a declared type that
// has no RM rules ([engineAttr].noRules), of a type no RM class is. The
// types are the Go primitive types; the primitive types the RM package
// names, rm.Real, rm.Integer, rm.Integer64 and rm.Character; and the
// pointers the generated access hands over for an optional primitive
// attribute, *string, *bool, *rm.Real and *rm.Integer, each of which it
// reads as present only when it is not nil. They are the pointer types the
// RM's primitive fields have, no more and no fewer, which a census of the
// registered classes' fields keeps. A test keeps every one of them outside
// the RM classes.
func primitiveLeaf(value any, a *engineAttr) bool {
	if !a.noRules {
		return false
	}
	switch value.(type) {
	case string, bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64,
		rm.Real, rm.Integer, rm.Integer64, rm.Character,
		*string, *bool, *rm.Real, *rm.Integer:
		return true
	}
	return false
}

// visit checks node n. A visit past the visit limit checks nothing: it
// reports `max_nodes` at n's path and ends the walk ([engine.spendVisit]).
// Otherwise visit checks
// the node against the template node it binds to, if any: its identity and
// its RM type ([findings.checkIdentity], [findings.checkRMType]); then it
// runs the RM rules of the node's class, recording the class as visited;
// then, at a template
// leaf, the template's value constraint ([checkLeaf]). Last it visits the
// node's attributes: those of a value of a registered RM class
// ([rmaccess.Covers]), and those the template declares on any value it
// binds. A value of no registered class that no template node binds is a
// leaf, checked by the rules of its declared type alone. At the depth limit
// visit goes no further, and the first node to reach it reports
// `max_depth`.
//
// A finding of the node's rules that a list holds no item, at the list's
// path or, for a HISTORY's events, at the node's, is withdrawn once the
// attributes are visited where the template reported that list at the list's
// path or below it, or, for a HISTORY's events, reported its summary: the
// template's finding is the one report for the list
// ([engine.withdrawGivenWay]).
//
// A rule of the node's class may read below the node, into one of its
// attributes. Where the template refused content below the node, an
// attribute it prohibits, a value that binds to no child or an item bound to
// a child it does not allow, a finding of the node's rules at or below the
// refused content's path is withdrawn once the attributes are visited: the
// refusal is the whole report for that content ([engine.withdrawInside]). A
// finding of theirs at the node's own path stays, though the rule read the
// refused content to reach it.
//
// A value constraint that leaves an absent part of the value to the RM rules
// is settled once the attributes are visited too ([engine.settle]); its
// findings are at the node's own path, never at or below refused content.
//
// An attribute a decode's report names ([WithMissing]) is read as absent
// where the walk visits it ([engine.visitAttribute]), and its absence is
// then the one report for the member: a finding of the node's rules, or of
// the rules of a node above it, at or below the attribute's path, read from
// the Go value there, is withdrawn once the node's attributes are visited,
// as a finding inside refused content is ([engine].absent). A finding of
// theirs at the node's own path stays.
func (e *engine) visit(n engineNode) {
	if !e.spendVisit(n.path, n.rmType) {
		return
	}
	scalar := false
	if n.bound != nil {
		scalar = e.checkIdentityAndType(n)
	}
	rulesFrom := len(e.found.issues)
	entry, class := classOf(n.rmType)
	byPath := n.bound != nil || n.missing != nil
	e.found.byPath = byPath
	e.found.checkInvariants(n.value, n.rmType, n.path, entry.rules)
	e.found.byPath = false
	rulesTo := len(e.found.issues)
	var rules rulesRange // most nodes' rules find nothing, which needs no record
	if rulesTo > rulesFrom {
		rules = e.openRules(n, rulesFrom, rulesTo, byPath)
	}
	held := false
	if n.bound != nil {
		n.bound, held = e.checkLeaf(n, scalar, class)
	}
	if n.bound == nil && !rmaccess.Covers(n.value) {
		if rules.to > rules.from {
			e.closeRules(rules, rulesTo)
		}
		return
	}
	if n.depth >= e.maxDepth {
		e.depthCuts++
		if !e.depthStopped {
			e.depthStopped = true
			at := n.path.String()
			e.found.emit(Issue{
				Path:   at,
				Code:   "max_depth",
				Detail: fmt.Sprintf("the walk reached its depth limit %d at %s; nothing below that depth is walked, and later stops there are not reported again", e.maxDepth, n.rmType),
			})
			e.stoppedAt = append(e.stoppedAt, at)
		}
		if rules.to > rules.from {
			e.closeRules(rules, rulesTo)
		}
		return
	}
	refusedFrom, absentFrom := len(e.refused), len(e.absent)
	e.visitAttributes(n, class, entry, rules.reads)
	if held {
		e.settle()
	}
	if n.bound != nil && rulesTo > rulesFrom {
		rulesTo = e.withdrawGivenWay(n, rulesFrom, rulesTo)
	}
	if refusals := e.refused[refusedFrom:]; len(refusals) > 0 && rulesTo > rulesFrom {
		rulesTo = e.withdrawInside(n.path, rulesFrom, rulesTo, refusals)
	}
	if absent := e.absent[absentFrom:]; len(absent) > 0 && rulesTo > rulesFrom {
		rulesTo = e.withdrawInside(n.path, rulesFrom, rulesTo, absent)
	}
	if rules.to > rules.from {
		e.closeRules(rules, rulesTo)
		if rules.byPath && e.found.cap > 0 {
			e.refused = e.dropUnread(e.refused, refusedFrom)
			e.absent = e.dropUnread(e.absent, absentFrom)
		}
	}
}

// rulesRange is the run of issues the rules of one node reported, at
// positions from up to to, from the end of the rules to the end of the
// node's visit ([engine.visit]).
type rulesRange struct {
	from, to int
	// byPath is set where the end of the visit may withdraw the issues by
	// their path or their rule: the node is bound to a template node, or the
	// call's report of missing members names something at or below it. The
	// issues are then pending until the end of the visit
	// ([findings].pending), and those past the cap are stubs
	// ([findings.omitsRule]).
	byPath bool
	// reads is set where one of the issues is a finding that gives way to
	// the template's report of its list ([engine.withdrawGivenWay]), which
	// the walk reads inside that list's attribute ([engine.readsAt]). The
	// run is then the innermost of readers until the visit ends.
	reads bool
}

// openRules returns the run of issues from up to to, not empty, that the
// rules of node n reported, with byPath as [findings].byPath was while they
// ran, and records what the rest of the visit reads of it. The visit closes
// the run it opens ([engine.closeRules]).
func (e *engine) openRules(n engineNode, from, to int, byPath bool) rulesRange {
	r := rulesRange{from: from, to: to, byPath: byPath}
	if byPath && e.found.cap > 0 {
		e.pathReaders = append(e.pathReaders, pathReader{at: n.path, from: from, to: to, size: -1})
	}
	if n.bound != nil && slices.ContainsFunc(e.found.issues[from:to], isListMemberFinding) {
		r.reads = true
		e.readers = append(e.readers, r)
	}
	return r
}

// closeRules ends the run r of issues the rules of a node reported, which
// now ends at end, once the node's visit has withdrawn what it withdraws:
// each stub left in it is counted as omitted and dropped, and the issues
// after it keep their order. Nothing after the run is pending on a position
// inside it.
func (e *engine) closeRules(r rulesRange, end int) {
	if r.reads {
		e.readers = e.readers[:len(e.readers)-1]
	}
	if !r.byPath {
		return
	}
	f := &e.found
	if f.cap > 0 {
		e.pathReaders = e.pathReaders[:len(e.pathReaders)-1]
	}
	f.pending -= r.to - r.from
	issues := f.issues
	kept := issues[:r.from]
	for _, iss := range issues[r.from:end] {
		if isStub(iss) {
			f.omitted++
			continue
		}
		kept = append(kept, iss)
	}
	if len(kept) == end {
		return
	}
	kept = append(kept, issues[end:]...)
	clear(issues[len(kept):])
	f.issues = kept
}

// readsAt reports whether the walk, visiting the attribute name of the node
// of the innermost visit readers holds, reads the template's issues by their
// path: the node's rules found the list name empty, or found that and the
// absence of name as the list's alternative, a finding the template's report
// of either withdraws ([engine.withdrawGivenWay]).
func (e *engine) readsAt(name string) bool {
	r := e.readers[len(e.readers)-1]
	return slices.ContainsFunc(e.found.issues[r.from:r.to], func(iss Issue) bool {
		if !isListMemberFinding(iss) {
			return false
		}
		m := listMemberRules[iss.Rule]
		return m.list == name || m.alternative != "" && m.alternative == name
	})
}

// withdrawInside removes, from the issues the rules of the node at at
// reported at positions from up to to, each one whose path is at or below
// one of under, the paths of content the template refused or of an
// attribute a decode's report named ([isAtOrBelow]), and returns where the
// issues kept from that range now end; the issues after to keep their
// order. A stub's path is the node's path followed by its own
// ([stubAtOrBelow]).
func (e *engine) withdrawInside(at issuePath, from, to int, under []string) int {
	issues := e.found.issues
	kept := issues[:from]
	size := -1
	for _, iss := range issues[from:to] {
		inside := func(u string) bool { return isAtOrBelow(iss.Path, u) }
		if isStub(iss) {
			if size < 0 {
				size = at.size()
			}
			inside = func(u string) bool { return stubAtOrBelow(at, size, iss.Path, u) }
		}
		if !slices.ContainsFunc(under, inside) {
			kept = append(kept, iss)
		}
	}
	if len(kept) == to {
		return to
	}
	end := len(kept)
	kept = append(kept, issues[to:]...)
	clear(issues[len(kept):])
	e.found.issues = kept
	return end
}

// isAtOrBelow reports whether the issue path path is under, or lies below
// it: under followed by an attribute or a predicate. A path that only shares
// a prefix with under is not below it: /items[10] is not below /items[1].
func isAtOrBelow(path, under string) bool {
	rest, ok := strings.CutPrefix(path, under)
	return ok && (rest == "" || rest[0] == '/' || rest[0] == '[')
}

// stubAtOrBelow reports what isAtOrBelow reports of the path a stub stands
// for, at.join(sub), and under, without writing that path: at is the path
// of the node whose rules reported the stub, whose written length is size,
// and under the path of content below that node, which the walk wrote while
// the node's steps were on its path stack, so it begins with the node's
// path. Below the root, the stub's path is the node's followed by sub; at
// the root, sub stands alone, and "/" where it is empty.
func stubAtOrBelow(at issuePath, size int, sub, under string) bool {
	if at.n == 0 {
		return isAtOrBelow(cmp.Or(sub, "/"), under)
	}
	return len(under) >= size && isAtOrBelow(sub, under[size:])
}

// checkIdentityAndType checks node n against the template node it binds to:
// its archetype_node_id against the node's pin, then its RM type against the
// node's. It reports whether the node is a
// scalar leaf ([scalarLeaf]), a Go primitive under an AOM 1.4 short name,
// which has no RM type to match.
func (e *engine) checkIdentityAndType(n engineNode) (scalar bool) {
	e.found.checkIdentity(n.bound, n.value, n.path)
	if scalar = scalarLeaf(n.bound, n.value); scalar {
		return true
	}
	e.found.checkRMType(n.bound, n.value, n.path)
	return false
}

// checkLeaf applies the template's value constraint to node n, of the bare
// RM class class, at a leaf of the template, and returns the template node
// n's attributes are visited against: n.bound itself, or nil where the
// template constrains nothing below the node. A slot leaf carries no
// structure below it, and a leaf with a primitive constraint checks the
// value by that constraint ([engine.judgeLeaf]); below either, the node's
// attributes are walked with the RM rules alone. A scalar leaf with no
// primitive constraint, a C_PRIMITIVE_OBJECT with no item, allows any value
// of its type and checks nothing. Where a part of the value
// the constraint reads is absent, checkLeaf also reports that the walk holds
// the judgement until it has visited the node's attributes
// ([engine.settle]).
// A CONSTRAINT_REF names a value set outside the SDK and checks nothing
// locally: its path is listed in [Coverage.External], and the bound value's
// attributes are visited against the node as at any other. A
// C_CODE_REFERENCE that names a reference set and lists no code is listed
// there too ([boundOutside]), and is judged by its code phrase as any other.
func (e *engine) checkLeaf(n engineNode, scalar bool, class string) (_ *tcimpl.CompiledNode, held bool) {
	if n.bound.IsSlot() {
		return nil, false
	}
	pc := n.bound.PrimitiveConstraint()
	if pc == nil {
		if scalar {
			return nil, false
		}
		return n.bound, false
	}
	held = e.judgeLeaf(n, class, pc)
	if boundOutside(pc) {
		e.external = append(e.external, n.path.String())
	}
	if !isConstraintRef(pc) || scalar {
		// Only a CONSTRAINT_REF's value has its attributes visited against
		// the node, and a scalar has no attributes to visit.
		return nil, held
	}
	return n.bound, held
}

// constrainedParts names, for each RM class whose value a primitive
// constraint reads by its parts, each part the constraint reads that the RM
// makes mandatory, as the attributes that lead from the value to the part:
// a CODE_PHRASE's code_string; a DV_QUANTITY's units, then its magnitude;
// the magnitude of the DV_COUNT and the value of the DV_BOOLEAN that the
// INTEGER and BOOLEAN short names bind; the value of the DV_DATE, DV_TIME,
// DV_DATE_TIME and DV_DURATION a temporal short name binds; and the code
// string of a DV_ORDINAL's symbol, three levels down, then its value. The
// position of a part in its class's list is its bit in a [partSet].
var constrainedParts = map[string][][]string{
	"CODE_PHRASE":  {{"code_string"}},
	"DV_QUANTITY":  {{"units"}, {"magnitude"}},
	"DV_COUNT":     {{"magnitude"}},
	"DV_BOOLEAN":   {{"value"}},
	"DV_DATE":      {{"value"}},
	"DV_TIME":      {{"value"}},
	"DV_DATE_TIME": {{"value"}},
	"DV_DURATION":  {{"value"}},
	"DV_ORDINAL":   {{"symbol", "defining_code", "code_string"}, {"value"}},
}

// The positions in [constrainedParts] of the parts [leftJudgement] tells
// apart.
const (
	quantityUnits = 0 // a DV_QUANTITY's units
	ordinalSymbol = 0 // a DV_ORDINAL's symbol, down to its code string
	ordinalValue  = 1 // a DV_ORDINAL's value
)

// partSet holds the absent parts of a value: bit i for the part at position
// i of its class's list in [constrainedParts].
type partSet uint8

// has reports whether s holds the part at position i.
func (s partSet) has(i int) bool {
	return s&(1<<i) != 0
}

// partSteps holds, for each absent part of a value, the number of the
// attributes that lead from the value to the first absent step on the way to
// the part, where the RM rules report it: entry i for the part at position i
// of its class's list in [constrainedParts], which a [partSet] has room for.
type partSteps [8]uint8

// heldJudgement is the judgement of a primitive constraint whose parts the
// RM rules may still report as absent, held by the walk until it has
// visited the node's attributes ([engine.judgeLeaf], [engine.settle]).
type heldJudgement struct {
	// node is the path of the node judged, a handle valid until the end of
	// the node's visit, where the judgement is settled; value is the node's
	// value and pc the constraint, which judges the whole value there when
	// it needs to.
	node  issuePath
	value any
	pc    constraints.PrimitiveConstraint
	// absent holds the absent parts; parts is the list of the parts of the
	// value's class ([constrainedParts]) and steps, for each absent part,
	// how many of its attributes lead to where the RM rules report it.
	absent partSet
	parts  [][]string
	steps  partSteps
	// from and to bound, in the issues the walk reported, those the
	// constraint drew on what the absent parts leave.
	from, to int
	// past is set when those issues lay past the cap when the walk judged
	// the node ([findings.pastCap]), and so does every issue the judgement
	// may draw: the walk then wrote none of them, and left counts those it
	// drew on what the parts leave.
	past bool
	left int
	// hits is where, in the walk's record of the `required` reported at
	// the absent parts of the judgements it holds ([findings].hits), those
	// reported since the walk judged the node begin.
	hits int
}

// heldHit is a `required` the walk reported, or left out past the cap, at
// an absent part of a judgement it holds: the judgement's position in
// [findings].held and the part's in its class's list.
type heldHit struct {
	judgement, part int
}

// judgeLeaf applies the primitive constraint pc to node n, of the bare RM
// class class, and reports its issues. Where the walk visits the node's
// attributes and a part of the value pc reads is absent
// ([engine.absentParts]), the RM rules may report that part, and their
// `required` there then stands for pc's finding: judgeLeaf reports what pc
// judges of what the absent parts leave ([leftJudgement]), holds the
// judgement until the walk has visited the attributes and seen whether each
// absent part was reported ([engine.settle]), and returns true. Otherwise pc
// judges the whole value at once, as at the depth limit, where the
// attributes are not visited, and judgeLeaf returns false. Where the issues
// it would report lie past the cap, it counts them and writes none of them,
// neither path nor detail.
func (e *engine) judgeLeaf(n engineNode, class string, pc constraints.PrimitiveConstraint) bool {
	absent, steps := e.absentParts(n, class)
	if absent == 0 {
		e.found.reportPrimitive(n.value, n.path, pc)
		return false
	}
	f := &e.found
	h := heldJudgement{
		node:   n.path,
		value:  n.value,
		pc:     pc,
		absent: absent,
		parts:  constrainedParts[class],
		steps:  steps,
		from:   len(f.issues),
		hits:   len(f.hits),
	}
	// What the judgement reports, and what it may report in its place,
	// lands where the first of its issues would: past the cap, so are all.
	h.past = f.pastCap() && !f.reads(LayerTemplate)
	if value, left, ok := leftJudgement(n.value, class, absent, pc); ok {
		if h.past {
			h.left = len(primitiveViolations(left, value))
		} else {
			f.issues = appendPrimitiveIssues(f.issues, value, n.path, left)
		}
	}
	h.to = len(f.issues)
	// Until settle, the issues of the judgement may be replaced.
	f.pending += h.to - h.from
	f.held = append(f.held, h)
	return true
}

// leftJudgement returns what the primitive constraint pc, bound to a value
// of the bare RM class class, judges of what the absent parts of value
// leave: the value and the constraint that judges it, with ok set, and ok
// unset where nothing is left to judge:
//
//   - of a CODE_PHRASE, the terminology: a C_CODE_PHRASE, or the one a
//     C_CODE_REFERENCE carries, judges it by its own rule, its code list set
//     aside;
//   - of a DV_QUANTITY whose units are present, the units and the precision:
//     a C_DV_QUANTITY judges them as a copy of it whose magnitude ranges are
//     unbounded does; with the units absent, nothing, its ranges being per
//     unit;
//   - of a DV_ORDINAL whose symbol alone is absent, the value, which
//     [primitiveInput] passes on as it is and the constraint judges alone;
//     of one whose value alone is absent, the symbol: nothing where the
//     constraint admits the symbol beside the value of a pair it lists
//     ([ordinalAdmitsSymbol]), and what it judges of the whole value where
//     it does not; with both absent, nothing.
//
// Any other constraint is left nothing to judge: those of a DV_COUNT, a
// DV_BOOLEAN and a temporal short name read the one part.
func leftJudgement(value any, class string, absent partSet, pc constraints.PrimitiveConstraint) (any, constraints.PrimitiveConstraint, bool) {
	switch class {
	case "CODE_PHRASE":
		if cp, ok := constraints.CodePhraseOf(pc); ok {
			return value, constraints.CodePhrase{Terminology: cp.Terminology}, true
		}
	case "DV_QUANTITY":
		if q, ok := pc.(constraints.DvQuantity); ok && !absent.has(quantityUnits) {
			return value, unboundedMagnitudes(q), true
		}
	case "DV_ORDINAL":
		in, ok := ordinalOf(value)
		if !ok || (absent.has(ordinalSymbol) && absent.has(ordinalValue)) {
			return nil, nil, false
		}
		if absent.has(ordinalSymbol) {
			return in.Value, pc, true
		}
		if !ordinalAdmitsSymbol(pc, in.Symbol) {
			return value, pc, true
		}
	}
	return nil, nil, false
}

// unboundedMagnitudes returns a copy of q whose entries' magnitude ranges
// are the zero [constraints.NumericRange], which is unbounded, so that the
// copy judges the units and the precision of a quantity alone.
func unboundedMagnitudes(q constraints.DvQuantity) constraints.DvQuantity {
	q.Units = slices.Clone(q.Units)
	for i := range q.Units {
		q.Units[i].Magnitude = constraints.NumericRange{}
	}
	return q
}

// ordinalAdmitsSymbol reports whether pc, the constraint of a DV_ORDINAL,
// admits symbol beside the value of a pair it lists, by its own rule
// ([constraints.CDvOrdinal.ValidateOrdinal]): the rule a listed symbol that
// names no terminology meets is applied as it is, not copied. It reports
// false for any other constraint, and for one that lists no pair.
func ordinalAdmitsSymbol(pc constraints.PrimitiveConstraint, symbol constraints.CodedTermRef) bool {
	c, ok := pc.(constraints.CDvOrdinal)
	return ok && slices.ContainsFunc(c.Values, func(p constraints.OrdinalSymbol) bool {
		return len(c.ValidateOrdinal(constraints.OrdinalSymbol{Value: p.Value, Symbol: symbol})) == 0
	})
}

// absentParts returns the parts of node n's value, of the bare RM class
// class, that a primitive constraint reads ([constrainedParts]) and that are
// absent where the RM rules may report them, with, for each, how many of
// its attributes lead to the first absent step on the way to it, where the
// RM rules report a missing mandatory attribute. They may when the walk
// visits the node's attributes, which it does on a value of a registered RM
// class short of the depth limit. A part is absent when the generated access
// reads a step on the way to it as absent, nil, a nil pointer, an empty
// string or a value struct it reads as empty, such as an omitted ordinal
// symbol, or when the call's report of missing members names a step
// ([WithMissing]): a number or a boolean is absent only where the report
// names it, its zero being a value in a value built in Go. Whether the RM
// rules report it depends on the role of the node that holds the step, a
// DV_SCALE symbol's code_string being one they let be blank, and on whether
// the walk reaches the step before a limit stops it: the walk sees that once
// it has visited the attributes ([engine.settle]). A primitive leaf is read
// without its value ([rmaccess.Peek]), and no path is written, so nothing
// is allocated.
func (e *engine) absentParts(n engineNode, class string) (absent partSet, steps partSteps) {
	parts, ok := constrainedParts[class]
	if !ok || n.depth >= e.maxDepth || !rmaccess.Covers(n.value) {
		return 0, steps
	}
	for i, names := range parts {
		value, missing := n.value, n.missing
		for k, name := range names {
			missing = missing.child(name)
			v, present, leaf := rmaccess.Peek(value, name)
			if !present || missing.marked() || (!leaf && (v == nil || rmaccess.IsTypedNilPointer(v))) {
				absent |= 1 << i
				steps[i] = uint8(k + 1)
				break
			}
			value = v
		}
	}
	return absent, steps
}

// noteRequired records a `required` the walk reports, or leaves out past
// the cap, at path, where it is at an absent part of a judgement the walk
// holds ([findings].hits). It compares path with the part's path by their
// steps ([issuePath.isAttributesOf]) and writes neither. path is below the
// node of each judgement held, whose visit is open.
//
// [findings.checkMandatory] is the one caller. Below a held node the walk
// applies the Reference Model rules alone, since a primitive constraint's
// leaf declares no attribute, so no template `required` lands at a part; and
// no constrained part is a list, so a nil item's `required` never does.
func (f *findings) noteRequired(path issuePath) {
	for j := range f.held {
		h := &f.held[j]
		for i, names := range h.parts {
			if h.absent.has(i) && path.isAttributesOf(h.node.n, names[:h.steps[i]]) {
				f.hits = append(f.hits, heldHit{judgement: j, part: i})
			}
		}
	}
}

// settle settles the innermost judgement the walk holds once it has visited
// the attributes of the judgement's node. Where the walk reported each
// absent part as `required`, those findings stand for the constraint's, and
// the issues the constraint drew on what the parts leave stay as they are.
// Where it did not report one, because the part is one the RM rules let be
// blank or a limit stopped the walk before it reached the part, the issues
// the constraint draws on the whole value take their place, so each part is
// reported either way, in walk order. A `required` a trial reported and
// withdrew is no report ([engine.truncate]). No issue at or before the
// judgement's was removed while the attributes were visited: a node below
// withdraws only issues reported after its own visit began
// ([engine.withdrawInside]).
//
// Under a cap, an issue of the judgement that can never be among the first
// cap issues the call keeps is counted as omitted and not kept, and a
// finding of the whole value that takes the place of the judgement's is
// written only where it may be among them: every issue the walk holds before
// it is kept ahead of it but the pending ones, which all lie before the
// judgement's at its settling, and so is every issue of the judgement before
// it. Where the judgement's issues lay past the cap when the walk judged the
// node, none was written, and settle counts those that stand.
func (e *engine) settle() {
	f := &e.found
	j := len(f.held) - 1
	h := f.held[j]
	clear(f.held[j:]) // the value and the constraint are not kept past the judgement
	f.held = f.held[:j]
	f.pending -= h.to - h.from
	reported := true
	for i := range h.parts {
		if h.absent.has(i) && !slices.Contains(f.hits[h.hits:], heldHit{judgement: j, part: i}) {
			reported = false
			break
		}
	}
	later := slices.DeleteFunc(f.hits[h.hits:], func(hit heldHit) bool { return hit.judgement == j })
	f.hits = f.hits[:h.hits+len(later)]
	if h.past {
		if reported {
			f.omitted += h.left
		} else {
			f.omitted += len(primitiveViolations(h.pc, h.value))
		}
		return
	}
	// room is how many issues of the judgement, from its first, may still be
	// among the first cap, -1 for all: the issue at from+i is past the cap
	// once from+i, less the pending issues before it, reaches cap.
	room := -1
	if f.cap > 0 && !f.reads(LayerTemplate) {
		room = max(0, f.cap+f.pending-h.from)
	}
	if !reported {
		whole := primitiveViolations(h.pc, h.value)
		n := len(whole)
		if room >= 0 {
			n = min(n, room)
		}
		f.omitted += len(whole) - n
		f.issues = slices.Replace(f.issues, h.from, h.to, appendViolationIssues(nil, whole[:n], h.node)...)
		return
	}
	if room >= 0 && h.to-h.from > room {
		f.omitted += h.to - h.from - room
		f.issues = slices.Delete(f.issues, h.from+room, h.to)
	}
}

// visitAttributes visits the attributes of node n, of the bare RM class
// class, whose rules and attribute table are entry's ([classOf]). At a node
// the template binds it visits first the attributes the template declares,
// in the template's order. Then it visits the other attributes the class
// metadata lists for class, in the class's order, with the RM rules alone:
// no template clause constrains them. Among them are those the compile
// injected into the bound node because the RM marks them mandatory for the
// node's class ([tcimpl.CompiledAttribute.Implicit]); an injected attribute
// the value's class does not list is not visited, so it draws no finding.
// It leaves out an attribute no serialization carries
// ([rminfo.IsNonStorableAttr]), one the template declares that the value's
// class does not list and the compile marks as absent from the bound node's
// class ([tcimpl.CompiledAttribute.NotInRM]), whose path it records for
// [Coverage.NotInRM], and one the metadata gives no type that the template
// does not declare. A value of no registered RM class
// ([rmaccess.Covers]) has no attributes the access reads and no class the
// metadata lists attributes for: the attributes the template declares on
// the node it binds to are each read as absent, and only the template
// reports one, where it requires it ([templateRequires]).
//
// What the class metadata says of each attribute, and how the walk reads
// each one it visits, is read from the table built once per class when the
// package is initialised ([classAttributes]), never from the template, so
// the RM rules read the pinned Reference Model whatever lookup compiled the
// template. Only the part the node's role decides is applied at the node
// ([engineAttr.inRole]).
//
// An attribute the class lists is visited in the template's order, and not
// again in the class's, when the bound node declares it as the template
// wrote it rather than as the compile injected it. The walk marks each such
// attribute by its position in the class's table while it visits the
// template's declarations (declared), once however many of them name it;
// a declaration of a name the class does not list marks none. The compile
// injects only attributes the template does not declare, so a name the
// template declares is never also an injected one, and no class's table
// walks more attributes than the mark holds ([attrMarks]).
//
// reads is set where n's rules found a list empty that the template may
// report too ([rulesRange].reads): inside that list's attribute, or its
// alternative's, where the template declares it, the walk reads the
// template's issues by their path, so the cap leaves none of them out
// ([findings].readTemplate). An attribute visited from the class's table
// carries no template declaration, so the template reports nothing inside
// it, and the walk reads nothing there.
func (e *engine) visitAttributes(n engineNode, class string, entry classEntry, reads bool) {
	var table *classAttributeTable
	if rmaccess.Covers(n.value) {
		table = entry.attrs
	}
	var declared attrMarks
	if n.bound != nil {
		leftOutFrom := len(e.notInRM)
		for _, decl := range tcimpl.NodeAttributes(n.bound) {
			if e.stopped {
				return // the visit limit ended the walk below this node
			}
			if decl.Implicit() {
				continue // no template clause: visited below, if the class lists it
			}
			var walked *engineAttr
			if i, ok := table.position(decl.Name()); ok {
				walked = &table.walked[i]
				declared |= 1 << i
			}
			a, visited := declaredAttr(n, decl, walked)
			if visited {
				open := reads && e.readsAt(a.name)
				if open {
					e.found.readTemplate++
				}
				e.visitAttribute(&n, class, &a)
				if open {
					e.found.readTemplate--
				}
			} else if decl.NotInRM() {
				e.leaveOutNotInRM(n.path, decl.Name(), leftOutFrom)
			}
		}
	}
	if table == nil {
		return
	}
	for i := range table.walked {
		if e.stopped {
			return
		}
		if declared&(1<<i) != 0 {
			continue // visited above in the template's order
		}
		a := &table.walked[i]
		if a.blankIn(n.role) {
			inRole := a.inRole(n.role)
			a = &inRole
		}
		e.visitAttribute(&n, class, a)
	}
}

// attrMarks marks attributes of a class's table by their position, bit i
// for the attribute at position i ([engine.visitAttributes]). No class's
// table walks more attributes than it has bits; a test keeps it so.
type attrMarks uint64

// leaveOutNotInRM records, for [Coverage.NotInRM], the path of the attribute
// name of the node at p, which the node's bound template node declares and
// the node's RM class does not have, so the walk left it out
// ([declaredAttr]). The paths recorded since from are those of the node and
// of the nodes below it, so a path among them is not recorded again: one
// node lists each such attribute once, however many declarations name it.
func (e *engine) leaveOutNotInRM(p issuePath, name string, from int) {
	path := p.join("/" + name)
	if !slices.Contains(e.notInRM[from:], path) {
		e.notInRM = append(e.notInRM, path)
	}
}

// declaredAttr returns the attribute decl the bound template node of n
// declares, as the walk visits it, with visited set, given walked, the
// attribute as the value's class table walks it
// ([classAttributeTable.position]), nil when the table walks none by decl's
// name. An attribute the class lists, a serialization carries and the
// metadata types is read as the class metadata gives it, in n's role. Any other is read as the template
// declares it, single-valued or a list. Of those, it is not visited when no
// instance can carry it: when no serialization of the bound node's class
// carries it, and when the compile marks it as one that class does not have
// ([tcimpl.CompiledAttribute.NotInRM]), which REQ-171 One walk leaves out.
// The bound node's class is the one the compile reads it as
// ([tcimpl.ReadAsRMType]), so an untyped node under a HISTORY's events is
// an EVENT, whose offset no serialization carries (REQ-111 A node that
// names no RM type).
func declaredAttr(n engineNode, decl *tcimpl.CompiledAttribute, walked *engineAttr) (a engineAttr, visited bool) {
	if walked != nil {
		a = walked.inRole(n.role)
		a.decl = decl
		return a, true
	}
	if decl.NotInRM() || rminfo.IsNonStorableAttr(bmmtype.Class(tcimpl.ReadAsRMType(n.bound)), decl.Name()) {
		return a, false
	}
	a = engineAttr{name: decl.Name(), rmType: decl.RMTypeName(), shape: shapeSingle, decl: decl}
	if decl.Cardinality() == template.Multiple {
		a.shape = shapeList
	}
	return a, true
}

// walkedAttr returns the attribute f describes, of a class whose rules are
// rules, nil for a class the type registry does not decode, as the class
// metadata gives it, with no template declaration, whatever the role of the
// node it is read on. The class's table holds it, built once per class
// ([classAttributes]). It is mandatory when the metadata marks it mandatory
// for the class and no rule of the class reports its absence itself; the
// role's part is left to [engineAttr.inRole]. It records whether its
// declared type has RM rules ([engineAttr].noRules).
func walkedAttr(f attributeFacts, rules *classRules) engineAttr {
	declared, _ := rulesFor(f.RMType)
	return engineAttr{
		name:      f.Name,
		rmType:    f.RMType,
		shape:     shapeFrom(f.Container, f.PrimitiveItems, f.Hash),
		mandatory: f.Mandatory && !rules.leavesOut(f.Name),
		noRules:   declared == nil,
	}
}

// inRole returns the attribute a of a class's table as the walk reads it on
// a node in role: no longer mandatory where it is single-valued and role
// lets it be blank ([mayBeBlank]).
func (a *engineAttr) inRole(role floorRole) engineAttr {
	out := *a
	if a.blankIn(role) {
		out.mandatory = false
	}
	return out
}

// blankIn reports whether the attribute a of a class's table, mandatory for
// the class, is not mandatory on a node in role: it is single-valued and
// role lets it be blank ([mayBeBlank]).
func (a *engineAttr) blankIn(role floorRole) bool {
	return a.mandatory && a.shape == shapeSingle && mayBeBlank(role, a.name)
}

// shapeFrom returns how the walk reads an attribute that is a container or
// not, whose items, for a container, are of a primitive type or not, and
// that is a Hash or not.
func shapeFrom(container, primitiveItems, hash bool) attrShape {
	switch {
	case container && primitiveItems:
		return shapeCounted
	case container:
		return shapeList
	case hash:
		return shapeHash
	}
	return shapeSingle
}

// visitAttribute visits the attribute a of node n, of class class: it reads
// the attribute once, and, when the attribute is one the walk visits
// ([visitedAt]), applies the steps in order. An attribute the template
// declares goes through the template's steps ([engine.visitDeclaredSingle],
// [engine.visitDeclaredItems]); one it does not constrain is visited with the
// RM rules alone. Presence: absent, a mandatory attribute is `required`; a
// mandatory list that is present and empty is `cardinality`. Then each item:
// a single value is walked at the attribute's path, each item of a list of
// RM values at the path the shared path rule writes for it
// ([resolvePredicates]), and each entry of a Hash at its position in
// ascending key order ([entryPredicate]), never at its key. Only a value of
// a registered RM class ([rmaccess.Covers]) is walked as an item of a list
// or a Hash; an item of a list that holds no RM value is reported at its
// path instead ([engine.walkUnconstrained]), and a counted list is never
// read item by item. A primitive leaf ([primitiveLeaf]) the template does
// not constrain is counted as one visit and not walked
// ([engine.spendLeafVisit]): walking it would do nothing more. The
// attribute's path is pushed onto the walk's path stack and written only
// where something records it ([issuePath]).
//
// An attribute the call's report of missing members names ([WithMissing])
// is read as absent, whatever the value holds there, so it is reported as
// any absent attribute is and not entered. Where the walk reports it as a
// missing mandatory attribute, its path is recorded so that no rule of a
// node above reports at or below it ([engine].absent); the record and the
// issue that reports the attribute share the one string the attribute's
// path handle writes ([issuePath.String]). Where the attribute is not
// mandatory on the node, a part of a reference whose own rule reports it or
// one the node's role lets be blank, that rule reports from the value as
// before. The report names the item of a list or the entry of a Hash below
// the attribute by its position or its key ([attrReading.itemMissing]).
//
// The items of a list are read onto the engine's items stack
// ([engine].items) and dropped once the visit is done, whichever way it
// ends: the walk below, the bind trials included, reads its own lists above
// them and drops those in turn.
func (e *engine) visitAttribute(n *engineNode, class string, a *engineAttr) {
	// Not a defer: every attribute of every value comes through here, and
	// a deferred drop made the whole walk 6 to 10% slower than this split
	// (BenchmarkValidateComposition, macOS arm64). visitReading returns on
	// every path, so the drop below follows each of them.
	from := len(e.items)
	e.visitReading(n, class, a)
	e.items = e.items[:from]
}

// visitReading reads the attribute a of node n, of class class, and visits
// it as [engine.visitAttribute] says, leaving the items of a list it read on
// the engine's items stack for visitAttribute to drop.
func (e *engine) visitReading(n *engineNode, class string, a *engineAttr) {
	r := e.readAttribute(n.value, a)
	reported := false
	if n.missing != nil {
		if r.missing = n.missing.child(a.name); r.missing.marked() {
			r, reported = attrReading{}, true
		}
	}
	if !visitedAt(a, r.present) {
		return
	}
	attrPath := e.path.attribute(n.path, a.name)
	if reported && a.mandatory && e.records(attrPath) {
		e.absent = append(e.absent, attrPath.String())
	}
	if a.decl == nil && (r.leaf || primitiveLeaf(r.value, a)) {
		// Walking a primitive leaf would only spend its visit (REQ-171
		// visit limit). Only a present single value is read into r.value,
		// so the mandatory-presence rule reports nothing. No RM class is of
		// a primitive leaf's type, so the leaf is read as its declared type,
		// has no identity, and has no attributes to visit, so the depth limit
		// does not reach it. That type has no RM rules to run or record.
		// So the visit is counted here, and the leaf's path is written only
		// when the visit limit is reported there.
		e.spendLeafVisit(attrPath, a.rmType)
		return
	}
	role := childRole(class, n.role, a.name)
	if a.decl != nil {
		if a.shape == shapeSingle {
			e.visitDeclaredSingle(n, a, &r, attrPath, role)
		} else {
			e.visitDeclaredItems(n, a, &r, attrPath, role)
		}
		return
	}
	if a.mandatory {
		e.found.checkMandatory(n.rmType, a.name, attrPath, a.shape.multiValued(), r.present, r.count)
	}
	if r.present {
		e.walkUnconstrained(n, a, &r, attrPath, role)
	}
}

// walkUnconstrained walks what the present attribute a of node n, read as r,
// holds, at attrPath, in role, with the RM rules alone: no template node
// binds it. An item of a list that holds no RM value, a nil element or a
// typed-nil pointer ([isNilItem]), is not walked. It counts as one visit
// ([engine.spendVisit]): within the visit limit it is reported at its own
// path by the mandatory-presence rule ([findings.checkNilItem]); past the
// limit it is reported as `max_nodes` instead, which ends the walk. Once the
// visit limit has ended the walk, no later item is reported or walked. This is
// the one place the RM rules meet a nil item: the walk with no template and
// an attribute the template leaves open both reach it, while a nil item
// under an attribute that declares children is the template's to refuse
// ([engine.visitDeclaredItems]) and never gets here.
func (e *engine) walkUnconstrained(n *engineNode, a *engineAttr, r *attrReading, attrPath issuePath, role floorRole) {
	switch a.shape {
	case shapeSingle:
		e.walk(engineNode{value: r.value, rmType: runtimeRMType(r.value, a.rmType), path: attrPath, role: role, depth: n.depth + 1, missing: r.missing})
	case shapeList:
		if !slices.ContainsFunc(r.items, walkedOrNil) {
			return
		}
		from := e.unboundPredicates(r.items)
		for i, item := range r.items {
			if e.stopped {
				break // the visit limit ended the walk at or inside an earlier item
			}
			path := e.path.item(attrPath, e.preds[from+i])
			if isNilItem(item) {
				if e.spendVisit(path, a.rmType) {
					e.found.checkNilItem(n.rmType, a.name, path)
				}
				continue
			}
			e.walkItem(n, item, a.rmType, path, role, r.itemMissing(i))
		}
		e.preds = e.preds[:from]
	case shapeHash:
		for i, entry := range r.items {
			e.walkItem(n, entry, a.rmType, e.path.item(attrPath, entryPredicate(i)), role, r.itemMissing(i))
		}
	case shapeCounted:
		// Nothing is below the items of a list of a primitive type.
	}
}

// walkItem walks item, an item of a list or an entry of a Hash of node n
// whose declared RM type is rmType, at path, in role, with missing the node
// of the call's report that stands for it, with the RM rules alone, when it
// is a value of a registered RM class; any other item has nothing below it
// to walk.
func (e *engine) walkItem(n *engineNode, item any, rmType string, path issuePath, role floorRole, missing *missingNode) {
	if !rmaccess.Covers(item) {
		return
	}
	e.walk(engineNode{value: item, rmType: runtimeRMType(item, rmType), path: path, role: role, depth: n.depth + 1, missing: missing})
}

// walkedOrNil reports whether item, an item of a list no template node
// binds, is one the walk has something to do with: a value of a registered
// RM class ([rmaccess.Covers]), which it walks, or an item that holds no RM
// value ([isNilItem]), which the RM rules report.
func walkedOrNil(item any) bool {
	return isNilItem(item) || rmaccess.Covers(item)
}

// visitDeclaredSingle visits the single-valued attribute a of node n, which
// the template declares, read as r, at attrPath, in role, by the steps of
// the one walk.
//
// Admission: a present value of an attribute the template prohibits
// ([isProhibited]) is reported once, as `prohibited`, and a value whose type
// no child the template allows admits, in any binding tier, is reported once
// ([typeRefusal]); either way the walk does not enter it. Presence: an
// absent attribute is reported as [engine.checkAbsent] says. Then the value
// is bound among the children of the first tier that admits it
// ([rmbind.Tier]): a tier of one child binds it to that child; a tier of more
// binds it to the first child under whose constraints it validates, else to
// the first child, whose findings stay ([engine.bindAmong]). Either way it is
// walked against the child it binds to ([engine.admitSingle]); where the
// template declares no child, it is walked with the RM rules alone.
func (e *engine) visitDeclaredSingle(n *engineNode, a *engineAttr, r *attrReading, attrPath issuePath, role floorRole) {
	if !r.present {
		e.checkAbsent(n, a, attrPath)
		return
	}
	if isProhibited(a.decl) {
		e.refuse(attrPath, func() Issue { return prohibitedIssue(a.decl, n.value, attrPath) })
		return
	}
	children := allowedChildren(a.decl)
	if len(children) == 0 {
		e.walk(engineNode{value: r.value, rmType: runtimeRMType(r.value, a.rmType), path: attrPath, role: role, depth: n.depth + 1, missing: r.missing})
		return
	}
	var buf [4]*tcimpl.CompiledNode
	tier := rmbind.Tier(buf[:0], children, r.value, anyChild)
	if len(tier) == 0 {
		e.refuse(attrPath, func() Issue { return typeRefusal(a.decl, children, r.value, attrPath) })
		return
	}
	at := engineNode{value: r.value, rmType: runtimeRMType(r.value, a.rmType), path: attrPath, role: role, depth: n.depth + 1, bound: tier[0], missing: r.missing}
	if len(tier) == 1 {
		e.admitSingle(a.decl, at)
		return
	}
	e.bindAmong(tier, nil, at, func(v engineNode) { e.admitSingle(a.decl, v) }, true)
}

// admitSingle walks v, the value of the single-valued attribute decl, against
// its bound child, a child the template allows that admits the value's type.
// A slot child whose assertions the value's archetype id does not satisfy
// refuses it instead: that is reported once, as `slot_fill`
// ([slotRefuses]), and the value is not walked.
func (e *engine) admitSingle(decl *tcimpl.CompiledAttribute, v engineNode) {
	if v.bound.IsSlot() && slotRefuses(v.bound, v.value) {
		e.refuse(v.path, func() Issue { return slotRefusal(decl, v.bound, v.value, v.path) })
		return
	}
	e.walk(v)
}

// visitDeclaredItems visits the multi-valued attribute a of node n, a list or
// a Hash the template declares, read as r, at attrPath, in role, by the steps
// of the one walk.
//
// Admission: a present attribute the template prohibits that holds an item
// is reported once, as `prohibited`, and not entered; each item that binds to
// none of the template's children ([engine.bindItems]) is reported once
// ([unboundItemIssue]) and not entered; each item bound to a child the
// template does not allow ([allowedChildren]), one whose occurrences upper
// bound is 0, is reported by that child's occurrences, among the counts, and
// not entered. Presence: an absent attribute is
// reported as [engine.checkAbsent] says, and one that is present and holds
// no item as [engine.checkEmpty] says. Counts: the template's child count and
// each child's occurrences. A list the template leaves optional by its
// existence ([optionalList]) has its children counted when it is absent
// too; while it holds no item, absent or present, the children counted are
// those that ask a list for a member ([engine.reportOccurrences]), and its
// child count is not reported: canonical JSON leaves out most empty optional
// lists, and canonical XML every empty list, so the two are judged alike.
// Then each
// admitted item is walked against the child it binds to, at the path the
// shared path rule writes for it, with the name the child pins where a
// sibling shares its id ([appendBoundPredicates]); where the template
// declares no child, each item
// is walked with the RM rules alone, which report an item that holds no RM
// value ([engine.walkUnconstrained]). A nil item under an attribute that
// declares children binds to none, so it is refused above and the RM rules
// never see it. The binding is held in runs on the engine's binding stacks
// ([engine].bindings), dropped once the visit is done, whichever way it
// ends.
func (e *engine) visitDeclaredItems(n *engineNode, a *engineAttr, r *attrReading, attrPath issuePath, role floorRole) {
	if !r.present {
		e.checkAbsent(n, a, attrPath)
		if optionalList(a.decl) {
			// No item binds to any child, so each child that asks the
			// list for a member is missing.
			e.reportOccurrences(a.decl, tcimpl.ChildNodes(a.decl), nil, attrPath, true)
		}
		return
	}
	if r.count > 0 && isProhibited(a.decl) {
		e.refuse(attrPath, func() Issue { return prohibitedIssue(a.decl, n.value, attrPath) })
		return
	}
	children := tcimpl.ChildNodes(a.decl)
	binds := len(children) > 0 && a.shape != shapeCounted
	var bound []*tcimpl.CompiledNode
	var admitted []bool
	from, held := len(e.preds), e.bindingMark()
	if binds {
		var byNodeID []bool
		bound, byNodeID = e.bindItems(n, a, children, r, attrPath, role)
		if e.stopped {
			e.dropBindings(held)
			return // the visit limit ended the walk inside a trial
		}
		e.preds = appendBoundPredicates(e.preds, r.items, bound, a.shape == shapeHash)
		allowed := allowedChildren(a.decl)
		admitted = pushRun(&e.admitted, len(r.items))
		for i, item := range r.items {
			switch {
			case bound[i] == nil:
				itemPath := e.path.item(attrPath, e.preds[from+i])
				e.refuse(itemPath, func() Issue { return unboundItemIssue(a.decl, children, item, byNodeID[i], itemPath) })
			case !slices.Contains(allowed, bound[i]):
				// The child's occurrences, reported with the counts below,
				// are the one report for the item.
				if itemPath := e.path.item(attrPath, e.preds[from+i]); e.records(itemPath) {
					e.refused = append(e.refused, itemPath.String())
				}
			default:
				admitted[i] = true
			}
		}
	}
	countOut := childCountOut(a.decl, r.count)
	// An empty optional list reads as an absent one: its child count is not
	// reported, and its children are counted as an absent list's are.
	missing := r.count == 0 && optionalList(a.decl)
	if missing {
		countOut = false
	}
	counted := missing || binds
	if r.count == 0 && (a.shape.multiValued() || a.decl.Cardinality() == template.Multiple) {
		// The template reports the container itself by its child count, or
		// by the occurrences of a child that has no id of its own, which are
		// written at the container's path ([optChildPaths]).
		e.checkEmpty(n, a, attrPath, countOut || counted && occurrencesAtList(a.decl, children, bound, missing))
	}
	if countOut && !e.found.omits(LayerTemplate) {
		e.found.emit(childCountIssue(a.decl, r.count, attrPath))
	}
	if counted {
		e.reportOccurrences(a.decl, children, bound, attrPath, missing)
	}
	switch {
	case len(children) == 0:
		e.walkUnconstrained(n, a, r, attrPath, role)
	case binds:
		for i, item := range r.items {
			if !admitted[i] {
				continue
			}
			e.walk(engineNode{value: item, rmType: runtimeRMType(item, a.rmType), path: e.path.item(attrPath, e.preds[from+i]), role: role, depth: n.depth + 1, bound: bound[i], missing: r.itemMissing(i)})
		}
	}
	e.preds = e.preds[:from]
	e.dropBindings(held)
}

// bindingMark is how far the stacks [engine.visitDeclaredItems] binds a
// list's items on reach at one point ([engine].bindings).
type bindingMark struct {
	bindings, byNodeID, admitted int
}

// bindingMark returns how far the binding stacks reach now.
func (e *engine) bindingMark() bindingMark {
	return bindingMark{bindings: len(e.bindings), byNodeID: len(e.byNodeID), admitted: len(e.admitted)}
}

// dropBindings drops the runs pushed onto the binding stacks since m.
func (e *engine) dropBindings(m bindingMark) {
	e.bindings = e.bindings[:m.bindings]
	e.byNodeID = e.byNodeID[:m.byNodeID]
	e.admitted = e.admitted[:m.admitted]
}

// optionalList reports whether the template declares attr multi-valued and
// leaves it optional by its existence, whose lower bound is not bounded and
// at least 1. On an object the instance carries, the children of such a
// list are counted against their occurrences whether the list holds items,
// is present and empty, or is absent: ADL 1.4 makes a child whose
// occurrences lower bound is 1 or more mandatory in its container, and the
// reading the generator's Required policy shares makes it ask for the
// container too. While the list holds no item, absent or present, only the
// children that ask a list for a member are counted
// ([engine.reportOccurrences]), and the list's own child count, which binds
// only a container that exists (ADL 1.4: "optional, but if present"), is
// not reported, since canonical JSON leaves out most empty optional lists,
// and canonical XML every empty list. A list the template requires by its
// existence fails existence alone when it is absent, whatever its counts
// ask ([engine.checkAbsent]); the children of a list the template writes as
// a single-valued attribute are alternatives, which its existence decides.
func optionalList(attr *tcimpl.CompiledAttribute) bool {
	return attr.Cardinality() == template.Multiple && !tcimpl.LowerAtLeastOne(attr.Existence())
}

// reportOccurrences reports, for the multi-valued attribute attr at
// attrPath, whose OPT children are children and whose items bind to the
// children bound holds, a `cardinality` issue, rule occurrences, for each
// child the template counts outside its occurrences ([outOfOccurrences]),
// unless the call leaves it out past its cap ([findings.omits]). Where
// missing is set, the list holds no item, and the children counted are
// those that ask such a list for a member ([tcimpl.MandatoryListChildren]),
// the ones the example generator's Required policy builds members of: no
// item binds to one, so it appears 0 times. A list the template prohibits,
// one of primitive values, and the children of an attribute the template
// writes as single-valued draw none of those. A child is written at the
// path it has among all the attribute's children ([optChildPaths]), which
// are written only for an issue the call keeps.
func (e *engine) reportOccurrences(attr *tcimpl.CompiledAttribute, children, bound []*tcimpl.CompiledNode, attrPath issuePath, missing bool) {
	var childPath []string
	for i, got := range outOfOccurrences(attr, children, bound, missing) {
		if e.found.omits(LayerTemplate) {
			continue
		}
		if childPath == nil {
			childPath = optChildPaths(attrPath.String(), children)
		}
		e.found.emit(occurrencesIssue(childPath[i], children[i], got, attr))
	}
}

// refuse reports content the template does not admit, at path, which the
// walk does not enter: the one issue build returns, built only where the
// call keeps it ([findings.omits]). The content's path is recorded in
// refused as [engine.records] says.
func (e *engine) refuse(path issuePath, build func() Issue) {
	if !e.found.omits(LayerTemplate) {
		e.found.emit(build())
	}
	if e.records(path) {
		e.refused = append(e.refused, path.String())
	}
}

// records reports whether the walk records path, of refused content or of an
// attribute read as absent, in refused or absent. With no cap on the issues,
// it always does: the issue that reports the content holds the same string,
// written once. Under a cap that issue may be left out, so the walk records
// the path only where it may withdraw a finding by it: a finding of an open
// visit's rules, which the end of that visit may withdraw by its path
// ([engine].pathReaders), lies at or below path. The rules of a node report
// all their findings before the walk visits the node's attributes, so every
// finding path can withdraw is known when the walk records it, and path,
// which lies below each open visit's node, is never written to tell.
func (e *engine) records(path issuePath) bool {
	return e.found.cap == 0 || e.readsAtOrBelow(path)
}

// pathReader is the run of findings, at positions from up to to of the
// issues, that the rules of the node at at reported, which the end of the
// node's visit may withdraw by their path; size is the written length of at
// once read ([issuePath.size]), -1 before.
type pathReader struct {
	at             issuePath
	from, to, size int
}

// readsAtOrBelow reports whether a finding of an open visit's rules
// ([engine].pathReaders) may lie at or below path, a path below the node of
// each open visit, which it reads by its steps without writing it
// ([tailAtOrBelow]). What a finding's path adds to its node's is a stub's own
// path ([findings.omitsRule]), or what follows the node's written path in an
// issue's: a rule's finding is at its node's path or below it by attributes.
// Where an issue's path is shorter than its node's, it reports true.
func (e *engine) readsAtOrBelow(path issuePath) bool {
	for i := range e.pathReaders {
		r := &e.pathReaders[i]
		for _, iss := range e.found.issues[r.from:r.to] {
			tail := iss.Path
			switch {
			case isStub(iss):
				if r.at.n == 0 {
					tail = cmp.Or(tail, "/") // at the root a sub-path stands alone
				}
			case r.at.n > 0:
				if r.size < 0 {
					r.size = r.at.size()
				}
				if len(tail) < r.size {
					return true
				}
				tail = tail[r.size:]
			}
			if tailAtOrBelow(path, r.at.n, tail) {
				return true
			}
		}
	}
	return false
}

// tailAtOrBelow reports whether a path that runs along the first from steps
// of p, written, and then reads tail can lie at or below p, reading p's
// steps after from without writing them. An attribute's step must begin what
// is left of tail as "/name". An item's predicate, which begins with "[",
// is taken to match wherever what is left of tail begins with "[", and one
// written as nothing matches nothing. So it reports true wherever
// [isAtOrBelow] does on the written paths, and is exact where tail holds no
// predicate past the steps it matched. Where p spans no step past from, any
// path along p is at or below it.
func tailAtOrBelow(p issuePath, from int, tail string) bool {
	for i := from; i < p.n; i++ {
		s := &p.stack.steps[i]
		if s.isItem {
			if s.item.kind == predicateNone {
				continue
			}
			return tail != "" && tail[0] == '['
		}
		name, ok := strings.CutPrefix(tail, "/")
		if !ok {
			return false
		}
		if tail, ok = strings.CutPrefix(name, s.attr); !ok {
			return false
		}
	}
	return tail == "" || tail[0] == '/' || tail[0] == '['
}

// dropUnread drops, from records, refused or absent, the paths recorded
// since position from that no finding of an open visit's rules lies at or
// below any more, under a cap on the issues, once the visit whose findings
// they were recorded for has ended ([engine.records]), and returns what is
// left. Each path it reads was recorded inside the visit of the node of each
// open visit, so it begins with that node's path ([stubAtOrBelow]).
func (e *engine) dropUnread(records []string, from int) []string {
	kept := records[:from]
	for _, path := range records[from:] {
		if e.readsString(path) {
			kept = append(kept, path)
		}
	}
	clear(records[len(kept):])
	return kept
}

// readsString reports what [engine.readsAtOrBelow] reports, exactly, of a
// path already written.
func (e *engine) readsString(path string) bool {
	for i := range e.pathReaders {
		r := &e.pathReaders[i]
		for _, iss := range e.found.issues[r.from:r.to] {
			if !isStub(iss) {
				if isAtOrBelow(iss.Path, path) {
					return true
				}
				continue
			}
			if r.size < 0 {
				r.size = r.at.size()
			}
			if stubAtOrBelow(r.at, r.size, iss.Path, path) {
				return true
			}
		}
	}
	return false
}

// checkAbsent reports the attribute a of node n, which the template declares
// and the instance lacks, at attrPath, once. Where the template requires it
// by its existence ([templateRequires]), a list or a Hash whatever its
// counts ask, since there is no container to meet that existence, it is the
// template's `required`. A Hash is described as multi-valued here, as a list
// is, although [attrShape.multiValued] leaves it out. Otherwise it is the RM's
// `required` where the RM marks it mandatory for the value's class, as the
// RM rules alone read it (a.mandatory), which leave out the part of a
// reference, whose own rule reports it, and a value the node's role lets be
// blank. The RM's requirement is read from the value's class alone: an
// attribute that class does not list draws no RM finding, whatever
// mandatory bit the compiled template carries for it.
func (e *engine) checkAbsent(n *engineNode, a *engineAttr, attrPath issuePath) {
	if templateRequires(a.decl) {
		if !e.found.omits(LayerTemplate) {
			e.found.emit(absentIssue(a.decl, n.value, attrPath, a.shape != shapeSingle))
		}
		return
	}
	if a.mandatory {
		e.found.checkMandatory(n.rmType, a.name, attrPath, a.shape.multiValued(), false, 0)
	}
}

// checkEmpty reports the multi-valued attribute a of node n, at attrPath,
// which is present and holds no item, once. Where the template asks for a
// member there ([templateAsksForMember]: its existence, and a cardinality or
// a child's occurrences that asks for a member, or an RM rule of the node's
// class that makes the list hold a member, [asksForMember]), it is the
// template's `required`.
// Where only the RM requires it, read from the value's class alone as
// [engine.checkAbsent] reads it, it is the RM's `cardinality`, rule
// cardinality, unless the template reports the same container itself
// (reported), and only for a list: a Hash that is present and empty breaks
// no mandatory rule, as the RM rules alone read it, however the template
// declares it.
func (e *engine) checkEmpty(n *engineNode, a *engineAttr, attrPath issuePath, reported bool) {
	if templateAsksForMember(a.decl, asksForMember(n, a.name)) {
		if !e.found.omits(LayerTemplate) {
			e.found.emit(emptyIssue(a.decl, n.value, attrPath))
		}
		return
	}
	if a.mandatory && a.shape.multiValued() && !reported {
		e.found.checkMandatory(n.rmType, a.name, attrPath, true, true, 0)
	}
}

// asksForMember reports whether an RM rule of the class of node n makes its
// list attr hold a member ([classRules.asksForMember]), so that the
// template's existence lower bound of 1 or more on the list asks for one
// (REQ-102 An existence lower bound alone asks for no member). The rules are
// those of the value's class, as the RM rules alone read it.
func asksForMember(n *engineNode, attr string) bool {
	rules, _ := rulesFor(n.rmType)
	return rules.asksForMember(n.value, attr)
}

// withdrawGivenWay removes, from the issues the RM rules of node n reported
// at positions from up to to, each finding of a rule of the REQ-112
// Non-empty lists entry ([listMemberRules]) whose list the template reported
// once the walk visited n's attributes, and returns where the findings of
// n's rules now end. The template reports the list at the list's path or
// below it ([templateReportsList]): its `required` or its cardinality at the
// list's path, or the occurrences of a child the list allows below it, and,
// for HISTORY Events_valid, the `required` of n's summary. A list that holds
// no item is then one finding, the template's (REQ-171 One walk, step 2).
// A template report on another attribute of n withdraws nothing. The issues
// after to keep their order.
func (e *engine) withdrawGivenWay(n engineNode, from, to int) int {
	issues := e.found.issues
	if !slices.ContainsFunc(issues[from:to], isListMemberFinding) {
		return to
	}
	later := issues[to:]
	kept := issues[:from]
	for _, iss := range issues[from:to] {
		if !isListMemberFinding(iss) || !templateReportsList(later, n.path, listMemberRules[iss.Rule]) {
			kept = append(kept, iss)
		}
	}
	if len(kept) == to {
		return to
	}
	end := len(kept)
	kept = append(kept, later...)
	clear(issues[len(kept):])
	e.found.issues = kept
	return end
}

// isListMemberFinding reports whether iss is a finding of a rule of the
// REQ-112 Non-empty lists entry ([listMemberRules]).
func isListMemberFinding(iss Issue) bool {
	if iss.Layer != LayerRM {
		return false
	}
	_, ok := listMemberRules[iss.Rule]
	return ok
}

// templateReportsList reports whether one of issues is the template's, at
// or below ([isAtOrBelow]) the path of the list m reads on the node at path,
// or, for a rule a second attribute keeps, at or below that attribute's
// path.
func templateReportsList(issues []Issue, path issuePath, m listMembers) bool {
	list := path.join("/" + m.list)
	alternative := ""
	if m.alternative != "" {
		alternative = path.join("/" + m.alternative)
	}
	return slices.ContainsFunc(issues, func(iss Issue) bool {
		if iss.Layer != LayerTemplate {
			return false
		}
		return isAtOrBelow(iss.Path, list) || (alternative != "" && isAtOrBelow(iss.Path, alternative))
	})
}

// unboundPredicates appends to the walk's predicates ([engine].preds) the
// predicate of each of items, the items of a list no template node binds,
// by the shared path rule ([resolvePredicates]), fed each item's
// archetype_node_id, and returns where they start. No template node binds
// these items, so the rule is fed no pinned name. The caller drops them
// once it has walked the items.
func (e *engine) unboundPredicates(items []any) (from int) {
	from = len(e.preds)
	for _, item := range items {
		e.preds = append(e.preds, predicate{id: locatableArchetypeNodeID(item)})
	}
	resolvePredicates(e.preds[from:], true)
	return from
}
