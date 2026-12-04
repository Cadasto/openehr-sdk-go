package simplified

import (
	"errors"
	"time"

	"github.com/cadasto/openehr-sdk-go/openehr/templatecompile"
)

// Option configures a decode (UnmarshalFlat / UnmarshalStructured).
// [WithTemplate] supplies the compiled template, and [WithDefaultTime] the
// start time it gives a body with none; [WithUnmatched] and [WithStrict] say
// what happens to input the decode does not read.
type Option func(*decodeConfig)

// decodeConfig holds the resolved decode options.
type decodeConfig struct {
	template    *templatecompile.Compiled
	defaultTime time.Time
	unmatched   func(path string)
	strict      bool
}

// WithUnmatched passes every unmatched item of the input to fn while the
// decode carries on. An item is unmatched when the decode does not read it:
// a key whose path the Web Template does not resolve, an underscore-prefixed
// segment that names no RM attribute this codec carries at that node, a
// suffix outside the suffix set of its datatype (or of its underscore
// family), and a `ctx/` field this codec does not read. At every level of a
// STRUCTURED body, a member whose name the FLAT grammar does not read there is
// unmatched whatever its value holds. A key the decode reads is never
// unmatched, even where the decode then
// refuses it, and these fail the decode in every mode: the keys with no
// carrier (a PARTICIPATION `time`, a FEEDER_AUDIT_DETAILS `other_details`);
// the reference's in-context
// spelling of RM data this codec's Web Template does not model (an ACTION's
// ISM transition and time); at a leaf whose datatype
// has neither a suffix set nor a sub-path grammar, its bare value and a suffix
// naming an attribute of its RM class; any malformed value, missing required suffix (a lone bare value
// where the datatype has no bare spelling among them), disagreeing pair of
// spellings of a key the decode reads, or index past its bound; and a key
// that is not well formed in the FLAT grammar, such as "a//b|".
//
// By default the decoder ignores unmatched content: the value it returns
// holds the rest of the input and none of it. With this option fn receives
// each item, once, in the order it appears in the input, and the value
// returned is the same as without the option.
//
// fn gets the item's path. For FLAT that is the key as written, such as
// "vital_signs/body_temperature:0/any_event:0/temperature|x-note". For
// STRUCTURED it is the path of members from the root, joined by "/", with
// the position of each array element as its own segment, counting from 0:
// "vital_signs/body_temperature/0/any_event/0/temperature/0/|x-note", or
// "ctx/x-flag" for a field of the ctx object. A member whose name resolves
// nothing is reported as that member, not as what it holds. The path carries
// names only,
// never a value from the input. fn runs on the caller's goroutine, after the
// decode has read the input. Without [WithStrict], fn runs only when the decode
// succeeds.
//
// A nil fn is the same as leaving the option out. Combined with
// [WithStrict], fn receives the first unmatched item, and no other, before
// the decode is refused.
func WithUnmatched(fn func(path string)) Option {
	return func(cfg *decodeConfig) { cfg.unmatched = fn }
}

// WithStrict refuses the decode at its first unmatched item (see
// [WithUnmatched] for what is unmatched and for the form of its path), the
// first in the order the input gives. The error wraps [ErrUnknownPath] and
// names the item's path, quoted; it carries none of the item's value.
//
// Strict covers unmatched content only. An absent key is never refused,
// mandatory or not, and neither is a boundary flag an interval leaves out.
// The keys the decode reads but refuses (see [WithUnmatched]) fail in every
// mode, so a body holding one of them can fail on it before strict refuses
// its unmatched content.
//
// By default the decoder ignores unmatched content.
func WithStrict() Option {
	return func(cfg *decodeConfig) { cfg.strict = true }
}

// tracked reports whether the decode reports or refuses unmatched content.
func (c decodeConfig) tracked() bool {
	return c.unmatched != nil || c.strict
}

// WithTemplate supplies the compiled template, switching decode into
// conformant mode. The mandatory LOCATABLE.name is repopulated on every
// reconstructed node from the archetype terminology (the formats carry no
// name but the composition's own, `<root>/_name`, which decode reads in both
// modes, and the Web Template collapses the HISTORY / ITEM_STRUCTURE
// wrappers, so the compiled template is the authoritative source). Where the
// template constrains a node's name as a DV_CODED_TEXT, the node gets the
// coded name the instance generator writes there with its example fill, which
// settles a code or a text the template leaves open (a code from an external
// value set, say). The node gets a DV_TEXT name only where the name's
// alternatives disagree, or its defining_code has alternatives or constrains
// the code other than through a code phrase. A
// structure the formats fold away takes the concrete ITEM_STRUCTURE subtype
// the template gives it, such as an ITEM_LIST, which the path alone cannot
// tell from an ITEM_TREE. An event the Web Template folds into its
// OBSERVATION that the template types POINT_EVENT reads no
// "<observation>/width", "<observation>/math_function" or
// "<observation>|sample_count": those keys are unmatched content there. The
// RM-mandatory attributes the formats omit
// (HISTORY.origin, EVENT.time, ENTRY language/encoding/subject,
// EVENT_CONTEXT.setting, …) are completed from ctx defaults and RM
// conventions; these are synthesised defaults, not recovered data. A
// HISTORY whose origin neither "<observation>/history_origin" nor
// ctx/history_origin gives takes the earliest time its own events carry,
// compared as instants, else the start time, and an event with no time takes
// its HISTORY's origin. An ACTION whose time neither the body nor
// ctx/action_time gives takes the start time. An ACTIVITY
// with no action_archetype_id takes the one the instance generator writes on
// its own template node: the default /.*/ where the first C_STRING that node
// allows on that attribute lists no string and admits it, as one with
// neither a list nor a pattern does, or where the node allows none there,
// and otherwise a value that C_STRING accepts, a member where it has a list. Decode leaves the id out where that C_STRING accepts
// no value the generator builds. A composition category the body does not spell is the one
// the template fixes, a single openehr code such as 431|persistent, or else
// 433|event. An empty structure (an ITEM_TREE or ITEM_LIST with no
// items, say) that the template requires and allows to stay empty has no key
// in the formats, so decode adds it back, empty, under a parent the body
// rebuilt, with the type, node id and name the template gives it. It is
// synthesised too, and decode adds none where the template asks the
// structure for a member. A coded text or an ordinal that leaves out what the
// format lets a client leave out takes it from the template: a coded text's
// terminology and text, an ordinal's value and text. A coded text whose
// terminology neither the body nor the template gives is refused as missing
// its |terminology. The decoded composition then validates against the
// OPT, provided each HISTORY has an event time and each ACTION a time, or the
// body gives a start time, or the caller passes [WithDefaultTime], when the
// template carries HISTORY/EVENT or ACTION nodes: their mandatory origin and
// times have no other source (see deviations.md).
//
// Without this option decode omits names, defaults and empty structures,
// completes no coded value, and infers a folded structure's subtype from its
// path: the round-trip stays format-idempotent but the result is not
// canonically complete. Nor can it tell a folded POINT_EVENT from a folded
// abstract EVENT, since the Web Template gives either one leaf of its own,
// its time, so any of the three keys above makes either an INTERVAL_EVENT.
func WithTemplate(c *templatecompile.Compiled) Option {
	return func(cfg *decodeConfig) { cfg.template = c }
}

// WithDefaultTime gives t to a body that carries no start time, in a decode
// with [WithTemplate]. A body carries its start time in ctx/time, in the ctx
// object's time member in STRUCTURED, or at "<root>/context/start_time"; an
// empty or null value there carries none. Decode then reads the body as if
// its ctx/time held t, in UTC and to the second: t is the context's
// start_time, the time of an ACTION that neither the body nor
// ctx/action_time gives one, and the origin of a HISTORY whose events carry
// no time and that neither the body nor ctx/history_origin gives one, which
// its events then take (see [WithTemplate]); the context it builds takes the
// 238|other care setting.
//
// On a composition whose category is 431|persistent, the one the body spells
// or else the one the template fixes, t builds no EVENT_CONTEXT. It still
// fills the other times, and it is the start time of a context the body
// builds, with a setting, say. A start time the body carries builds the
// context whatever the category.
//
// The Simplified Formats give a missing ctx/time the current time. Decode
// reads no clock, so the caller passes one, such as time.Now(). The zero time
// leaves the option off, and without [WithTemplate] it does nothing.
func WithDefaultTime(t time.Time) Option {
	return func(cfg *decodeConfig) { cfg.defaultTime = t }
}

func newDecodeConfig(opts []Option) decodeConfig {
	var cfg decodeConfig
	for _, o := range opts {
		if o != nil {
			o(&cfg)
		}
	}
	return cfg
}

// Media types for the Simplified Formats. Emit these canonical
// types, as [Format.MediaType] does. [ParseMediaType] also accepts the
// deprecated `.schema`-suffixed variants (retired from the specification,
// still served by EHRbase) on input; the codecs themselves take bytes, so
// negotiation happens one call before them.
const (
	MediaTypeFlat       = "application/openehr.wt.flat+json"
	MediaTypeStructured = "application/openehr.wt.structured+json"
)

var (
	// ErrNoTemplate is returned when a nil Web Template is passed to a
	// conversion that needs one to resolve identifiers, types, and level
	// removal.
	ErrNoTemplate = errors.New("simplified: nil web template")
	// ErrUnknownPath is returned when a FLAT/STRUCTURED key is unmatched and
	// the decode is strict, or when a key the decode reads cannot be placed.
	//
	// Under [WithStrict] the first unmatched item refuses the decode with an
	// error that wraps this sentinel and names the item (see [WithUnmatched]).
	// By default unmatched content is ignored and never returns it.
	//
	// In every mode it is returned for a key that cannot be placed faithfully
	// (an invalid, out-of-bound or sparse :index, including on a `_family:N`
	// list, an index past :0 on a single-valued attribute, a slot conflict
	// between two keys, a key that walks through one of several reused
	// siblings that no pinned name tells apart, or the decoded-node budget),
	// and for keys that each resolve
	// but cannot be honoured at once: two accepted spellings of one
	// composition-metadata field that disagree, a ctx/composer_self of true
	// beside a composer name, identifier or relationship (a PARTY_SELF has
	// none of them),
	// two spellings of one single-valued underscore attribute or of one
	// sub-path inside an underscore family, a bare value
	// and its `|id` or `|value` spelling with differing values, or a key the
	// decode reads and the same key ending in a bare `|` with differing values.
	// The codec fails rather than dropping the entry or inventing a precedence
	// rule. A key that is not well formed in the FLAT grammar (an empty path
	// segment, as in "a//b|", a segment with no id before its :index, a second
	// |suffix or a segment after its |suffix) returns it in every mode, from
	// decode and from [FlatToStructured]. So does every refusal that wraps
	// [ErrNotModelled].
	ErrUnknownPath = errors.New("simplified: path not in web template")
	// ErrNotModelled is returned, in every mode, for a key the Simplified
	// Formats define and the decode reads but this SDK does not model: an
	// ACTION's ISM transition and time in the spelling the reference writes
	// where the Web Template has no node for them. The decode refuses such a
	// key rather than drop its data or replace it with a default.
	//
	// It also matches [ErrUnknownPath], so a check for that sentinel matches
	// these refusals as before. A check for this one tells a key this SDK does
	// not support yet from a key the template has no place for, such as a
	// mistyped key [WithStrict] refuses.
	ErrNotModelled error = notModelledError{}
	// ErrUnsupportedDatatype is returned when a leaf's RM datatype is not mapped
	// to/from a FLAT suffix set and cannot ride |raw, when a suffix or ctx/
	// value is not valid for its slot (a value the canonical-JSON decode of its
	// RM attribute would refuse, named by its FLAT key, or a required suffix
	// that is missing or null), when a |raw / |other suffix is
	// misused, when a key the decode reads has no carrier (a PARTICIPATION
	// `time`, a FEEDER_AUDIT_DETAILS `other_details`), when a composer cannot
	// be written (a PARTY_IDENTIFIED with an empty name, or with no name,
	// reference or identifiers), when a PARTY_RELATED at any party position
	// has no relationship, or when an underscore-prefixed
	// RM attribute family is missing an RM-mandatory key or holds a value the
	// family's suffixes cannot express (a coded LINK.meaning, a decorated
	// `context/_end_time`, an OBJECT_REF id that is neither GENERIC_ID nor
	// HIER_OBJECT_ID). Those families have no |raw carrier, so there is
	// nothing to fall back to. The codec fails rather than silently omitting
	// or mistyping a value.
	//
	// A decode refusal of a value the format admits and the template at its
	// position does not also matches [ErrTemplateConstraint].
	ErrUnsupportedDatatype = errors.New("simplified: unsupported datatype")
	// ErrTemplateConstraint is returned by FLAT and STRUCTURED decode, in
	// every mode, for a value the format admits and the template at its
	// position refuses:
	//   - `|other` at a coded text leaf whose Web Template value sets are all
	//     closed;
	//   - with [WithTemplate], a coded text or an ordinal that leaves out its
	//     `|value` or `|ordinal` where the template lists codes there and not
	//     the body's code in the body's terminology, and an ordinal
	//     `|terminology` the template's code and value pairs contradict;
	//   - a careflow step at an archetyped ISM transition node coded with a
	//     code other than the node's id, and one with no `|value` at an
	//     ACTION's in-context ISM transition node whose code that node does
	//     not list.
	//
	// It also matches [ErrUnsupportedDatatype], so a check for that sentinel
	// matches these refusals as before. A check for this one tells a body the
	// template refuses from one the format refuses, such as a malformed key
	// or value, a misused suffix or a missing required suffix the template
	// does not determine. Where one leaf breaks a format rule and a template
	// rule, decode reports the format rule: `|other` beside another suffix is
	// a misused suffix whatever the template says. Encode never returns it.
	ErrTemplateConstraint error = templateConstraintError{}
	// ErrMissingContext is returned when mandatory context (ctx/language,
	// ctx/territory) is absent on decode.
	ErrMissingContext = errors.New("simplified: missing mandatory context")
	// ErrNilComposition is returned when a nil composition is passed to an
	// encode.
	ErrNilComposition = errors.New("simplified: nil composition")
)

// notModelledError is the type of [ErrNotModelled]: a sentinel with text of
// its own that also matches [ErrUnknownPath].
type notModelledError struct{}

func (notModelledError) Error() string { return "simplified: path not modelled" }

// Unwrap returns [ErrUnknownPath].
func (notModelledError) Unwrap() error { return ErrUnknownPath }

// templateConstraintError is the type of [ErrTemplateConstraint]: a sentinel
// with text of its own that also matches [ErrUnsupportedDatatype].
type templateConstraintError struct{}

func (templateConstraintError) Error() string { return "simplified: value refused by template" }

// Unwrap returns [ErrUnsupportedDatatype].
func (templateConstraintError) Unwrap() error { return ErrUnsupportedDatatype }

// MarshalFlat is implemented in flat_encode.go.
// UnmarshalFlat is implemented in flat_decode.go.
// MarshalStructured / UnmarshalStructured / FlatToStructured / StructuredToFlat
// are implemented in structured.go.
