package simplified

// REQ-053 — FLAT encode: project an *rm.Composition into the FLAT map by
// walking the Web Template tree and resolving each node's value against the
// composition via openehr/rm/rmpath. The Web Template already carries the
// level-removed id-chain (FLAT path) and each node's canonical aqlPath, so
// the walk needs no separate flattening engine.

import (
	"bytes"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/rm/rmpath"
	"github.com/cadasto/openehr-sdk-go/openehr/rm/typereg"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/canjson"
	"github.com/cadasto/openehr-sdk-go/openehr/template/webtemplate"
	"github.com/cadasto/openehr-sdk-go/openehr/terminology"
)

// MarshalFlat encodes comp as FLAT JSON using wt.
func MarshalFlat(comp *rm.Composition, wt *webtemplate.WebTemplate) ([]byte, error) {
	m, err := encodeFlat(comp, wt)
	if err != nil {
		return nil, err
	}
	return marshalSized(m)
}

// marshalSized returns json.Marshal(v) for v built of maps, lists and
// scalars, written into a buffer sized for v up front rather than one grown by
// doubling as the document is written.
func marshalSized(v any) ([]byte, error) {
	var buf bytes.Buffer
	// A quarter more than the document needs: the encoder grows a buffer
	// with less than that free once it has written the whole value.
	n := jsonSizeHint(v)
	buf.Grow(n + n/4)
	// The v1 options make this json.Marshal byte for byte.
	if err := jsonv2.MarshalWrite(&buf, v, json.DefaultOptionsV1()); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// jsonSizeHint estimates the size of v's JSON form. An escaped character or a
// value of another type can make it short, in which case the buffer grows.
func jsonSizeHint(v any) int {
	switch v := v.(type) {
	case map[string]any:
		n := 2 // the braces
		for k, e := range v {
			n += len(k) + 4 + jsonSizeHint(e) // quotes, colon and comma
		}
		return n
	case []any:
		n := 2 // the brackets
		for _, e := range v {
			n += jsonSizeHint(e) + 1 // and a comma
		}
		return n
	case string:
		return len(v) + 2
	case json.Number:
		return len(v)
	case bool:
		return 5
	case nil:
		return 4
	}
	return 24
}

// encodeFlat builds the FLAT path->value map. The root COMPOSITION is the
// resolution root; its FLAT path is the tree id.
func encodeFlat(comp *rm.Composition, wt *webtemplate.WebTemplate) (map[string]any, error) {
	if wt == nil || wt.Tree == nil {
		return nil, ErrNoTemplate
	}
	if comp == nil {
		return nil, ErrNilComposition
	}
	out := make(map[string]any)
	root := wt.Tree
	if err := emitContext(out, comp, root.ID); err != nil {
		return nil, err
	}
	// Reused siblings (REQ-111) that pinned names tell apart resolve by those
	// names. Where every sibling pins one, an item carrying none of them is
	// refused first, since no sibling would claim it. Siblings nothing tells
	// apart are refused in emitNode once data resolves at them.
	sib := reusedSiblingsOf(wt)
	if err := sib.refuseUnclaimedItems(comp); err != nil {
		return nil, err
	}
	for _, ch := range root.Children {
		if err := emitNode(out, ch, root.ID, comp, sib.nodePath(root), sib); err != nil {
			return nil, err
		}
	}
	// REQ-140 — the root COMPOSITION's own underscore attributes (it is a
	// LOCATABLE the node walk never visits, because the walk starts at its
	// children), its own name, and the EVENT_CONTEXT optionals: the facility
	// its name alone does not hold and the participations under the real
	// `context` segment, the rest in ctx/ (ADR 0015 decision 6). The context prefix is spelled here rather than taken
	// from a Web Template node because those attributes are RM-optional and a
	// template need not constrain `context` at all — decode resolves the same
	// prefix the same way (rmattrOwnerAt).
	if err := rmattrEncode(comp, root.ID, out); err != nil {
		return nil, err
	}
	if err := compositionNameRMAttr(out, root.ID, comp.Name, impliedCompositionName(wt)); err != nil {
		return nil, err
	}
	if err := rmattrEncode(comp.Context, root.ID+"/context", out); err != nil {
		return nil, err
	}
	return out, nil
}

// emitContext writes composition-level metadata under the ctx/ prefix (REQ-053):
// the mandatory language and territory code strings, the composer, the context
// start time, and the context setting (ctx/setting|code + |value — the sixth
// respelled field; ADR 0015's left-open emission gap, closed 2026-08-05). The
// other EVENT_CONTEXT optionals are written by [eventContextRMAttrs], and no
// ctx/ short form is written for a workflow id (deviations.md). (category is
// not a ctx/ field at all: it is a template-constrained leaf and rides its
// own Web Template path.)
//
// The composer is the one field the ctx/ short forms carry only in part:
// [emitComposer] writes it there when one of them carries it whole, and at its
// real path below rootID otherwise. A setting the ctx/setting pair cannot
// carry is refused rather than omitted (emitContextSetting).
func emitContext(out map[string]any, comp *rm.Composition, rootID string) error {
	if comp.Language.CodeString != "" {
		out["ctx/language"] = comp.Language.CodeString
	}
	if comp.Territory.CodeString != "" {
		out["ctx/territory"] = comp.Territory.CodeString
	}
	if err := emitComposer(out, comp.Composer, rootID); err != nil {
		return err
	}
	if comp.Context != nil {
		if comp.Context.StartTime.Value != "" {
			out["ctx/time"] = comp.Context.StartTime.Value
		}
		if err := emitContextSetting(out, comp.Context.Setting); err != nil {
			return err
		}
	}
	return nil
}

// emitComposer writes the composition's composer (REQ-053, ADR 0015), so that
// one body spells it one way.
//
// A composer one ctx/ short form carries whole is written in that form, as it
// always was: a PARTY_SELF with no external_ref as `ctx/composer_self: true`,
// and a PARTY_IDENTIFIED with a name and nothing else as `ctx/composer_name`.
// Every other composer is written whole at its real path `<root>/composer`, in
// the party grammar every other party position uses ([partyRMAttr]), and no
// ctx/ composer key is written for it: a PARTY_IDENTIFIED carrying a reference
// or identifiers (its name, if any, as `<root>/composer|name`), a
// PARTY_RELATED, and a PARTY_SELF carrying an external_ref, written as
// `<root>/composer_self: true` beside the reference's keys. The reference's
// `|type` is written only when it is not PARTY ([partyRefToFlat]).
//
// A PARTY_IDENTIFIED with an empty name, or with no name, external_ref or
// identifiers, is refused rather than written: the RM forbids both (the
// invariants `Name_valid` and `Basic_validity`), and written as nothing it
// would read back as PARTY_SELF ([partyIdentifiedToFlat]).
func emitComposer(out map[string]any, c rm.PartyProxy, rootID string) error {
	if c == nil || rm.IsTypedNil(c) {
		// Absent composer: nothing to represent, nothing substituted.
		return nil
	}
	path := rootID + "/" + composerSeg
	if self, ok := as[rm.PartySelf](c); ok {
		if self.ExternalRef == nil {
			out["ctx/composer_self"] = true
			return nil
		}
		out[rootID+"/composer_self"] = true
		return partyRefToFlat(out, path, *self.ExternalRef)
	}
	if identified, ok := as[rm.PartyIdentified](c); ok &&
		identified.Name != nil && *identified.Name != "" &&
		identified.ExternalRef == nil && len(identified.Identifiers) == 0 {
		out["ctx/composer_name"] = *identified.Name
		return nil
	}
	if _, related := as[rm.PartyRelated](c); !related {
		if _, identified := as[rm.PartyIdentified](c); !identified {
			return fmt.Errorf("%w: composer %T is not a party this codec spells; the composer is a PARTY_IDENTIFIED, a PARTY_RELATED or a PARTY_SELF",
				ErrUnsupportedDatatype, c)
		}
	}
	return partyRMAttr(out, path, c)
}

// emitContextSetting writes EVENT_CONTEXT.setting as ctx/setting|code +
// ctx/setting|value (REQ-053, amended 2026-08-05). The pair carries exactly an
// openehr-coded code+value — the terminology is implied, not written — so a
// populated setting outside that shape is ErrUnsupportedDatatype naming
// ctx/setting rather than an omission: omitting it would let a WithTemplate
// decode substitute the 238|other care default silently (the same stance as
// [emitComposer] takes on a composer it cannot write). That refuses a non-openehr terminology
// (including an empty one — rebuilding it as openehr would re-terminologise
// the value), extras beyond code+value (mappings, formatting, a preferred
// term, …), and a value carried without a defining code.
//
// The all-zero value writes nothing: setting is a non-pointer DV_CODED_TEXT on
// EVENT_CONTEXT, so "unset" and "zero" coincide (the CODE_PHRASE all-zero
// precedent) — an unconditional emit would put blank setting keys on every
// composition decoded through the ctx/ forms.
func emitContextSetting(out map[string]any, s rm.DVCodedText) error {
	extras := len(s.Mappings) > 0 || s.Formatting != nil || s.Hyperlink != nil ||
		s.Language != nil || s.Encoding != nil || s.DefiningCode.PreferredTerm != nil
	if s.DefiningCode.CodeString == "" {
		if s.Value == "" && !extras && s.DefiningCode.TerminologyID.Value == "" {
			return nil // all-zero: absent, nothing substituted
		}
		return fmt.Errorf("%w: ctx/setting requires a coded value, but EVENT_CONTEXT.setting carries a value with no defining code", ErrUnsupportedDatatype)
	}
	if s.DefiningCode.TerminologyID.Value != terminology.ID {
		return fmt.Errorf("%w: ctx/setting implies the openehr terminology, but EVENT_CONTEXT.setting is not coded in it", ErrUnsupportedDatatype)
	}
	if extras {
		return fmt.Errorf("%w: ctx/setting carries only code and value, but EVENT_CONTEXT.setting has extras (mappings, formatting, a preferred term, …)", ErrUnsupportedDatatype)
	}
	// A code with no rubric is refused rather than emitted with an empty
	// |value: parseCtx refuses that pair on the way back in, so emitting it
	// would produce a body this codec's own decode rejects. DV_TEXT.value is
	// RM-mandatory anyway, so the value is a defect at the source — the mirror
	// of the decode-side rule, and the same stance as value-without-code above.
	if s.Value == "" {
		return fmt.Errorf("%w: ctx/setting requires the code's rubric, but EVENT_CONTEXT.setting carries a code with an empty value", ErrUnsupportedDatatype)
	}
	out["ctx/setting|code"] = s.DefiningCode.CodeString
	out["ctx/setting|value"] = s.Value
	return nil
}

// ctxOnlyLeafPaths are the canonical paths of the composition-level metadata
// leaves [emitContext] writes. [emitNode] skips them: writing one again from
// the node walk would spell a single value under two keys. Four of them are
// ctx/-only (ADR 0015; decode still accepts both spellings — see
// metadataAliases). The composer is written by [emitComposer], in its ctx/
// short form or at its real path (ADR 0015), whether or not the Web Template
// carries a composer node, so the node walk never writes it either.
//
// The rule is asserted here rather than left to fall out of a gap elsewhere.
// Three of the five are unreachable today because `rmpath` deliberately does
// not resolve them, and `composer` was unreachable because [leafToFlat] mapped
// no PARTY_PROXY — until REQ-140's party grammar gave it one. "The codec cannot
// write it" is not a spelling decision; this table is.
var ctxOnlyLeafPaths = map[string]bool{
	"/language":           true,
	"/territory":          true,
	"/composer":           true,
	"/context/start_time": true,
	"/context/setting":    true,
}

// emitNode resolves node against resolveRoot (whose resolution path is
// resolveRootAql) and writes FLAT entries under flatPrefix. A repeating node
// enumerates its instances and stamps a zero-based :index; a container
// recurses into its children; a value leaf maps its datatype to suffix keys.
// Absent optional nodes resolve to nothing and are silently skipped.
//
// sib says which reused siblings (REQ-111) their pinned names tell apart: a
// node is resolved by its resolution path, which keeps exactly those names.
// For siblings that nothing tells apart, the same RM instance answers to
// *every* sibling — with data present, one sibling's values would be emitted
// under all sibling ids, silently misattributed. emitNode refuses those
// instead; such a node that resolves to nothing is still skipped like any
// absent optional, so compositions that do not touch them keep encoding.
func emitNode(out map[string]any, node *webtemplate.Node, flatPrefix string, resolveRoot rm.Locatable, resolveRootAql string, sib *reusedSiblings) error {
	rmType := nodeRMType(node)
	isContainer := len(node.Children) > 0
	// A value leaf normally carries input descriptors, but the Web Template emits
	// none for some datatypes (DV_URI, DV_MULTIMEDIA, DV_PARSABLE, the in-context
	// CODE_PHRASE pair, …); any childless node of a value leaf type is still a
	// value leaf and must be emitted (bare/suffixed or |raw), not dropped.
	isLeaf := !isContainer && (len(node.Inputs) > 0 || isValueLeafType(rmType))
	// Resolution against the RM instance keys on archetype_node_id, so a
	// REQ-111 name predicate the Web Template carries is dropped here, except
	// where it tells reused siblings apart. rmpath honours a `node,'name'`
	// predicate, which filters instances by their runtime LOCATABLE.name. For
	// a node alone at its bare path that is an over-constraint: the template
	// pins the name a node is *modelled* with, while encoding must emit
	// whatever instance sits at that node id, and keeping it would silently
	// drop values whose stored name differs. For reused siblings the name is
	// the only thing that tells which instance is whose: a sibling that pins
	// none takes every instance the others' names leave (sc.itemsAt), and where
	// each pins one, an instance carrying none of their names is refused before
	// the walk (refuseUnclaimedItems).
	relPath := strings.TrimPrefix(sib.nodePath(node), resolveRootAql)
	sc := scope{root: resolveRoot, path: resolveRootAql, sib: sib}
	if !isContainer && !isLeaf {
		// A childless node carrying no value inputs and no RM type this codec
		// spells: nothing to write, unless the composition holds a value there.
		return refuseUnspelledNode(flatPrefix+"/"+node.ID, rmType, sc, relPath)
	}
	if isLeaf && ctxOnlyLeafPaths[bareAQLPath(node.AQLPath)] {
		return nil
	}
	if isLeaf && rmType == stringLeafType {
		// An RM String attribute is single-valued, so the leaf takes no :index.
		return emitStringLeaf(out, flatPrefix+"/"+node.ID, sc, relPath)
	}

	if node.Max != 1 {
		// A repeatable collapsed leaf is walked from its ELEMENT owners, not
		// from their values (REQ-140). Resolving `…/value` across instances
		// loses which ELEMENT each value came from, so the underscore
		// attributes would be read off the *unindexed* owner path — which
		// matches every instance at once (ErrPathAmbiguous, failing the whole
		// document) and, were it unique, would stamp one instance's attributes
		// onto every :index. It also misses an ELEMENT carrying only a
		// `_null_flavour`, which has no value to resolve at all.
		if !isContainer {
			owners, err := repeatingLeafOwners(sc, relPath)
			if err != nil {
				return err
			}
			if len(owners) > 0 {
				return emitRepeatingLeafOwners(out, node, flatPrefix, owners, sib)
			}
		}
		vals, err := sc.itemsAt(relPath)
		if err != nil {
			return skipNotFound(err, relPath)
		}
		if len(vals) > 0 {
			if err := refuseReusedSibling(node, sib); err != nil {
				return err
			}
		}
		// The :index counts emitted instances, not RM list positions: an
		// instance whose subtree contributes no FLAT keys is omitted without
		// consuming an index. Stamping by list position would leave a sparse
		// sequence (":0",":2") that the decoder rejects as phantom gap-fill,
		// breaking the round-trip on valid compositions (see deviations.md).
		idx := 0
		for _, v := range vals {
			sub := make(map[string]any)
			if err := emitValue(sub, node, flatPrefix+"/"+node.ID+":"+strconv.Itoa(idx), v, isContainer, resolveRoot, resolveRootAql, sib); err != nil {
				return err
			}
			if len(sub) == 0 {
				continue
			}
			maps.Copy(out, sub)
			idx++
		}
		return nil
	}
	v, err := sc.itemAt(relPath)
	if err != nil {
		if !errors.Is(err, rmpath.ErrPathNotFound) {
			return fmt.Errorf("simplified: resolve %q: %w", relPath, err)
		}
		// An absent leaf *value* does not mean an absent owner: a collapsed ELEMENT
		// whose `value` is Void carries a `_null_flavour` in its place (REQ-140), and
		// that is precisely the shape the value resolution cannot see. Every other
		// absent optional still writes nothing, because the owner walk below finds no
		// ELEMENT (or no attributes on it) either.
		if isContainer {
			return nil
		}
		sub := make(map[string]any)
		if err := emitLeafOwnerRMAttrs(sub, node, flatPrefix+"/"+node.ID, resolveRoot, resolveRootAql, sib); err != nil {
			return err
		}
		if len(sub) == 0 {
			return nil
		}
		if err := refuseReusedSibling(node, sib); err != nil {
			return err
		}
		maps.Copy(out, sub)
		return nil
	}
	if err := refuseReusedSibling(node, sib); err != nil {
		return err
	}
	return emitValue(out, node, flatPrefix+"/"+node.ID, v, isContainer, resolveRoot, resolveRootAql, sib)
}

// refuseUnspelledNode is the encode backstop for a childless Web Template node
// the codec cannot classify: no children, no input descriptors, and an RM type
// that is no value leaf (a container the template left empty, a type the codec
// does not map, a malformed type name). Such a node has no FLAT spelling, so a
// value the composition holds there would be lost without a word — REQ-140
// forbids that, and the node is refused with ErrUnsupportedDatatype naming its
// FLAT path and RM type, never the value. With nothing at the node, it is
// skipped like any absent optional; so is the zero value rmpath hands back for
// an attribute held by value that the composition never set ([isZeroRMValue]).
//
// The backstop sees only what rmpath resolves. It is honest because rmpath
// resolves every node the Web Template builder emits, which
// webtemplate.TestWebTemplatePathsResolveViaRmpath enforces for every vendored
// OPT.
func refuseUnspelledNode(flatPath, rmType string, sc scope, relPath string) error {
	vals, err := sc.itemsAt(relPath)
	if err != nil {
		return skipNotFound(err, relPath)
	}
	for _, v := range vals {
		if v != nil && !rm.IsTypedNil(v) && !isZeroRMValue(v) {
			return fmt.Errorf("%w: %q is a childless Web Template node typed %q, which has no FLAT spelling, and the composition carries a value there",
				ErrUnsupportedDatatype, flatPath, rmType)
		}
	}
	return nil
}

// isZeroRMValue reports whether v is the zero value of its RM type: what
// rmpath hands back for an attribute held by value (ENTRY language, ACTION
// ism_transition, EVENT time, …) that the composition never set. It is the
// reading the codec already gives an empty CODE_PHRASE, an all-zero ctx/setting
// and an empty STRING. Reflection-free: the zero value comes from typereg, and
// the two are compared in canonical JSON. A value it cannot judge counts as
// set, so the backstop errs towards refusing.
func isZeroRMValue(v any) bool {
	if s, ok := v.(string); ok {
		return s == ""
	}
	name, ok := rm.RMTypeName(v)
	if !ok {
		return false
	}
	ctor, ok := typereg.Default.Lookup(name)
	if !ok {
		return false
	}
	got, err := canjson.Marshal(v)
	if err != nil {
		return false
	}
	zero, err := canjson.Marshal(ctor())
	if err != nil {
		return false
	}
	return bytes.Equal(got, zero)
}

// refuseReusedSibling fails encoding when node is one of several reused
// siblings that no pinned name tells apart (they share its resolution path)
// and data resolved at it: the instance cannot be attributed to this sibling
// id versus the others, so emitting would alias one sibling's data under
// every sibling's FLAT id. The wrapped sentinel is rmpath.ErrPathAmbiguous —
// the ambiguity is real, it just lives across template nodes rather than
// across RM instances.
func refuseReusedSibling(node *webtemplate.Node, sib *reusedSiblings) error {
	if !sib.isShared(node) {
		return nil
	}
	return fmt.Errorf("simplified: FLAT id %q is one of several reused siblings sharing the path %q — not yet encodable (see deviations.md): %w", node.ID, sib.nodePath(node), rmpath.ErrPathAmbiguous)
}

// scope is an RM instance encode resolves Web Template nodes against: root,
// the resolution path of the node it stands for ([reusedSiblings]), and the
// template's reused siblings, which say how to resolve a path below it.
type scope struct {
	root rm.Locatable
	path string
	sib  *reusedSiblings
}

// itemsAt resolves rel, a resolution path relative to the scope's root, as
// [rmpath.ItemsAtPath] does ([reusedSiblings.itemsAt]).
func (sc scope) itemsAt(rel string) ([]any, error) {
	return sc.sib.itemsAt(sc.root, sc.path, rel)
}

// itemAt resolves rel, a resolution path relative to the scope's root, as
// [itemAtPath] does ([reusedSiblings.itemAt]).
func (sc scope) itemAt(rel string) (any, error) {
	return sc.sib.itemAt(sc.root, sc.path, rel)
}

// itemAtPath is [rmpath.ItemAtPath] for the encoder, which reads a path that
// resolves to nothing as an absent optional node, never as a fault: such a
// path comes back as [rmpath.ErrPathNotFound] itself, without the error
// ItemAtPath builds to name the path, since no caller passes it on. Every
// other result is ItemAtPath's.
func itemAtPath(root rm.Locatable, path string) (any, error) {
	items, err := rmpath.ItemsAtPath(root, path)
	switch {
	case err != nil:
		return nil, err
	case len(items) == 1:
		return items[0], nil
	case len(items) == 0:
		return nil, rmpath.ErrPathNotFound
	}
	// The path is ambiguous, which ItemAtPath reports in its own words.
	return rmpath.ItemAtPath(root, path)
}

// skipNotFound treats an absent optional node (ErrPathNotFound) as a no-op,
// but surfaces real faults — a malformed path (ErrPathSyntax) or a Max==1
// node that resolves to multiple items (ErrPathAmbiguous) — rather than
// silently dropping data.
func skipNotFound(err error, relPath string) error {
	if errors.Is(err, rmpath.ErrPathNotFound) {
		return nil
	}
	return fmt.Errorf("simplified: resolve %q: %w", relPath, err)
}

// emitValue recurses into a container instance or maps a leaf value. An
// ELEMENT with value types is the one container whose children are not walked
// one by one ([emitElementValue]).
// ancestorRoot/ancestorAql are the enclosing Locatable resolution root against
// which node was resolved; they carry through when a container is not itself
// Locatable (e.g. EVENT_CONTEXT), so its children resolve from that ancestor by
// their full relative paths rather than being dropped.
func emitValue(out map[string]any, node *webtemplate.Node, flatPath string, v any, isContainer bool, ancestorRoot rm.Locatable, ancestorAql string, sib *reusedSiblings) error {
	if isContainer && hasValueTypes(node) {
		// An ELEMENT with a child per value type writes its value under one
		// child alone, which every child's path would otherwise resolve.
		if el, ok := as[rm.Element](v); ok {
			return emitElementValue(out, node, flatPath, v, el)
		}
	}
	if isContainer {
		root, rootAql := ancestorRoot, ancestorAql
		loc, isLocatable := v.(rm.Locatable)
		if isLocatable {
			// A Locatable container becomes the new resolution root for its
			// children (each repeatable instance is resolved independently).
			root, rootAql = loc, sib.nodePath(node)
		}
		inContextIsm := hasInContextIsmTransition(node)
		for _, ch := range node.Children {
			if inContextIsm && archetypedIsmTransition(ch) {
				// The in-context node writes the ACTION's transition, in the
				// reference's spelling; writing it under its per-step node too
				// would spell one transition twice (REQ-053).
				continue
			}
			if err := emitNode(out, ch, flatPath, root, rootAql, sib); err != nil {
				return err
			}
		}
		// REQ-053 — the attributes the Simplified Formats spell where the Web
		// Template has no node: an event's sample count, an abstract EVENT's
		// interval attributes, an OBSERVATION's history origin.
		if err := emitCodecAttrs(out, node, flatPath, v, root, rootAql, sib); err != nil {
			return err
		}
		// REQ-140 — after the node's own emission, its underscore attributes.
		// A LOCATABLE owns most: EVENT_CONTEXT is handled from the root (its
		// FLAT prefix is fixed, template node or not). The one non-Locatable
		// container with a family is ISM_TRANSITION, whose `reason` list is
		// `_reason:N`.
		if isLocatable {
			return rmattrEncode(loc, flatPath, out)
		}
		if tr, ok := as[rm.IsmTransition](v); ok {
			return ismReasonRMAttr(out, flatPath, tr.Reason)
		}
		return nil
	}
	if err := leafToFlat(out, flatPath, v, nodeRMType(node), leafListOpen(node)); err != nil {
		return err
	}
	return emitLeafOwnerRMAttrs(out, node, flatPath, ancestorRoot, ancestorAql, sib)
}

// hasInContextIsmTransition reports whether node, an ACTION's Web Template
// node, has the in-context `ism_transition` child: an ISM_TRANSITION node with
// no node id.
func hasInContextIsmTransition(node *webtemplate.Node) bool {
	return nodeRMType(node) == "ACTION" && slices.ContainsFunc(node.Children, func(ch *webtemplate.Node) bool {
		return nodeRMType(ch) == "ISM_TRANSITION" && ch.NodeID == ""
	})
}

// archetypedIsmTransition reports whether node is an archetyped per-step
// `ism_transition[atNNNN]` node.
func archetypedIsmTransition(node *webtemplate.Node) bool {
	return nodeRMType(node) == "ISM_TRANSITION" && node.NodeID != ""
}

// ismReasonRMAttr writes an ISM_TRANSITION's reasons as `<base>/_reason:N`
// (REQ-140), each in the DV_TEXT leaf form `_null_reason` takes: a bare value
// with its `|formatting`, the `|code` spelling of a coded text, and `|raw`
// for one those cannot carry. The :index counts the reasons written, so a nil
// entry, which carries nothing, takes none.
func ismReasonRMAttr(out map[string]any, base string, reasons []rm.DVTextLike) error {
	idx := 0
	for _, r := range reasons {
		if r == nil || rm.IsTypedNil(r) {
			continue
		}
		if _, err := emitLeafValue(out, base+"/"+ismReasonFamily+":"+strconv.Itoa(idx), r, "DV_TEXT", false, false); err != nil {
			return err
		}
		idx++
	}
	return nil
}

// emitLeafOwnerRMAttrs writes the REQ-140 underscore attributes of the LOCATABLE
// a collapsed leaf hides. The Web Template folds ELEMENT.value into its leaf
// node, so `<leaf>/_uid` and `<leaf>/_link:N` belong to the ELEMENT one
// attribute up — the one owner the node walk cannot reach, since the walk
// resolves the leaf's own `…/value` path.
//
// Keyed on the canonical trailing `/value` attribute *and* on the resolved
// parent actually being an ELEMENT. Every other childless leaf sits directly on
// a non-LOCATABLE attribute of an enclosing node (`context/start_time`, ENTRY
// `language`, an ISM_TRANSITION member, ACTIVITY `timing`), and that enclosing
// node emits its own attributes at its own FLAT path — so emitting here too
// would double-spell them.
func emitLeafOwnerRMAttrs(out map[string]any, node *webtemplate.Node, flatPath string, ancestorRoot rm.Locatable, ancestorAql string, sib *reusedSiblings) error {
	rel := strings.TrimPrefix(sib.nodePath(node), ancestorAql)
	ownerRel, isElementValue := strings.CutSuffix(rel, "/value")
	if !isElementValue || ownerRel == "" {
		return nil
	}
	owner, err := sib.itemAt(ancestorRoot, ancestorAql, ownerRel)
	if err != nil {
		return skipNotFound(err, ownerRel)
	}
	if _, isElement := as[rm.Element](owner); !isElement {
		return nil
	}
	return rmattrEncode(owner, flatPath, out)
}

// repeatingLeafOwners resolves the ELEMENT instances hidden behind a repeatable
// collapsed leaf, or nil when the node is not one — a childless leaf sitting on
// a non-LOCATABLE attribute (`context/start_time`, an ISM_TRANSITION member,
// ACTIVITY `timing`) has no ELEMENT owner and keeps the plain value walk.
func repeatingLeafOwners(sc scope, relPath string) ([]any, error) {
	ownerRel, isElementValue := strings.CutSuffix(relPath, "/value")
	if !isElementValue || ownerRel == "" {
		return nil, nil
	}
	owners, err := sc.itemsAt(ownerRel)
	if err != nil {
		return nil, skipNotFound(err, ownerRel)
	}
	for _, owner := range owners {
		if _, isElement := as[rm.Element](owner); !isElement {
			return nil, nil
		}
	}
	return owners, nil
}

// emitRepeatingLeafOwners writes one :index per resolved ELEMENT instance: its
// collapsed value — absent when the ELEMENT carries only a `_null_flavour` —
// followed by that same instance's underscore attributes.
func emitRepeatingLeafOwners(out map[string]any, node *webtemplate.Node, flatPrefix string, owners []any, sib *reusedSiblings) error {
	// The :index counts emitted instances, not RM list positions — an instance
	// contributing no FLAT key is omitted without consuming an index, for the
	// reason spelled out in emitNode.
	idx := 0
	for _, owner := range owners {
		sub := make(map[string]any)
		flatPath := flatPrefix + "/" + node.ID + ":" + strconv.Itoa(idx)
		if el, isElement := as[rm.Element](owner); isElement && el.Value != nil && !rm.IsTypedNil(el.Value) {
			if err := leafToFlat(sub, flatPath, el.Value, nodeRMType(node), leafListOpen(node)); err != nil {
				return err
			}
		}
		if err := rmattrEncode(owner, flatPath, sub); err != nil {
			return err
		}
		if len(sub) == 0 {
			continue
		}
		// Refused on the first actual **emission**: a reused sibling no name
		// tells apart that contributes no key is skipped like any absent
		// optional, so a composition that never touches it still encodes. Owners
		// existing is not enough — a degenerate ELEMENT carrying neither a value
		// nor an underscore attribute writes nothing and must not trip the guard.
		// Pinned by TestRepeatingLeafOwnersRefuseReusedSiblingOnFirstEmission.
		//
		// Note this is *stricter* than the repeating-container arm above, which
		// still trips on resolution (`len(vals) > 0`, emitNode). Both are safe —
		// nothing emitted means nothing misattributed — but the two arms do not
		// yet state one rule; aligning them is a follow-up, not this fix.
		if err := refuseReusedSibling(node, sib); err != nil {
			return err
		}
		maps.Copy(out, sub)
		idx++
	}
	return nil
}
