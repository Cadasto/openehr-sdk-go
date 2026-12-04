package simplified

// REQ-053 — the ctx/ reference defaults. A ctx/ key that gives an id builds a
// PARTY_REF from it and from ctx/id_namespace and ctx/id_scheme, and
// ctx/id_namespace also fills the namespace of every reference the body spells
// without one. ctx/id_scheme fills no reference the body spells: a body
// reference spelled without |id_scheme is a HIER_OBJECT_ID.

import (
	"fmt"
	"strconv"
	"strings"
)

// ctxRefs holds what ctx/id_namespace and ctx/id_scheme give the references
// a decode builds or completes. The zero value, and a nil *ctxRefs, give
// neither.
type ctxRefs struct {
	namespace, scheme         string
	haveNamespace, haveScheme bool
}

// readCtxRefs reads ctx/id_namespace and ctx/id_scheme out of ctx, the ctx/
// map [siphonContext] built, origin naming the body key each arrived under.
// A value that is not a string is refused naming its key. A null one never
// reaches ctx: it is absent (REQ-053).
func readCtxRefs(ctx map[string]any, origin map[string]string) (ctxRefs, error) {
	var r ctxRefs
	var err error
	if v, given := ctx[ctxIDNamespace]; given {
		if r.namespace, err = ctxString(ctxSpelling(origin, ctxIDNamespace), v); err != nil {
			return ctxRefs{}, err
		}
		r.haveNamespace = true
	}
	if v, given := ctx[ctxIDScheme]; given {
		if r.scheme, err = ctxString(ctxSpelling(origin, ctxIDScheme), v); err != nil {
			return ctxRefs{}, err
		}
		r.haveScheme = true
	}
	return r, nil
}

// defaultNamespace returns the namespace ctx/id_namespace gives a reference
// the body spells without one, and whether it gives one.
func (r *ctxRefs) defaultNamespace() (string, bool) {
	if r == nil {
		return "", false
	}
	return r.namespace, r.haveNamespace
}

// partyRef builds the PARTY_REF the ctx/ key spelled label gives with id: of
// type PARTY, in the namespace ctx/id_namespace gives, its id a GENERIC_ID
// whose scheme is ctx/id_scheme, else ctx/id_namespace, as the reference
// implementation has it. An id with no ctx/id_namespace is refused naming
// label, as the party grammar refuses |id without |id_namespace.
func (r *ctxRefs) partyRef(label, id string) (map[string]any, error) {
	namespace, given := r.defaultNamespace()
	if !given {
		return nil, fmt.Errorf("%w: %s gives a reference id, but no ctx/id_namespace gives its namespace (RM-mandatory on OBJECT_REF)",
			ErrUnsupportedDatatype, strconv.Quote(label))
	}
	scheme := namespace
	if r.haveScheme {
		scheme = r.scheme
	}
	return map[string]any{
		"_type":     "PARTY_REF",
		"id":        map[string]any{"_type": "GENERIC_ID", "value": id, "scheme": scheme},
		"namespace": namespace,
		"type":      partyRefType,
	}, nil
}

// refID returns the id value of the reference ref holds, a canonical
// OBJECT_REF, and whether it holds one.
func refID(ref any) (string, bool) {
	r, _ := ref.(map[string]any)
	id, _ := r["id"].(map[string]any)
	v, ok := id["value"].(string)
	return v, ok
}

// compactIdentifiers reads a compact ctx/participation_identifiers value, s,
// spelled label: `issuer::assigner::id::type` items joined by `;`, each one
// DV_IDENTIFIER, an empty part absent. An item that does not have four parts,
// and one with no id (DV_IDENTIFIER `Id_valid`), are refused naming label and
// never the item, which can hold a person's identifier.
func compactIdentifiers(label, s string) ([]any, error) {
	items := strings.Split(s, ";")
	out := make([]any, 0, len(items))
	for i, item := range items {
		parts := strings.Split(item, "::")
		if len(parts) != 4 {
			// The item is left out: it can hold a person's identifier.
			return nil, fmt.Errorf("%w: %q item %d does not have the four parts issuer::assigner::id::type",
				ErrUnsupportedDatatype, label, i)
		}
		dv, err := identifierFromParts(label, parts[0], parts[1], parts[2], parts[3])
		if err != nil {
			return nil, err
		}
		out = append(out, dv)
	}
	return out, nil
}

// identifierFromParts builds the DV_IDENTIFIER with id and, where not empty,
// issuer, assigner and typ. An empty id is refused naming label: the RM
// requires one (DV_IDENTIFIER `Id_valid`).
func identifierFromParts(label, issuer, assigner, id, typ string) (map[string]any, error) {
	if id == "" {
		return nil, fmt.Errorf("%w: %q gives an identifier with no id (RM invariant `Id_valid`)", ErrUnsupportedDatatype, label)
	}
	dv := map[string]any{"_type": "DV_IDENTIFIER", "id": id}
	for field, v := range map[string]string{"issuer": issuer, "assigner": assigner, "type": typ} {
		if v != "" {
			dv[field] = v
		}
	}
	return dv, nil
}

// spellsExpandedIdentifiers reports whether fields, one participation's fields
// by slot, hold an expanded ctx/participation_identifiers key.
func spellsExpandedIdentifiers(fields map[string]ctxParticipationField) bool {
	for slot := range fields {
		if strings.HasPrefix(slot, ctxIdentifiersField+"|") {
			return true
		}
	}
	return false
}

// expandedIdentifiers builds the DV_IDENTIFIERs the expanded
// ctx/participation_identifiers keys of one participation spell, fields being
// that participation's fields by slot ([ctxPartKey.slot]). Each index M is one
// identifier, the indexes running from 0 with no gap; an identifier with no
// id is refused naming one of its keys. Expanded values are kept as written.
func expandedIdentifiers(fields map[string]ctxParticipationField) ([]any, error) {
	byIndex := make(map[int]map[string]ctxParticipationField)
	for slot, f := range fields {
		rest, ok := strings.CutPrefix(slot, ctxIdentifiersField+"|")
		if !ok {
			continue
		}
		item, idx, _ := strings.Cut(rest, ":")
		m, err := strconv.Atoi(idx)
		if err != nil {
			// Unreachable: [ctxParticipationKey] read the index.
			return nil, fmt.Errorf("%w: invalid :index in %q", ErrUnknownPath, f.label)
		}
		if byIndex[m] == nil {
			byIndex[m] = make(map[string]ctxParticipationField)
		}
		byIndex[m][item] = f
	}
	out := make([]any, 0, len(byIndex))
	for m := range len(byIndex) {
		item, present := byIndex[m]
		if !present {
			return nil, fmt.Errorf("%w: %q sits in a sparse :index sequence of identifiers (no :%d); the indexes must run 0..%d",
				ErrUnknownPath, highestIdentifierLabel(byIndex), m, len(byIndex)-1)
		}
		label := anyCtxParticipationLabel(item)
		if id, given := item["id"]; given {
			label = id.label
		}
		dv, err := identifierFromParts(label, item["issuer"].value, item["assigner"].value, item["id"].value, item["type"].value)
		if err != nil {
			return nil, err
		}
		// An expanded key holds what it spells, an empty issuer, assigner or
		// type included.
		for _, field := range []string{"issuer", "assigner", "type"} {
			if f, given := item[field]; given {
				dv[field] = f.value
			}
		}
		out = append(out, dv)
	}
	return out, nil
}

// highestIdentifierLabel names a key of the highest index in byIndex, the one
// a gap below it leaves sparse.
func highestIdentifierLabel(byIndex map[int]map[string]ctxParticipationField) string {
	top := -1
	for m := range byIndex {
		top = max(top, m)
	}
	return anyCtxParticipationLabel(byIndex[top])
}
