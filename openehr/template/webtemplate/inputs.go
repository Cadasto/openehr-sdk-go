package webtemplate

import (
	impl "github.com/cadasto/openehr-sdk-go/internal/templatecompile"
	"github.com/cadasto/openehr-sdk-go/openehr/template/constraints"
	"github.com/cadasto/openehr-sdk-go/openehr/templatecompile"
)

// inputsFor maps a compiled value node to the WebTemplate inputs for the
// core clinical datatype subset (REQ-106). Input suffix and type mirror the
// EHRbase v2.3 reference exactly; list values, terminology, pattern and
// numeric-range validation are populated where the constraint carries them.
// Deeper input contents (date patterns, default values, duration/precision
// ranges, per-unit validation, term bindings) are documented deviations —
// see deviations.md. cfg gives the languages of the list items' labels.
func inputsFor(v *templatecompile.CompiledNode, cfg *config) []Input {
	return valueInputs(v.RMTypeName(), v, cfg)
}

// valueInputs is inputsFor for a value of rmType whose compiled node is v, or
// nil for a value the template does not constrain: the inputs of a constraint
// that constrains nothing.
func valueInputs(rmType string, v *templatecompile.CompiledNode, cfg *config) []Input {
	switch rmType {
	case "DV_TEXT":
		return textInputs(v)
	case "DV_CODED_TEXT":
		return codedTextInputs(v, cfg)
	case "DV_QUANTITY":
		return quantityInputs(v)
	case "DV_COUNT":
		return []Input{{Type: "INTEGER", Validation: intRangeValidation(childConstraint[constraints.CInteger](v, "magnitude").Range)}}
	case "DV_ORDINAL":
		return ordinalInputs(v, cfg)
	case "DV_DATE_TIME":
		return []Input{{Type: "DATETIME", Validation: patternValidation(childConstraint[constraints.CDateTime](v, "value").Pattern)}}
	case "DV_DATE":
		return []Input{{Type: "DATE", Validation: patternValidation(childConstraint[constraints.CDate](v, "value").Pattern)}}
	case "DV_TIME":
		return []Input{{Type: "TIME", Validation: patternValidation(childConstraint[constraints.CTime](v, "value").Pattern)}}
	case "DV_BOOLEAN":
		return []Input{{Type: "BOOLEAN"}}
	case "DV_DURATION":
		return durationInputs(v)
	case "DV_PROPORTION":
		return proportionInputs(v)
	case "PARTY_PROXY":
		return partyProxyInputs()
	}
	return nil
}

// textInputs emits the single TEXT input for DV_TEXT. The C_STRING
// constraint lives on the value node's value child; its list becomes the
// input's list, each entry labelled with its own string, its list_open flag
// becomes listOpen, and a pattern that is not blank becomes the input's
// validation pattern, mirroring the reference. This listOpen is the OPT's
// flag, not the empty-list reading codedTextInputs applies.
func textInputs(v *templatecompile.CompiledNode) []Input {
	in := Input{Type: "TEXT"}
	cs := childConstraint[constraints.CString](v, "value")
	for _, s := range cs.List {
		in.List = append(in.List, InputListItem{Value: s, Label: s})
	}
	in.ListOpen = cs.ListOpen
	in.Validation = patternValidation(cs.Pattern)
	return []Input{in}
}

// codedTextInputs emits the single "code" input for DV_CODED_TEXT. The
// C_CODE_PHRASE constraint, or the one a C_CODE_REFERENCE carries, lives on
// the value node's defining_code child; an absent or code-less constraint
// leaves the list open. A C_CODE_REFERENCE whose code phrase names no
// terminology takes the one its terminology: URI names
// ([constraints.CodePhraseWithTerminologyOf]), as the reference reads that
// URI; deviations.md names where the two spell it differently. Local
// (archetype-internal) terminology is implied and omitted, mirroring the
// reference, which carries `terminology` only for external bindings. A
// local code the value's own archetype defines no term for is left out of
// the list, as the reference leaves it out, and a list left with no code
// is open, as a code-less one is. A local code's entry carries the code's
// labels in the template's languages ([listItem]).
func codedTextInputs(v *templatecompile.CompiledNode, cfg *config) []Input {
	in := Input{Suffix: "code", Type: "CODED_TEXT"}
	cp, _ := constraints.CodePhraseWithTerminologyOf(childConstraint[constraints.PrimitiveConstraint](v, "defining_code"))
	if cp.Terminology != localTerminology {
		in.Terminology = cp.Terminology
	}
	for _, code := range cp.CodeList {
		if cp.Terminology != localTerminology {
			item, _ := listItem(v, code, nil)
			in.List = append(in.List, item)
			continue
		}
		if item, defined := listItem(v, code, cfg); defined {
			in.List = append(in.List, item)
		}
	}
	in.ListOpen = len(in.List) == 0
	return []Input{in}
}

// localTerminology is the archetype-internal terminology id; the
// reference omits `terminology` for it (only external bindings such as
// "openehr" are surfaced).
const localTerminology = "local"

// quantityInputs emits the magnitude (DECIMAL) + unit (CODED_TEXT) pair.
func quantityInputs(v *templatecompile.CompiledNode) []Input {
	mag := Input{Suffix: "magnitude", Type: "DECIMAL"}
	unit := Input{Suffix: "unit", Type: "CODED_TEXT"}
	dq := constraintOf[constraints.DvQuantity](v)
	for _, u := range dq.Units {
		unit.List = append(unit.List, InputListItem{Value: u.Units, Label: u.Units})
	}
	if len(dq.Units) == 1 {
		mag.Validation = rangeValidation(dq.Units[0].Magnitude)
	}
	return []Input{mag, unit}
}

// ordinalInputs emits the single CODED_TEXT input carrying the ordinal list,
// each entry of a local symbol with its labels in the template's languages
// ([listItem]). A symbol of another terminology gets none, as a coded text's
// external code gets none, even where the archetype defines a term under its
// code string.
func ordinalInputs(v *templatecompile.CompiledNode, cfg *config) []Input {
	in := Input{Type: "CODED_TEXT"}
	for _, sym := range constraintOf[constraints.CDvOrdinal](v).Values {
		labels := cfg
		if sym.Symbol.Terminology != localTerminology {
			labels = nil
		}
		item, _ := listItem(v, sym.Symbol.CodeString, labels)
		ordinal := sym.Value
		item.Ordinal = &ordinal
		in.List = append(in.List, item)
	}
	return []Input{in}
}

// durationInputs emits the INTEGER duration fields. When the C_DURATION
// pattern (on the value child) constrains which components are allowed, only
// those fields are emitted, in the pattern's letter order (e.g. "PYMWD" →
// year, month, week, day). An empty pattern emits all seven fields.
func durationInputs(v *templatecompile.CompiledNode) []Input {
	fields := durationFields(childConstraint[constraints.CDuration](v, "value").Pattern)
	out := make([]Input, 0, len(fields))
	for _, f := range fields {
		out = append(out, Input{Suffix: f, Type: "INTEGER"})
	}
	return out
}

// unconstrainedDurationInputs emits the duration fields for an in-context
// DV_DURATION leaf — one the template never constrains, so there is no
// C_DURATION pattern to narrow the set. The reference emits all seven
// fields, each carrying a ">= 0" range (a duration component cannot be
// negative); measured on INTERVAL_EVENT.width in the corona golden.
func unconstrainedDurationInputs() []Input {
	fields := durationFields("")
	out := make([]Input, 0, len(fields))
	for _, f := range fields {
		zero := 0.0
		out = append(out, Input{
			Suffix:     f,
			Type:       "INTEGER",
			Validation: &Validation{Range: &Range{Min: &zero, MinOp: ">="}},
		})
	}
	return out
}

// durationFields returns the allowed duration component names in order. An
// ISO-8601-style pattern (e.g. "PYMWD", "PYMDTHMS") maps each letter to a
// field; "M" is month before the "T" separator and minute after it. An empty
// pattern yields all seven fields in EHRbase's default order.
func durationFields(pattern string) []string {
	if pattern == "" {
		return []string{"year", "month", "day", "week", "hour", "minute", "second"}
	}
	var out []string
	afterT := false
	for _, r := range pattern {
		switch r {
		case 'T':
			afterT = true
		case 'Y':
			out = append(out, "year")
		case 'M':
			if afterT {
				out = append(out, "minute")
			} else {
				out = append(out, "month")
			}
		case 'W':
			out = append(out, "week")
		case 'D':
			out = append(out, "day")
		case 'H':
			out = append(out, "hour")
		case 'S':
			out = append(out, "second")
		}
	}
	return out
}

// proportionInputs emits the numerator + denominator DECIMAL pair. When
// the OPT fixes the proportion kind to percent (type C_INTEGER list [2])
// and carries no explicit denominator constraint, the reference derives
// the denominator bound `>=100 <=100` from the kind — mirrored here.
func proportionInputs(v *templatecompile.CompiledNode) []Input {
	num := Input{Suffix: "numerator", Type: "DECIMAL", Validation: rangeValidation(childConstraint[constraints.CReal](v, "numerator").Range)}
	den := Input{Suffix: "denominator", Type: "DECIMAL", Validation: rangeValidation(childConstraint[constraints.CReal](v, "denominator").Range)}
	if den.Validation == nil {
		den.Validation = kindDenominatorValidation(childConstraint[constraints.CInteger](v, "type").List)
	}
	return []Input{num, den}
}

// proportionKindPercent is the openEHR PROPORTION_KIND pk_percent value:
// the denominator is fixed at 100.
const proportionKindPercent = 100

// kindDenominatorValidation derives the fixed denominator bound implied
// by a single-valued proportion-kind constraint, or nil. Only the percent
// kind (2) is mirrored — the only kind the reference fixture pins
// (deviations.md lists the rest). Each call allocates its bounds afresh:
// a built tree is read-only, and fresh bounds keep a caller who edits one
// tree anyway from reaching any other Build's.
func kindDenominatorValidation(kinds []int64) *Validation {
	if len(kinds) != 1 || kinds[0] != 2 {
		return nil
	}
	lo, hi := float64(proportionKindPercent), float64(proportionKindPercent)
	return &Validation{Range: &Range{Min: &lo, MinOp: ">=", Max: &hi, MaxOp: "<="}}
}

// intRangeValidation is rangeValidation for INTEGER inputs: the
// reference normalises exclusive integer bounds to inclusive
// (>10 → >=11, <15 → <=14), mirrored here.
func intRangeValidation(nr constraints.NumericRange) *Validation {
	v := rangeValidation(nr)
	if v == nil {
		return nil
	}
	if v.Range.Min != nil && v.Range.MinOp == ">" {
		*v.Range.Min++
		v.Range.MinOp = ">="
	}
	if v.Range.Max != nil && v.Range.MaxOp == "<" {
		*v.Range.Max--
		v.Range.MaxOp = "<="
	}
	return v
}

// patternValidation wraps a constraint pattern, a temporal one (e.g.
// "yyyy-mm-ddTHH:MM:SS") or a C_STRING's, as input validation, or nil when
// unconstrained. The reference copies the OPT pattern verbatim.
func patternValidation(pattern string) *Validation {
	if pattern == "" {
		return nil
	}
	return &Validation{Pattern: pattern}
}

// partyProxyInputs emits the four fixed TEXT identity inputs.
func partyProxyInputs() []Input {
	return []Input{
		{Suffix: "id", Type: "TEXT"},
		{Suffix: "id_scheme", Type: "TEXT"},
		{Suffix: "id_namespace", Type: "TEXT"},
		{Suffix: "name", Type: "TEXT"},
	}
}

// listItem builds a coded list entry, its label the text of the code's term
// in the value node's nearest enclosing archetype root, as [termText] reads a
// node's own, and none where that root does not define the code; the second
// result reports whether it does.
//
// Where cfg lists languages beyond the document language, the entry's
// localized labels hold the text of that term in each of them that has one,
// the document language included, as the reference fills them; a language
// whose term is missing gets no label. A template in one language, or a nil
// cfg, gives no localized labels, so the output of a template in one
// language stays as it was.
func listItem(v *templatecompile.CompiledNode, code string, cfg *config) (InputListItem, bool) {
	label, defined := impl.RootTermItem(v, code, "text")
	item := InputListItem{Value: code, Label: label}
	if cfg == nil || len(cfg.languages) < 2 {
		return item, defined
	}
	for _, lang := range cfg.languages {
		text, _ := impl.RootTermItemLang(cfg.compiled, v, code, lang, "text")
		if text == "" {
			continue
		}
		if item.LocalizedLabels == nil {
			item.LocalizedLabels = make(map[string]string, len(cfg.languages))
		}
		item.LocalizedLabels[lang] = text
	}
	return item, defined
}

// childNode returns the first child of v reached through attribute attr, or
// nil, also for a nil v.
func childNode(v *templatecompile.CompiledNode, attr string) *templatecompile.CompiledNode {
	if v == nil {
		return nil
	}
	a := v.Attribute(attr)
	if a == nil {
		return nil
	}
	if cs := impl.ChildNodes(a); len(cs) > 0 {
		return cs[0]
	}
	return nil
}

// childConstraint returns the typed primitive constraint on v's child reached
// through attribute attr, or the zero value when absent.
func childConstraint[T any](v *templatecompile.CompiledNode, attr string) T {
	return constraintOf[T](childNode(v, attr))
}

// constraintOf returns v's primitive constraint as a T, or the zero value when
// v is nil or carries no constraint of that type.
func constraintOf[T any](v *templatecompile.CompiledNode) T {
	var zero T
	if v == nil {
		return zero
	}
	if pc, ok := v.PrimitiveConstraint().(T); ok {
		return pc
	}
	return zero
}

// rangeValidation converts a numeric range constraint into input validation,
// or nil when the range constrains nothing — unbounded on both sides, or
// the zero NumericRange that childConstraint yields when the constraint is
// absent (IsBounded covers both; a zero range must not become the
// impossible interval 0<x<0).
func rangeValidation(nr constraints.NumericRange) *Validation {
	if !nr.IsBounded() {
		return nil
	}
	r := &Range{}
	if !nr.LowerUnbounded {
		lo := nr.Lower
		r.Min = &lo
		r.MinOp = ">"
		if nr.LowerInclusive {
			r.MinOp = ">="
		}
	}
	if !nr.UpperUnbounded {
		hi := nr.Upper
		r.Max = &hi
		r.MaxOp = "<"
		if nr.UpperInclusive {
			r.MaxOp = "<="
		}
	}
	return &Validation{Range: r}
}
