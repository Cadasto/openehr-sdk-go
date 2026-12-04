// Package simplified converts an openEHR COMPOSITION to and from the FLAT
// and STRUCTURED Simplified Formats. These are the two variants named by
// the STABLE ITS-REST Simplified Formats specification; the older
// "Simplified Data Template" / simSDT / structSDT naming is superseded.
//
// These are serializations of a data instance, not a template. Field
// identifiers are the human-readable Web Template ids, not canonical
// AQL/AOM paths, so conversion to and from canonical RM is
// template-specific and requires the composition's Web Template. Given the
// template the conversion is bidirectional and semantics-preserving. The
// simplified forms are not self-standing (they depend on the template),
// but they are not lossy. Reconstructing the template/OPT from a data
// instance is out of scope.
//
// The Web Template gives the second and later of siblings that would share
// an id a numeric suffix: "blood_pressure", "blood_pressure_1",
// "blood_pressure_2". The reference implementation, and earlier releases of
// this package, write "blood_pressure2" and "blood_pressure3" there. Decode
// reads that spelling too: a segment "<id><N>" reads as the sibling
// "<id>_<N-1>" where the parent has no child "<id><N>" of its own and has
// both "<id>" and "<id>_<N-1>". Encode writes the suffixed id. A body that
// spells one key both ways is read once where the values agree, and refused
// with [ErrUnknownPath] where they differ.
//
// The codecs take an *rm.Composition and a *webtemplate.WebTemplate and
// return bytes (or the reverse). They keep what they derive from a Web
// Template for later calls with it, so a Web Template, built or decoded or
// assembled by hand, is not changed once made, as [webtemplate.WebTemplate]
// says. They import only openehr/rm (+ rmpath /
// rminfo / typereg), openehr/terminology, openehr/template (+ constraints /
// webtemplate), openehr/templatecompile (the WithTemplate name/default
// source), openehr/serialize/canjson, module-internal helpers, and the
// standard library. They never import the transport, auth, or client layers.
//
// Context output-form and exotic-datatype fallbacks are documented in
// deviations.md beside the package tests.
//
// # Composition context
//
// Composition-level metadata travels in the ctx/ short forms: ctx/language,
// ctx/territory, ctx/composer_name, ctx/composer_self, ctx/time, the
// ctx/setting|code and ctx/setting|value pair, and the context's ctx/end_time
// and ctx/location. Decode also reads the reference implementation's spelling
// of each under the template root, such as "<root>/language|code" and
// "<root>/context/_end_time", and two spellings of one field must agree.
//
// The context's health care facility travels as ctx/health_care_facility|name
// when it is a name and nothing else, and otherwise whole under
// "<root>/context/_health_care_facility"; decode reads both, and also
// ctx/health_care_facility|id as the id of the facility's reference. A name or
// an id given beside the whole facility must be its name, or its reference's
// id. Encode writes participations under "<root>/context/_participation:N"
// only. Decode also reads ctx/participation_name, ctx/participation_function,
// ctx/participation_mode, ctx/participation_id and
// ctx/participation_identifiers, each with an optional ":N", one participation
// per index, as the reference implementation reads them: as defaults for the
// context and for every entry the body gives no other participations. The
// identifiers come as one "issuer::assigner::id::type" value, items joined by
// ";" and an empty part absent, or as ctx/participation_identifiers:N|id:M and
// its "|issuer:M", "|assigner:M" and "|type:M" companions, one identifier per
// M.
//
// ctx/composer_id, ctx/participation_id, ctx/health_care_facility|id and
// ctx/provider_id each build a reference of type PARTY: its namespace is
// ctx/id_namespace, which decode requires beside them, and its id a
// GENERIC_ID whose scheme is ctx/id_scheme, else ctx/id_namespace.
// ctx/id_namespace also fills the namespace of every party reference, work
// flow id and guideline id the body spells without one; ctx/id_scheme fills
// nothing the body spells. Encode writes none of these keys, and each
// reference at its own key.
//
// Decode also reads the entry defaults, as the reference implementation does,
// and gives each value to every target the body leaves without one:
// ctx/provider_name and ctx/provider_id to each entry's provider;
// ctx/work_flow_id|id, "|id_scheme", "|namespace" and "|type" to each entry's
// work flow id, whose id is a GENERIC_ID, its scheme ctx/id_scheme, else
// ctx/id_namespace, and its namespace ctx/namespace, else ctx/id_namespace,
// where the suffixes give neither; ctx/action_time to each ACTION's time;
// ctx/action_ism_transition_current_state, an instruction state's code or
// rubric, to each ACTION's current state, with an ISM transition built where
// the body spells none; ctx/activity_timing to each ACTIVITY's timing, in the
// formalism "timing"; ctx/history_origin to the origin of each OBSERVATION's
// histories; ctx/instruction_narrative to each INSTRUCTION's narrative; and
// ctx/link:N|meaning, "|type" and "|target" to the composition's links, one
// link per index, where the body gives the composition none. An ACTION, an
// ACTIVITY or an INSTRUCTION that neither the body nor these keys give a
// current state, a timing or a narrative gets none. Encode writes none of
// these keys either.
//
// The format gives a body without ctx/time the current time, but decode reads
// no clock. With [WithTemplate], [WithDefaultTime] passes it one: a body with
// no start time decodes as if its ctx/time held the caller's time, and on a
// persistent composition that default builds no EVENT_CONTEXT.
//
// The composer is the one field those short forms carry only in part:
// ctx/composer_name carries a party with a name and nothing else, and
// ctx/composer_self a composer that is the record subject; ctx/composer_id
// gives either a reference, and is one more spelling of "<root>/composer|id".
// The composer's own path under the template root carries the whole composer,
// in the party spelling every other party position uses: "<root>/composer|name",
// "|id", "|id_scheme", "|id_namespace" and "|type" for its external
// reference, "<root>/composer/_identifier:N" for its identifiers and
// "<root>/composer/relationship" for a related party's relationship. Decode
// reads those keys beside the ctx/ fields and merges them into one composer;
// a composer_self of true beside a reference is a PARTY_SELF carrying that
// reference, and beside a name, an identifier or a relationship it is
// refused. Encode writes a composer one ctx/ short form carries whole in that
// form, and every other composer whole under the template root with no ctx/
// composer key. It refuses a PARTY_IDENTIFIED composer with an empty name or
// with no name, reference or identifiers, and a PARTY_RELATED with no
// relationship at any party position.
//
// The composition's own name travels as "<root>/_name", spelled as a text
// leaf is: a bare name, beside its "|formatting" if it has one, or a coded
// name as "|code", "|value" and "|terminology". Decode names the composition
// from it, and after the Web Template root, or the template id where the root
// has no name, when the body has none. Encode writes it unless the name is
// plain text, uncoded and with nothing but its value, equal to that root name.
// A "_name" under any other node is unmatched content.
//
// # Attributes with no Web Template node
//
// The Simplified Formats spell four RM attributes the Web Template gives no
// node of its own, and the codecs read and write them: an event's sample
// count as "<event>|sample_count", at an EVENT or INTERVAL_EVENT node; an
// interval event's "<event>/math_function" and "<event>/width" at an abstract
// EVENT node, which an INTERVAL_EVENT node has as children; and an
// OBSERVATION's history origin as "<observation>/history_origin". At an
// abstract EVENT node an event the body gives any of those three keys decodes
// as an INTERVAL_EVENT, and any other as a POINT_EVENT. Decode reads
// history_origin ahead of the origin [WithTemplate] derives, and encode writes
// it unless it sets its value alone and that value is, as written, the
// earliest time the events carry. Any other spelling of the four, such as
// "<event>/sample_count", is unmatched content.
//
// An event that is its history's only event and occurs at most once, of any
// event type, has no Web Template node: the Web Template folds it into its
// OBSERVATION, whose node holds the event's "time" leaf and its data. Its
// three interval keys are then spelled at the OBSERVATION, as
// "<observation>/width", "<observation>/math_function" and
// "<observation>|sample_count". A folded INTERVAL_EVENT has the first two as
// leaves of the OBSERVATION's node, and decode rebuilds it as an
// INTERVAL_EVENT whatever keys the body gives. With [WithTemplate], a folded
// event the template types POINT_EVENT reads none of the three, which are
// then unmatched content. Any other folded event is read as at an abstract
// EVENT node, so any of the three keys makes it an INTERVAL_EVENT; without
// [WithTemplate] that holds for a folded POINT_EVENT too, since the Web
// Template does not tell it from a folded EVENT. An OBSERVATION that folds in
// two or more events gives those keys to none of them: decode reads them as
// unmatched content, and encode refuses an INTERVAL_EVENT among the events
// that holds any of the three with [ErrUnsupportedDatatype].
//
// # An ELEMENT with several value types
//
// An ELEMENT with one value alternative, or with two that are a coded text
// and a free text, is a single leaf, keyed without a trailing "/value". One
// with any other two or more, or none, is a node with one child per
// alternative, named after its type: "quantity_value", "count_value",
// "interval_of_date_time_value". Its
// value is spelled under the child of its type, as
// "<element>/quantity_value|magnitude", with the value's own underscore
// attributes such as "_normal_range" below that child, and the ELEMENT's own,
// such as "_null_flavour", at the ELEMENT. Encode writes a value under the
// first child of its type; a coded text with no such child under the first
// free-text child, in the coded-text suffixes; an interval whose bounds name
// no type under the first interval child; and any other value as "|raw"
// under the first child. Decode reads a key at the ELEMENT itself, as
// "<element>|magnitude", the spelling of releases that gave such an ELEMENT a
// single leaf of its first type, as the same key under its first child. It
// refuses with [ErrUnknownPath] a body whose keys reach two children of one
// ELEMENT, or the ELEMENT itself and a child, since an ELEMENT holds one
// value. A child id the Web Template does not give the ELEMENT is unmatched
// content.
//
// # An ACTION's transition and time
//
// The Web Template gives every ACTION a "time" leaf and an in-context
// "ism_transition" node, holding "current_state" and "transition" and, where
// the template models one transition node per careflow step and the
// in-context node merges them, "careflow_step". The codecs carry the
// transition's reasons as "_reason:N" under any transition node, each a
// DV_TEXT. Encode writes an
// ACTION's transition at that node alone, never under a per-step node. Decode
// reads both spellings, and refuses with [ErrUnknownPath] a body that spells
// one transition both ways. A current state or transition with no
// |terminology is read as openehr, the only terminology the RM admits for
// them. At the merged node a careflow step with no |terminology is read as
// local, one with no |value takes the label the node lists for its code, and
// a body that spells no careflow step gets the one step whose current states
// hold its current state's code, where exactly one does. A careflow step there
// is kept whatever its code, for validation to judge.
//
// # An ACTION's instruction details
//
// An ACTION's instruction details travel as "<action>/_instruction_details"
// with three suffixes: "|composition_uid", the id of the composition holding
// the instruction, "|activity_id", and "|path", the instruction's path in
// that composition. Decode reads them as a reference to an INSTRUCTION in the
// "local" namespace whose id is a HIER_OBJECT_ID, and reads an empty "|path"
// as none. It refuses details without "|composition_uid" or "|activity_id"
// with [ErrUnsupportedDatatype]. Encode writes "|path" only when it is not
// empty, and refuses with [ErrUnsupportedDatatype] a reference in another
// namespace, to another type or with another kind of id, and details that
// carry wf_details, since the three suffixes cannot carry them.
//
// # A bare value beside its leaf's members
//
// In STRUCTURED a leaf's bare value is its array element, as in
// "dv_text": ["text"]. Where the leaf also carries suffixes or members, the
// element is an object, and encode writes the bare value as its "|value"
// member, as in "any": [{"|value": "text", "|formalism": "text/plain"}].
// A multimedia value's uri is the exception: encode writes it as the ""
// member, as in "any": [{"": "https://example.com", "|mediatype":
// "application/pdf", "|size": 1024}], the spelling the CDRs read there.
// Where the leaf also carries a "|value" of its own, or the bare value is
// null, encode writes it as the "|" member instead, so two values never share
// one member. Decode reads "|value", "|" and "" as the bare value of every
// datatype that has one, and refuses two of them that disagree. A coded text,
// an ordinal and a scale have a "|value" of their own and no bare value.
//
// A proportion's bare value is its magnitude, the numerator divided by the
// denominator, which the reference implementation writes beside them. Decode
// reads it and refuses, with [ErrUnsupportedDatatype], one that differs from
// that quotient by more than one part in a billion, or that stands beside a
// zero denominator. The value holds no magnitude of its own, so a bare value
// without both a numerator and a denominator is refused as the proportion
// missing them, and encode writes none.
//
// An ordinal's or a scale's "|terminology" is its symbol's terminology. Without
// one the symbol is in local, or, with [WithTemplate], in the terminology the
// template's ordinal list gives its code and value. With [WithTemplate], an
// ordinal's "|terminology" that names another terminology than that list
// gives its code and value is refused with [ErrTemplateConstraint]. Encode
// writes no "|terminology": an ordinal or a scale coded outside local rides
// "|raw".
//
// FLAT reads "|value" the same way: "<leaf>|value" is the bare value of every
// datatype that has one. [StructuredToFlat] writes a "|value" member as that
// key and the "|" and "" members as the bare key, so the decode, which knows
// each leaf's datatype, reads them, and the conversion needs no template.
// [FlatToStructured] has no template either, so it cannot tell whether a
// leaf's datatype has a bare value: it keeps a bare value beside its leaf's
// members as the "|" member, the FLAT key's own spelling, and never writes
// "|value" for it. Each conversion then gives the other's output back as
// written, and a bare value the leaf's datatype has no place for stays one
// the decode refuses, in STRUCTURED as in FLAT. For the "|value" and ""
// spellings, encode the composition with [MarshalStructured].
//
// # Unmatched content
//
// Input the decode does not read is unmatched: a key whose path the Web
// Template does not resolve, an underscore-prefixed segment that names no RM
// attribute this codec carries at that node, a suffix outside the suffix set
// of its datatype or underscore family, and a ctx/ field the codec does not
// read. STRUCTURED applies one rule at every level of the body: a member
// whose name the FLAT grammar does not read at that level is unmatched
// whatever its value holds, and is reported as that member; a name it reads
// keeps the shape refusals. A key the decode reads is never unmatched, even
// where the decode then refuses it: a PARTICIPATION `time` and a
// FEEDER_AUDIT_DETAILS `other_details` have no carrier and fail the decode in
// every mode. So do the reference's spellings
// of an ACTION's ISM transition and time where the Web Template does not
// resolve them: a `current_state`, `transition` or `careflow_step` leaf under
// a transition node with no child of that id (such as the careflow step of an
// ACTION whose template constrains no transition), any of them or a `_reason`
// family under an `ism_transition` segment the Web Template has no node for,
// and an ACTION's `time` where it has no such leaf. They name RM data decode
// would otherwise drop or replace. Those keys are paths the Simplified Formats
// define and this SDK does not model: their refusal matches [ErrNotModelled]
// as well as [ErrUnknownPath]. A leaf whose
// datatype has neither a suffix set nor a sub-path grammar refuses its bare
// value and any suffix naming an attribute of its RM class.
// So does malformed content: a value of the wrong shape, a missing required
// suffix (a lone bare value where the datatype has no bare spelling, a null
// required suffix, and with [WithTemplate] a coded text's |terminology the
// template does not determine; a coded text's |value or |terminology, or an
// ordinal's |value or |ordinal, that the template determines is taken from it
// and not missing), two spellings of one field the decode
// reads that disagree (such as `x` and `x|`; a lone `x|` reads as `x`), an
// index past its bound, and a key that is not well formed in the FLAT grammar,
// with an empty path segment ("a//b|"), a segment with no id before its
// :index, a second |suffix or a segment after its |suffix. A value that does not fit its RM attribute, one the
// canonical-JSON decode of that attribute would refuse, is refused with
// [ErrUnsupportedDatatype] naming the FLAT key.
//
// A value the format admits and the template at its position does not is
// refused with [ErrTemplateConstraint], which also matches
// [ErrUnsupportedDatatype]: a lone |other at a coded text leaf whose Web
// Template inputs are all closed, and, with [WithTemplate], a coded text's
// |value or an ordinal's |value or |ordinal left out where the template lists
// codes there and not the body's code. A |value or |ordinal left out where
// the template lists no code there, or its alternatives disagree, stays a
// missing required suffix. Where one leaf breaks a format rule and a template
// rule, the format rule is reported, so |other beside another suffix is a
// misused suffix whatever the value set.
//
// A JSON null held by a key the decode reads is absent, never the zero of its
// type: a leaf whose keys are all null is not built, a null ctx/ field is a
// missing one, and a null key the decode would refuse for want of a carrier
// carries nothing to refuse. An empty string at the bare value of a
// DV_DATE_TIME, DV_DATE, DV_TIME, DV_DURATION, DV_URI or DV_EHR_URI leaf is
// absent the same way where no other key decorates that value, since encode
// writes no key for it, and so is an empty ctx/time, which spells the start
// time, a DV_DATE_TIME. A key the decode does not read is unmatched
// whatever its value. In STRUCTURED a null member or array element reads the
// same way, and OPT-free conversion carries it to FLAT as a key holding null.
// Two spellings of a key the decode does not read are two unmatched keys. A
// key is judged segment by segment from the left: an index past the bound of a
// segment that resolves makes the key malformed, whatever follows it. In
// STRUCTURED the same holds for an element's position in its member's array,
// whatever the element holds.
//
// By default the decoder ignores unmatched content: the value holds the rest
// of the input and none of it, exactly as if the input had left those keys
// out. [WithUnmatched] passes each item, in the order the input gives it, to
// a caller function as its path: the key as written for FLAT, such as
// "vital_signs/body_temperature:0/any_event:0/temperature|x-note", and for
// STRUCTURED the member names from the root joined by "/", with each array
// element's position as a segment, such as
// "vital_signs/body_temperature/0/any_event/0/temperature/0/|x-note". The
// path names the item and carries none of its value. [WithStrict] refuses the
// decode at the first item with an error wrapping [ErrUnknownPath]. Strict
// never refuses an absent key.
//
// The options belong to one decode: concurrent decodes with different options
// do not see each other's policy. [FlatToStructured] and [StructuredToFlat]
// take no options; they restructure every key whatever it names.
package simplified
