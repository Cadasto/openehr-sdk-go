package validation

// walk_composition.go: the template's rules the one walk (engine.go) applies
// at a node and at an attribute: identity and RM type against the bound
// template node, admission of a single value and binding of a list's items
// to the template's children, the existence, cardinality and occurrences
// findings, and the template's value constraint at a primitive leaf. Each
// returns or appends its issues; the walk decides where they run and in
// which order.

import (
	"fmt"
	"iter"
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
)

// scalarLeaf reports whether optNode is an AOM 1.4 primitive short-name leaf
// on a BMM scalar channel (DV_COUNT.magnitude under INTEGER, DV_DURATION.value
// under DURATION) whose short name rmValue, a Go primitive, matches. Such a
// node is checked by its primitive constraint alone, and by nothing where it
// carries none, a C_PRIMITIVE_OBJECT with no item allowing any value of its
// type: it has no RM type to match and no attributes to walk.
func scalarLeaf(optNode *tcimpl.CompiledNode, rmValue any) bool {
	return tcimpl.IsAOMPrimitiveShortName(optNode.RMTypeName()) &&
		rmbind.PrimitiveValueMatchesShortName(optNode.RMTypeName(), rmValue)
}

// isConstraintRef reports whether pc is a CONSTRAINT_REF: a value set bound
// outside the template, which the SDK cannot consult ([Coverage.External]).
func isConstraintRef(pc constraints.PrimitiveConstraint) bool {
	_, isRef := pc.(constraints.ConstraintRef)
	return isRef
}

// boundOutside reports whether pc binds its value set outside the template,
// which the SDK cannot consult ([Coverage.External]): a CONSTRAINT_REF, or a
// C_CODE_REFERENCE that names a reference set and lists no code. A
// C_CODE_REFERENCE that lists codes, or names no reference set, is checked
// locally by the code phrase constraint it carries, as a C_CODE_PHRASE is.
func boundOutside(pc constraints.PrimitiveConstraint) bool {
	if ref, ok := pc.(constraints.CodeReference); ok {
		return ref.ReferenceSetURI != "" && len(ref.CodeList) == 0
	}
	return isConstraintRef(pc)
}

// slotRefuses reports whether the slot child slot refuses val, the value of
// a single-valued attribute: the value's archetype id is empty or does not
// satisfy the slot's assertions. The value is then not walked.
func slotRefuses(slot *tcimpl.CompiledNode, val any) bool {
	archetypeID := locatableArchetypeNodeID(val)
	return archetypeID == "" || !slot.AllowsArchetypeID(archetypeID)
}

// slotRefusal returns the `slot_fill` issue that refuses val, the value of
// the single-valued attribute attr at attrPath, under the slot child slot,
// which refuses it ([slotRefuses]).
func slotRefusal(attr *tcimpl.CompiledAttribute, slot *tcimpl.CompiledNode, val any, attrPath issuePath) Issue {
	return Issue{
		Path:     attrPath.String(),
		Code:     "slot_fill",
		Layer:    LayerTemplate,
		Rule:     ruleSlot,
		Detail:   fmt.Sprintf("RM value %s under %q does not satisfy slot %s", describeLocatableID(val), attr.Name(), slot.NodeID()),
		Severity: Error,
	}
}

// typeRefusal returns the issue that refuses val, the value of the
// single-valued attribute attr at attrPath, when none of children, the
// children the OPT allows, admits its RM type in any binding tier
// ([rmbind.Tier]): an `rm_type_mismatch` when the attribute allows one child
// (a plain type constraint) and an `alternative_mismatch` when it allows
// more, listing their RM types. The value is then not walked.
func typeRefusal(attr *tcimpl.CompiledAttribute, children []*tcimpl.CompiledNode, val any, attrPath issuePath) Issue {
	// With multiple OPT children the OPT declared AnyOf alternatives; with
	// a single child it is a plain type constraint. The Issue.Code tells
	// "wrong type" from "didn't match any of N allowed types".
	if len(children) == 1 {
		return Issue{
			Path:     attrPath.String(),
			Code:     "rm_type_mismatch",
			Layer:    LayerTemplate,
			Rule:     ruleType,
			Detail:   fmt.Sprintf("RM value of type %s under %q does not satisfy template RM type %s", describeRMType(val), attr.Name(), children[0].RMTypeName()),
			Severity: Error,
		}
	}
	return Issue{
		Path:     attrPath.String(),
		Code:     "alternative_mismatch",
		Layer:    LayerTemplate,
		Rule:     ruleType,
		Detail:   fmt.Sprintf("RM value of type %s under %q matches none of the OPT alternatives %s", describeRMType(val), attr.Name(), formatAllowedTypes(children)),
		Severity: Error,
	}
}

// anyChild admits every child to the binding tiers of a single-valued
// attribute's value, a slot included ([rmbind.Tier]).
func anyChild(*tcimpl.CompiledNode) bool { return true }

// nonSlot admits every child but a slot to the binding tiers of an item that
// carries no archetype_node_id ([matchChildByRMType]).
func nonSlot(c *tcimpl.CompiledNode) bool { return !c.IsSlot() }

// formatAllowedTypes renders the OPT child RM types for inclusion
// in alternative_mismatch Detail messages.
func formatAllowedTypes(children []*tcimpl.CompiledNode) string {
	names := make([]string, len(children))
	for i, c := range children {
		names[i] = c.RMTypeName()
	}
	return "[" + strings.Join(names, ", ") + "]"
}

// absentIssue returns the issue the template reports for the attribute attr
// of parentRM, at attrPath, when the instance lacks it and the template
// requires it by its existence ([templateRequires]): `required`, on the
// template layer, rule existence. A multi-valued attribute is described as
// one, and is required whatever its counts ask: its existence asks for the
// container, which an absent list is not. The RM's requirement is not read
// here: the walk reads it from the value's class ([engine.checkAbsent]).
func absentIssue(attr *tcimpl.CompiledAttribute, parentRM any, attrPath issuePath, multiValued bool) Issue {
	detail := fmt.Sprintf("required attribute %q absent on %s", attr.Name(), describeRMType(parentRM))
	if multiValued {
		detail = fmt.Sprintf("required multi-valued attribute %q absent on %s", attr.Name(), describeRMType(parentRM))
	}
	return Issue{
		Path:     attrPath.String(),
		Code:     "required",
		Layer:    LayerTemplate,
		Rule:     ruleExistence,
		Detail:   detail,
		Severity: Error,
	}
}

// emptyIssue returns the issue the template reports for the multi-valued
// attribute attr of parentRM, at attrPath, when it is present and holds no
// item and the template asks for a member there ([templateAsksForMember]):
// its existence requires the list, and its cardinality, or the occurrences
// of a child it allows, asks for at least one member
// ([tcimpl.AsksForMember]), or an RM rule of parentRM's class makes the list
// hold a member: `required`, on the template layer, rule existence. The
// RM's requirement is not read here: the walk reads it from the value's
// class ([engine.checkEmpty]).
func emptyIssue(attr *tcimpl.CompiledAttribute, parentRM any, attrPath issuePath) Issue {
	return Issue{
		Path:     attrPath.String(),
		Code:     "required",
		Layer:    LayerTemplate,
		Rule:     ruleExistence,
		Detail:   fmt.Sprintf("required multi-valued attribute %q is empty on %s", attr.Name(), describeRMType(parentRM)),
		Severity: Error,
	}
}

// childCountOut reports whether the OPT pins a child-count interval on the
// multi-valued attribute attr that n items fall outside.
func childCountOut(attr *tcimpl.CompiledAttribute, n int) bool {
	cm := attr.ChildMultiplicity()
	return cm != nil && outOfMultiplicityInterval(n, cm)
}

// childCountIssue returns the `cardinality` issue for the multi-valued
// attribute attr at attrPath, whose n items fall outside the child-count
// interval the OPT pins ([childCountOut]).
func childCountIssue(attr *tcimpl.CompiledAttribute, n int, attrPath issuePath) Issue {
	cm := attr.ChildMultiplicity()
	return Issue{
		Path:     attrPath.String(),
		Code:     "cardinality",
		Layer:    LayerTemplate,
		Rule:     ruleCardinality,
		Detail:   fmt.Sprintf("attribute %q has %d children; OPT cardinality %s", attr.Name(), n, formatInterval(cm)),
		Severity: Error,
	}
}

// appendBoundPredicates appends to preds the predicate of each of the items
// of a multi-valued attribute, bound to the OPT children bound holds, and
// returns the extended slice. The items of a list are written by the shared
// path rule ([resolvePredicates]), which reads each item's id and the name
// pinned on the child it binds to: the binding comes first, because an
// item's predicate depends on its siblings' ids and on the names their bound
// OPT nodes pin. An entry of a Hash attribute (isHash) is written by its
// position in ascending key order, never by its key ([entryPredicate]).
func appendBoundPredicates(preds []predicate, items []any, bound []*tcimpl.CompiledNode, isHash bool) []predicate {
	from := len(preds)
	for idx, item := range items {
		if isHash {
			preds = append(preds, entryPredicate(idx))
			continue
		}
		p := predicate{id: locatableArchetypeNodeID(item)}
		if bound[idx] != nil {
			p.name = bound[idx].NodeName()
		}
		preds = append(preds, p)
	}
	if !isHash {
		resolvePredicates(preds[from:], true)
	}
	return preds
}

// outOfOccurrences yields, in OPT order, the index among children, the OPT
// children of the multi-valued attribute attr, of each child the template
// counts outside its occurrences, with the number of items bound to it.
// Where missing is set, the list holds no item and the children counted are
// those that ask such a list for a member ([tcimpl.MandatoryListChildren]),
// each bound 0 times. Otherwise each child that pins an occurrences interval
// is counted, against the items bound holds bound to it.
func outOfOccurrences(attr *tcimpl.CompiledAttribute, children, bound []*tcimpl.CompiledNode, missing bool) iter.Seq2[int, int] {
	return func(yield func(int, int) bool) {
		if missing {
			for c := range tcimpl.MandatoryListChildren(attr) {
				if !yield(slices.Index(children, c), 0) {
					return
				}
			}
			return
		}
		for i, c := range children {
			occ := c.Occurrences()
			if occ == nil {
				continue
			}
			got := 0
			for _, b := range bound {
				if b == c {
					got++
				}
			}
			if outOfMultiplicityInterval(got, occ) && !yield(i, got) {
				return
			}
		}
	}
}

// occurrencesAtList reports whether one of the occurrences issues
// [outOfOccurrences] yields would be written at the path of the list
// itself: that of a child that declares no id, which has no predicate of
// its own ([optChildPaths]). No path is written to tell.
func occurrencesAtList(attr *tcimpl.CompiledAttribute, children, bound []*tcimpl.CompiledNode, missing bool) bool {
	for i := range outOfOccurrences(attr, children, bound, missing) {
		if optChildID(children[i]) == "" {
			return true
		}
	}
	return false
}

// occurrencesIssue is the `cardinality` issue, rule occurrences, at path
// for the OPT child c of the attribute attr, to which got items bind
// outside its occurrences interval.
func occurrencesIssue(path string, c *tcimpl.CompiledNode, got int, attr *tcimpl.CompiledAttribute) Issue {
	return Issue{
		Path:     path,
		Code:     "cardinality",
		Layer:    LayerTemplate,
		Rule:     ruleOccurrences,
		Detail:   fmt.Sprintf("OPT child %s appears %d times under %q; occurrences %s", childIdentity(c), got, attr.Name(), formatInterval(c.Occurrences())),
		Severity: Error,
	}
}

// itemRank appends to dst the children of a multi-valued attribute an item
// binds among, in OPT order, and returns the extended slice: for an item
// that binds by its archetype_node_id (byNodeID), the rank
// [matchChildByID] gives; for any other, the binding tier
// [matchChildByRMType] gives. It appends none when no child takes the item.
func itemRank(dst, children []*tcimpl.CompiledNode, item any, byNodeID bool) []*tcimpl.CompiledNode {
	if byNodeID {
		return matchChildByID(dst, children, item)
	}
	return matchChildByRMType(dst, children, item)
}

// hasRoom reports whether the OPT child c has room for one more item, given
// that bound items of the list are bound to it already: its occurrences upper
// bound is not reached yet, or it states none (REQ-102 Structural — binding
// items).
func hasRoom(c *tcimpl.CompiledNode, bound int) bool {
	occ := c.Occurrences()
	return occ == nil || occ.UpperUnbounded() || bound < occ.Upper()
}

// childIdentity describes an OPT child for inclusion in cardinality
// diagnostics. Prefers the archetype id (for *ArchetypeRoot children)
// then the at-code then the RM type name.
func childIdentity(c *tcimpl.CompiledNode) string {
	if id := c.ArchetypeID(); id != "" {
		return id
	}
	if id := c.NodeID(); id != "" {
		return id
	}
	return c.RMTypeName()
}

// reportPrimitive reports what appendPrimitiveIssues appends, each issue
// unless the call leaves it out past its cap ([findings.omits]); the path
// is written only for an issue it reports.
func (f *findings) reportPrimitive(rmValue any, path issuePath, pc constraints.PrimitiveConstraint) {
	for _, v := range primitiveViolations(pc, rmValue) {
		if f.omits(LayerTemplate) {
			continue
		}
		f.emit(Issue{
			Path:     path.String(),
			Code:     "primitive_" + string(v.Code),
			Layer:    LayerTemplate,
			Rule:     string(v.Code),
			Detail:   v.Detail,
			Severity: Error,
			Value:    v.Value,
		})
	}
}

// appendPrimitiveIssues runs the REQ-103 primitive constraint pc against
// the RM value bound to its node, at path, and appends to issues one Issue
// per Violation; the path is written only when there is one.
// The constraint judges what [primitiveViolations] reads of the value.
//
// The violation's Detail is value-free, and the value it read moves
// over to Issue.Value unchanged, still redacted (REQ-168).
func appendPrimitiveIssues(issues []Issue, rmValue any, path issuePath, pc constraints.PrimitiveConstraint) []Issue {
	return appendViolationIssues(issues, primitiveViolations(pc, rmValue), path)
}

// appendViolationIssues appends to issues one Issue per violation of a
// primitive constraint, at path, as [appendPrimitiveIssues] does; the path
// is written only when there is one.
func appendViolationIssues(issues []Issue, violations []constraints.Violation, path issuePath) []Issue {
	if len(violations) == 0 {
		return issues
	}
	at := path.String()
	for _, v := range violations {
		issues = append(issues, Issue{
			Path:     at,
			Code:     "primitive_" + string(v.Code),
			Layer:    LayerTemplate,
			Rule:     string(v.Code),
			Detail:   v.Detail,
			Severity: Error,
			Value:    v.Value,
		})
	}
	return issues
}

// primitiveViolations returns what pc.Validate(primitiveInput(rmValue))
// returns, pc being the primitive constraint of the node rmValue is bound
// to. A code phrase constraint, a code reference's included, a quantity
// constraint and an ordinal constraint check a value [primitiveInput] reads
// as their structured input with their typed check instead
// ([constraints.CodePhrase.ValidateCode],
// [constraints.DvQuantity.ValidateQuantity],
// [constraints.CDvOrdinal.ValidateOrdinal]), which returns what Validate
// returns for the same value and does not box the input into an any.
func primitiveViolations(pc constraints.PrimitiveConstraint, rmValue any) []constraints.Violation {
	switch c := pc.(type) {
	case constraints.CodePhrase:
		if ref, ok := codedTermOf(rmValue); ok {
			return c.ValidateCode(ref)
		}
	case constraints.CodeReference:
		if ref, ok := codedTermOf(rmValue); ok {
			return c.ValidateCode(ref)
		}
	case constraints.DvQuantity:
		if q, ok := quantityOf(rmValue); ok {
			return c.ValidateQuantity(q)
		}
	case constraints.CDvOrdinal:
		if s, ok := ordinalOf(rmValue); ok {
			return c.ValidateOrdinal(s)
		}
	}
	return pc.Validate(primitiveInput(rmValue))
}

// primitiveInput converts an RM value into the Go value the typed
// primitive validator expects. Handles six layers:
//
//   - rm.DataValue concretes (DvQuantity, DvCodedText, DvText, …)
//     via dataValueInput — REQ-103 primitive types that bind to
//     ELEMENT.value.
//   - rm.CodePhrase directly (e.g. category/defining_code) — bind
//     to constraints.CodedTermRef, as [codedTermOf] reads it.
//   - an optional primitive the RM holds by pointer (an *rm.Integer
//     precision, an *rm.Real accuracy, a *bool accuracy_is_percent):
//     the value it points to, read as that value is
//     ([rmbind.PrimitiveValue]).
//   - an optional String the RM holds by pointer (a *string
//     formatting): the text it points to, or the empty string when it
//     is not set. [rmbind.PrimitiveValue] leaves a *string as it is;
//     the *string case below reads it.
//   - a Character (an rm.Character, TERM_MAPPING.match): the one-character
//     string it is, which a C_STRING judges, the only constraint AOM 1.4
//     has for it.
//   - everything else: pass through unchanged. The typed primitive
//     validator returns CodeWrongType when the input shape does not
//     fit; that is a contract failure on the caller side, not a
//     constraint failure.
func primitiveInput(rmValue any) any {
	if dv, ok := rmValue.(rm.DataValue); ok {
		if input, ok := dataValueInput(dv); ok {
			return input
		}
		return dv
	}
	if ref, ok := codedTermOf(rmValue); ok {
		return ref
	}
	value := rmbind.PrimitiveValue(rmValue)
	switch v := value.(type) {
	case *string:
		// An optional String attribute: validate the text, not the pointer.
		if v == nil {
			return ""
		}
		return *v
	case rm.Character:
		return string(v)
	case rm.Integer:
		return int64(v)
	case rm.Integer64:
		// DV_COUNT.magnitude: a C_INTEGER constraint reads a bare int64,
		// and the constraints package cannot name the RM type.
		return int64(v)
	case rm.Real:
		// Normalise the named float64 to a bare float64 so a C_REAL
		// constraint validates it instead of rejecting it as
		// wrong_type (REQ-102: REAL on DV_QUANTITY.magnitude).
		return float64(v)
	}
	return value
}

// templateRequires reports whether the template itself requires the
// compiled attribute, single-valued or multi-valued (a list or a Hash): its
// OPT existence interval has a bounded lower bound of 1 or more. On a
// multi-valued attribute that existence asks for the container alone, so an
// absent list fails it whatever its counts ask, and a present one meets it
// unless the template asks for a member too ([templateAsksForMember]). The
// mandatory bit the compile carries from the lookup it was given
// ([tcimpl.CompiledAttribute.Required]) is not the template's requirement
// and is not read: the RM rules read the pinned Reference Model, from the
// value's class.
func templateRequires(attr *tcimpl.CompiledAttribute) bool {
	return tcimpl.LowerAtLeastOne(attr.Existence())
}

// templateAsksForMember reports whether a present multi-valued attribute
// attr that holds no item fails the existence the template requires it by
// ([templateRequires]): the template also asks it for a member, by its
// cardinality or the occurrences of a child it allows
// ([tcimpl.AsksForMember]), or an RM rule makes the list, once present, hold
// a member (rmAsks, [classRules.asksForMember]), so the container the
// existence asks for cannot exist without one.
func templateAsksForMember(attr *tcimpl.CompiledAttribute, rmAsks bool) bool {
	return templateRequires(attr) && (rmAsks || tcimpl.AsksForMember(attr))
}

// isProhibited reports whether the OPT prohibits the compiled attribute:
// its existence interval has a bounded upper bound of 0, or it declares at
// least one child and allows none of them ([allowedChildren]). An attribute
// with no child is open, not prohibited. The compile decides it once per
// attribute ([tcimpl.Prohibited]).
func isProhibited(attr *tcimpl.CompiledAttribute) bool {
	return tcimpl.Prohibited(attr)
}

// allowedChildren returns the children of attr the OPT allows, in OPT
// order: those whose occurrences upper bound is unbounded, or bounded above
// 0, or that state none. The compile resolves them once per attribute
// ([tcimpl.AllowedChildNodes]); the caller must not change the slice.
func allowedChildren(attr *tcimpl.CompiledAttribute) []*tcimpl.CompiledNode {
	return tcimpl.AllowedChildNodes(attr)
}

// prohibitedIssue returns the issue that reports the attribute attr, which
// the OPT prohibits, as present on parentRM, at attrPath. The caller then
// leaves the attribute: the walk checks nothing more on it and does not
// descend into it. The Detail names the attribute, the parent's RM type and
// how the template prohibits it, never the value.
func prohibitedIssue(attr *tcimpl.CompiledAttribute, parentRM any, attrPath issuePath) Issue {
	how := "it allows none of the attribute's children"
	if e := attr.Existence(); e != nil && !e.UpperUnbounded() && e.Upper() == 0 {
		how = "existence " + formatInterval(e)
	}
	return Issue{
		Path:     attrPath.String(),
		Code:     "prohibited",
		Layer:    LayerTemplate,
		Rule:     ruleExistence,
		Detail:   fmt.Sprintf("attribute %q is present on %s, but the template prohibits it (%s)", attr.Name(), describeRMType(parentRM), how),
		Severity: Error,
	}
}

// outOfMultiplicityInterval reports whether `count` falls outside the
// closed interval encoded in `m`. Honours the unbounded flags.
func outOfMultiplicityInterval(count int, m *template.Multiplicity) bool {
	if !m.LowerUnbounded() && count < m.Lower() {
		return true
	}
	if !m.UpperUnbounded() && count > m.Upper() {
		return true
	}
	return false
}

// formatInterval renders a Multiplicity for inclusion in human-
// readable Issue.Detail strings.
func formatInterval(m *template.Multiplicity) string {
	lo := strconv.Itoa(m.Lower())
	if m.LowerUnbounded() {
		lo = "*"
	}
	hi := strconv.Itoa(m.Upper())
	if m.UpperUnbounded() {
		hi = "*"
	}
	return "[" + lo + ".." + hi + "]"
}

// bindsByNodeID reports whether an item of the multi-valued attribute
// attrName, on a node of type parentRMType, is bound by its
// archetype_node_id. It holds for every LOCATABLE, a typed-nil one
// included. A nil item has no type of its own, so it follows the
// attribute's declared item type: node id where that type is a
// LOCATABLE (COMPOSITION.content), RM type where it is not
// (ACTOR.languages, FOLDER.items). Every other item carries no
// archetype_node_id and is bound by RM type (REQ-102).
func bindsByNodeID(item any, parentRMType, attrName string) bool {
	if item == nil {
		return declaresLocatableItems(parentRMType, attrName)
	}
	_, isLocatable := item.(rm.Locatable)
	return isLocatable
}

// declaresLocatableItems reports whether the pinned BMM declares the
// items of attrName on parentRMType as LOCATABLE. An attribute or type
// the BMM does not know keeps the node-id path, as before REQ-102 bound
// items by RM type.
func declaresLocatableItems(parentRMType, attrName string) bool {
	itemType, ok := rminfo.Default.AttributeRMType(bmmtype.Class(parentRMType), attrName)
	if !ok {
		return true
	}
	h, ok := rminfo.Default.(rminfo.Hierarchy)
	if !ok {
		return true
	}
	conforms, known := h.ConformsTo(bmmtype.Class(itemType), "LOCATABLE")
	return conforms || !known
}

// isNilItem reports whether item carries no RM value: nil, or a
// typed-nil pointer.
func isNilItem(item any) bool {
	return item == nil || rmaccess.IsTypedNilPointer(item)
}

// matchChildByID appends to dst the OPT children an item that binds by its
// archetype_node_id binds among, and returns the extended slice: the
// non-slot children whose ArchetypeID (for archetype-root pins) or NodeID
// (for at-code pins) matches the item's id, in OPT order; failing any, the
// first slot whose parsed assertions admit the id. Where several non-slot
// children carry the id, as when a template reuses one archetype under
// distinct names, the item's name ranks them ([rankByPinnedName]). It
// serves only items that [bindsByNodeID] accepts. It appends none when no
// child matches, and always for an empty or unreadable id (a typed-nil
// LOCATABLE, a nil under a LOCATABLE attribute); the caller then emits
// slot_fill.
func matchChildByID(dst, children []*tcimpl.CompiledNode, item any) []*tcimpl.CompiledNode {
	id := locatableArchetypeNodeID(item)
	if id == "" {
		return dst
	}
	from := len(dst)
	for _, c := range children {
		if !c.IsSlot() && carriesID(c, id) {
			dst = append(dst, c)
		}
	}
	switch carriers := len(dst) - from; {
	case carriers > 1:
		return rankByPinnedName(dst, from, locatableName(item))
	case carriers == 1:
		return dst
	}
	for _, c := range children {
		if c.IsSlot() && slotFitsArchetypeID(c, id) {
			return append(dst, c)
		}
	}
	return dst
}

// carriesID reports whether the OPT child c pins id: as its archetype id
// (an archetype root) or as its at-code.
func carriesID(c *tcimpl.CompiledNode, id string) bool {
	return (c.ArchetypeID() != "" && c.ArchetypeID() == id) || (c.NodeID() != "" && c.NodeID() == id)
}

// rankByPinnedName keeps, of dst[from:], the non-slot children that carry
// one id, the rank an item named name binds among, in OPT order, and returns
// dst cut to them: those whose pinned name (the template-level node name) is
// name; failing any, those that pin no name; failing any, all of them, where
// the name constraint of the child the item binds to then reports the
// mismatch. The name only ranks the children; no issue path or message
// carries it.
func rankByPinnedName(dst []*tcimpl.CompiledNode, from int, name string) []*tcimpl.CompiledNode {
	pins := func(c *tcimpl.CompiledNode) bool { return name != "" && c.NodeName() == name }
	if slices.ContainsFunc(dst[from:], pins) {
		return keepRank(dst, from, pins)
	}
	if slices.ContainsFunc(dst[from:], pinsNoName) {
		return keepRank(dst, from, pinsNoName)
	}
	return dst
}

// pinsNoName reports whether the OPT child c pins no template-level name.
func pinsNoName(c *tcimpl.CompiledNode) bool { return c.NodeName() == "" }

// keepRank keeps, of dst[from:], the children inRank holds, in order, and
// returns dst cut to them.
func keepRank(dst []*tcimpl.CompiledNode, from int, inRank func(*tcimpl.CompiledNode) bool) []*tcimpl.CompiledNode {
	kept := slices.DeleteFunc(dst[from:], func(c *tcimpl.CompiledNode) bool { return !inRank(c) })
	return dst[:from+len(kept)]
}

// locatableName returns the value of a LOCATABLE item's name, a DV_TEXT
// or a DV_CODED_TEXT, read as the walk reads the name it checks against
// the template, or "" when the item has none.
func locatableName(item any) string {
	v, ok := rmaccess.Single(item, "name")
	if !ok {
		return ""
	}
	like, ok := v.(rm.DVTextLike)
	if !ok {
		return ""
	}
	text, ok := rm.AsDVText(like)
	if !ok {
		return ""
	}
	return text.Value
}

// matchChildByRMType appends to dst the non-slot children an item that
// carries no archetype_node_id (REQ-102) binds among, and returns the
// extended slice: those of the first of the three tiers a single-valued
// attribute uses that admits the item's RM type ([rmbind.Tier]), in OPT
// order; a slot child is skipped in every tier. A nil or typed-nil item has
// no value to bind, so no child takes it, not even an untyped one. It
// appends none when no child admits the item.
func matchChildByRMType(dst, children []*tcimpl.CompiledNode, item any) []*tcimpl.CompiledNode {
	if isNilItem(item) {
		return dst
	}
	return rmbind.Tier(dst, children, item, nonSlot)
}

// unboundItemIssue reports an item of a multi-valued attribute that
// no OPT child binds, at the item's own path. An item that binds by
// node id is a slot_fill. An item without an archetype_node_id is
// never a slot_fill (REQ-102): it is an rm_type_mismatch when the
// attribute has one child and an alternative_mismatch when it has
// more, as on a single-valued attribute. The Detail names the item's
// RM type and the children's, never a value; a nil or typed-nil item
// has no RM type to name, so its Detail says it is a nil item.
func unboundItemIssue(
	attr *tcimpl.CompiledAttribute,
	children []*tcimpl.CompiledNode,
	item any,
	byNodeID bool,
	itemPath issuePath,
) Issue {
	if byNodeID {
		return Issue{
			Path:     itemPath.String(),
			Code:     "slot_fill",
			Layer:    LayerTemplate,
			Rule:     ruleSlot,
			Detail:   fmt.Sprintf("RM item %s does not match any OPT child of %q (archetype/at-code mismatch)", describeLocatableID(item), attr.Name()),
			Severity: Error,
		}
	}
	code := "alternative_mismatch"
	if len(children) == 1 {
		code = "rm_type_mismatch"
	}
	var detail string
	switch {
	case isNilItem(item):
		detail = fmt.Sprintf("nil item under %q has no RM value for an OPT child to bind", attr.Name())
	case len(children) == 1:
		detail = fmt.Sprintf("RM value of type %s under %q does not satisfy template RM type %s", describeRMType(item), attr.Name(), children[0].RMTypeName())
	default:
		detail = fmt.Sprintf("RM value of type %s under %q matches none of the OPT alternatives %s", describeRMType(item), attr.Name(), formatAllowedTypes(children))
	}
	return Issue{
		Path:     itemPath.String(),
		Code:     code,
		Layer:    LayerTemplate,
		Rule:     ruleType,
		Detail:   detail,
		Severity: Error,
	}
}

// slotFitsArchetypeID checks whether archetypeID satisfies the
// slot's REQ-103 include / exclude rules, including the RM-type-
// prefix fallback when no includes were parsed.
func slotFitsArchetypeID(slot *tcimpl.CompiledNode, archetypeID string) bool {
	return slot.AllowsArchetypeID(archetypeID)
}

// locatableArchetypeNodeID extracts archetype_node_id from any RM
// LOCATABLE value. Returns "" for non-LOCATABLE values (DataValue
// subtypes, PartyProxy, EventContext). Thin wrapper over
// [rmTypeInfo], which reads the generated identity surface (ADR 0013).
func locatableArchetypeNodeID(v any) string {
	_, id, _ := rmTypeInfo(v)
	return id
}

// describeLocatableID renders an RM item identity for diagnostic
// messages. Falls back to the Go type when the value carries no
// archetype_node_id (e.g. DataValue subtypes).
func describeLocatableID(v any) string {
	if id := locatableArchetypeNodeID(v); id != "" {
		return fmt.Sprintf("%s[%s]", describeRMType(v), id)
	}
	return describeRMType(v)
}

// checkIdentity reports node_id_mismatch / archetype_id_mismatch when the
// RM's archetype_node_id disagrees with the OPT-pinned id at this node,
// unless the call leaves it out past its cap ([findings.omits]).
// Archetype-root nodes compare against ArchetypeID(); inner nodes
// (at-code-pinned) compare against NodeID().
func (f *findings) checkIdentity(opt *tcimpl.CompiledNode, rmValue any, path issuePath) {
	if opt.IsSlot() {
		// Slot fit is by the parsed REQ-103 archetype-id assertion
		// grammar (RM-type-prefix fallback when no includes parsed).
		// The slot's NodeID is the OPT's own at-code for the slot
		// point — it
		// is not expected to match the filling archetype's
		// archetype_node_id, so a direct identity check here would
		// false-positive on every legitimate slot fill.
		return
	}
	id := locatableArchetypeNodeID(rmValue)
	if id == "" {
		return
	}
	if want := opt.ArchetypeID(); want != "" {
		if id == want || f.omits(LayerTemplate) {
			return
		}
		f.emit(Issue{
			Path:     path.join("/archetype_node_id"),
			Code:     "archetype_id_mismatch",
			Layer:    LayerTemplate,
			Rule:     ruleIdentity,
			Detail:   fmt.Sprintf("archetype_node_id %q does not match template archetype id %q at %s", id, want, path.String()),
			Severity: Error,
		})
		return
	}
	if want := opt.NodeID(); want != "" && id != want && !f.omits(LayerTemplate) {
		f.emit(Issue{
			Path:     path.join("/archetype_node_id"),
			Code:     "node_id_mismatch",
			Layer:    LayerTemplate,
			Rule:     ruleIdentity,
			Detail:   fmt.Sprintf("archetype_node_id %q does not match template node_id %q at %s", id, want, path.String()),
			Severity: Error,
		})
	}
}

// checkRMType reports rm_type_mismatch when the concrete RM type does not
// conform to the compiled OPT node's RMTypeName, unless the call leaves it
// out past its cap ([findings.omits]). Conformance is the pinned BMM's class
// hierarchy, as the compile recorded it for the node
// ([rmbind.ConformsToNode]), for an abstract and a concrete ancestor alike: a node
// declared as ITEM_STRUCTURE admits ITEM_TREE, one declared as DV_TEXT
// admits DV_CODED_TEXT.
func (f *findings) checkRMType(opt *tcimpl.CompiledNode, rmValue any, path issuePath) {
	want := opt.RMTypeName()
	if want == "" {
		return
	}
	got := describeRMType(rmValue)
	if got == want {
		return
	}
	if rmbind.ConformsToNode(opt, got) || intervalRMTypeMatches(got, want, rmValue) || f.omits(LayerTemplate) {
		return
	}
	at := path.String()
	f.emit(Issue{
		Path:     at,
		Code:     "rm_type_mismatch",
		Layer:    LayerTemplate,
		Rule:     ruleType,
		Detail:   fmt.Sprintf("RM type %s does not satisfy template RM type %s at %s", got, want, at),
		Severity: Error,
	})
}

// intervalRMTypeMatches reports whether a concrete interval RM type
// name satisfies an OPT-declared generic interval type (REQ-052 / REQ-102).
//
// REQ-052 sub-gap B: a DV_INTERVAL<T> value that has been through a
// canonical-JSON round-trip re-decodes as the bare DVInterval[DVOrdered]
// (typereg has a single "DV_INTERVAL" registration), so describeRMType
// reports "DV_INTERVAL" and the OPT's "DV_INTERVAL<DV_QUANTITY>" would
// spuriously fail. The wire form and the bounds are correct, so when the
// declared type is a parameterised interval and the value collapsed to a
// bare one, decide conformance from the bounds' runtime types via `val`
// ([rmbind.IntervalConformsTo]).
func intervalRMTypeMatches(got, want string, val any) bool {
	if got == want {
		return true
	}
	if _, gotTyped := rmbind.TypedIntervalBound(got); want == "DV_INTERVAL" && gotTyped {
		return true
	}
	return rmbind.IntervalConformsTo(got, want, val)
}
