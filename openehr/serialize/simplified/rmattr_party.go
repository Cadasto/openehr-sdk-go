package simplified

// REQ-140 — the **party** grammar, decode side: PARTY_IDENTIFIED /
// PARTY_RELATED / PARTY_SELF and the PARTICIPATION that carries one.
//
// One implementation serves every position a party appears at, because the
// underscore grammar is recursive and the reference spells a party identically
// wherever it reaches one (design constraint 5):
//
//   - `context/_health_care_facility` — a party as a family's whole value;
//     a facility that is a name alone travels as ctx/health_care_facility|name
//     instead (REQ-053, ADR 0015 decision 6);
//   - `context/_participation:N` and `<entry>/_other_participation:N` — a party
//     inlined beside the PARTICIPATION's own suffixes on the same key base
//     (the ctx/ participation keys spell a name alone, [ctxParticipations]);
//   - the ENTRY `subject` in-context leaf (REQ-053, flat_decode.go's party-leaf
//     siphon) — a party at a Web Template leaf;
//   - the COMPOSITION `composer` at its real path `<root>/composer` (REQ-053,
//     ADR 0015), merged with the `ctx/` composer short forms ([decodeComposer]);
//   - and from Phase C3, FEEDER_AUDIT_DETAILS' `/location`, `/subject` and
//     `/provider`.
//
// The grammar, exactly as the vendored PROBE-086 corpus spells it (ADR 0014):
//
//	|id  |id_scheme  |id_namespace   PARTY_IDENTIFIED.external_ref, decomposed
//	|name                            PARTY_IDENTIFIED.name
//	/_identifier:N|id|issuer|…       PARTY_IDENTIFIED.identifiers (DV_IDENTIFIER)
//	/relationship|code|value|…       PARTY_RELATED.relationship (DV_CODED_TEXT)
//
// Three discriminations are load-bearing and all three are read off the keys
// rather than guessed:
//
//   - `/relationship` selects PARTY_RELATED; any other party key alone selects
//     PARTY_IDENTIFIED; *no* party key at all is PARTY_SELF (a performer the
//     reference writes as a bare `|function` + `|mode` pair —
//     `ehrbase_conformance_party_self.json`) or, at the ENTRY `subject` leaf,
//     absence.
//   - `|id_scheme` selects the `external_ref`'s OBJECT_ID subtype, the same
//     policy C0 fixed for OBJECT_REF (rmattr.go): present ⇒ GENERIC_ID carrying
//     that scheme, absent ⇒ HIER_OBJECT_ID. Note the suffix here is
//     `|id_namespace` where the OBJECT_REF families spell `|namespace`.
//   - a PARTICIPATION spells its performer's identifiers as **inlined indexed
//     suffixes** (`|identifiers_id:N`), not as the nested `_identifier:N` a
//     standalone party uses. Both spellings rebuild the same DV_IDENTIFIER list
//     and each position accepts only its own, so a nested `_identifier:N` on a
//     participation is refused naming the key.
//
// The grammar is closed and has **no `|raw` carrier**: a party is not a
// DataValue, so there is no canonical-fragment escape hatch behind it. Every
// shape the suffixes cannot express is therefore a typed error on both sides —
// which is why encode refuses an untypeable OBJECT_ID, a PARTY_SELF carrying an
// external reference, a coded `|function` and a PARTICIPATION `time`
// (rmattr_party_encode.go) instead of narrowing any of them.

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/cadasto/openehr-sdk-go/openehr/terminology"
)

// partyRefType is the OBJECT_REF `type` a party reference carries when the
// payload does not spell one. The reference implementation writes `|id`,
// `|id_scheme` and `|id_namespace` at a party and no `|type` at all — it
// hardcodes this value — so it is the default both directions agree on, and a
// corpus body round-trips byte-exactly without ever emitting a `|type` key.
//
// It is a *default*, not a fixed value, because real PARTY_REFs are typed
// `PERSON` and `ORGANISATION` (the vendored PROBE-076 fixture
// `clinical_content_validation.json` carries both), and dropping that would be
// the silent loss REQ-053 forbids. Encode therefore spells `|type` when — and
// only when — it differs from this default. That suffix is not invented
// vocabulary: `|type` is the reference's own spelling of **the same RM
// attribute** in the OBJECT_REF families (`_work_flow_id|type`, rmattr.go); this
// codec writes it at one more position, where the reference is lossy. Recorded in
// deviations.md.
const partyRefType = "PARTY"

// partyIdentifierSeg is the sub-path segment carrying a standalone party's
// DV_IDENTIFIER list. It is `_`-prefixed because it *is* an underscore RM
// attribute — one nested inside another family's tails rather than routed, which
// is why it has no entry in [rmattrFamilies]: every position that reaches a party
// reaches it through this grammar, so the party implementation owns it and there
// is no owner for the router to resolve it against. The composition's composer
// is one of those positions: [siphonContext] collects its real-path keys and
// [decodeComposer] reads them (ADR 0015).
const partyIdentifierSeg = "_identifier"

// partyProxyTypeSuffix is the PARTY_PROXY subtype discriminator, and
// partySelfType the one value it carries.
//
// It is **not** a general party suffix: a PARTY_IDENTIFIED needs no discriminator
// (any party key implies it) and a PARTY_RELATED is discriminated by
// `/relationship`, so the only subtype that needs spelling is PARTY_SELF — and
// only where its absence would be ambiguous. That is exactly one position in the
// reference's grammar: a FEEDER_AUDIT_DETAILS `subject`, whose attribute is
// RM-optional, so the absence of every party key already means *absent*.
// `ehrbase_conformance_party_self.json` writes
// `originating_system_audit/subject|_type: "PARTY_SELF"` and nothing else there.
// (A PARTICIPATION performer and an ENTRY `subject` are RM-mandatory, so absence
// is unambiguous and *is* the PARTY_SELF spelling — see [partySuffixes].)
const (
	partyProxyTypeSuffix = "_type"
	partySelfType        = "PARTY_SELF"
)

// partyOwnTails / partySubTails / partyListTails are the party grammar's three
// tail positions. partyProxyOwnTails adds the PARTY_PROXY discriminator, for the
// one position that spells it.
var (
	partyOwnTails  = map[string]bool{"id": true, "id_scheme": true, "id_namespace": true, "type": true, "name": true}
	partySubTails  = map[string]bool{"relationship": true}
	partyListTails = map[string]bool{partyIdentifierSeg: true}

	partyProxyOwnTails = func() map[string]bool {
		out := map[string]bool{partyProxyTypeSuffix: true}
		maps.Copy(out, partyOwnTails)
		return out
	}()
)

// decodeRMAttrHealthCareFacility decodes `context/_health_care_facility` — a
// party as one family's whole value.
func decodeRMAttrHealthCareFacility(g rmattrGroup, _ string) (any, error) {
	party, populated, err := partyLeafSuffixes(g)
	if err != nil {
		return nil, err
	}
	if !populated {
		// Unreachable while the allowlist admits only party keys, but a fabricated
		// PARTY_IDENTIFIED with no name, identifier or reference would breach the
		// RM's own invariant, so say so rather than emit one.
		return nil, fmt.Errorf("%w: %s carries no party key (PARTY_IDENTIFIED needs at least one of |name, |id or an _identifier)",
			ErrUnsupportedDatatype, g.prefix())
	}
	return party, nil
}

// partyLeafSuffixes decodes a **standalone** party — one whose whole value is the
// position: `context/_health_care_facility`, the ENTRY `subject` leaf
// (flat_decode.go's party-leaf siphon) and, from Phase C3, a FEEDER_AUDIT_DETAILS
// party. It is the nested `_identifier:N` spelling of the identifier list, as
// against a PARTICIPATION's inlined one.
func partyLeafSuffixes(g rmattrGroup) (map[string]any, bool, error) {
	ts, err := partyTails(g, partyOwnTails)
	if err != nil {
		return nil, false, err
	}
	ids, err := partyIdentifiers(g, ts)
	if err != nil {
		return nil, false, err
	}
	return partySuffixes(g, ts, ids, nil)
}

// partyTails splits a standalone party's tails, own being its own-suffix set,
// and sets aside every key the party grammar does not read (REQ-170): a tail
// outside the grammar, and a suffix of `/relationship` or of an
// `_identifier:N` outside its datatype's set. It returns [errNothingMatched]
// when nothing is left.
func partyTails(g rmattrGroup, own map[string]bool) (rmattrTails, error) {
	ts, err := splitRMAttrTails(g, partySubTails, partyListTails)
	if err != nil {
		return rmattrTails{}, err
	}
	ts.check(g, own, partySubTails)
	ts.filterSub(g, "relationship", "DV_CODED_TEXT")
	ts.filterSublist(g, partyIdentifierSeg, "DV_IDENTIFIER")
	if ts.empty() {
		return rmattrTails{}, errNothingMatched
	}
	return ts, nil
}

// decodeRMAttrProvider decodes `_provider` on an ENTRY — ENTRY.provider, an
// RM-optional PARTY_PROXY, which is therefore the `|_type` spelling of PARTY_SELF
// rather than the by-absence one (see [partyProxyTypeSuffix]). The corpus writes it
// as a bare `|name` on `ehrbase_conformance_observation`'s OBSERVATION.
func decodeRMAttrProvider(g rmattrGroup, _ string) (any, error) {
	return partyProxyLeafSuffixes(g)
}

// partyProxyLeafSuffixes decodes a **PARTY_PROXY-typed** standalone party at an
// RM-optional position — the FEEDER_AUDIT_DETAILS `subject` and the ENTRY
// `_provider`, where PARTY_SELF is spelled by an explicit `|_type` rather than by
// absence (see [partyProxyTypeSuffix]).
//
// The discriminator is exclusive: it names PARTY_SELF and nothing else (a subtype
// the party keys already imply would be redundant, and re-emitting it would put a
// key on the wire the reference never writes), and it may not stand beside a party
// key it would contradict. Both are typed errors naming the key.
func partyProxyLeafSuffixes(g rmattrGroup) (map[string]any, error) {
	ts, err := partyTails(g, partyProxyOwnTails)
	if err != nil {
		return nil, err
	}
	subtype, spelled, err := ts.ownString(g, partyProxyTypeSuffix)
	if err != nil {
		return nil, err
	}
	ids, err := partyIdentifiers(g, ts)
	if err != nil {
		return nil, err
	}
	// partySuffixes reads its four own suffixes by name and never iterates, so the
	// `_type` left in ts is invisible to it — `_type` and `type` are distinct keys.
	party, populated, err := partySuffixes(g, ts, ids, nil)
	if err != nil {
		return nil, err
	}
	if spelled {
		key := ts.key(g, ownTail(partyProxyTypeSuffix))
		if subtype != partySelfType {
			return nil, fmt.Errorf("%w: %q spells a subtype other than %q, the only one the discriminator spells — every other PARTY_PROXY subtype is implied by the party keys themselves",
				ErrUnsupportedDatatype, key, partySelfType)
		}
		if populated {
			return nil, fmt.Errorf("%w: %q says %s, but the position also carries party keys, which contradict it",
				ErrUnsupportedDatatype, key, partySelfType)
		}
		return map[string]any{"_type": partySelfType}, nil
	}
	if !populated {
		return nil, fmt.Errorf("%w: %s carries no party key and no %s discriminator (PARTY_IDENTIFIED needs at least one of |name, |id or an _identifier)",
			ErrUnsupportedDatatype, g.prefix(), "|"+partyProxyTypeSuffix)
	}
	return party, nil
}

// partySuffixes assembles the canonical party carried by one grammar position's
// tails: the four own suffixes plus the PARTY_RELATED `/relationship`, with the
// DV_IDENTIFIER list handed in by the caller because the two positions spell it
// differently (nested for a standalone party, inlined for a PARTICIPATION).
//
// populated is false when the position carries no party key at all. What that
// means is the caller's to decide — a PARTICIPATION performer becomes PARTY_SELF,
// an ENTRY `subject` stays absent — so this reports the fact instead of picking.
//
// ctxRef, where not nil, is the external_ref a ctx/ key builds for this party
// (ctx/composer_id), taken where the tails spell no `|id`; it counts toward
// `Basic_validity` as a spelled one does.
func partySuffixes(g rmattrGroup, ts rmattrTails, identifiers []any, ctxRef map[string]any) (party map[string]any, populated bool, err error) {
	party = map[string]any{"_type": "PARTY_IDENTIFIED"}
	if len(identifiers) > 0 {
		party["identifiers"] = identifiers
		populated = true
	}
	name, haveName, err := ts.ownString(g, "name")
	if err != nil {
		return nil, false, err
	}
	if haveName {
		// `Name_valid` — a present-but-empty name is not a party without one,
		// and encode refuses it. Accepting it here would decode a body that
		// then fails to re-encode.
		if name == "" {
			return nil, false, fmt.Errorf("%w: %s is present but empty (RM invariant `Name_valid`); a party carrying no name is spelled by the key's absence",
				ErrUnsupportedDatatype, g.key("|name"))
		}
		party["name"] = name
		populated = true
	}
	ref, haveRef, err := partyExternalRef(g, ts)
	if err != nil {
		return nil, false, err
	}
	if !haveRef && ctxRef != nil {
		ref, haveRef = ctxRef, true
	}
	if haveRef {
		party["external_ref"] = ref
		populated = true
	}
	if _, related := ts.sub["relationship"]; related {
		rel, err := ts.value(g, "relationship", "DV_CODED_TEXT")
		if err != nil {
			return nil, false, err
		}
		// `relationship` is PARTY_RELATED's own attribute and does not satisfy
		// the PARTY_IDENTIFIED half it inherits: `Basic_validity` still wants
		// one of name / identifiers / external_ref, and encode refuses a party
		// carrying none of them.
		if !populated {
			return nil, false, fmt.Errorf("%w: %s carries a /relationship but neither a name, an identifier nor an external_ref (RM invariant `Basic_validity`)",
				ErrUnsupportedDatatype, g.prefix())
		}
		party["_type"] = "PARTY_RELATED"
		party["relationship"] = rel
		// Redundant while the guard above holds, and kept deliberately: without
		// it the final !populated check depends on that guard for correctness,
		// and softening the guard would turn a relationship-only party into a
		// silent drop rather than a refusal.
		populated = true
	}
	if !populated {
		return nil, false, nil
	}
	return party, true, nil
}

// partyExternalRef rebuilds PARTY_IDENTIFIED.external_ref from `|id`,
// `|id_scheme`, `|id_namespace` and the optional `|type`. A missing
// `|id_namespace` takes the namespace ctx/id_namespace gives, where it gives
// one ([rmattrGroup.refs]); ctx/id_scheme gives no scheme here.
//
// `|id` is what makes a reference exist: a scheme, a namespace or a type on its
// own qualifies nothing, so any of them alone is refused rather than dropped.
// `namespace` is RM-mandatory on OBJECT_REF and has no default that would not be
// a fabrication, so `|id` without `|id_namespace` is refused too; `type` is
// RM-mandatory as well, but it *has* a default the reference itself writes by
// (see [partyRefType]).
func partyExternalRef(g rmattrGroup, ts rmattrTails) (map[string]any, bool, error) {
	id, haveID, err := ts.ownString(g, "id")
	if err != nil {
		return nil, false, err
	}
	scheme, haveScheme, err := ts.ownString(g, "id_scheme")
	if err != nil {
		return nil, false, err
	}
	namespace, haveNamespace, err := ts.ownString(g, "id_namespace")
	if err != nil {
		return nil, false, err
	}
	refType, haveType, err := ts.ownString(g, "type")
	if err != nil {
		return nil, false, err
	}
	if !haveID {
		for _, spelled := range []struct {
			suffix  string
			present bool
		}{{"id_scheme", haveScheme}, {"id_namespace", haveNamespace}, {"type", haveType}} {
			if spelled.present {
				return nil, false, fmt.Errorf("%w: %s carries |%s without |id, which qualifies no reference",
					ErrUnsupportedDatatype, g.prefix(), spelled.suffix)
			}
		}
		return nil, false, nil
	}
	if !haveNamespace {
		// ctx/id_namespace fills a namespace the body leaves out (REQ-053).
		if namespace, haveNamespace = g.refs.defaultNamespace(); !haveNamespace {
			return nil, false, fmt.Errorf("%w: %s is missing |id_namespace (RM-mandatory on OBJECT_REF), and no ctx/id_namespace gives one",
				ErrUnsupportedDatatype, g.prefix())
		}
	}
	objectID := map[string]any{"_type": "HIER_OBJECT_ID", "value": id}
	if haveScheme {
		objectID = map[string]any{"_type": "GENERIC_ID", "value": id, "scheme": scheme}
	}
	if !haveType {
		refType = partyRefType
	}
	return map[string]any{
		"_type": "PARTY_REF", "id": objectID,
		"namespace": namespace, "type": refType,
	}, true, nil
}

// partyIdentifiers decodes a standalone party's nested `_identifier:N` list,
// each instance through the DV_IDENTIFIER leaf builder so the nested and the
// clinical-leaf spellings of one datatype cannot diverge.
func partyIdentifiers(g rmattrGroup, ts rmattrTails) ([]any, error) {
	slots, err := ts.listSlots(g, partyIdentifierSeg)
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(slots))
	for _, i := range slots {
		dv, err := ts.listValue(g, partyIdentifierSeg, i, "DV_IDENTIFIER")
		if err != nil {
			return nil, err
		}
		out = append(out, dv)
	}
	return out, nil
}

// --- the composer --------------------------------------------------------

// putComposerKey records one key at the composer's real path in g, the
// composer's party group, under tail, its spelling below the composer segment.
//
// Two keys reach one tail when they differ only by the `:0` of the template
// root's or the composer's own segment (`<root>/composer|id` beside
// `<root>:0/composer:0|id`): two spellings of one field. The second is held
// as a [tailDup] for [rmattrGroup.settleDups] to judge once the grammar has
// read the group, exactly as [splitRMAttrTails] holds two spellings of one
// sub-path, so they must agree and a null one is absent (REQ-053). The group
// spells composition metadata ([rmattrGroup.metadata]), so a pair that
// disagrees is refused with [ErrUnknownPath], as the name's two spellings are.
func putComposerKey(g *rmattrGroup, tail string, val any, key string) {
	held, taken := g.tails[tail]
	if !taken {
		g.put(tail, val, key)
		return
	}
	first := g.key(tail)
	if held == nil && val != nil {
		g.put(tail, val, key)
		*g.dups = append(*g.dups, tailDup{first: key, second: first, firstVal: val, secondVal: held})
		return
	}
	*g.dups = append(*g.dups, tailDup{first: first, second: key, firstVal: held, secondVal: val})
}

// decodeComposer builds COMPOSITION.composer from the composer's real-path
// keys in g and the ctx/ composer fields in ci, or returns nil for a body that
// spells no composer. origin names the body key each ctx/ field arrived under.
//
// The real path carries the whole composer in the party grammar every other
// party position uses (REQ-053, ADR 0015): `|id`, `|id_scheme`,
// `|id_namespace` and `|type` its external_ref, `/_identifier:N` its
// identifiers, `/relationship` a PARTY_RELATED's relationship. Its `|name` is
// the alias of `ctx/composer_name`, so the name arrives in ci, already
// checked against the other spelling, and joins the real-path keys here:
// different fields merge into one composer. A `composer_self: true` beside an
// external_ref reads as a PARTY_SELF carrying that reference; beside an
// identifier or a relationship it is refused, as it is beside a name
// ([parseCtx]), since PARTY_SELF has none of them.
//
// A body whose real path carries nothing the grammar reads (no key, or only
// null and unmatched ones) spells its composer in the ctx/ fields alone.
func decodeComposer(g *rmattrGroup, ci ctxInfo, origin map[string]string) (map[string]any, error) {
	ts, err := partyTails(*g, partyOwnTails)
	if errors.Is(err, errNothingMatched) {
		if err := g.settleDups(); err != nil {
			return nil, err
		}
		composer := ctxComposerJSON(ci)
		if ci.composerRef != nil {
			if composer == nil {
				composer = map[string]any{"_type": "PARTY_IDENTIFIED"}
			}
			composer["external_ref"] = ci.composerRef
		}
		return composer, nil
	}
	if err != nil {
		return nil, err
	}
	var composer map[string]any
	if ci.composerSelf {
		composer, err = composerSelfJSON(*g, ts, ctxSpelling(origin, "ctx/composer_self"))
	} else {
		composer, err = composerPartyJSON(*g, ts, ci, origin)
	}
	if err != nil {
		return nil, err
	}
	if err := takeComposerRef(*g, composer, ci); err != nil {
		return nil, err
	}
	if err := g.settleDups(); err != nil {
		return nil, err
	}
	return composer, nil
}

// takeComposerRef gives composer, read from the real-path group g, the
// reference ctx/composer_id builds, where ci carries one: ctx/composer_id is
// one more spelling of `<root>/composer|id`. A composer that spells no |id
// takes the reference; one that does keeps its own, whose id must be the one
// ctx/composer_id gives, or decode refuses naming both keys (REQ-053).
func takeComposerRef(g rmattrGroup, composer map[string]any, ci ctxInfo) error {
	if ci.composerRef == nil {
		return nil
	}
	own, spelled := composer["external_ref"]
	if !spelled {
		composer["external_ref"] = ci.composerRef
		return nil
	}
	want, _ := refID(ci.composerRef)
	if got, _ := refID(own); got != want {
		return fmt.Errorf("%w: conflicting spellings of the composer's reference id: %q and %q give different values; remove one",
			ErrUnknownPath, ci.composerIDLabel, g.key("|id"))
	}
	return nil
}

// ctxComposerJSON is the composer the ctx/ fields spell on their own: a
// PARTY_SELF for `composer_self: true`, a PARTY_IDENTIFIED carrying the name
// for `composer_name`, or nil for neither.
func ctxComposerJSON(ci ctxInfo) map[string]any {
	switch {
	case ci.composerSelf:
		return map[string]any{"_type": "PARTY_SELF"}
	case ci.haveComposerName:
		return map[string]any{"_type": "PARTY_IDENTIFIED", "name": ci.composerName}
	}
	return nil
}

// composerPartyJSON reads a PARTY_IDENTIFIED or PARTY_RELATED composer from
// the real-path tails ts of g, with the name ci carries, if any, as its
// `|name`. An empty name never gets here: [parseCtx] refuses it in either
// spelling (RM invariant `Name_valid`), naming the spelling it arrived under,
// whether or not the composer has other keys.
func composerPartyJSON(g rmattrGroup, ts rmattrTails, ci ctxInfo, origin map[string]string) (map[string]any, error) {
	if ci.haveComposerName {
		ts.own["name"] = ci.composerName
		g.keys["|name"] = ctxSpelling(origin, "ctx/composer_name")
	}
	ids, err := partyIdentifiers(g, ts)
	if err != nil {
		return nil, err
	}
	// ctx/composer_id's reference is given before the party is judged, so a
	// relationship it is the only identity beside is read (REQ-053).
	party, populated, err := partySuffixes(g, ts, ids, ci.composerRef)
	if err != nil {
		return nil, err
	}
	if !populated {
		// Unreachable: [partyTails] left a key the grammar reads, and
		// [partySuffixes] either builds a party from it or refuses it.
		return nil, fmt.Errorf("%w: %s carries no party key (PARTY_IDENTIFIED needs at least one of |name, |id or an _identifier)",
			ErrUnsupportedDatatype, g.prefix())
	}
	return party, nil
}

// composerSelfJSON reads the real-path tails ts of g beside a
// `composer_self: true`, spelled selfKey: a PARTY_SELF carrying the
// external_ref the tails decompose. An identifier or a relationship beside it
// is refused naming the first such key, since PARTY_SELF has neither.
func composerSelfJSON(g rmattrGroup, ts rmattrTails, selfKey string) (map[string]any, error) {
	var conflicting []string
	for suffix := range ts.sub["relationship"] {
		conflicting = append(conflicting, ts.key(g, subTail("relationship", suffix)))
	}
	for idx, sfx := range ts.sublist[partyIdentifierSeg] {
		for suffix := range sfx {
			conflicting = append(conflicting, ts.key(g, subListTail(partyIdentifierSeg, idx, suffix)))
		}
	}
	if len(conflicting) > 0 {
		return nil, fmt.Errorf("%w: conflicting composer spellings: %q makes the composer the EHR subject (PARTY_SELF), which has no identifiers and no relationship, but %q gives it one; remove one",
			ErrUnknownPath, selfKey, slices.Min(conflicting))
	}
	ref, haveRef, err := partyExternalRef(g, ts)
	if err != nil {
		return nil, err
	}
	self := map[string]any{"_type": partySelfType}
	if haveRef {
		self["external_ref"] = ref
	}
	return self, nil
}

// --- PARTICIPATION ------------------------------------------------------

// participationOwnTails is PARTICIPATION's own-suffix grammar: its two suffixes
// plus the performer's party suffixes, which the reference inlines on the same
// key base. The performer's `|identifiers_*:N` are removed from the tails before
// the check ([takeInlineIdentifiers]), because their `:index` makes each one a
// distinct suffix that no fixed allowlist could enumerate. Its sub-path set is
// the party's ([partySubTails]) — a performer's `/relationship` and nothing else.
var participationOwnTails = func() map[string]bool {
	out := map[string]bool{"function": true, "mode": true}
	maps.Copy(out, partyOwnTails)
	return out
}()

// participationTimeSuffix is the name that would carry PARTICIPATION.time, the
// RM attribute the reference's grammar has no channel for, whether as an own
// suffix (`|time`) or as a sub-path (`/time`, `/time/lower`, the interval
// grammar's spelling of its DV_INTERVAL). The key names an attribute the
// decode knows, so it is refused rather than unmatched.
const participationTimeSuffix = "time"

// tailNaming returns the first of g's tails, in sorted order, whose own suffix
// or first sub-path segment (its `:index` aside) is name and that holds a
// value. It removes from g every such tail that holds JSON null: a key with no
// carrier that holds null carries nothing to drop, so it is absent (REQ-053)
// rather than refused, and it must not reach the grammar, which would set it
// aside as unmatched.
func tailNaming(g rmattrGroup, name string) (string, bool) {
	for _, tail := range slices.Sorted(maps.Keys(g.tails)) {
		var first string
		switch {
		case strings.HasPrefix(tail, "|"):
			first = tail[1:]
		case strings.HasPrefix(tail, "/"):
			first = tail[1:]
			if cut := strings.IndexAny(first, "/|"); cut >= 0 {
				first = first[:cut]
			}
			if id, idx, found := strings.Cut(first, ":"); found {
				if _, err := strconv.Atoi(idx); err == nil {
					first = id
				}
			}
		}
		switch {
		case first != name:
		case g.tails[tail] == nil:
			delete(g.tails, tail)
		default:
			return tail, true
		}
	}
	return "", false
}

// decodeRMAttrParticipation decodes one `context/_participation:N` or
// `<entry>/_other_participation:N` instance. Both families are the same
// PARTICIPATION grammar on two owners, so they share this decoder.
//
// PARTICIPATION.time is deliberately unmodelled: the reference's suffix set has
// no channel for it and the corpus never writes one, so a `|time` key resolves
// but has no carrier, and decode refuses it in every mode (REQ-170), as encode
// refuses a populated one rather than dropping it (rmattr_party_encode.go;
// recorded in deviations.md).
func decodeRMAttrParticipation(g rmattrGroup, _ string) (any, error) {
	// PARTICIPATION.time is refused in every spelling, before the grammar below
	// would set a sub-path spelling aside as unmatched.
	if tail, timed := tailNaming(g, participationTimeSuffix); timed {
		return nil, fmt.Errorf("%w: %q addresses PARTICIPATION.time, which the reference's suffix set has no channel for — deferred rather than dropped (see deviations.md)",
			ErrUnsupportedDatatype, g.key(tail))
	}
	// lists is nil: a participation's identifiers ride the inlined suffix
	// spelling, so the nested `/_identifier:N` names nothing here and is
	// unmatched content.
	ts, err := splitRMAttrTails(g, partySubTails, nil)
	if err != nil {
		return nil, err
	}
	ids, err := takeInlineIdentifiers(g, ts)
	if err != nil {
		return nil, err
	}
	ts.check(g, participationOwnTails, partySubTails)
	ts.filterSub(g, "relationship", "DV_CODED_TEXT")
	if ts.empty() && len(ids) == 0 {
		return nil, errNothingMatched
	}
	function, haveFunction, err := ts.ownString(g, "function")
	if err != nil {
		return nil, err
	}
	if !haveFunction {
		return nil, fmt.Errorf("%w: %s is missing the required |function (RM-mandatory on PARTICIPATION)",
			ErrUnsupportedDatatype, g.prefix())
	}
	p := map[string]any{"_type": "PARTICIPATION", "function": textJSON(function)}
	rubric, haveMode, err := ts.ownString(g, "mode")
	if err != nil {
		return nil, err
	}
	if haveMode {
		mode, err := participationModeJSON(ts.key(g, ownTail("mode")), rubric)
		if err != nil {
			return nil, err
		}
		p["mode"] = mode
	}
	performer, populated, err := partySuffixes(g, ts, ids, nil)
	if err != nil {
		return nil, err
	}
	if !populated {
		// No party key: the performer is the record subject. PARTY_SELF is the one
		// PARTY_PROXY subtype the grammar spells by *absence*, which is why the
		// corpus's `party_self` fixture writes a participation as `|function` +
		// `|mode` alone.
		performer = map[string]any{"_type": "PARTY_SELF"}
	}
	p["performer"] = performer
	return p, nil
}

// inlineIdentifierFields maps a PARTICIPATION's inlined identifier suffix stem
// onto the DV_IDENTIFIER suffix the nested `_identifier:N` spelling uses.
var inlineIdentifierFields = map[string]string{
	"identifiers_id":       "id",
	"identifiers_issuer":   "issuer",
	"identifiers_assigner": "assigner",
	"identifiers_type":     "type",
}

// takeInlineIdentifiers removes a participation's `|identifiers_<field>:N`
// suffixes from ts and decodes them into the DV_IDENTIFIER list they spell.
//
// They are taken out rather than allowlisted because the `:index` is part of the
// suffix, so the set is unbounded; what remains in ts is what a fixed allowlist
// can judge. An `|identifiers_id` with **no** index is left behind on purpose —
// the reference always indexes, so the allowlist sets it aside as unmatched
// content instead of this function guessing slot 0. One that holds JSON null
// is absent (REQ-053): it fills no slot.
func takeInlineIdentifiers(g rmattrGroup, ts rmattrTails) ([]any, error) {
	slots := make(map[int]map[string]any)
	keys := make(map[int]map[string]string)
	for _, suffix := range slices.Sorted(maps.Keys(ts.own)) {
		stem, index, indexed := strings.Cut(suffix, ":")
		field, known := inlineIdentifierFields[stem]
		if !indexed || !known {
			continue
		}
		key := ts.key(g, ownTail(suffix))
		n, err := strconv.Atoi(index)
		if err != nil || n < 0 || strconv.Itoa(n) != index {
			return nil, fmt.Errorf("%w: invalid :index %q in %q", ErrUnknownPath, index, key)
		}
		if n > maxRepeatIndex {
			return nil, fmt.Errorf("%w: %q :index %d exceeds bound %d", ErrUnknownPath, key, n, maxRepeatIndex)
		}
		v := ts.own[suffix]
		delete(ts.own, suffix)
		if v == nil {
			continue
		}
		if slots[n] == nil {
			slots[n] = make(map[string]any)
			keys[n] = make(map[string]string)
		}
		slots[n][field] = v
		keys[n][field] = key
	}
	out := make([]any, 0, len(slots))
	for i := range len(slots) {
		sfx := slots[i]
		if sfx == nil {
			return nil, fmt.Errorf("%w: %s's inlined identifiers sit in a sparse :index sequence (no :%d); the occurrences must run 0..%d",
				ErrUnknownPath, g.prefix(), i, len(slots)-1)
		}
		dv, err := dvFromSuffixes("DV_IDENTIFIER", false, sfx, func(field string) string { return keys[i][field] })
		if err != nil {
			return nil, fmt.Errorf("simplified: decode %q: %w", g.key("|identifiers_*:"+strconv.Itoa(i)), err)
		}
		out = append(out, dv)
	}
	return out, nil
}

// --- the `participation mode` group, read from the pin ------------------

// participationModeJSON rebuilds PARTICIPATION.mode from the rubric `|mode`
// carries, naming key on an unknown one.
//
// `|mode` needs the group because the reference gives it **no code channel**:
// the corpus writes the bare rubric (`"face-to-face communication"`,
// `"not specified"`) where PARTICIPATION.mode is a DV_CODED_TEXT whose
// `defining_code` is RM-mandatory, so reading the code back out of the group is
// the only way to decode the key without fabricating an empty CODE_PHRASE. The
// group is [terminology.ParticipationMode] — the pinned openEHR Terminology
// table this SDK generates from `resources/terminology/openehr_terminology.xml`
// (REQ-034), not a hand-typed copy and not a runtime terminology lookup. Both
// the code and its terminology are rebuilt, since the wire carries neither.
//
// A rubric outside the group is refused loudly rather than guessed;
// [participationModeRubric] is the exact inverse. Recorded in deviations.md
// § vendored vocabularies.
func participationModeJSON(key, rubric string) (map[string]any, error) {
	code, known := terminology.ParticipationMode.Code(rubric)
	if !known {
		return nil, fmt.Errorf("%w: %q is not a rubric of the openEHR `participation mode` group; the key carries no code, so there is nothing else to rebuild PARTICIPATION.mode from",
			ErrUnsupportedDatatype, key)
	}
	return map[string]any{
		"_type": "DV_CODED_TEXT", "value": rubric,
		"defining_code": codePhraseJSON(code, terminology.ID),
	}, nil
}

// --- the ctx/ participations ---------------------------------------------

// ctxParticipationField is one ctx/ participation field as [parseCtx] read
// it: its value, and the body key it arrived under, for an error to name.
type ctxParticipationField struct {
	value, label string
}

// ctxParticipations builds the PARTICIPATIONs the ctx/ participation keys
// spell, one per index (REQ-053), from slots, each index's fields by slot
// ([ctxPartKey.slot]). The indexes run from 0 with no gap, as an
// `_participation:N` list's do.
//
// `function` is the DV_TEXT the RM makes mandatory, and a participation
// without one is refused as [decodeRMAttrParticipation] refuses it. `mode`
// is a member of the openEHR `participation mode` group named by its code
// or its rubric, as the reference reads it ([ctxParticipationModeJSON]).
// The performer is built by [ctxPerformer] from refs.
func ctxParticipations(slots map[int]map[string]ctxParticipationField, refs *ctxRefs) ([]any, error) {
	out := make([]any, 0, len(slots))
	for i, index := range slices.Sorted(maps.Keys(slots)) {
		fields := slots[index]
		if index != i {
			return nil, fmt.Errorf("%w: %q sits in a sparse :index sequence of ctx/ participations (no :%d); the indexes must run 0..%d",
				ErrUnknownPath, anyCtxParticipationLabel(fields), i, len(slots)-1)
		}
		function, haveFunction := fields["function"]
		if !haveFunction {
			return nil, fmt.Errorf("%w: %q gives a participation no ctx/participation_function:%d (RM-mandatory on PARTICIPATION)",
				ErrUnsupportedDatatype, anyCtxParticipationLabel(fields), index)
		}
		p := map[string]any{"_type": "PARTICIPATION", "function": textJSON(function.value)}
		if mode, given := fields["mode"]; given {
			coded, err := ctxParticipationModeJSON(mode.label, mode.value)
			if err != nil {
				return nil, err
			}
			p["mode"] = coded
		}
		performer, err := ctxPerformer(fields, refs)
		if err != nil {
			return nil, err
		}
		p["performer"] = performer
		out = append(out, p)
	}
	return out, nil
}

// ctxPerformer builds the performer of one ctx/ participation from its
// fields: a PARTY_IDENTIFIED carrying the name, the external_ref the id
// builds from refs ([ctxRefs.partyRef]) and the identifiers, in the compact
// form or the expanded one, where any is given, and the record subject,
// PARTY_SELF, otherwise. An empty name is refused, as the RM forbids it
// (`Name_valid`), and so are both identifier forms for one participation,
// naming the compact key.
func ctxPerformer(fields map[string]ctxParticipationField, refs *ctxRefs) (map[string]any, error) {
	party := map[string]any{"_type": "PARTY_IDENTIFIED"}
	if name, given := fields["name"]; given {
		if name.value == "" {
			return nil, fmt.Errorf("%w: %q is present but empty (RM invariant `Name_valid`); a performer carrying no name is spelled by the key's absence",
				ErrUnsupportedDatatype, name.label)
		}
		party["name"] = name.value
	}
	if id, given := fields["id"]; given {
		ref, err := refs.partyRef(id.label, id.value)
		if err != nil {
			return nil, err
		}
		party["external_ref"] = ref
	}
	compact, given := fields[ctxIdentifiersField]
	if given && spellsExpandedIdentifiers(fields) {
		// Judged before the expanded keys are read, so a gap among them does
		// not hide the two forms (REQ-053).
		return nil, fmt.Errorf("%w: %q gives the performer's identifiers in the compact form beside the expanded one; remove one",
			ErrUnsupportedDatatype, compact.label)
	}
	expanded, err := expandedIdentifiers(fields)
	if err != nil {
		return nil, err
	}
	switch {
	case given:
		ids, err := compactIdentifiers(compact.label, compact.value)
		if err != nil {
			return nil, err
		}
		party["identifiers"] = ids
	case len(expanded) > 0:
		party["identifiers"] = expanded
	}
	if len(party) == 1 {
		return map[string]any{"_type": partySelfType}, nil
	}
	return party, nil
}

// anyCtxParticipationLabel names one body key of a ctx/ participation, the
// first by field name, for an error about the whole participation.
func anyCtxParticipationLabel(fields map[string]ctxParticipationField) string {
	return fields[slices.Min(slices.Collect(maps.Keys(fields)))].label
}

// participationModeCode gives the code of the openEHR `participation mode`
// member val names by its rubric, and val itself for anything else, so a
// mode spelled by code and by rubric is one value to [putCtx];
// [ctxParticipationModeJSON] judges what is left.
func participationModeCode(val any) any {
	s, ok := val.(string)
	if !ok {
		return val
	}
	if _, isCode := terminology.ParticipationMode.Rubric(s); isCode {
		return s
	}
	if c, isRubric := terminology.ParticipationMode.Code(s); isRubric {
		return c
	}
	return val
}

// ctxParticipationModeJSON rebuilds PARTICIPATION.mode from a ctx/
// participation mode, which names a member of the openEHR `participation
// mode` group by its code or by its rubric, read as a code first. A value
// that is neither is refused naming key.
func ctxParticipationModeJSON(key, s string) (map[string]any, error) {
	code, rubric := s, ""
	if r, isCode := terminology.ParticipationMode.Rubric(s); isCode {
		rubric = r
	} else if c, isRubric := terminology.ParticipationMode.Code(s); isRubric {
		code, rubric = c, s
	} else {
		return nil, fmt.Errorf("%w: %q is neither a code nor a rubric of the openEHR `participation mode` group, so it names no PARTICIPATION.mode",
			ErrUnsupportedDatatype, key)
	}
	return map[string]any{
		"_type": "DV_CODED_TEXT", "value": rubric,
		"defining_code": codePhraseJSON(code, terminology.ID),
	}, nil
}
