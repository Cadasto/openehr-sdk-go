package simplified

// REQ-053 — the ctx/ entry defaults. Each key gives its value to every target
// the body leaves without one, with or without the template: the provider and
// the work flow id to each ENTRY, a time and a current state to each ACTION, a
// timing to each ACTIVITY, an origin to each OBSERVATION HISTORY, a narrative
// to each INSTRUCTION, and links to the COMPOSITION where the body gives its
// root none. The start time and the earliest event time stand behind
// ctx/action_time and ctx/history_origin only in a decode given the template
// ([completeRequired]), which runs after these defaults are placed.

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/cadasto/openehr-sdk-go/internal/bmmtype"
	tcimpl "github.com/cadasto/openehr-sdk-go/internal/templatecompile"
	"github.com/cadasto/openehr-sdk-go/openehr/terminology"
)

// The ctx/ entry-default keys ([ctxFields]). ctxWorkflowPrefix starts the four
// ctx/work_flow_id suffix keys, and ctxNamespace, read only for the work flow
// id, gives its namespace where |namespace is absent.
const (
	ctxProviderName   = "ctx/provider_name"
	ctxProviderID     = "ctx/provider_id"
	ctxWorkflowPrefix = "ctx/work_flow_id"
	ctxNamespace      = "ctx/namespace"
	ctxActionTime     = "ctx/action_time"
	ctxCurrentState   = "ctx/action_ism_transition_current_state"
	ctxActivityTiming = "ctx/activity_timing"
	ctxHistoryOrigin  = "ctx/history_origin"
	ctxNarrative      = "ctx/instruction_narrative"
)

// ctxEntryKeys are the entry-default keys parseCtx reads into
// [ctxEntryFields], each with the suffix the table gives it, if any.
var ctxEntryKeys = []string{
	ctxProviderName, ctxProviderID, ctxNamespace,
	ctxWorkflowPrefix + "|id", ctxWorkflowPrefix + "|id_scheme", ctxWorkflowPrefix + "|namespace", ctxWorkflowPrefix + "|type",
	ctxActionTime, ctxCurrentState, ctxActivityTiming, ctxHistoryOrigin, ctxNarrative,
}

// ctxLinkPrefix starts each ctx/link key, `ctx/link|<suffix>` or
// `ctx/link:N|<suffix>`, the suffix one of [linkTails].
const ctxLinkPrefix = "ctx/link"

// ctxLinkKey reads key as a ctx/link key: the index it carries, -1 where it
// carries none, and its suffix tail, such as "|meaning". isLink is false for
// a key with another suffix, no suffix or a sub-path: that key is unmatched
// content (REQ-170). An index that is not a decimal, or that passes
// [maxRepeatIndex], is refused naming the key.
func ctxLinkKey(key string) (index int, tail string, isLink bool, err error) {
	rest, ok := strings.CutPrefix(key, ctxLinkPrefix)
	if !ok || strings.Contains(rest, "/") {
		return 0, "", false, nil
	}
	head, suffix, suffixed := strings.Cut(rest, "|")
	if !suffixed || !linkTails["|"+suffix] {
		return 0, "", false, nil
	}
	if head == "" {
		return -1, "|" + suffix, true, nil
	}
	idx, indexed := strings.CutPrefix(head, ":")
	if !indexed {
		return 0, "", false, nil
	}
	n, err := ctxKeyIndex(key, idx)
	if err != nil {
		return 0, "", true, err
	}
	return n, "|" + suffix, true, nil
}

// ctxEntryFields collects the entry-default keys parseCtx meets, for
// [ctxEntryFields.build] to read once every key, the reference keys
// included, is in hand.
type ctxEntryFields struct {
	// fields holds each string key of [ctxEntryKeys] by its ctx/ key.
	fields map[string]ctxParticipationField
	// links holds one ctx/link group per index as written, -1 for none.
	links map[int]*rmattrGroup
}

// read records key, an entry-default key, and its value val, which the body
// spelled as label. A ctx/link value is kept as written for the LINK grammar
// to judge; every other value must be a string.
func (e *ctxEntryFields) read(key, label string, val any) error {
	if index, tail, isLink, _ := ctxLinkKey(key); isLink {
		if e.links == nil {
			e.links = make(map[int]*rmattrGroup)
		}
		g := e.links[index]
		if g == nil {
			g = newRMAttrGroup("ctx", "link", index, nil, nil)
			e.links[index] = g
		}
		g.put(tail, val, label)
		return nil
	}
	s, err := ctxString(label, val)
	if err != nil {
		return err
	}
	if e.fields == nil {
		e.fields = make(map[string]ctxParticipationField)
	}
	e.fields[key] = ctxParticipationField{value: s, label: label}
	return nil
}

// entryDefaults are the values the ctx/ entry defaults give their targets
// ([applyEntryDefaults]), each nil where no key gives one.
type entryDefaults struct {
	provider, workflow              map[string]any
	actionTime, historyOrigin       map[string]any
	currentState, timing, narrative map[string]any
	links                           []any
}

// build reads the collected keys into the values they give, with refs, what
// ctx/id_namespace and ctx/id_scheme give a reference. It refuses, naming the
// key and wrapping [ErrUnsupportedDatatype], an empty provider name or
// narrative, a current state that is neither a code nor a rubric of the
// openEHR instruction states group, and a work flow id nothing gives a scheme.
func (e ctxEntryFields) build(refs *ctxRefs) (entryDefaults, error) {
	var d entryDefaults
	var err error
	if d.provider, err = e.providerJSON(refs); err != nil {
		return d, err
	}
	if d.workflow, err = e.workflowJSON(refs); err != nil {
		return d, err
	}
	if f, given := e.fields[ctxActionTime]; given {
		d.actionTime = map[string]any{"_type": "DV_DATE_TIME", "value": f.value}
	}
	if f, given := e.fields[ctxHistoryOrigin]; given {
		d.historyOrigin = map[string]any{"_type": "DV_DATE_TIME", "value": f.value}
	}
	if f, given := e.fields[ctxCurrentState]; given {
		if d.currentState, err = ctxCurrentStateJSON(f); err != nil {
			return d, err
		}
	}
	if f, given := e.fields[ctxActivityTiming]; given {
		// The formalism the spec's own ACTIVITY examples write.
		d.timing = map[string]any{"_type": "DV_PARSABLE", "value": f.value, "formalism": "timing"}
	}
	if f, given := e.fields[ctxNarrative]; given {
		if f.value == "" {
			return d, fmt.Errorf("%w: %q is present but empty (RM invariant `Valid_value`); an instruction carrying no narrative is spelled by the key's absence",
				ErrUnsupportedDatatype, f.label)
		}
		d.narrative = textJSON(f.value)
	}
	if d.links, err = e.linksJSON(); err != nil {
		return d, err
	}
	return d, nil
}

// providerJSON builds the PARTY_IDENTIFIED ctx/provider_name and
// ctx/provider_id give, or nil where neither is given: the name, and the
// reference the id builds ([ctxRefs.partyRef]). An empty name is refused, as
// the RM forbids it (`Name_valid`).
func (e ctxEntryFields) providerJSON(refs *ctxRefs) (map[string]any, error) {
	name, haveName := e.fields[ctxProviderName]
	id, haveID := e.fields[ctxProviderID]
	if !haveName && !haveID {
		return nil, nil
	}
	party := map[string]any{"_type": "PARTY_IDENTIFIED"}
	if haveName {
		if name.value == "" {
			return nil, fmt.Errorf("%w: %q is present but empty (RM invariant `Name_valid`); a provider carrying no name is spelled by the key's absence",
				ErrUnsupportedDatatype, name.label)
		}
		party["name"] = name.value
	}
	if haveID {
		ref, err := refs.partyRef(id.label, id.value)
		if err != nil {
			return nil, err
		}
		party["external_ref"] = ref
	}
	return party, nil
}

// workflowJSON builds the OBJECT_REF the ctx/work_flow_id suffixes give, or
// nil where none is given. Its id is always a GENERIC_ID: a missing
// |id_scheme takes ctx/id_scheme, else ctx/id_namespace, and one none of the
// three gives is refused naming |id. A missing |namespace takes
// ctx/namespace, else ctx/id_namespace; |id, |namespace and |type are
// RM-mandatory, as in the _work_flow_id grammar, and one still missing is
// refused naming its key.
func (e ctxEntryFields) workflowJSON(refs *ctxRefs) (map[string]any, error) {
	suffix := func(s string) (ctxParticipationField, bool) {
		f, given := e.fields[ctxWorkflowPrefix+"|"+s]
		return f, given
	}
	id, haveID := suffix("id")
	scheme, haveScheme := suffix("id_scheme")
	namespace, haveNamespace := suffix("namespace")
	typ, haveType := suffix("type")
	if !haveID && !haveScheme && !haveNamespace && !haveType {
		return nil, nil
	}
	missing := func(s string) error {
		return fmt.Errorf("%w: ctx/work_flow_id is missing the required %q (RM-mandatory on OBJECT_REF)",
			ErrUnsupportedDatatype, ctxWorkflowPrefix+"|"+s)
	}
	if !haveID {
		return nil, missing("id")
	}
	if !haveScheme {
		switch {
		case refs.haveScheme:
			scheme.value = refs.scheme
		case refs.haveNamespace:
			scheme.value = refs.namespace
		default:
			return nil, fmt.Errorf("%w: %q gives a reference id, but none of %q, ctx/id_scheme and ctx/id_namespace gives its scheme (GENERIC_ID scheme is mandatory)",
				ErrUnsupportedDatatype, id.label, ctxWorkflowPrefix+"|id_scheme")
		}
	}
	if !haveNamespace {
		if ns, given := e.fields[ctxNamespace]; given {
			namespace.value = ns.value
		} else if namespace.value, haveNamespace = refs.defaultNamespace(); !haveNamespace {
			return nil, missing("namespace")
		}
	}
	if !haveType {
		return nil, missing("type")
	}
	return map[string]any{
		"_type":     "OBJECT_REF",
		"id":        map[string]any{"_type": "GENERIC_ID", "value": id.value, "scheme": scheme.value},
		"namespace": namespace.value,
		"type":      typ.value,
	}, nil
}

// ctxCurrentStateJSON builds the DV_CODED_TEXT f names: the member of the
// openEHR instruction states group whose code, or else whose rubric, it
// holds. A value that is neither is refused naming its key.
func ctxCurrentStateJSON(f ctxParticipationField) (map[string]any, error) {
	code, rubric := f.value, ""
	var member bool
	if rubric, member = terminology.InstructionStates.Rubric(code); !member {
		if code, member = terminology.InstructionStates.Code(f.value); member {
			rubric = f.value
		}
	}
	if !member {
		return nil, fmt.Errorf("%w: %q holds %s, which is neither a code nor a rubric of the openEHR instruction states group",
			ErrUnsupportedDatatype, f.label, strconv.Quote(f.value))
	}
	return map[string]any{
		"_type": "DV_CODED_TEXT", "value": rubric,
		"defining_code": codePhraseJSON(code, terminology.ID),
	}, nil
}

// linksJSON builds one LINK per ctx/link index, read as `_link:N` is: each
// with its RM-mandatory |meaning, |type and |target, the indexes running from
// 0 with no gap, a key with no index the `:0` one and refused beside it.
func (e ctxEntryFields) linksJSON() ([]any, error) {
	if len(e.links) == 0 {
		return nil, nil
	}
	indexes := make(map[int]bool, len(e.links))
	for index := range e.links {
		indexes[index] = true
	}
	// The rules judge the whole sequence; a refusal names its highest index,
	// the one a gap or a collision leaves out of place.
	order := slices.Sorted(maps.Keys(e.links))
	if err := checkRMAttrIndexes(*e.links[order[len(order)-1]], rmattrFamilies["_link"], indexes); err != nil {
		return nil, err
	}
	out := make([]any, len(e.links))
	for _, index := range order {
		g := *e.links[index]
		link, err := decodeRMAttrLink(g, "")
		if err != nil {
			return nil, err
		}
		out[g.slot()] = link
	}
	return out, nil
}

// applyEntryDefaults gives each value d holds to every target in compJSON
// that the body leaves without one (REQ-053): the links to the composition
// where the body gives it none, and the rest to the entries, activities and
// histories below it ([entryDefaults.fill]). Each value placed is a copy,
// charged to budget, since the copies grow with the targets.
func applyEntryDefaults(compJSON map[string]any, d entryDefaults, budget *allocBudget) error {
	if len(d.links) > 0 {
		if given, _ := compJSON["links"].([]any); len(given) == 0 {
			if err := budget.add(len(d.links)); err != nil {
				return err
			}
			compJSON["links"] = d.links
		}
	}
	if d.provider == nil && d.workflow == nil && d.actionTime == nil && d.historyOrigin == nil &&
		d.currentState == nil && d.timing == nil && d.narrative == nil {
		return nil
	}
	return d.fillUnder(compJSON["content"], budget)
}

// fillUnder fills every object in node, at any depth ([entryDefaults.fill]).
func (d entryDefaults) fillUnder(node any, budget *allocBudget) error {
	switch n := node.(type) {
	case []any:
		for _, e := range n {
			if err := d.fillUnder(e, budget); err != nil {
				return err
			}
		}
	case map[string]any:
		if t, _ := n["_type"].(string); t != "" {
			if err := d.fill(n, bmmtype.Class(t), budget); err != nil {
				return err
			}
		}
		for _, v := range n {
			if err := d.fillUnder(v, budget); err != nil {
				return err
			}
		}
	}
	return nil
}

// fill gives n, an object of RM class class, each value of d it takes and
// lacks: an ENTRY its provider and workflow_id, an ACTION its time and its ISM
// transition's current state, the transition built where n has none, an
// ACTIVITY its timing, an INSTRUCTION its narrative, and an OBSERVATION the
// origin of its data and state HISTORY.
func (d entryDefaults) fill(n map[string]any, class string, budget *allocBudget) error {
	set := func(obj map[string]any, attr string, v map[string]any) error {
		if v == nil || obj[attr] != nil {
			return nil
		}
		if err := budget.add(1); err != nil {
			return err
		}
		obj[attr] = deepCopyJSON(v)
		return nil
	}
	if entry, _ := tcimpl.ClassConformsTo(class, "ENTRY"); entry {
		if err := set(n, "provider", d.provider); err != nil {
			return err
		}
		if err := set(n, "workflow_id", d.workflow); err != nil {
			return err
		}
	}
	switch class {
	case "ACTION":
		if err := set(n, "time", d.actionTime); err != nil {
			return err
		}
		if d.currentState == nil {
			return nil
		}
		tr, _ := n["ism_transition"].(map[string]any)
		if tr == nil {
			if n["ism_transition"] != nil {
				return nil // a value canonical JSON judges
			}
			if err := budget.add(1); err != nil {
				return err
			}
			tr = map[string]any{"_type": "ISM_TRANSITION"}
			n["ism_transition"] = tr
		}
		return set(tr, "current_state", d.currentState)
	case "ACTIVITY":
		return set(n, "timing", d.timing)
	case "INSTRUCTION":
		return set(n, "narrative", d.narrative)
	case "OBSERVATION":
		for _, attr := range []string{"data", "state"} {
			if history, _ := n[attr].(map[string]any); history != nil {
				if err := set(history, "origin", d.historyOrigin); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
