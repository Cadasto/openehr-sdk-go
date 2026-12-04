package simplified

// REQ-053 — the STRUCTURED format and the FLAT<->STRUCTURED
// interconversion. STRUCTURED is FLAT re-nested: every non-root segment
// becomes an array (arrays throughout, even at single cardinality), leaf
// attribute suffixes become |-prefixed keys inside the array element, and the
// template-id root is a single object. The two variants share one identifier
// grammar, so interconversion needs no Web Template (spec §Conversion Between
// Formats).

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/template/webtemplate"
)

// MarshalStructured encodes comp as STRUCTURED JSON using wt.
func MarshalStructured(comp *rm.Composition, wt *webtemplate.WebTemplate) ([]byte, error) {
	flat, err := encodeFlat(comp, wt)
	if err != nil {
		return nil, err
	}
	s, err := flatToStructured(flat, bareAsValue)
	if err != nil {
		return nil, err
	}
	return json.Marshal(s)
}

// UnmarshalStructured decodes STRUCTURED JSON into a canonical COMPOSITION
// using wt. It restructures to FLAT and decodes that as [UnmarshalFlat] does.
//
// A member the decode does not read is ignored by default, and the value
// holds the rest of the body. [WithUnmatched] reports each such member by its
// path of members from the root, and [WithStrict] refuses the first, wrapping
// [ErrUnknownPath].
func UnmarshalStructured(data []byte, wt *webtemplate.WebTemplate, opts ...Option) (*rm.Composition, error) {
	s, err := unmarshalObject(data)
	if err != nil {
		return nil, err
	}
	var judge *webtemplate.WebTemplate
	if wt != nil && wt.Tree != nil {
		judge = wt
	}
	flat, skipped, err := structuredToFlatJudged(s, judge)
	if err != nil {
		return nil, err
	}
	if judge == nil {
		return nil, ErrNoTemplate
	}
	cfg := newDecodeConfig(opts)
	var loc locator
	if cfg.tracked() {
		if loc, err = structuredLocations(data); err != nil {
			return nil, err
		}
	}
	return decodeFlatMap(flat, wt, cfg, loc, memberKeys(skipped))
}

// FlatToStructured restructures FLAT JSON into STRUCTURED JSON (no OPT needed).
//
// Without a template the restructuring cannot tell which datatype a leaf has,
// so a bare value beside the leaf's suffixes or members stays the "|" member,
// the spelling of the FLAT key itself, and [StructuredToFlat] gives that key
// back as written. Decode reads the "|" member as the bare value, as it reads
// the "|value" member. For the reference implementation's "|value" spelling,
// encode the composition with [MarshalStructured], which knows each leaf's
// datatype.
func FlatToStructured(data []byte) ([]byte, error) {
	flat, err := unmarshalObject(data)
	if err != nil {
		return nil, err
	}
	s, err := flatToStructured(flat, bareAsKey)
	if err != nil {
		return nil, err
	}
	return json.Marshal(s)
}

// StructuredToFlat restructures STRUCTURED JSON into FLAT JSON (no OPT needed).
func StructuredToFlat(data []byte) ([]byte, error) {
	s, err := unmarshalObject(data)
	if err != nil {
		return nil, err
	}
	flatMap, err := structuredToFlat(s)
	if err != nil {
		return nil, err
	}
	return json.Marshal(flatMap)
}

// flatToStructured nests a FLAT map. The first path segment (template id) is a
// single object; every deeper segment is an array indexed by its :index. Keys
// are processed in sorted order — output must not depend on Go map iteration
// (determinism is a hard requirement) — and a key whose placement conflicts
// with another key's (scalar vs object at one slot) is an error, never a
// last-write-wins overwrite. spelling is the member a bare value beside its
// leaf's members takes.
func flatToStructured(flat map[string]any, spelling bareSpelling) (map[string]any, error) {
	// A key that is no path in the FLAT grammar has no STRUCTURED member to
	// become: refused, as decode refuses it (REQ-170).
	keys := slices.Sorted(maps.Keys(flat))
	if err := checkFlatKeys(keys); err != nil {
		return nil, err
	}
	// `x|` spells the bare value of `x`: the two are one key here, and differing
	// values are refused, since restructuring cannot tell which one a decode
	// would read.
	flat, fold := foldEmptySuffix(flat, keys)
	if fold.spellings != nil {
		keys = slices.Sorted(maps.Keys(flat))
	}
	if err := fold.settle(nil); err != nil {
		return nil, err
	}
	root := make(map[string]any)
	budget := &allocBudget{limit: maxTotalNodes}
	var ctxObj map[string]any
	// bares holds the element objects a bare value was placed on, for
	// [spellBareValues] to respell once every key is placed, where spelling
	// asks for it.
	var bares []map[string]any
	for _, key := range keys {
		val := flat[key]
		// Context is grouped under a ctx object with direct (non-arrayified)
		// values, unlike clinical data (spec §Structured format).
		if rest, ok := strings.CutPrefix(key, "ctx/"); ok {
			if ctxObj == nil {
				ctxObj = make(map[string]any)
				root["ctx"] = ctxObj
			}
			// A suffixed ctx field nests its |suffix members under the field name,
			// the same shape a clinical leaf takes — `ctx/setting|code` becomes
			// ctx.setting["|code"], not a literal "setting|code" member. ctx/setting
			// (REQ-053, 2026-08-05) is the first suffixed ctx field, so this is the
			// first time the distinction is observable; a flat piped member would
			// not round-trip through a reference-shaped STRUCTURED body.
			if base, suffix, piped := strings.Cut(rest, "|"); piped {
				leaf, isObj := ctxObj[base].(map[string]any)
				if !isObj {
					leaf = make(map[string]any)
					if prev, taken := ctxObj[base]; taken {
						// The field's direct value, placed before its suffixes by
						// the sorted key order, moves onto the field's object as the
						// `"|"` member, which a leaf slot's bare value keeps beside
						// a |value of its own ([bareStructuredKey]): ctx/setting
						// has one. STRUCTURED → FLAT gives it back as the field's
						// own key (REQ-140). A null one is carried
						// as written, as the null member, for decode to read as
						// absent (REQ-053). An object never gets here: it is
						// refused below, before its field's suffixes.
						leaf[bareStructuredKey] = prev
					}
					ctxObj[base] = leaf
				}
				leaf["|"+suffix] = val
				continue
			}
			// A ctx/ field holds a value, and its suffixes ride keys of their
			// own. An object here has the shape the field's suffixes take, so
			// it would merge with them above, one overwriting the other, or be
			// read back as suffixes by STRUCTURED → FLAT: refused instead. Keys
			// run sorted and `x|` is folded onto `x`, so a direct value always
			// comes before its field's |suffix keys, which find it above.
			if _, isObj := val.(map[string]any); isObj {
				return nil, fmt.Errorf("%w: %q holds a JSON object; a ctx/ field holds a value, and its suffixes ride keys of their own",
					ErrUnsupportedDatatype, key)
			}
			ctxObj[rest] = val
			continue
		}
		pk, err := parseFlatKey(key)
		if err != nil {
			return nil, err
		}
		if len(pk.segs) == 0 || pk.segs[0].id == "" {
			return nil, fmt.Errorf("%w: empty root segment in %q", ErrUnknownPath, key)
		}
		rootID := pk.segs[0].id
		obj, _ := root[rootID].(map[string]any)
		if obj == nil {
			obj = make(map[string]any)
			root[rootID] = obj
		}
		rest := pk.segs[1:]
		if len(rest) == 0 {
			if pk.suffix == "" {
				// A bare value on the root segment has no STRUCTURED slot; the
				// decoder rejects the same key, so dropping it here would make
				// interconversion silently lossy.
				return nil, fmt.Errorf("%w: bare value at root segment %q", ErrUnknownPath, key)
			}
			// The root segment's `:0` spelling reaches the same member.
			if err := placeMember(obj, "|"+pk.suffix, val, rootID, 0); err != nil {
				return nil, fmt.Errorf("simplified: structured %q: %w", key, err)
			}
			continue
		}
		if err := insertStructured(obj, rest, pk.suffix, val, budget, &bares); err != nil {
			return nil, fmt.Errorf("simplified: structured %q: %w", key, err)
		}
	}
	if spelling == bareAsValue {
		spellBareValues(bares)
	}
	return root, nil
}

// bareSpelling is the STRUCTURED member [flatToStructured] gives a bare value
// that sits beside its leaf's suffixes or members.
type bareSpelling bool

const (
	// bareAsKey keeps the bare value as [bareStructuredKey], the FLAT key's
	// own spelling. OPT-free conversion writes it: without a template it
	// cannot tell whether the leaf's datatype has a bare value, so it gives
	// the key back as written, and FLAT → STRUCTURED → FLAT and STRUCTURED →
	// FLAT → STRUCTURED are both exact (REQ-053).
	bareAsKey bareSpelling = false
	// bareAsValue respells the bare value as [bareValueMember], the
	// reference implementation's spelling, or a DV_MULTIMEDIA's as
	// [emptyBareMember] ([spellBareValues]). Encode writes it, since encode
	// writes a bare value only at a datatype that has one.
	bareAsValue bareSpelling = true
)

// bareValueMember is the STRUCTURED member encode gives a leaf's **bare** FLAT
// value when that leaf also carries |suffixes or nested `_` attributes, so the
// array element has to be an object: `|value`, the reference implementation's
// spelling (ADR 0014). A DV_MULTIMEDIA's uri is the exception: encode writes
// it as [emptyBareMember], since neither reference CDR reads `|value` there
// (REQ-053, issue 532).
//
// A leaf carrying *only* a bare value stays a bare scalar in the array, which is
// what every STRUCTURED body this codec has ever emitted looks like; the member
// appears exactly where the alternative is a scalar/object collision. Several FLAT
// leaves genuinely have that shape — a DV_TEXT beside `|formatting`, a DV_COUNT
// beside `|normal_status`, any bare leaf carrying a REQ-140 `_` family, a
// DV_PARSABLE beside its RM-mandatory `|formalism`, and a DV_MULTIMEDIA, whose
// bare key is the uri and whose `|mediatype` + `|size` are RM-mandatory.
//
// OPT-free STRUCTURED → FLAT writes the member as `x|value`, which the FLAT decode
// reads as the bare value of every datatype that has one ([readsBareValue]), and
// as the own `|value` of DV_CODED_TEXT, DV_ORDINAL and DV_SCALE, which have no
// bare value: the Web Template decides at decode what the conversion cannot.
// OPT-free FLAT → STRUCTURED writes no such member for a bare key: it keeps
// [bareStructuredKey] ([bareAsKey]).
const bareValueMember = "|" + bareValueSuffix

// mediaTypeMember is the STRUCTURED member of a DV_MULTIMEDIA's media type,
// the suffix [multimediaToFlat] writes for every DV_MULTIMEDIA, since its
// media_type is RM-mandatory. No other datatype reads that suffix
// ([allowedSuffixes]), so an element holding it is a DV_MULTIMEDIA's, and
// [spellBareValues] tells the datatype by it.
const mediaTypeMember = "|mediatype"

// bareStructuredKey is the STRUCTURED member, `"|"`, that a bare value keeps
// where its element also holds a `|value` suffix of its own: the `"|"+suffix`
// convention with the empty suffix the FLAT key itself spells. The two values
// then never share one member, and OPT-free conversion gives each back as
// written. FLAT → STRUCTURED places every bare value here. OPT-free
// conversion keeps it there ([bareAsKey]); encode moves it to
// [bareValueMember], or a DV_MULTIMEDIA's to [emptyBareMember], once every
// key is placed ([spellBareValues]), except a null one and one beside a
// `|value` of its own. A ctx/ field keeps it too,
// since ctx/setting has a `|value` of its own.
const bareStructuredKey = "|"

// emptyBareMember is the STRUCTURED member `""`, another spelling of a bare
// value beside its leaf's members that decode reads as [bareStructuredKey].
// Encode writes a DV_MULTIMEDIA's uri as it, the one spelling of it both
// reference CDRs read ([spellBareValues]).
const emptyBareMember = ""

// isBareMember reports whether name is [bareStructuredKey] or
// [emptyBareMember], the members decode reads as the bare value of the
// element they sit on.
func isBareMember(name string) bool {
	return name == bareStructuredKey || name == emptyBareMember
}

// spellBareValues moves the bare value of each element object in bares, which
// holds it as [bareStructuredKey], to [bareValueMember], as encode writes it,
// or to [emptyBareMember] where the element is a DV_MULTIMEDIA's, one holding
// [mediaTypeMember]: the reference writes `|value` there too, but neither it
// nor another CDR reads it back, and both read `""` (REQ-053).
// An element that also holds a |value suffix keeps [bareStructuredKey], so two
// values never share one member. So does a null bare value, which carries
// nothing and is absent wherever its key resolves (REQ-053), where a `|value`
// would be a suffix a position with no bare value does not read. Encode
// writes a bare value only at a datatype that has one, so the respelling
// never turns a bare value into a datatype's own `|value`; OPT-free
// conversion, which cannot tell the datatype, does not respell ([bareAsKey]).
func spellBareValues(bares []map[string]any) {
	for _, el := range bares {
		v, held := el[bareStructuredKey]
		if _, own := el[bareValueMember]; !held || own || v == nil {
			continue
		}
		delete(el, bareStructuredKey)
		member := bareValueMember
		if _, multimedia := el[mediaTypeMember]; multimedia {
			member = emptyBareMember
		}
		el[member] = v
	}
}

// heldNull marks an array slot that a bare FLAT value of JSON null was placed
// in, so that a suffix or child placed at the same slot later carries the null
// as the bare value member, as it carries a bare value that is not null
// (REQ-053: OPT-free conversion carries a null as written). A slot no key
// filled, such as one padded before a higher :index, holds nil instead and
// gains no member. The STRUCTURED map is only ever marshalled, and heldNull
// marshals as null.
type heldNull struct{}

// MarshalJSON writes the null the slot holds.
func (heldNull) MarshalJSON() ([]byte, error) { return []byte("null"), nil }

// insertStructured places val at segs (relative to obj), growing arrays by
// :index. A bare leaf sets the array element to the scalar value, unless the slot
// already holds (or later needs) an object, in which case it takes
// [bareStructuredKey] and the object joins bares; a suffixed leaf sets a |suffix
// key on the element object. The :index is bounded so a hostile key cannot force
// an unbounded allocation; two values competing for one slot is an error, never a
// last-write-wins overwrite.
func insertStructured(obj map[string]any, segs []flatSeg, suffix string, val any, budget *allocBudget, bares *[]map[string]any) error {
	seg := segs[0]
	idx := max(seg.idx, 0)
	if idx > maxRepeatIndex {
		return fmt.Errorf("%w: :index %d on %q exceeds bound %d", ErrUnknownPath, idx, seg.id, maxRepeatIndex)
	}
	arr, _ := obj[seg.id].([]any)
	if need := idx + 1 - len(arr); need > 0 {
		if err := budget.add(need); err != nil {
			return err
		}
	}
	for len(arr) <= idx {
		arr = append(arr, nil)
	}
	obj[seg.id] = arr

	isLeaf := len(segs) == 1
	if isLeaf && suffix == "" {
		switch cur := arr[idx].(type) {
		case nil, heldNull:
			// A null is absent beside a value, so a second spelling of the slot
			// that holds a value replaces a held null rather than conflicting.
			if val == nil {
				val = heldNull{}
			}
			arr[idx] = val
		case map[string]any:
			*bares = append(*bares, cur)
			return placeMember(cur, bareStructuredKey, val, seg.id, idx)
		default:
			// A second spelling holding null is absent beside the value the
			// slot holds, whichever of the two the sorted key order placed first.
			if val != nil {
				return fmt.Errorf("%w: conflicting values at %q index %d", ErrUnknownPath, seg.id, idx)
			}
		}
		return nil
	}
	el, ok := arr[idx].(map[string]any)
	if !ok {
		el = make(map[string]any)
		// A scalar already at this slot is the same leaf's bare value, placed before
		// its suffixes by the sorted key order: it moves onto the object rather than
		// colliding with it, a null one included.
		switch cur := arr[idx].(type) {
		case nil:
		case heldNull:
			el[bareStructuredKey] = nil
			*bares = append(*bares, el)
		default:
			el[bareStructuredKey] = cur
			*bares = append(*bares, el)
		}
		arr[idx] = el
	}
	if isLeaf {
		return placeMember(el, "|"+suffix, val, seg.id, idx)
	}
	return insertStructured(el, segs[1:], suffix, val, budget, bares)
}

// placeMember sets the member name of el, an array element at index idx of
// id, to val, for a FLAT key that spells it. Two spellings of one slot (`x`
// and `x:0`) can both reach one member; a null is absent beside a value
// (REQ-053), so one holding null gives way to the other, whichever the sorted
// key order placed first, and two that both hold a value conflict.
func placeMember(el map[string]any, name string, val any, id string, idx int) error {
	cur, taken := el[name]
	switch {
	case !taken, cur == nil:
		el[name] = val
	case val != nil:
		return fmt.Errorf("%w: conflicting values at %q index %d", ErrUnknownPath, id, idx)
	}
	return nil
}

// structuredToFlat flattens a STRUCTURED map into a FLAT map. Each array
// element takes a :index; |-prefixed keys become the FLAT |suffix. A malformed
// shape (non-object root, non-array clinical child) is an error rather than a
// silent drop (REQ-053). A null is absent (REQ-053), and the restructuring
// carries it as written: a null array element becomes a FLAT key holding null
// at its :index, and a null member a FLAT key holding null without one, which
// a decode then reads as absent wherever the key resolves. A null top-level
// member (the template root, ctx) has no FLAT key to hold it, and is absent.
func structuredToFlat(s map[string]any) (map[string]any, error) {
	out, _, err := structuredToFlatJudged(s, nil)
	return out, err
}

// structuredToFlatJudged is [structuredToFlat] for a decode against wt. At
// every level of the body a member whose name the FLAT grammar does not read
// there is unmatched content whatever the JSON shape of its value (REQ-170):
// it is set aside, not flattened, and skipped returns its member path,
// slash-joined with each array position as a segment of its own. A name the
// grammar reads keeps the shape refusals. [memberLevel] holds the rule. With a
// nil wt nothing is judged, as OPT-free conversion needs.
func structuredToFlatJudged(s map[string]any, wt *webtemplate.WebTemplate) (map[string]any, []string, error) {
	w := structuredWalker{out: make(map[string]any), wt: wt}
	for rootID, v := range s {
		if wt != nil && rootID != wt.Tree.ID && rootID != "ctx" {
			w.skipped = append(w.skipped, rootID)
			continue
		}
		if v == nil {
			// Absent (REQ-053): no FLAT key holds a root or the ctx object.
			continue
		}
		obj, ok := v.(map[string]any)
		if !ok {
			return nil, nil, fmt.Errorf("%w: structured root %q is not an object (%T)", ErrUnknownPath, rootID, v)
		}
		// The ctx object holds direct values (no arrays / :index), inverse of
		// the ctx grouping in flatToStructured.
		if rootID == "ctx" {
			if err := w.ctx(obj); err != nil {
				return nil, nil, err
			}
			continue
		}
		level := opaqueLevel
		if wt != nil {
			level = nodeLevel(wt.Tree, "")
		}
		if err := w.walk(rootID, rootID, level, obj); err != nil {
			return nil, nil, err
		}
	}
	return w.out, w.skipped, nil
}

// structuredWalker accumulates the FLAT entries of a STRUCTURED body and,
// against a Web Template, the member paths it set aside as unmatched.
type structuredWalker struct {
	out     map[string]any
	wt      *webtemplate.WebTemplate
	skipped []string
	// ctxFrom records the ctx member path each ctx/ key came from, for
	// [structuredWalker.putCtx] to name.
	ctxFrom map[string]string
}

// ctxFieldNames are the ctx/ fields the decode reads, by member name: the
// fields of [ctxFields], each suffix pair under its one field, the ctx/
// participation fields and ctx/link. A ctx member is judged by its base ([memberBase]), so
// `"setting|code"` is the setting's and `"participation_name:1"` the
// participation name's.
var ctxFieldNames = func() map[string]bool {
	names := make(map[string]bool, len(ctxFields)+len(ctxParticipationFields))
	for key := range ctxFields {
		name, _, _ := strings.Cut(strings.TrimPrefix(key, "ctx/"), "|")
		names[name] = true
	}
	for field := range ctxParticipationFields {
		names[strings.TrimPrefix(ctxParticipationPrefix, "ctx/")+field] = true
	}
	names[strings.TrimPrefix(ctxLinkPrefix, "ctx/")] = true
	return names
}()

// ctx flattens the fields of the ctx object. A field the decode does not read
// is set aside whatever it holds; so is a member of a field's object that is
// not a suffix, since a ctx/ field reads its suffixes and nothing else, and an
// object under a piped member the decode does not read, such as
// `"participation_name|note"`, whose FLAT keys would all be unmatched. Two
// members that spell one FLAT key, a field's |suffix member and the piped
// member, must give it one value (REQ-053).
func (w *structuredWalker) ctx(obj map[string]any) error {
	for _, k := range slices.Sorted(maps.Keys(obj)) {
		cv := obj[k]
		if w.wt != nil && !ctxFieldNames[memberBase(k)] {
			w.skipped = append(w.skipped, "ctx/"+k)
			continue
		}
		// Inverse of the suffix nesting above: a ctx field carrying |suffix
		// members flattens back to one piped FLAT key per member.
		if leaf, nested := cv.(map[string]any); nested {
			if w.wt != nil && strings.Contains(k, "|") && !ctxKeyRead("ctx/"+k) {
				w.skipped = append(w.skipped, "ctx/"+k)
				continue
			}
			// An empty leaf object is refused, not skipped: flattening it to
			// nothing turns an explicit `"setting": {}` into an absent field,
			// which a WithTemplate decode then completes with the
			// 238|other care default the body plainly did not ask for — the
			// same "explicit empty is not absent" rule parseCtx enforces for
			// the FLAT pair (REQ-053).
			if len(leaf) == 0 {
				return fmt.Errorf("%w: ctx/%s is an empty object; omit the field for an absent value",
					ErrUnsupportedDatatype, k)
			}
			for _, sk := range slices.Sorted(maps.Keys(leaf)) {
				if sk == bareStructuredKey {
					// The field's direct value, spelled as a member because the
					// field also carries suffixes, as at a leaf ([bareStructuredKey]).
					if err := w.putCtx("ctx/"+k, k, leaf[sk]); err != nil {
						return err
					}
					continue
				}
				if strings.HasPrefix(sk, "|") {
					if err := w.putCtx("ctx/"+k+sk, k+"/"+sk, leaf[sk]); err != nil {
						return err
					}
					continue
				}
				if w.wt == nil {
					return fmt.Errorf("%w: ctx/%s carries member %q; a suffixed ctx leaf holds only |suffix members",
						ErrUnknownPath, k, sk)
				}
				w.skipped = append(w.skipped, "ctx/"+k+"/"+sk)
			}
			continue
		}
		if err := w.putCtx("ctx/"+k, k, cv); err != nil {
			return err
		}
	}
	return nil
}

// putCtx sets key, the FLAT key the ctx member path member spells. A second
// member that spells key with another value is refused naming both, rather
// than keeping whichever sorts last (REQ-053); a null one is absent, so it
// neither disagrees nor replaces a value.
func (w *structuredWalker) putCtx(key, member string, v any) error {
	if prev, seen := w.out[key]; seen && prev != nil {
		if v == nil {
			return nil
		}
		if !sameCtxValue(prev, v) {
			return fmt.Errorf("%w: conflicting spellings of %s: ctx members %q and %q give different values; remove one",
				ErrUnknownPath, key, w.ctxFrom[key], member)
		}
	}
	if w.ctxFrom == nil {
		w.ctxFrom = make(map[string]string)
	}
	w.out[key] = v
	w.ctxFrom[key] = member
	return nil
}

// walk descends an object whose keys are either member names (mapping to
// arrays) or |-prefixed suffixes, accumulating FLAT entries under path.
// member is the object's member path and level what the FLAT grammar reads
// among its members ([memberLevel.judge]). An element that contributes no
// FLAT entry at all ("{}", or an object holding only empty arrays) would
// vanish from the conversion — it is an error, per the fail-loud posture —
// unless what it held was set aside as unmatched.
func (w *structuredWalker) walk(path, member string, level memberLevel, obj map[string]any) error {
	if err := w.bareValue(path, member, obj); err != nil {
		return err
	}
	for k, v := range obj {
		if isBareMember(k) {
			continue
		}
		if strings.HasPrefix(k, "|") {
			w.out[path+k] = v
			continue
		}
		below, read := level.judge(k)
		if !read {
			w.skipped = append(w.skipped, member+"/"+k)
			continue
		}
		if v == nil {
			// A null member is carried as written, for the decode to read as
			// absent (REQ-053).
			w.out[path+"/"+k] = nil
			continue
		}
		arr, ok := v.([]any)
		if !ok {
			return fmt.Errorf("%w: structured: expected an array at %q, got %T", ErrUnknownPath, path+"/"+k, v)
		}
		for i, el := range arr {
			// The position is judged before what the element holds, as the
			// FLAT decode judges a key's segments from the left (REQ-170).
			if err := below.bound.check(path, k, i); err != nil {
				return err
			}
			seg := path + "/" + k + ":" + strconv.Itoa(i)
			switch obj := el.(type) {
			case map[string]any:
				before, skippedBefore := len(w.out), len(w.skipped)
				if err := w.walk(seg, member+"/"+k+"/"+strconv.Itoa(i), below, obj); err != nil {
					return err
				}
				if len(w.out) == before && len(w.skipped) == skippedBefore {
					return fmt.Errorf("%w: structured: element at %q carries no entries", ErrUnknownPath, seg)
				}
			default:
				// A scalar, or a null element carried as written for the
				// decode to read as absent (REQ-053).
				w.out[seg] = el
			}
		}
	}
	return nil
}

// bareValue flattens the bare value obj, an object at path, holds beside its
// suffixes or members as [bareStructuredKey] or [emptyBareMember], onto path
// itself. The reference's [bareValueMember] is a suffix member like any other:
// the FLAT decode reads `x|value` as the bare value of every datatype that has
// one ([readsBareValue]). The two members here make one FLAT key, so where both
// hold a value the values must agree, and the refusal names the object's
// member path and neither value; a null one is absent beside the other
// (REQ-053).
func (w *structuredWalker) bareValue(path, member string, obj map[string]any) error {
	v, pipe := obj[bareStructuredKey]
	e, empty := obj[emptyBareMember]
	switch {
	case !pipe && !empty:
		return nil
	case pipe && empty && v != nil && e != nil && !sameCtxValue(v, e):
		return fmt.Errorf("%w: structured: the %q and %q members of %q spell one bare value twice and disagree; remove one",
			ErrUnknownPath, bareStructuredKey, emptyBareMember, member)
	case !pipe || v == nil:
		v = e
	}
	if _, taken := w.out[path]; taken {
		return fmt.Errorf("%w: structured: %q is spelled twice", ErrUnknownPath, path)
	}
	w.out[path] = v
	return nil
}
