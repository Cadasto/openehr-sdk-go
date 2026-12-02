package simplified

// REQ-140 — underscore-prefixed RM attributes, encode side.
//
// [rmattrEncode] is the post-node hook: after a node's own emission, it
// inspects the owner's RM type and writes every populated in-scope `_` key
// under that node's FLAT path. It is called for the composition root, for every
// resolved LOCATABLE node the Web Template walk reaches, for the ELEMENT a
// collapsed leaf hides, and for the composition's EVENT_CONTEXT.
//
// The resolution-first / leaf-second architecture is untouched: this hook runs
// *beside* the leaf mapping, never in front of the rmpath resolution that feeds
// it. What it adds is the one thing the walk cannot express — attributes with no
// Web Template node of their own.
//
// Nothing populated is ever dropped (REQ-053 fail-loud, REQ-140 § Behavioural
// rules). Where the grammar has no channel for a value — a coded LINK.meaning, a
// decorated end_time, an OBJECT_REF whose id is neither GENERIC_ID nor
// HIER_OBJECT_ID — the result is a typed error, because none of these families
// has a `|raw` carrier to fall back to.

import (
	"fmt"
	"strconv"

	"github.com/cadasto/openehr-sdk-go/openehr/rm"
)

// rmattrEncode writes owner's underscore-prefixed RM attributes under the FLAT
// path base. A nil or typed-nil owner writes nothing.
//
// An owner the underscore grammar does not model is a typed error rather than a
// silent no-op: every call site passes a composition-tree LOCATABLE or the
// EVENT_CONTEXT, so a miss means a new RM shape reached the walk and its
// attributes would go unwritten.
func rmattrEncode(owner any, base string, out map[string]any) error {
	if owner == nil || rm.IsTypedNil(owner) {
		return nil
	}
	if ec, ok := as[rm.EventContext](owner); ok {
		return eventContextRMAttrs(out, base, ec)
	}
	links, feederAudit, modelled := rmattrLocatableAttrs(owner)
	if !modelled {
		return fmt.Errorf("%w: %q owns a %T, which the underscore RM attribute grammar does not model",
			ErrUnsupportedDatatype, base, owner)
	}
	if loc, ok := owner.(rm.Locatable); ok {
		if err := uidRMAttr(out, base, loc.GetUID()); err != nil {
			return err
		}
	}
	if err := linksRMAttr(out, base, links); err != nil {
		return err
	}
	if err := feederAuditRMAttr(out, base+"/_feeder_audit", feederAudit); err != nil {
		return err
	}
	if el, isElement := as[rm.Element](owner); isElement {
		if err := nullRMAttrs(out, base, el); err != nil {
			return err
		}
	}
	if err := objectRefRMAttr(out, base+"/_work_flow_id", entryWorkflowIDOf(owner)); err != nil {
		return err
	}
	if err := objectRefRMAttr(out, base+"/_guideline_id", careEntryGuidelineIDOf(owner)); err != nil {
		return err
	}
	if err := partyProxyRMAttr(out, base+"/_provider", entryProviderOf(owner)); err != nil {
		return err
	}
	if i, ok := as[rm.Instruction](owner); ok {
		if err := wfDefinitionRMAttr(out, base+"/_wf_definition", i.WfDefinition); err != nil {
			return err
		}
	}
	if a, ok := as[rm.Action](owner); ok {
		if err := instructionDetailsRMAttr(out, base+"/_instruction_details", a.InstructionDetails); err != nil {
			return err
		}
	}
	return participationsRMAttr(out, base, "_other_participation", entryOtherParticipationsOf(owner))
}

// compositionNameRMAttr writes the composition's own name as `<base>/_name`,
// base being the template root (REQ-140), in the DV_TEXT leaf form: a plain
// name as the bare value with any `|formatting`, a coded one in the
// `|code` + `|value` + `|terminology` substitution form (REQ-053), and one the
// suffixes cannot carry as `_name|raw`, since no underscore family nests below
// `_name`. implied is the name decode gives a body without `_name`
// ([impliedCompositionName]): a plain DV_TEXT of that value, one that is no
// coded text and sets nothing but its value, writes nothing, so a round trip
// names the composition the same way and one named after its template carries
// no extra key. A nil name writes nothing either.
func compositionNameRMAttr(out map[string]any, base string, name rm.DVTextLike, implied string) error {
	if name == nil || rm.IsTypedNil(name) {
		return nil
	}
	m, err := canonicalObject(name)
	if err != nil {
		return err
	}
	if value := m.member("value"); plainText(m) && value.isString() && value.textIs(implied) {
		return nil
	}
	_, err = emitLeafValue(out, base+"/_name", name, "DV_TEXT", false, false)
	return err
}

// plainText reports whether a canonical object is a DV_TEXT that carries
// nothing but its value.
func plainText(m canonValue) bool {
	if !m.member("_type").textIs("DV_TEXT") {
		return false
	}
	for k := range m.members {
		if string(k) != "_type" && string(k) != "value" {
			return false
		}
	}
	return true
}

// wfDefinitionRMAttr writes INSTRUCTION.wf_definition, a DV_PARSABLE, at path
// (`<instruction>/_wf_definition`) through the DV_PARSABLE leaf emitter, so a
// value its suffixes cannot carry, such as one with a charset or a language,
// rides `_wf_definition|raw` at its own key, as an `original_content` does.
// The emitter writes the value under the bare key; this family spells it
// `|value`, as ITS-REST 1.1.0 Simplified Formats § INSTRUCTION and the
// PROBE-086 corpus do, so the bare key is written there instead. A nil one
// writes nothing.
func wfDefinitionRMAttr(out map[string]any, path string, wf *rm.DVParsable) error {
	if wf == nil {
		return nil
	}
	sub := make(map[string]any, 2)
	if _, err := emitLeafValue(sub, path, *wf, "DV_PARSABLE", false, false); err != nil {
		return err
	}
	for key, v := range sub {
		if key == path {
			key += "|value"
		}
		out[key] = v
	}
	return nil
}

// nullRMAttrs writes an ELEMENT's `_null_flavour` and `_null_reason` — the two
// families that stand in for the value a collapsed leaf would otherwise carry.
//
// Both go out through [emitLeafValue], so each is spelled in its own datatype's
// suffix form (`|code`+`|value`(+`|terminology`) for the coded null flavour, a
// bare value for the reason) with the `|raw` carrier behind it for a decorated
// one. Both fields are pointers/interfaces, so nil is genuine absence and there
// is no zero/absent ambiguity to resolve.
func nullRMAttrs(out map[string]any, base string, el rm.Element) error {
	if el.NullFlavour != nil {
		if _, err := emitLeafValue(out, base+"/_null_flavour", *el.NullFlavour, "DV_CODED_TEXT", false, false); err != nil {
			return err
		}
	}
	if el.NullReason != nil && !rm.IsTypedNil(el.NullReason) {
		if _, err := emitLeafValue(out, base+"/_null_reason", el.NullReason, "DV_TEXT", false, false); err != nil {
			return err
		}
	}
	return nil
}

// rmattrLocatableAttrs returns the two LOCATABLE-wide attributes the underscore
// grammar carries — the LINK list and the FEEDER_AUDIT — and whether owner is a
// LOCATABLE the grammar models at all.
//
// `uid` rides the generated rm.Locatable.GetUID accessor (ADR 0013), but
// LOCATABLE.links and LOCATABLE.feeder_audit have none, and the SDK uses no
// reflection (idiom.md § API conventions) — so the composition-tree LOCATABLE
// set is enumerated here.
// Demographic LOCATABLEs (PERSON, ROLE, PARTY_IDENTITY, …) are deliberately absent:
// no COMPOSITION attribute reaches one, and admitting a type the walk cannot
// produce would weaken the fail-loud report [rmattrEncode] makes of a miss.
func rmattrLocatableAttrs(owner any) ([]rm.Link, *rm.FeederAudit, bool) {
	if v, ok := as[rm.Composition](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.Section](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.Observation](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.Evaluation](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.Instruction](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.Action](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.AdminEntry](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.GenericEntry](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.Activity](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.Cluster](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.Element](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.ItemTree](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.ItemList](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.ItemTable](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.ItemSingle](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.History[rm.ItemStructure]](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.PointEvent[rm.ItemStructure]](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	if v, ok := as[rm.IntervalEvent[rm.ItemStructure]](owner); ok {
		return v.Links, v.FeederAudit, true
	}
	return nil, nil, false
}

// entryWorkflowIDOf returns ENTRY.workflow_id, or nil when owner is not an
// ENTRY. All five ENTRY subtypes declare it; GENERIC_ENTRY does not (it is a
// CONTENT_ITEM, not an ENTRY), and nothing above ENTRY does — which is what
// makes the decode-side rminfo check refuse `_work_flow_id` on a SECTION, a
// CLUSTER or an ELEMENT.
func entryWorkflowIDOf(owner any) rm.ObjectRefLike {
	if v, ok := as[rm.Observation](owner); ok {
		return v.WorkflowID
	}
	if v, ok := as[rm.Evaluation](owner); ok {
		return v.WorkflowID
	}
	if v, ok := as[rm.Instruction](owner); ok {
		return v.WorkflowID
	}
	if v, ok := as[rm.Action](owner); ok {
		return v.WorkflowID
	}
	if v, ok := as[rm.AdminEntry](owner); ok {
		return v.WorkflowID
	}
	return nil
}

// entryOtherParticipationsOf returns ENTRY.other_participations, or nil when
// owner is not an ENTRY. Same owner set as `workflow_id` — all five ENTRY
// subtypes declare it and nothing else does, which is what makes the decode-side
// rminfo check refuse `_other_participation:N` on a SECTION or a CLUSTER.
func entryOtherParticipationsOf(owner any) []rm.Participation {
	if v, ok := as[rm.Observation](owner); ok {
		return v.OtherParticipations
	}
	if v, ok := as[rm.Evaluation](owner); ok {
		return v.OtherParticipations
	}
	if v, ok := as[rm.Instruction](owner); ok {
		return v.OtherParticipations
	}
	if v, ok := as[rm.Action](owner); ok {
		return v.OtherParticipations
	}
	if v, ok := as[rm.AdminEntry](owner); ok {
		return v.OtherParticipations
	}
	return nil
}

// entryProviderOf returns ENTRY.provider, or nil when owner is not an ENTRY. Same
// owner set as `workflow_id`; neither `rmpath` nor the Web Template builder
// projects the attribute, so `_provider` is its only FLAT spelling and there is no
// double-spelling hazard of the kind the composer has.
func entryProviderOf(owner any) rm.PartyProxy {
	if v, ok := as[rm.Observation](owner); ok {
		return v.Provider
	}
	if v, ok := as[rm.Evaluation](owner); ok {
		return v.Provider
	}
	if v, ok := as[rm.Instruction](owner); ok {
		return v.Provider
	}
	if v, ok := as[rm.Action](owner); ok {
		return v.Provider
	}
	if v, ok := as[rm.AdminEntry](owner); ok {
		return v.Provider
	}
	return nil
}

// careEntryGuidelineIDOf returns CARE_ENTRY.guideline_id, or nil when owner is
// not a CARE_ENTRY.
//
// The owner set is **narrower** than `workflow_id`'s: `guideline_id` is declared
// on CARE_ENTRY, and ADMIN_ENTRY is an ENTRY but not a CARE_ENTRY, so it has no
// `_guideline_id` at all. wire.md § REQ-140's table says "ENTRY subtypes" for
// both, which is the coarse reading; the RM is the authority for which class
// declares what, and the corpus agrees —
// `ehrbase_conformance_admin_entry.json` carries `_work_flow_id|*` and no
// `_guideline_id`, while `action` / `evaluation` / `instruction` / `observation`
// carry both.
func careEntryGuidelineIDOf(owner any) rm.ObjectRefLike {
	if v, ok := as[rm.Observation](owner); ok {
		return v.GuidelineID
	}
	if v, ok := as[rm.Evaluation](owner); ok {
		return v.GuidelineID
	}
	if v, ok := as[rm.Instruction](owner); ok {
		return v.GuidelineID
	}
	if v, ok := as[rm.Action](owner); ok {
		return v.GuidelineID
	}
	return nil
}

// uidRMAttr writes `<base>/_uid`.
//
// The key is a bare string, so the concrete UID_BASED_ID subtype has no channel
// of its own and decode re-derives it from the lexical form ([uidBasedIDType]).
// A value whose form implies the *other* subtype would therefore come back
// retyped — the codec refuses rather than emitting a payload that does not
// round-trip. An OBJECT_VERSION_ID whose value is not a well-formed version id
// is refused for the same reason, and its error says so. An all-zero id writes
// nothing, the same reason [codePhraseToFlat] skips an empty code_string: there
// is no value to carry, and an unconditional emit would put a blank `_uid` on
// every composition.
func uidRMAttr(out map[string]any, base string, uid rm.UIDBasedID) error {
	var value, kind string
	switch u := uid.(type) {
	case nil:
		return nil
	case rm.HierObjectID:
		value, kind = u.Value, "HIER_OBJECT_ID"
	case *rm.HierObjectID:
		if u == nil {
			return nil
		}
		value, kind = u.Value, "HIER_OBJECT_ID"
	case rm.ObjectVersionID:
		value, kind = u.Value, "OBJECT_VERSION_ID"
	case *rm.ObjectVersionID:
		if u == nil {
			return nil
		}
		value, kind = u.Value, "OBJECT_VERSION_ID"
	default:
		return fmt.Errorf("%w: %q cannot carry a %T", ErrUnsupportedDatatype, base+"/_uid", uid)
	}
	if value == "" {
		return nil
	}
	if implied := uidBasedIDType(value); implied != kind {
		if kind == "OBJECT_VERSION_ID" {
			// The value fails rm.ParseObjectVersionID. Its parse error quotes
			// the value, so it stays out of this value-free text.
			return fmt.Errorf("%w: %q carries an OBJECT_VERSION_ID whose value is not a well-formed object_id::creating_system_id::version_tree_id, so decode would read it as a HIER_OBJECT_ID",
				ErrUnsupportedDatatype, base+"/_uid")
		}
		return fmt.Errorf("%w: %q carries a %s whose value is the lexical form of a %s; the bare `_uid` key cannot distinguish them, so decode would retype it",
			ErrUnsupportedDatatype, base+"/_uid", kind, implied)
	}
	out[base+"/_uid"] = value
	return nil
}

// linksRMAttr writes `<base>/_link:N|meaning`, `|type` and `|target` for each
// LINK, indexed by list position. All three attributes are RM-mandatory, so a
// populated list always contributes the full triple.
func linksRMAttr(out map[string]any, base string, links []rm.Link) error {
	for i, l := range links {
		path := base + "/_link:" + strconv.Itoa(i)
		meaning, err := plainDVText(path+"|meaning", l.Meaning, "LINK")
		if err != nil {
			return err
		}
		typ, err := plainDVText(path+"|type", l.Type, "LINK")
		if err != nil {
			return err
		}
		out[path+"|meaning"] = meaning
		out[path+"|type"] = typ
		out[path+"|target"] = l.Target.Value
	}
	return nil
}

// plainDVText reduces an RM-mandatory DV_TEXT attribute to the plain string its
// suffix carries — LINK's `|meaning` / `|type`, PARTICIPATION's `|function`.
// owner names the RM class in the "absent" message.
//
// None of these suffixes has a channel for a coded term or a DV_TEXT decoration
// (`formatting`, `hyperlink`, `language`, `encoding`, `mappings`), and these
// families have no `|raw` carrier anywhere in the grammar, so such a value is a
// typed error rather than a silent narrowing to its rubric.
func plainDVText(key string, v rm.DVTextLike, owner string) (string, error) {
	if v == nil || rm.IsTypedNil(v) {
		return "", fmt.Errorf("%w: %q is RM-mandatory on %s but absent", ErrUnsupportedDatatype, key, owner)
	}
	dv, plain := as[rm.DVText](v)
	if !plain {
		return "", fmt.Errorf("%w: %q cannot carry a %T; the %s suffixes take a plain DV_TEXT", ErrUnsupportedDatatype, key, v, owner)
	}
	if dv.Formatting != nil || dv.Hyperlink != nil || dv.Language != nil || dv.Encoding != nil || len(dv.Mappings) > 0 {
		return "", fmt.Errorf("%w: %q cannot carry a decorated DV_TEXT (formatting, hyperlink, language, encoding or mappings)", ErrUnsupportedDatatype, key)
	}
	return dv.Value, nil
}

// objectRefRMAttr writes an OBJECT_REF family (`_work_flow_id`,
// `_guideline_id`) as `|id`, the optional `|id_scheme`, `|namespace` and
// `|type` — the corpus's spelling, which uses `|namespace` where the party
// grammar uses `|id_namespace`.
//
// `|id_scheme` is the OBJECT_ID discriminator both ways: present for a
// GENERIC_ID (it carries the scheme), absent for a HIER_OBJECT_ID. Every other
// OBJECT_ID subtype is scheme-less and would therefore be indistinguishable
// from HIER_OBJECT_ID on the wire, so it is refused instead of being retyped by
// the round-trip. An OBJECT_REF *subtype* (PARTY_REF, LOCATABLE_REF,
// ACCESS_GROUP_REF) is refused on the same grounds — the suffix set carries no
// `_type`.
func objectRefRMAttr(out map[string]any, path string, ref rm.ObjectRefLike) error {
	if ref == nil || rm.IsTypedNil(ref) {
		return nil
	}
	o, plain := as[rm.ObjectRef](ref)
	if !plain {
		return fmt.Errorf("%w: %q cannot carry a %T; the suffix set carries no subtype discriminator", ErrUnsupportedDatatype, path, ref)
	}
	// A typed nil (`(*GenericID)(nil)` held in the OBJECT_ID interface) misses
	// the `case nil` arm, so each pointer arm re-checks: MarshalFlat is public
	// API and a Go-constructed OBJECT_REF can carry one. uidRMAttr guards the
	// same shape.
	switch id := o.ID.(type) {
	case nil:
		return fmt.Errorf("%w: %q is RM-mandatory on OBJECT_REF but absent", ErrUnsupportedDatatype, path+"|id")
	case rm.GenericID:
		out[path+"|id"] = id.Value
		out[path+"|id_scheme"] = id.Scheme
	case *rm.GenericID:
		if id == nil {
			return fmt.Errorf("%w: %q is RM-mandatory on OBJECT_REF but absent", ErrUnsupportedDatatype, path+"|id")
		}
		out[path+"|id"] = id.Value
		out[path+"|id_scheme"] = id.Scheme
	case rm.HierObjectID:
		out[path+"|id"] = id.Value
	case *rm.HierObjectID:
		if id == nil {
			return fmt.Errorf("%w: %q is RM-mandatory on OBJECT_REF but absent", ErrUnsupportedDatatype, path+"|id")
		}
		out[path+"|id"] = id.Value
	default:
		return fmt.Errorf("%w: %q cannot carry a %T; only GENERIC_ID (with `|id_scheme`) and HIER_OBJECT_ID (without) are distinguishable in this suffix set",
			ErrUnsupportedDatatype, path+"|id", o.ID)
	}
	out[path+"|namespace"] = o.Namespace
	out[path+"|type"] = o.Type
	return nil
}

// eventContextRMAttrs writes the EVENT_CONTEXT optionals. end_time, location
// and a facility its name alone holds ride the ctx/ short forms the reference
// reads as defaults that land on EVENT_CONTEXT alone: ctx/end_time,
// ctx/location and ctx/health_care_facility|name (REQ-053, ADR 0015 decision
// 6). Any other facility is written whole as `_health_care_facility`, and the
// participations as `_participation:N`, under the real `context` segment
// (REQ-140): a ctx/ participation would also fill every ENTRY without
// other_participations in the reference, which adds data. `end_time` and
// `location` are pointers and `health_care_facility` an interface, so nil is
// genuine absence and there is no zero/absent ambiguity of the kind
// EVENT_CONTEXT.setting has.
func eventContextRMAttrs(out map[string]any, base string, ec rm.EventContext) error {
	if ec.EndTime != nil {
		if err := bareDateTimeRMAttr(out, ctxEndTime, *ec.EndTime); err != nil {
			return err
		}
	}
	if ec.Location != nil {
		out[ctxLocation] = *ec.Location
	}
	if name, alone := facilityNameAlone(ec.HealthCareFacility); alone {
		out[ctxFacilityName] = name
	} else if err := partyRMAttr(out, base+"/_health_care_facility", ec.HealthCareFacility); err != nil {
		return err
	}
	return participationsRMAttr(out, base, "_participation", ec.Participations)
}

// facilityNameAlone returns the name of a health care facility that is a
// PARTY_IDENTIFIED holding a non-empty name and nothing else, the one
// ctx/health_care_facility|name carries whole. alone is false for any other
// facility, a PARTY_RELATED among them.
func facilityNameAlone(p rm.PartyIdentifiedLike) (name string, alone bool) {
	if p == nil || rm.IsTypedNil(p) {
		return "", false
	}
	identified, ok := as[rm.PartyIdentified](p)
	if !ok || identified.Name == nil || *identified.Name == "" ||
		identified.ExternalRef != nil || len(identified.Identifiers) > 0 {
		return "", false
	}
	return *identified.Name, true
}

// bareDateTimeRMAttr writes a DV_DATE_TIME the grammar spells as a bare value at
// key — EVENT_CONTEXT's ctx/end_time and FEEDER_AUDIT_DETAILS' `|time`.
//
// A decorated DV_DATE_TIME (a magnitude_status, an accuracy, a normal status or
// range) has no carrier there — and unlike a template-constrained leaf there is no
// `|raw` to fall back on, since the key is one scalar inside a family's grammar —
// so it is a typed error. An empty value writes nothing, matching [uidRMAttr].
func bareDateTimeRMAttr(out map[string]any, key string, t rm.DVDateTime) error {
	if t.MagnitudeStatus != nil || t.Accuracy != nil || t.NormalStatus != nil ||
		t.NormalRange != nil || len(t.OtherReferenceRanges) > 0 {
		return fmt.Errorf("%w: %q is a bare value and cannot carry a decorated DV_DATE_TIME (magnitude_status, accuracy, normal status or range)",
			ErrUnsupportedDatatype, key)
	}
	if t.Value == "" {
		return nil
	}
	out[key] = t.Value
	return nil
}
