# Simplified Formats — documented deviations & deferrals (REQ-053)

Parity with the openEHR *Simplified Formats* (ITS-REST, STABLE) is **structural, not
byte-exact**. This file records where `openehr/serialize/simplified` intentionally
deviates from, or has not yet implemented, part of the spec. Each entry says what the
current behaviour is and where the full behaviour lands.

Status legend: **Deviation** = deliberate, permanent-ish choice; **Deferred** = not yet
implemented; each is recorded in the rows below, and the refusals the upstream corpus
meets are counted in [SKIPPED.md](../../../testkit/conformance/webtemplate/SKIPPED.md).
This package landed in [PR 76](https://github.com/Cadasto/openehr-sdk-go/pull/76).

## Fail-loud posture and unmatched content

The codec never succeeds while silently losing or altering data the Web Template
models (REQ-053 is semantics-preserving), with four registered narrowings on the
**encode** leg and no others: the folded structural wrappers (§ below),
`archetype_details` (§ Deviations below), the `careflow_step` of a transition on an ACTION
whose `ism_transition` node merges no archetyped one (the ISM transition note below), and an empty
repeat instance (§ below). The
first three are the attribute classes `wire.md` § REQ-140 names as deliberately out of
scope; the fourth is a FLAT structural limit, not an attribute. The composer's
`external_ref` and `identifiers` were a fifth narrowing until
[ADR 0015](../../../docs/adr/0015-flat-metadata-spelling.md) made the composer's real
path their carrier (§ `ctx/` context row below). Instance data the template does not model
at all is outside the claim: encode walks the Web Template, so it never reaches that data.
Decode holds the same line from the other side (REQ-170): a key the codec does not read
is **unmatched content**, not modelled data, so it is ignored by default and reported or
refused on request (`WithUnmatched`, `WithStrict`), while a key it reads but cannot carry,
and malformed content, stay errors in every mode. Nothing the codec reads is dropped or
altered without an error.
Concretely:

- **Encode** — a **clinical** datatype (`DV_*`) is emitted as its FLAT suffix form only
  when that form fully captures the value; a **decorated** value (carrying `normal_range`,
  `other_reference_ranges`, `mappings`, a non-`openehr` `normal_status`, … — anything outside
  the datatype's captured keys) and any datatype outside the core set are embedded as a
  lossless `|raw` canonical
  fragment rather than partially/silently dropped. A `DV_*` leaf the Web Template gives no
  input descriptors for (e.g. `DV_URI`, `DV_MULTIMEDIA`, `DV_PARSABLE`) is still emitted (as
  bare/suffixed or `|raw`), not skipped — including the in-context `ACTIVITY.timing`
  (`DV_PARSABLE`), which rides its **suffix form** since REQ-140 Phase C3 and rode `|raw` before
  that (it became resolvable with REQ-121). A **party** leaf (the ENTRY `subject`) decomposes
  through the REQ-140 party grammar and a **DV_INTERVAL** leaf through its interval grammar; the
  **STRING** leaf (ACTIVITY `action_archetype_id`, the one RM String attribute the Web Template
  gives a leaf) rides its **bare value**, per the REQ-053 *Leaf datatypes* row. A leaf's RM type is
  read through one normaliser (`nodeRMType`), so a Web Template spelling it with white space
  (`" DV_INTERVAL<DV_QUANTITY>"`, `"DV_QUANTITY "`) classifies exactly like the clean spelling. A
  childless node whose RM type the codec cannot spell (a container left empty, an unmapped or
  malformed type name) is skipped only while the composition holds nothing there: a populated
  value is `ErrUnsupportedDatatype` naming the node's FLAT path and RM type, never the value
  (REQ-140). "Nothing there" includes the zero value `rmpath` hands back for an attribute held by
  value that the composition never set (an unset ENTRY `language`, ACTION `ism_transition`, …),
  the same reading an empty `CODE_PHRASE` and an all-zero `ctx/setting` already get. The backstop
  sees only what `rmpath` resolves, so it relies on `rmpath` resolving every node the Web
  Template builder emits; `webtemplate.TestWebTemplatePathsResolveViaRmpath` enforces that for
  every vendored OPT rooted at a COMPOSITION, with the `ctx/`-owned paths and the derived EVENT
  `offset` as its only reasoned exemptions. An ACTION's **ISM transition** round-trips through the
  in-context `ism_transition` node the Web Template gives every ACTION, since 2026-11-11 (issue
  421). Encode writes the transition there alone, in the reference's spelling:
  `<action>/ism_transition/current_state`, `transition` and `careflow_step`, each as `|code`,
  `|value` and `|terminology`, and `_reason:N` for each reason, a DV_TEXT in its leaf form; the
  ACTION's `time` goes to `<action>/time`. Where the template models archetyped
  `ism_transition[atNNNN]` nodes, one per careflow step, the in-context node merges them, and the
  per-step nodes stay in the Web Template beside it: encode writes nothing under them, and decode
  still reads a transition spelled there by the rules it had. One body that spells an ACTION's
  transition both ways is `ErrUnknownPath`, since its keys reach the single-valued
  `ism_transition` through two Web Template nodes. Where the in-context node merges none
  (the template models no archetyped transition, or only ones constraining no attribute of it), it
  has no `careflow_step`, so a populated careflow step is dropped on encode (the third narrowing
  above). Until 2026-11-11 encode wrote a transition under the per-step node its careflow step
  matched, `rmpath` matching the predicate against the careflow
  step code in the `local` terminology (an ISM_TRANSITION carries no `archetype_node_id`, and
  ADL 1.4 codes each careflow step with its node id); it dropped a transition no node matched,
  and its `transition` and `reason` everywhere.

  Decode reads a `current_state` or `transition` with no `|terminology`, or a null one, as
  `openehr`, at every node and in both modes: RM `Current_state_valid` and `Transition_valid` admit
  no other terminology, the footing `ctx/setting` has in `Setting_valid`. A `|terminology` the body
  gives is read as written, and validation reports a wrong one. Before 2026-10-26 such a state
  decoded with no `terminology_id`, which validation reported as `required`, and before 2026-11-11
  the transition was refused. The rest depends on the node:

  - **The merged in-context node.** A careflow step that names no terminology (none, null or
    blank) takes `local`; one with no `|value` takes the label the node's `careflow_step` input
    lists for its code where it is coded in `local`. Otherwise it is a value the template refuses
    (`ErrTemplateConstraint`) where the input does not list its code in `local`, and a missing
    `|value` where it lists the code with no label. A careflow step that carries its `|value` is
    never refused for its code: encode moves no transition between nodes, so it is kept as written
    for validation to judge. A body that spells no careflow step gets the
    one input item whose `currentStates` hold its current state's `openehr` code, as a `local`
    code with the item's label; none where no item, or more than one, holds it.
  - **An archetyped per-step node.** A transition without a careflow step gets the one the node
    names (the node id as a `local` code, the node's Web Template name as its value); a careflow
    step that names no terminology takes `local`; one coded with another code is
    `ErrTemplateConstraint`, and one in another terminology `ErrUnsupportedDatatype` (the
    **Decode** item below).
  - **An in-context node that merges no archetyped one.** Decode gives the transition no
    careflow step, and rebuilds no transition for a body that spells no state, since it invents
    none.

  Decode refuses the reference's spelling of an ACTION's ISM transition and time in every mode
  (REQ-170, since 2026-10-12) wherever the Web Template does not resolve it: a `careflow_step`
  leaf, with any suffix, under an in-context node that merges no archetyped one; a `transition`
  leaf under an archetyped node whose archetype constrains none; and, against a Web Template
  without the in-context nodes, any of the three leaves or a `_reason` family under
  `ism_transition`, and the ACTION's `time`. Each names RM data the decode would
  otherwise drop, or for `time` replace with the `ctx/time` default a `WithTemplate` decode fills
  in, so the refusal names the key, or the `_reason` family instance, and carries no value. It
  wraps `ErrNotModelled`, which also matches `ErrUnknownPath`, and since 2026-11-10 (issue 428)
  it says the key is a Simplified Formats path this SDK does not model, where it said "path not
  in web template" and pointed to this file. The refusal names the RM attribute it refuses:
  REQ-140's third out-of-scope class covers the careflow step of an ACTION whose
  `ism_transition` node merges no archetyped one, and REQ-170 the rest. Until 2026-11-11 the Web
  Template had no ACTION `time` leaf and no in-context `transition`, `careflow_step` or `_reason`, and the
  refusal covered them too.

- **Attributes the Web Template has no node for, read and written by the codec** (REQ-053,
  since 2026-11-10, issue 424). The Simplified Formats spell an INTERVAL_EVENT's
  `sample_count` as `<event>|sample_count`, its `math_function` and `width` as leaves under
  the event, and an OBSERVATION's `history.origin` as `<observation>/history_origin`. Neither
  this SDK's Web Template nor the reference's gives them a node of their own (the reference
  adds them while it walks), and the Web Template stays the reference's, so the codec reads
  them itself: `|sample_count` at an EVENT or INTERVAL_EVENT node, `math_function` and
  `width` at an EVENT node (an INTERVAL_EVENT node has them as children), and
  `history_origin` at an OBSERVATION node whose children name its HISTORY's node id. An
  abstract EVENT that occurs at most once has no node of its own: the Web Template folds it
  into its OBSERVATION node, which holds the event's `time` leaf. Its three are then spelled
  at the OBSERVATION, `<observation>/width`, `<observation>/math_function` and
  `<observation>|sample_count`, as the reference writes them, and read and written there as
  at an EVENT node (since 2026-11-16, issue 456); before, decode reported them as unmatched
  content and encode dropped an INTERVAL_EVENT's three there. Where the node holds no leaf of
  the event's own for `math_function` or `width` and has a child whose id is that attribute's
  name, the key is the child's, and decode reads it as the child:
  encode then refuses an INTERVAL_EVENT there with `ErrUnsupportedDatatype` naming the key,
  where it wrote the attribute at the child's key. Where the OBSERVATION folds in two or more
  abstract EVENTs, the keys name none of them: decode reads them as unmatched content, and
  encode refuses an INTERVAL_EVENT among them that holds any of the three with
  `ErrUnsupportedDatatype` naming the key (since 2026-11-16), where it wrote none of them, so
  decode rebuilt the event as a POINT_EVENT. Since 2026-11-17 (issue 452) the Web Template
  folds in an event of any type that is its HISTORY's only event at `max == 1`, as the
  reference does, so `webtemplate.Build` folds two events into one OBSERVATION only where its
  `data` and `state` HISTORYs each hold one. A folded
  INTERVAL_EVENT takes these keys too, and has its `math_function` and `width` as leaves of
  the OBSERVATION's node, at the event's own paths: encode writes each once, there, and
  decode rebuilds the event as an INTERVAL_EVENT whatever keys the body gives. A folded
  POINT_EVENT takes them in a decode without `WithTemplate`, which cannot tell it from a
  folded abstract EVENT (below). A `WithTemplate` decode reads none of the three there: the
  compiled template types the event a POINT_EVENT, which has none of them, and the reference
  has no node for them, so they are unmatched content. Each, where read, is
  single-valued, so an index past `:0` on it is refused whatever follows it, and a segment
  below it is unmatched content, as below any leaf. Until
  then decode refused all four in every mode. Each other spelling of them
  (`<event>/sample_count`, `<event>|width`, `<observation>|history_origin`) is unmatched
  content. Two readings differ from the reference's:
  - An event at an EVENT node, or folded into its OBSERVATION node and not an
    INTERVAL_EVENT there, is an INTERVAL_EVENT where the body gives it any of the three keys,
    and a POINT_EVENT otherwise. The Web Template does not tell a folded POINT_EVENT from a
    folded abstract EVENT, so without `WithTemplate` this holds for a folded POINT_EVENT too;
    the reference's filter keeps each event it folds in, with its type, beside its Web
    Template (`Filter.filter`). With `WithTemplate` the compiled template gives that type,
    and a folded POINT_EVENT reads none of the three (since 2026-11-17, issue 452).
    The reference keys on `math_function` alone and
    refuses a `width` or `sample_count` it does not consume; a `WithTemplate` decode here
    gives the missing `math_function` and `width` their defaults instead (below).
  - Encode writes `history_origin` unless the origin is, as written and with nothing else,
    the earliest time the HISTORY's events carry, so the round trip keeps it. The reference
    compares the two to the second, and writes no `history_origin` for an origin a fraction
    of a second before that time, which its decode then replaces with the event's (PROBE-105
    records three such corpus compositions).

  The composition-level metadata leaves (`language`, `territory`, `composer`,
  `context/start_time`, `context/setting`) are held back from the node walk **by name**
  (`ctxOnlyLeafPaths`), because the context emission writes them: `language`, `territory`,
  `context/start_time` and `context/setting` in their `ctx/`-only spelling (ADR 0015), the
  composer in its `ctx/` short form or at its real path ([ADR 0015](../../../docs/adr/0015-flat-metadata-spelling.md)), whether or not the
  Web Template carries a composer node. Writing one again from the walk would spell one value
  twice. A container node that resolves to a
  non-`Locatable` RM object (e.g. `EVENT_CONTEXT`) is recursed via the enclosing Locatable
  ancestor, not dropped. A typed-nil RM pointer is treated as an absent leaf (skipped).
  An unset `DV_CODED_TEXT` (the Go zero value: no value, code, terminology or formatting) writes no
  keys, as an absent leaf does.
  A **composer** one `ctx/` short form carries whole is written in that form:
  `ctx/composer_self` for a `PARTY_SELF` with no `external_ref`, `ctx/composer_name` for a
  `PARTY_IDENTIFIED` with a name and nothing else. Every other composer is written whole at
  its real path `<root>/composer` in the REQ-140 party grammar, with no `ctx/` composer key,
  so a body spells its composer one way ([ADR 0015](../../../docs/adr/0015-flat-metadata-spelling.md)): a `PARTY_IDENTIFIED` with a
  reference or identifiers (its name as `<root>/composer\|name`), a `PARTY_RELATED` (with
  `/relationship`), and a `PARTY_SELF` with an `external_ref` (`<root>/composer_self: true`
  beside the reference's keys). A `PARTY_IDENTIFIED` with an empty `name`, or with no `name`,
  `external_ref` or `identifiers`, is `ErrUnsupportedDatatype` naming the composer, not an
  omission: written as nothing it would read back as `PARTY_SELF`, a silent type
  substitution. A `PARTY_RELATED` with no `relationship` is refused the same way, at the
  composer and at every other party position: written without `/relationship` it would read
  back as a `PARTY_IDENTIFIED` (before 2026-10-15 it was written so).
- **Decode** — input the decode does not read is **unmatched content** (REQ-170): a key
  that does not resolve to a Web Template node, an underscore segment that names no RM
  attribute this codec carries at that node (an unknown family, or one the owner's RM class
  does not declare), a suffix outside the suffix set of its datatype or family (e.g. a
  `\|unitt` typo, a bare value at a DV_QUANTITY), and a `ctx/` field the codec
  does not read. STRUCTURED applies one rule at every level of the body: a member whose name
  the FLAT grammar does not read at that level is unmatched whatever the JSON shape of its value,
  and is reported as that member, while a name the grammar reads keeps the shape refusals. The
  levels are the top level, the ctx fields (a ctx field reads its suffixes only), the Web
  Template's nodes and leaves, a leaf's sub-paths (an interval's `lower` and `upper`, a party's
  `relationship` and `_identifier`), the underscore families an owner carries and the grammar
  inside each, and everything below those. The composer's party sub-structure (`_identifier` and
  `relationship`) is read whether or not the Web Template carries a composer node, in
  STRUCTURED as in FLAT, and a member below it that the party grammar does not read is
  unmatched ([ADR 0015](../../../docs/adr/0015-flat-metadata-spelling.md)). A name that spells more than one FLAT piece (a `:`,
  `\|` or `/` in it) is judged by its base, the id before the first of them: where the base
  reads nothing the member is unmatched; where it reads something the member is flattened as
  written, the FLAT decode judges the key it spells, and a value that is not an array is
  refused. It is **ignored by
  default**: the decode carries on, and the value holds what the input says without it, exactly as
  if the input had left those keys out (structural checks such as a dense `:index` sequence
  included). It never reaches the value anywhere.
  [`WithUnmatched`](simplified.go) reports each item, in document order, by its path (the key
  as written for FLAT, the slash-joined member path for STRUCTURED), and
  [`WithStrict`](simplified.go) refuses the first with an error that wraps `ErrUnknownPath`,
  names the path and carries no value. Before REQ-170 every such key was refused, and a body
  carrying a producer's extension key could not be read at all.

  A key the decode **reads** is never unmatched, and it stays an error in every mode where it
  cannot be honoured: the keys that resolve but have no carrier (PARTICIPATION `\|time` and FEEDER_AUDIT_DETAILS
  `other_details` — the REQ-140 deliberate exclusions; `_wf_definition` at an INSTRUCTION was one
  until it landed on 2026-11-10, and `_instruction_details` at an ACTION until it landed on
  2026-11-16), the keys the decode recognises as the reference's spelling
  of RM data this SDK's Web Template does not model, resolved or not (an ACTION's ISM transition
  and time where the Web Template does not resolve the reference's spelling, the ISM transition
  note above; an
  INTERVAL_EVENT's attributes and an OBSERVATION's `history_origin` were among them until
  2026-11-10), the
  bare value of a leaf whose
  datatype has neither a suffix set nor a sub-path grammar (an unmapped datatype such as
  `DV_STATE`) and a suffix naming an attribute of its RM class (any other suffix there is
  unmatched, and so is
  every key but `\|raw` at an unparameterised `DV_INTERVAL` leaf, whose interval grammar has no
  bound datatype to read with),
  a suffix of `language`, `territory`, `context/setting` or `context/start_time` that the leaf's
  datatype has but its `ctx/` form cannot carry (`ErrUnsupportedDatatype` naming the key and the
  `ctx/` form), and malformed matched content. That is a misused `\|raw`/`\|other`
  (`ErrUnsupportedDatatype`), or a lone `\|other` at a leaf whose Web Template inputs are all
  closed (`ErrTemplateConstraint`, which also matches `ErrUnsupportedDatatype`; `\|other` beside
  another suffix is the misuse whatever the value set), a missing **required** suffix (an error, not a
  coerced zero value; a `null` one beside a present key of its leaf among them, since a null
  reads as absent, so `\|magnitude: null` beside a unit is a quantity without a magnitude, never
  one of 0; a bare value alone at a leaf whose datatype has no bare spelling, such as a
  DV_CODED_TEXT or a DV_QUANTITY, is such a value missing every required suffix, and so is a
  DV_PROPORTION's bare value, its magnitude, without both its numerator and its denominator;
  a DV_IDENTIFIER's bare value is its `\|id`, and a bare
  `ctx/setting` names the setting by its code or its rubric, the `ctx/` context row below; with
  `WithTemplate`, a coded text's `\|terminology` the template does not determine is one, while a
  coded text's `\|value` or `\|terminology`, or an ordinal's `\|value` or `\|ordinal`, that the
  template determines is taken from it, § Deviations, the ordinal and coded-text entries), a bare
  `ctx/setting` that is neither a code nor a rubric of the openEHR `setting` group (it names no
  setting, so it is refused naming the key), two spellings of one leaf value that disagree (a
  DV_IDENTIFIER's bare value and `\|id`, a bare value and its `\|value` at any datatype that
  has a bare value, refused with `ErrUnknownPath` naming both keys), a DV_PROPORTION's bare
  value that is not its numerator divided by its denominator to within one part in a billion,
  or that stands beside a zero denominator (`ErrUnsupportedDatatype` naming the key), an
  ordinal's `\|terminology` that names another terminology than the one the template's pairs
  give its code and value, with `WithTemplate` (`ErrUnsupportedDatatype` naming the key), a value that
  does not fit its attribute (one the canonical-JSON decode of its RM attribute would refuse,
  [ADR 0022](../../../docs/adr/0022-canonical-json-encoding-json-v2.md#numbers) tolerance included: a string
  that is no decimal where the attribute is a number, a number or a Boolean where it is a
  `String`, a number with a non-zero fraction or outside the int32 range where it is an
  `Integer`; refused with `ErrUnsupportedDatatype` naming the FLAT key, required and optional
  suffixes and the bare value alike, so it never surfaces as a canonical-JSON error naming a path
  the caller did not write; the key named is the key as written, except that a bare value
  spelled `x\|` is named `x`, the key it spells, and a STRUCTURED value is named by the FLAT key
  its conversion makes, with an `:index` on every segment below the template root; a `\|code`
  at a DV_TEXT leaf that is present and not `""` selects the DV_CODED_TEXT whatever its JSON
  kind, so one that is not a string is refused this way, naming the `\|code` key; the check
  decodes the value with canonical JSON's own decoder for the attribute's RM type, so it admits
  everything canonical JSON admits, a quoted decimal and a whole number written `1.0` included),
  a bare value at a key that resolves to a
  node with children (`ErrUnsupportedDatatype` naming the node's RM type, while a suffix such a
  node does not read is unmatched), two spellings of one field the decode
  reads that disagree (including a key and the same key ending in a bare `\|`, the empty suffix
  that spells the bare value: refused with `ErrUnknownPath` unless their values are equal, when
  the value is read once; a lone `x\|` reads as `x`; two spellings of a key the decode does not
  read are two unmatched keys, each reported as written, whatever their values; inside a
  `_feeder_audit` the index-less spelling of a sub-path segment and its `:0` name one slot and
  merge, under the same rule for a key spelled under both),
  a key that walks
  through one of several reused siblings that no pinned name tells apart, and an out-of-bound,
  over-budget or sparse `:index`.
  Trailing JSON after the object is rejected too, and so, in every mode, is a key that is not
  well formed in the FLAT grammar: an empty path segment (`a//b\|`, a leading or trailing
  `/`), a segment with no id before its `:index`, a second `\|suffix`, or a segment after its
  `\|suffix`. That is `ErrUnknownPath` naming the key, from decode and from FLAT → STRUCTURED
  conversion; until 2026-11-10 decode set such a key aside as unmatched content and the
  conversion nested it as a member named `""`. A key is judged segment by segment from the
  left, so an index past the bound of a segment that resolves makes the key malformed whatever
  follows it. An `:index` past `:0` on the template root's own segment (a key that is that
  segment alone, `<root>:1\|x_note`, included), on a segment of the
  Web Template path that addresses a single-valued RM attribute (`<root>/context:1/…`, an
  ACTION's `ism_transition` node, an ENTRY's `language`, a party leaf, an interval leaf on a
  single-valued attribute), or on a composition-metadata segment, whether or not the Web
  Template carries its node, is an index past its bound (REQ-170): `ErrUnknownPath` naming the
  key, never merged into the one value. STRUCTURED judges an element's position in its member's
  array the same way, before what the element holds: an element past the bound of a
  single-valued node, metadata segment, underscore family, FEEDER_AUDIT sub-path, or sub-path
  inside a family or a composite leaf's grammar is refused even when every member it holds is
  unmatched content. An interval leaf's index belongs to the ELEMENT the Web
  Template folds away, judged on the RM attribute that holds it as any other leaf's, so a
  repeating interval ELEMENT takes `:N` and round-trips.
  The same index on a sub-path inside an underscore family's value, an interval value or a
  party's grammar (`…/interval_dv_quantity/lower:1\|magnitude`, `…/dv_count/_normal_range/lower:1`,
  `…/subject/relationship:1\|code`) is `ErrUnknownPath` too, whatever follows it
  (`…/_normal_range/lower:1/x_unknown` too), as it is on a single-valued `_family`
  (`…/_uid:1`), on a FEEDER_AUDIT sub-path (`…/_feeder_audit/originating_system_audit:1\|system_id`)
  and past the repeat bound of a party's `_identifier` list. So are two spellings of one
  sub-path that disagree, both FEEDER_AUDIT `original_content` spellings, and a list family
  whose attribute another key holds: keys that cannot be placed. Until 2026-11-10 those
  sub-path refusals wrapped `ErrUnsupportedDatatype`, against what `ErrUnknownPath`'s doc
  said. Every one of these names the key, or the path up to the offending
  segment, and carries no value (`TestREQ170IndexPastBoundSentinels`).
  An ISM transition rebuilt at an `ism_transition[atNNNN]` node without a
  careflow step gets the one the node names (the node id as a `local` code, the node's Web
  Template name as its value); a careflow step that names no terminology (none, null or blank)
  takes `local`; one coded with another code is `ErrTemplateConstraint`, and one in another
  terminology, or with a `terminology_id` of another shape, is `ErrUnsupportedDatatype`. At the
  merged in-context `ism_transition` node a careflow step that carries its `\|value` is never
  refused for its code (the ISM transition note in § Fail-loud posture).
  Keys that reach two Web Template nodes standing for one single-valued RM attribute (two
  transition nodes of one ACTION, the in-context node and a per-step one among them) are
  `ErrUnknownPath`, never merged into one object.

  A JSON `null` held by a key the decode reads is **absent** (REQ-053), never the zero of its
  type: a leaf, an interval bound or a `_` family instance whose keys are all null is absent;
  a null required suffix beside a present key of its leaf is missing; a null `ctx/` field is
  absent, so a null `ctx/language` is `ErrMissingContext`; a null key that resolves but has no
  carrier (PARTICIPATION `\|time`, FEEDER_AUDIT_DETAILS `other_details`, a
  ctx/-owned leaf spelling, the reference's in-context
  spelling of RM data the Web Template does not model) carries nothing to drop and is not
  refused; and a null spelling of a field beside another spelling (`x\|` beside `x`, a
  sub-path with and without `:0`) is no disagreement. A null key at the composer's real path is
  absent like a null key at any other party position (ADR 0015). A key the decode does
  **not** read is unmatched content whatever its value, null included. In STRUCTURED a null
  member or array element is carried into FLAT as a key holding null, read the same way, and
  OPT-free STRUCTURED → FLAT conversion writes it so (`{"leaf":[null]}` becomes
  `leaf:0: null`); a null template root or `ctx` object, which no FLAT key can hold, is absent.
  FLAT → STRUCTURED carries a null as written as well: a lone null bare value as a null array
  element, a null suffix as a null `\|suffix` member, and a null bare value beside its leaf's
  suffixes or children as the null `"\|"` member, as it carries one that is not null. Two
  spellings that reach one slot (`x` and `x:0`, `x\|unit` and `x:0\|unit`, `<root>\|x` and
  `<root>:0\|x`) give one value there: a null one is absent beside the other's value,
  whichever of the two sorts first, and two that both hold a value are refused. A null
  `ctx/` field beside its suffixes (`ctx/setting: null` beside `ctx/setting\|code`) takes the
  null `"\|"` member of the field's object the same way, and STRUCTURED → FLAT reads that
  member back as the field's own key, as it does at a leaf, a member that holds a value
  included (`{"\|": "x"}` gives `ctx/setting: "x"`, where it gave `ctx/setting\|` before, a
  spelling decode reads alike). A `ctx/` field holding a value beside its suffixes takes the
  `"\|"` member the same way (`ctx/setting: "x"` beside `ctx/setting\|code` gives
  `{"\|": "x", "\|code": …}`), so OPT-free conversion carries it both ways (REQ-140). A
  `ctx/` field whose value is a JSON object, the shape its suffixes take, is refused by
  FLAT → STRUCTURED rather than merged with them.
  Before 2026-10-15 a null suffix decoded to the zero of its type, a null STRUCTURED element
  was refused as a hole in the array, and FLAT → STRUCTURED refused a `ctx/` field beside
  its suffixes as a direct value beside a suffixed leaf, null or not, echoing the value, and
  merged an object-valued one with its suffixes, the later key overwriting the earlier.
  FLAT → STRUCTURED also refused a null spelling of a slot beside a value as a conflict
  unless the null sorted first, and at the template root the later of two spellings
  overwrote the earlier, a null included.

Consequence: a payload that spells a not-yet-supported feature (below) in keys the codec does
not read decodes without those keys by default, and the caller learns which they were through
`WithUnmatched`, or has the payload refused through `WithStrict`; a payload that spells one in
keys the codec reads but cannot carry is **rejected** in every mode. Nothing the codec reads is
partially or silently accepted.

## Deferred features

| Feature | Current behaviour | Lands in |
|---|---|---|
| `ctx/` context — **core supported**: `ctx/language`, `ctx/territory` (both mandatory on decode → `ErrMissingContext`), `ctx/composer_name` / `ctx/composer_self`, `ctx/time` (context `start_time`), `ctx/setting\|code` + `ctx/setting\|value` (context `setting`; the `openehr` terminology is implied, not written; a `ctx/setting\|terminology` witness, like the real-path `context/setting\|terminology`, is dropped when it names `openehr` and refused with `ErrUnsupportedDatatype` when it names anything else). | Emitted on encode; rebuilt on decode. The **all-zero** setting writes nothing (non-pointer field — "unset" and "zero" coincide, the CODE_PHRASE precedent); a **populated** setting the pair cannot carry — a non-`openehr` (or empty) terminology, extras beyond code+value (`mappings`, `formatting`, a `preferred_term`, …), or a value without a code — is `ErrUnsupportedDatatype` naming `ctx/setting`, not an omission (omitting it would let a `WithTemplate` decode substitute the `238 other care` default silently, the stance encode takes on a composer it cannot write). Since 2026-11-10 decode completes one half of the pair, in either spelling, from the openEHR `setting` group: `\|code` alone takes its member's rubric, and `\|value` alone its member's code, a `\|value` being read as a rubric only. A half the group does not complete (a code outside it, a value that is no rubric of it, an empty half) is refused with `ErrUnsupportedDatatype` naming the missing key, as every half was before. Since 2026-11-10 decode also reads a **bare** `ctx/setting`, or the bare real path `<root>/context/setting`, as ITS-REST 1.1.0 § setting allows ("either value or code is accepted"): its value is looked up in the openEHR `setting` group, as a code first and then as a rubric, and read as the pair that member gives. Beside the pair, or beside another bare spelling, it must agree; a value in neither is refused with `ErrUnsupportedDatatype` naming the key; a null one is absent. Before, a bare setting was refused as the pair missing both halves. An empty composer name, `ctx/composer_name: ""` or `<root>/composer\|name: ""`, is refused with `ErrUnsupportedDatatype` naming the key, alone or beside the composer's other keys, since PARTY_IDENTIFIED's `Name_valid` forbids it; a null one is absent. Before 2026-10-15 an empty name alone decoded to a `PARTY_IDENTIFIED` with an empty name, which encode then refused. | landed (Task 6; `setting` 2026-08-05, REQ-053 amended) |
| Composition metadata in the reference's **real-path** spelling (`<root>/language\|code`, `<root>/territory\|code`, `<root>/composer\|name`, `<root>/composer_self`, `<root>/context/start_time`, and since 2026-12-02 `<root>/context/_end_time` and `<root>/context/_location`) | **Accepted on decode**, normalised onto the `ctx/` short forms ([ADR 0015](../../../docs/adr/0015-flat-metadata-spelling.md)); **never emitted** — `ctx/` is the only output spelling, except for a composer no `ctx/` short form carries whole, which is written whole at its real path (§ Fail-loud posture, [ADR 0015](../../../docs/adr/0015-flat-metadata-spelling.md)). A `\|terminology` witness is checked against the terminology the `ctx/` form implies and then discarded; a mismatch, or two spellings of one field that disagree, is an error rather than a precedence rule — including a composite (object/array) value, which no `ctx/` field can hold and which is refused before it can be compared. `composer_self: true` beside a composer **name** (either spelling) is refused on the same grounds: they are mutually exclusive representations of one RM attribute, and the `PARTY_SELF` branch would silently drop the name (`composer_self: false` beside a name is fine). Respellings only: `context/setting\|code` / `\|value` **are** aliases since 2026-08-05 (the amended REQ-053 closed the `ctx/setting` emission gap ADR 0015 had left open), with `context/setting\|terminology` as an `openehr` witness; the composer's other real-path keys (`\|id`, `\|id_scheme`, `\|id_namespace`, `\|type`, `_identifier:N`, `/relationship`) are no aliases: no `ctx/` field carries them, and they carry the rest of the composer at its real path, merged with the name either spelling gives (ADR 0015). `composer_self: true` beside them reads as a `PARTY_SELF` carrying the `external_ref`, and beside an identifier or a relationship is refused as it is beside a name. The same real path with `:0` on its segments, the template root's own segment included (`<root>/language:0\|code`, `<root>:0/composer:0\|name`, `<root>/context:0/start_time:0`, the spelling OPT-free STRUCTURED → FLAT conversion writes), is read exactly as the unindexed one, under the same disagreement and witness rules and the same refusals; any other index on those single-valued segments (`<root>/language:1\|code`, `<root>:1/…`) is refused naming the key (`ErrUnknownPath`). Until 2026-10-11 the indexed form missed the alias table: `language:0\|code`, `territory:0\|code`, `context:0/start_time:0` and `context:0/setting:0\|code` + `\|value` decoded as ordinary leaves and were then overwritten by a `ctx/` value with no error, and the indexed composer spellings were refused. | landed (ADR 0015; `setting` alias 2026-08-05; indexed spelling 2026-10-11) |
| `ctx/` context — **EVENT_CONTEXT optionals** (since 2026-12-02, issue 532, [ADR 0015](../../../docs/adr/0015-flat-metadata-spelling.md) decision 6): `ctx/end_time`, `ctx/location`, `ctx/health_care_facility\|name`, and `ctx/participation_name`, `ctx/participation_function` and `ctx/participation_mode`, each with an optional `:N`; and since 2026-12-04 (issue 539) the **reference keys** `ctx/composer_id`, `ctx/participation_id[:N]` and `ctx/health_care_facility\|id`, qualified by `ctx/id_namespace` and `ctx/id_scheme`, and `ctx/participation_identifiers[:N]`; and since 2026-12-04 the **entry defaults** `ctx/provider_name`, `ctx/provider_id`, `ctx/work_flow_id\|id`, `\|id_scheme`, `\|namespace` and `\|type` with `ctx/namespace`, `ctx/action_time`, `ctx/action_ism_transition_current_state`, `ctx/activity_timing`, `ctx/history_origin`, `ctx/instruction_narrative` and `ctx/link:N\|meaning`, `\|type` and `\|target`. **Not read**: every other participation or facility key (`ctx/participation_id_namespace`, `ctx/health_care_facility\|id_scheme`, …). | Encode writes `ctx/end_time`, `ctx/location`, and `ctx/health_care_facility\|name` for a facility that is a `PARTY_IDENTIFIED` holding a name and nothing else. Any other facility, and every participation, it writes in the underscore grammar under `<root>/context` (§ underscore-prefixed RM attributes below): EHRbase refuses those underscore keys on a template that does not constrain EVENT_CONTEXT, and both reference CDRs keep the `ctx/` forms. Decode reads `<root>/context/_end_time` and `_location` as respellings of the `ctx/` forms, so two that disagree are refused with `ErrUnknownPath` naming both keys; a `ctx/health_care_facility\|name` beside the underscore facility must be that facility's name, which is then kept whole, and is otherwise refused the same way. Each index of the `ctx/` participation keys is one PARTICIPATION, a key with no index the `:0` one: `function` is required (`ErrUnsupportedDatatype`), `mode` names a member of the openEHR `participation mode` group by code or by rubric, and the performer is a `PARTY_IDENTIFIED` where a name, an id or an identifier is given, or `PARTY_SELF` otherwise. `ctx/participation_identifiers` gives the performer's identifiers in the compact form (`issuer::assigner::id::type` items joined by `;`, an empty part absent) or the expanded one (`ctx/participation_identifiers:N\|issuer:M`, `\|assigner:M`, `\|id:M`, `\|type:M`, in STRUCTURED the `\|…:M` members of the `participation_identifiers:N` member); a compact item without four parts, an identifier with no id and both forms for one participation are refused with `ErrUnsupportedDatatype`. Each reference key builds a `PARTY_REF` of type `PARTY` in the namespace `ctx/id_namespace` gives, its id a `GENERIC_ID` whose scheme is `ctx/id_scheme`, else `ctx/id_namespace`; an id with no `ctx/id_namespace` is refused with `ErrUnsupportedDatatype` naming the key. `ctx/composer_id` is one more spelling of `<root>/composer\|id` and `ctx/health_care_facility\|id` of the underscore facility's `\|id`: beside them each must give the same id, or decode refuses with `ErrUnknownPath` naming both keys, and the body's reference is kept whole; a real-path composer that spells no `\|id` takes the built reference, while an underscore facility that spells none is refused with `ErrUnknownPath` naming both keys. Each entry default gives its value to every target the body leaves without one, with or without the template: the provider (a `PARTY_IDENTIFIED` with the name and the reference `ctx/provider_id` builds) and the `workflow_id` to each ENTRY, the time and the ISM transition's current state to each ACTION (the transition built where the body spells none), the timing to each ACTIVITY (a `DV_PARSABLE` of formalism `timing`), the origin to each OBSERVATION's `data` and `state` HISTORY, the narrative to each INSTRUCTION, and one LINK per `ctx/link` index to the COMPOSITION where the body gives its root no `_link`. The work flow id is always a `GENERIC_ID`: a missing `\|id_scheme` takes `ctx/id_scheme`, else `ctx/id_namespace`, and a missing `\|namespace` takes `ctx/namespace`, else `ctx/id_namespace`. `ctx/action_time` stands ahead of `ctx/time` and `WithDefaultTime` for an ACTION's time, and `ctx/history_origin` ahead of the earliest event time for a HISTORY's origin; those two fallbacks reach a decode given the template only. Decode refuses with `ErrUnsupportedDatatype`, naming the key, a current state that is neither a code nor a rubric of the openEHR `instruction states` group, an empty `ctx/provider_name` or `ctx/instruction_narrative`, a `ctx/work_flow_id` nothing gives a scheme, and one missing its RM-mandatory `\|id`, namespace or `\|type`; a `ctx/link` index is read as `_link:N`'s, so a gap or a key with and without `:0` is refused with `ErrUnknownPath`. A current state from `ctx/` beside a body careflow step whose current states do not hold it is left to validation. Five readings **depart from the reference implementation** (wire.md § Reference defaults and § Entry defaults): `ctx/namespace` is read, where the reference reads none; `ctx/link` lands on the COMPOSITION alone, where the reference appends the links to every LOCATABLE; `ctx/id_scheme` fills no reference the body spells, which stays a `HIER_OBJECT_ID` without its `\|id_scheme`, where the reference builds every party reference as a `GENERIC_ID`; `ctx/id_namespace` fills the namespace of every party reference, `_work_flow_id` and `_guideline_id` the body spells without one, where the reference fills the provider's, the participations' and the `work_flow_id`'s; and an ACTION, an ACTIVITY or an INSTRUCTION that neither the body nor a `ctx/` key gives a current state, a timing or a narrative gets none, where the reference gives `completed`, `R1` and `<none>`. Encode writes none of the reference keys or the entry defaults: it writes each value at its own key, the composer's reference at its real path. As in the reference, these participations are **defaults**: decode gives them to the EVENT_CONTEXT where the body gives no `_participation`, and to every ENTRY whose `other_participations` the body leaves empty, so a body with `ctx/participation_name:0` decodes with that participation on its ENTRYs too. A `ctx/` field of the EVENT_CONTEXT builds one where the body builds none, as `ctx/time` does. The keys not read, and a key above with a suffix or an index it does not take, are unmatched content on decode (REQ-170): ignored by default, reported by `WithUnmatched`, refused with `ErrUnknownPath` under `WithStrict`; before 2026-12-04 the reference keys and the entry defaults were among them, and a `ctx/composer_id` decoded by default to a composer without its `external_ref`. No source value is dropped on encode: the composer's `external_ref` round-trips at its real path (`<root>/composer\|id`, …, since 2026-10-15) and ENTRY `work_flow_id` as `<entry>/_work_flow_id\|*`. Fields that do not belong here: `category` is a template-constrained Web Template leaf; `setting` left this row on 2026-08-05 (§ core supported above); template-constrained `other_context` content rides its Web Template paths (REQ-121). Before 2026-12-02 encode wrote all four EVENT_CONTEXT optionals in the underscore grammar and decode set every `ctx/` key for them aside as unmatched content. | landed 2026-12-02 (EVENT_CONTEXT optionals); reference keys and entry defaults 2026-12-04 |
| Datatypes — **first-class** suffix form: `DV_TEXT`, `DV_CODED_TEXT`, `DV_DATE_TIME`, `DV_DATE`, `DV_TIME`, `DV_QUANTITY`, `DV_COUNT`, `DV_BOOLEAN`, `DV_DURATION`, `DV_URI`, `DV_EHR_URI`, `DV_ORDINAL`, `DV_SCALE`, `DV_PROPORTION`, `DV_IDENTIFIER`, `DV_PARSABLE`, `DV_MULTIMEDIA` (§ encapsulated leaves below), and `DV_INTERVAL<T>` (not a suffix set at all — the REQ-140 interval grammar). Any other `DV_*`, a decorated instance of the above, or a **substituted subtype** (the value's dynamic type differs from the leaf type, e.g. `DV_EHR_URI` at a `DV_URI` leaf), rides `\|raw` — with **one carve-out** (REQ-053, amended 2026-08-05): a **fully-captured `DV_CODED_TEXT` at a `DV_TEXT`-typed leaf** rides the DV_CODED_TEXT suffix set (`\|code` + `\|value` + `\|terminology`, `\|formatting` where populated; **no bare key**), matching the reference's `dv_coded_text_as_dv_text` corpus shape; on decode, `\|code` at a `DV_TEXT` leaf re-selects the DV_CODED_TEXT builder under that type's own rules (`\|value` required). **Input shorthands** (ITS-REST 1.1.0, since 2026-11-10): decode reads a `DV_IDENTIFIER`'s bare value as its `\|id` ("For the input \|id might be left out"), and `\|value` as the bare value of every datatype that has one, a `DV_TEXT` with no `\|code` and a `DV_PARSABLE` among them, wherever the datatype is read (a Web Template leaf, a reference range's `meaning`, `original_content`, a party's `_identifier:N`, a feeder item id, EVENT_CONTEXT's `_end_time` since 2026-11-16); `_uid` and `_location`, a UID and a String, stay bare-only. Both spellings of one value may be present when they agree; two that disagree are refused with `ErrUnknownPath` naming both keys. Encode writes `\|id` and the bare value, as before. **A `DV_PROPORTION`'s bare value** (since 2026-11-16, issue 456): ITS-REST 1.1.0 lists it as the magnitude, "calculated on output", and the reference writes it beside `\|numerator` and `\|denominator`. Decode reads it, in every spelling of a bare value, and refuses with `ErrUnsupportedDatatype`, naming the key, one that differs from numerator/denominator by more than one part in a billion of it, or that stands beside a zero denominator; without both a numerator and a denominator it is the proportion missing them. Encode does not write it: the RM stores no magnitude, and the reference's STRUCTURED reader refuses a DV_PROPORTION `\|value`. Before, decode reported it as unmatched content, so a default decode dropped it without an error. A *decorated* coded text whose extras the suffixes cannot carry (`mappings`, a `preferred_term`, …) still rides `\|raw` stamped `DV_CODED_TEXT`, and every **other** substituted subtype keeps riding `\|raw`. This changed emitted bytes for the fully-captured substituted value only (previously a `\|raw` fragment). | Both directions. | landed (Task 6; substitution carve-out 2026-08-05) |
| Optional `DV_ORDERED` / `DV_QUANTIFIED` / `DV_AMOUNT` attributes — **first-class** suffix form: `\|magnitude_status`, `\|normal_status`, `\|accuracy`, `\|accuracy_is_percent`, `\|precision`, `\|units_system`, `\|units_display_name`, and `DV_TEXT`'s `\|formatting`. | Supported both directions. **This changed emitted bytes:** a value carrying one of these previously rode `\|raw` as a whole and now rides the suffix form. An *undecorated* value is byte-identical to before — an absent attribute writes no suffix. `\|normal_status` carries the bare ordinal code and decode rebuilds it in the implied `openehr` terminology, so a status coded elsewhere still rides `\|raw`. On decode each value is checked against its RM attribute (REQ-053 *A value must fit its attribute*: `\|accuracy` a `Real`, `\|accuracy_is_percent` a `Boolean`, `\|precision` an `Integer`, …) so a malformed value is refused naming the offending FLAT key rather than escaping as a canonical-path error from `canjson`; the refusal wraps `ErrUnsupportedDatatype`, as every value that does not fit its attribute does. The check admits everything `canjson` admits and so adds no strictness: a **quoted** number (`\|accuracy: "0.5"`) still decodes, since `canjson` parses a numeric string into `Real` / `Integer`, and so does a whole number written with a fraction where the attribute is an `Integer` (`\|precision: 2.0`), while `\|precision: 1.5` is refused. Before 2026-10-15 the check was by JSON kind alone, carried no sentinel, and let `\|precision: 1.5` through to fail in `canjson` naming no key. The RM's own value constraints (`\|magnitude_status` against its code set, …) are left to the validation package. | landed (PROBE-086 ratchet) |
| Underscore-prefixed RM attributes ([REQ-140](../../../docs/specifications/wire.md#req-140--underscore-prefixed-rm-attributes)) — **landed**: `_uid` (any LOCATABLE the Web Template **models** — the composition root, an ENTRY, a SECTION, a CLUSTER, a collapsed `ELEMENT` leaf and an ELEMENT with value types; see § folded structural wrappers below for the ones it does not), `_name` (the composition's own name, at the template root only, in the DV_TEXT leaf grammar; § Deviations, `LOCATABLE.name` on decode), `_link:N` (`\|meaning` + `\|type` + `\|target`), `_work_flow_id` / `_guideline_id` (OBJECT_REF: `\|id`, `\|id_scheme`, `\|namespace`, `\|type`), `context/_end_time`, `context/_location` (decoded; since 2026-12-02 encode writes them as `ctx/end_time` and `ctx/location`, § `ctx/` context above); and the **value-decoration** families on a collapsed `ELEMENT` leaf — `_normal_range` (DV_INTERVAL of the leaf's anchor type: `/lower` + `/upper` in the anchor's own suffix form, `\|lower_included` / `\|upper_included` / `\|lower_unbounded` / `\|upper_unbounded`), `_other_reference_ranges:N` (REFERENCE_RANGE — that interval grammar with the RM's `range` level **elided**, plus `/meaning` as DV_TEXT or DV_CODED_TEXT), `_mapping:N` (TERM_MAPPING — `\|match`, `/target` CODE_PHRASE, optional `/purpose` DV_CODED_TEXT), `_null_flavour` and `_null_reason`; ISM_TRANSITION `_reason:N` (landed 2026-11-11, issue 421), its `reason` list, at any ISM transition node, each a DV_TEXT in the leaf grammar `_null_reason` takes; and INSTRUCTION `_wf_definition` (landed 2026-11-10, issue 426), a DV_PARSABLE in that datatype's value grammar: decode reads the value bare or as `\|value` beside the RM-mandatory `\|formalism`, encode writes `\|value` + `\|formalism` as ITS-REST 1.1.0 *Simplified Formats* § INSTRUCTION and the corpus spell it, and a value the two cannot carry, such as one with a charset, rides `_wf_definition\|raw`; and ACTION `_instruction_details` (landed 2026-11-16, issue 457), an INSTRUCTION_DETAILS spelled `\|composition_uid` + `\|activity_id`, both RM-mandatory, + `\|path`. | Both directions, byte-exact, with three exceptions: `context/_end_time` and `context/_location` re-encode as `ctx/end_time` and `ctx/location`; a `<root>/_name` holding the plain name a body without it decodes to (the Web Template root's name, or the template id where the root has none) re-encodes with no `_name` key, and an `_instruction_details\|path` holding `""`, which EHRbase writes on every ACTION, re-encodes with no `\|path` key. `_instruction_details` spells neither its reference's namespace and type nor its id's subtype, so decode builds what the reference implementation's unmarshaller builds, a LOCATABLE_REF to an `INSTRUCTION` in namespace `local` whose id is a HIER_OBJECT_ID, except that it reads an empty `\|path` as absent where the reference keeps `""`; an empty path and none both mean the composition itself. Encode refuses with `ErrUnsupportedDatatype`, naming the key, a reference of another namespace, type or id subtype and a populated `wf_details`, since the family has no `\|raw` carrier. The reference refuses `\|instruction_uid`, `\|wt_path`, `\|instruction_index` and `\|activity_index`, inputs it would compute the path or the activity id from; here they are outside the suffix set and so unmatched content (REQ-170). **This changed emitted bytes**: a composition carrying a populated `uid`, `links`, `workflow_id`, `guideline_id`, `end_time` or `location`, or a name other than the plain Web Template root name, now emits those keys where it previously emitted nothing at all. It is new coverage rather than a `\|raw` narrowing — none of these attributes ever had a FLAT spelling here — but any consumer diffing emitted FLAT will see the new keys (notably `<path>/_uid`, which `instance.Generate` stamps on a LOCATABLE, an ENTRY and the composition root included, only where its template requires a uid — `requiresUID` in `openehr/instance/generate.go` — not on every archetyped node; and `<root>/_name: "example"`, since `instance.Generate` names every composition `example`). Three subtype policies are load-bearing, and all three refuse rather than retype: (a) `_uid` is one bare string, so the concrete `UID_BASED_ID` is re-derived from the lexical form — three `::` parts with a valid `VERSION_TREE_ID` is `OBJECT_VERSION_ID`, anything else `HIER_OBJECT_ID` — and a value whose form implies the *other* subtype is `ErrUnsupportedDatatype`; (b) an OBJECT_REF's `\|id_scheme` is the `OBJECT_ID` discriminator (present ⇒ `GENERIC_ID`, absent ⇒ `HIER_OBJECT_ID`), every other subtype being scheme-less and therefore indistinguishable on the wire; (c) `\|meaning` / `\|type` on a LINK and the bare `context/_end_time` carry a plain undecorated value only, and these families have **no `\|raw` carrier**, so a coded LINK meaning or a decorated `DV_DATE_TIME` is a typed error. Owner admissibility comes from the RM itself (`rminfo`), not a hand table, which makes `_guideline_id` CARE_ENTRY-only — `ADMIN_ENTRY` carries `_work_flow_id` and no `_guideline_id`, exactly as the corpus writes it. A single-valued family admits `:0` beside the index-less spelling, because the OPT-free FLAT ↔ STRUCTURED interconversion re-spells every segment with an explicit index — as does a *sub-path* segment inside a family (`_normal_range/lower:0`), which the same interconversion produces. **The value-decoration families narrow the `\|raw` boundary and therefore change emitted bytes** (unlike C0's, which were new coverage): a value whose only extras are `normal_range`, `other_reference_ranges` or `mappings` now rides its suffix form **plus** `_` keys where it previously rode one whole `\|raw` fragment. `capturedKeysDecorated` derives that widening from `rminfo`, so the encode boundary and the decode router's admissibility rule are the same rule; a value with an extra still outside the grammar (a non-`openehr` `normal_status`, DV_TEXT's `language` / `encoding`) keeps riding `\|raw` **whole, with no `_` keys beside it** — never both spellings for one value. Which family a leaf admits comes from the **leaf datatype** (`normal_range` on every DV_ORDERED, `mappings` on DV_TEXT and its coded subtype), not from the ELEMENT: one FLAT path addresses both objects (an ELEMENT with value types is the exception: its own families at the ELEMENT, its value's under the child, § ELEMENT value types row), and `_null_flavour` / `_null_reason` are the two that decorate the ELEMENT itself — which is what makes them legal beside an **absent** value (an ELEMENT with a null flavour and no value emits the `_null_flavour` keys and no bare key, and decodes back to exactly that). Nested values reuse the leaf machinery in both directions, so an interval bound, a `/meaning`, a `/target` or a `/purpose` the suffix set cannot capture rides `\|raw` at its own position rather than being refused. Two boundary rules are load-bearing: `\|*_unbounded` is emitted only when **true** and `\|*_included` only when **false** (see § interval boundary flags below), and `\|match` is validated lexically against `=` `<` `>` `?` on both sides because the RM types it as a bare Character. | landed (REQ-140 Phase C0 + C1, 2026-08-05; `_name` 2026-10-15; `_wf_definition` 2026-11-10; `_reason` 2026-11-11; `_instruction_details` 2026-11-16) |
| Underscore-prefixed RM attributes — the **party** families ([REQ-140](../../../docs/specifications/wire.md#req-140--underscore-prefixed-rm-attributes)): `context/_health_care_facility` (since 2026-12-02 encode writes a facility that is a name alone as `ctx/health_care_facility\|name`, § `ctx/` context above), `context/_participation:N`, the five ENTRY subtypes' `_other_participation:N`, and the nested `_identifier:N` (DV_IDENTIFIER) every party position carries. | Both directions, byte-exact (except a `context/_health_care_facility` that is a name alone, which re-encodes as `ctx/health_care_facility\|name`), with **one implementation for every position the grammar reaches a party** — a family's whole value, a PARTICIPATION performer inlined on the same key base, the ENTRY `subject` leaf, (Phase C3) a FEEDER_AUDIT_DETAILS party, and (ADR 0015) the composition's composer at its real path `<root>/composer`. Three discriminations are read off the keys: `/relationship` selects PARTY_RELATED, any other party key selects PARTY_IDENTIFIED, and **no** party key is PARTY_SELF — which is how the reference writes a record-subject performer (`\|function` + `\|mode` alone) and what keeps the `WithTemplate` PARTY_SELF `subject` default byte-identical on re-encode. `\|id_scheme` is the `external_ref`'s OBJECT_ID discriminator, the same policy the OBJECT_REF families use (present ⇒ GENERIC_ID, absent ⇒ HIER_OBJECT_ID; note the suffix is `\|id_namespace` here where those spell `\|namespace`). A PARTICIPATION spells its performer's identifiers as the reference's **inlined** `\|identifiers_<field>:N` and a standalone party as the nested `_identifier:N`; each position reads only its own, so the nested spelling on a participation is unmatched content there (REQ-170). **This changed emitted bytes**: a composition carrying a `health_care_facility`, `participations`, `other_participations` or an ENTRY `subject` now emits those keys where it previously emitted nothing. The party grammar has no `\|raw` fallback, so every shape the suffixes cannot express is a typed error: a PARTICIPATION `time` (no channel in the reference's suffix set, corpus-unexercised — **deferred**); a coded or decorated `\|function`; and, from the PR #89 review, a PARTY_IDENTIFIED carrying none of `name` / `identifiers` / `external_ref` or carrying an empty `name` (RM invariants `Basic_validity` / `Name_valid` — it would write no key, and no party key is how this grammar spells PARTY_SELF), plus a nil RM-mandatory `PARTICIPATION.performer` for the same reason, and (since 2026-10-15) a PARTY_RELATED whose relationship writes no key, which would read back as a PARTY_IDENTIFIED. Decode refuses all four shapes symmetrically, in every mode: a PARTICIPATION `\|time` key resolves but has no carrier, and the other three are malformed (REQ-170). | landed (REQ-140 Phase C2, 2026-08-05) |
| The party `external_ref`'s `type` — `\|type`, emitted **only** when it differs from the reference's hardcoded `PARTY`. | The reference writes no `\|type` at a party and hardcodes `PARTY`, which is lossy: the vendored `clinical_content_validation` composition carries `PERSON` and `ORGANISATION` references at its composer, health-care facility and every participation performer. So absent decodes as `PARTY` — every corpus body round-trips byte-exactly and never gains the key — and encode spells `\|type` where the value differs, rather than normalising it away (a silent loss) or refusing it (which would have failed a green PROBE-076 leg). The suffix is not invented vocabulary: `\|type` is the reference's own spelling of the same RM attribute in the OBJECT_REF families (`_work_flow_id\|type`), written at one further position. An **empty** `type` is `ErrUnsupportedDatatype`, not a defaulted one. | landed (REQ-140 Phase C2, 2026-08-05) |
| **Vendored vocabulary** — the openEHR Terminology `participation mode` group (codes 193–224, code ↔ rubric), read from `openehr/terminology` (`terminology.ParticipationMode`). | The only terminology this codec reads, and it reads it because the reference gives `\|mode` **no code channel**: it writes the bare rubric (`"face-to-face communication"`) where PARTICIPATION.mode is a DV_CODED_TEXT whose `defining_code` is RM-mandatory, so rebuilding the code is the only alternative to fabricating an empty CODE_PHRASE. **No hand-typed copy remains in the codec** (since 2026-09-07, [§ REQ-034](../../../docs/specifications/reference-model.md#openehr-terminology-vocabulary-req-034)): the table is generated from the pinned `resources/terminology/openehr_terminology.xml` (TERM Release-3.0.0), so it is versioned with the openEHR specifications rather than transcribed here — and it is still a compiled-in table, not a runtime terminology lookup. The same package supplies the terminology **identifiers** the codec implies: `openehr` for `\|normal_status`, `ctx/setting` and an ISM transition's `current_state` that names none (§ Fail-loud posture), and the external identifiers of the openEHR code sets for `\|compression_algorithm` and `\|integrity_check_algorithm` (`openehr_compression_algorithms`, `openehr_integrity_check_algorithms`); only `\|mediatype`'s `IANA_media-types` is still typed in the codec. It also supplies the rubrics of the three `ctx/` completion defaults (`238 other care`, `433 event`, `640 actual`), so no rubric is typed beside a code anywhere in the codec. A rubric outside the group is refused loudly; encode is the exact inverse and refuses a mode whose code, terminology (`openehr` is implied) or value that rebuild would not reproduce, plus any DV_CODED_TEXT decoration the bare key cannot hold. `TestParticipationModeRoundTripsEveryGroupMember` pins the round trip over all 32 members, and `TestCtxDefaultsAreGroupMembersWithPinnedRubrics` pins that each `ctx/` default is a group member carrying the pin's own rubric. | landed (REQ-140 Phase C2, 2026-08-05; reads the pin since REQ-034, 2026-09-07) |
| **Implied terminology** — one code-set identifier per `DV_MULTIMEDIA` coded attribute, in `datatypes.go`: `IANA_media-types` for `media_type`, `openehr_compression_algorithms` for `compression_algorithm` and `openehr_integrity_check_algorithms` for `integrity_check_algorithm`. | Not a vocabulary but one code-set **identifier** per attribute, implied because `\|mediatype`, `\|compression_algorithm` and `\|integrity_check_algorithm` each carry the code alone. None is invented: the RM names the openEHR code set for each attribute. The `media types` identifier is the one this SDK already pins in the template-instance writer (`rmwrite`, REQ-107). The two algorithm identifiers are the external ids the pinned openEHR terminology gives the `compression algorithms` and `integrity check algorithms` code sets, read from `openehr/terminology` (`terminology.CompressionAlgorithms`, `terminology.IntegrityCheckAlgorithms`, [§ REQ-034](../../../docs/specifications/reference-model.md#openehr-terminology-vocabulary-req-034)), so the codec types neither. Only the identifier is read: decode does not check that the code is a member of the set, as it does not for `\|normal_status`; membership is the validation floor's to check. The implication is safe only because encode refuses to take the suffix form for a value coded in any other terminology, or carrying a `preferred_term` — that value rides `\|raw` whole rather than being re-terminologised — which is the `\|normal_status` rule one attribute up; an **absent** terminology contradicts nothing the implication asserts and survives the suffix form, as it does for `\|normal_status`. **This changed decoded output**: the two algorithms used to decode to a code-only CODE_PHRASE, without the `terminology_id` the RM makes mandatory, and a value in its implied code set now takes the suffix form on encode where it rode `\|raw`. | landed (REQ-140 Phase C3, 2026-08-05; the algorithm identifiers from the pin since 2026-10-14) |
| Underscore-prefixed RM attributes — the **DataValue-member** families ([REQ-140](../../../docs/specifications/wire.md#req-140--underscore-prefixed-rm-attributes)): `_charset`, `_language`, `_encoding` (CODE_PHRASE), `_thumbnail` (a nested DV_MULTIMEDIA) and `_accuracy` (a bare DV_DURATION). | Both directions, byte-exact. All five are ordinary **value** families whose admissibility is read off the RM (`rminfo`): `charset` reaches the two DV_ENCAPSULATED subtypes, `language` those two **and** DV_TEXT with its coded subtype, `encoding` only DV_TEXT, `thumbnail` only DV_MULTIMEDIA. `_accuracy` needs one extra gate — DV_TEMPORAL redefines `accuracy` as a DV_DURATION **object** where DV_AMOUNT declares a `Real`, and the `Real` form already has the scalar `\|accuracy` suffix, so the family carries a declared-type predicate (`rmattrFamily.attrType`) and reaches DV_DATE / DV_DATE_TIME / DV_TIME and nothing else. One attribute therefore never has two channels at one owner. Each member goes out through its own datatype's **leaf** emitter, so the `\|raw` carrier behind that key takes anything the suffixes cannot hold (a decorated `TERMINOLOGY_ID` → `_charset\|raw`; a thumbnail carrying its own charset → `_thumbnail\|raw`, which is why the family needs no recursive sub-path spelling and the corpus never writes one). A member whose `code_string` is **empty** is a typed error rather than a silent skip: these are pointer fields, so "present but blank" is distinguishable from absent, and `codePhraseToFlat` writes nothing for an empty code. **This narrows the `\|raw` boundary**: a DV_TEXT or DV_CODED_TEXT carrying a `language` / `encoding`, and a temporal carrying its DV_DURATION `accuracy`, now ride suffixes plus `_` keys where they rode one whole `\|raw` fragment; `hyperlink` is what still forces it for a text value. | landed (REQ-140 Phase C3, 2026-08-05) |
| The **encapsulated** leaves — `DV_PARSABLE` (bare value + `\|formalism`; decode also reads the value as `\|value`, the datatypes row above) and `DV_MULTIMEDIA` (bare **uri** + `\|mediatype` + `\|size` + `\|data` + `\|alternatetext` + `\|integrity_check` + `\|integrity_check_algorithm` + `\|compression_algorithm`). | Both directions, byte-exact, at a Web Template leaf and at every nested position the underscore grammar reaches one (`_thumbnail`, `original_content`, `original_content_multimedia`). Four corpus findings are load-bearing and all four correct an earlier guess: (a) DV_MULTIMEDIA's **bare key is the `uri`**, not the inline data — the octets ride `\|data`, and the corpus `_thumbnail` spells `\|data` with no bare key at all; (b) the reference writes `\|mediatype` and `\|alternatetext` **without** the underscore the RM attribute has; (c) `\|data` and `\|integrity_check` carry the **base64** of the RM's `Byte[]`, which is what the canonical JSON form uses, so the wire value round-trips through `[]byte` unchanged; (d) the three CODE_PHRASE-valued attributes travel as a **bare code**, each in an implied terminology (the *Implied terminology* row above): `media_type` in `IANA_media-types`, the two algorithms in their openEHR code sets, by the identifiers the pinned terminology gives them (`openehr_compression_algorithms`, `openehr_integrity_check_algorithms`, REQ-034); a value that rebuild would re-terminologise, or one carrying a `preferred_term`, rides `\|raw` **whole**. Both types' `charset` / `language` ride the `_charset` / `_language` members above, so a DV_PARSABLE at a leaf is now **always** fully captured and never rides `\|raw`; at a *nested* position (`original_content`) those members have no key, so a charset-carrying value rides `original_content\|raw` — lossless, and the shape the corpus never writes stays unwritten. `media_type` and `size` are RM-mandatory and required on decode, so a half-spelled multimedia is refused rather than zero-filled. **This changed emitted bytes** for `ACTIVITY.timing`, which rode `\|raw` and now rides its two suffixes. | landed (REQ-140 Phase C3, 2026-08-05) |
| The `DV_INTERVAL<T>` leaf — the REQ-140 interval grammar at a template-modelled node: `/lower` + `/upper` in the bound datatype's own suffix form, plus the four boundary Booleans. | Both directions, byte-exact, sharing C1's one implementation (`intervalSuffixes` / `intervalToFlat`) with `_normal_range` and `_other_reference_ranges:N`. The **anchor** — the datatype the bounds are spelled with — comes from the Web Template leaf type, which names it inside the angle brackets (`DV_INTERVAL<DV_QUANTITY>`); a bare, unparameterised `DV_INTERVAL` names none, so it is not treated as an interval leaf and rides `\|raw` rather than being mis-spelled. Decode siphons the leaf's keys before the ordinary leaf loop (`compositeLeafGroups`, generalised from C2's party-leaf siphon), because `/lower` and `/upper` are not Web Template children and would otherwise fail as unresolvable paths. Encode enumerates the generated `DVInterval[T]` instantiations explicitly (no reflection) — including the abstract `DVInterval[DVOrdered]` a canonical decode produces. A value of another type rides `\|raw` at the leaf, which decode reads back as the whole value, refused beside the interval's own keys; before 2026-11-11 encode refused such a value and decode reported that `\|raw` unmatched. | landed (REQ-140 Phase C3, 2026-08-05) |
| Underscore-prefixed RM attributes — the **`_feeder_audit`** family ([REQ-140](../../../docs/specifications/wire.md#req-140--underscore-prefixed-rm-attributes)), on any LOCATABLE the Web Template **models** (the corpus writes it at nine positions across 14 of its 34 bodies; on a folded structural wrapper it is dropped — § folded structural wrappers below): `originating_system_item_id:N` / `feeder_system_item_id:N` (DV_IDENTIFIER lists — the FLAT segment is **singular** where the RM attribute is plural), `originating_system_audit` (RM-mandatory) / `feeder_system_audit` (FEEDER_AUDIT_DETAILS: `\|system_id` mandatory, `\|version_id` and `\|time` optional; `/location`, `/subject`, `/provider`), and `original_content` **or** `original_content_multimedia`. | Both directions, byte-exact. It is the deepest family in the grammar and the only one whose tails nest **three** levels (`…/originating_system_audit/provider/_identifier:0\|id`), which the C1 tail machinery cannot express — it flattens a multi-segment sub-path and admits a `:index` only on the leading segment. Rather than widen that, `rmattrChildGroups` re-roots each sub-path segment into its own group, so every level is decoded by the machinery that already owns it: a party by C2's `partyLeafSuffixes` (nested `_identifier:N` and PARTY_RELATED `/relationship` included), an item id and an `original_content` by the datatype leaf builder. The **DV_ENCAPSULATED choice is by key name** in both directions — `original_content` is the DV_PARSABLE, `original_content_multimedia` the DV_MULTIMEDIA — and a body carrying both spellings of the one RM attribute is a typed error, not a silent pick. FEEDER_AUDIT has no scalar attribute at all, so a bare value or a `\|suffix` on the family itself is unmatched content (REQ-170), as is a sub-path no FEEDER_AUDIT or FEEDER_AUDIT_DETAILS attribute spells; an absent `originating_system_audit` is refused rather than defaulted (fabricating one would put an empty `system_id` on the wire), and so is an empty `system_id` on encode. **This changed emitted bytes**: a composition carrying a `feeder_audit` anywhere now emits those keys where it previously emitted nothing. | landed (REQ-140 Phase C3, 2026-08-05) |
| PARTY_SELF at an **RM-optional** PARTY_PROXY position — `\|_type: "PARTY_SELF"` at FEEDER_AUDIT_DETAILS' `subject` and ENTRY's `_provider`. | Both directions. PARTY_SELF is spelled by the **absence** of every party key wherever that absence is unambiguous — a PARTICIPATION performer and an ENTRY `subject`, both RM-mandatory. At an RM-**optional** PARTY_PROXY absence already means *absent*, so the reference writes the discriminator explicitly (`ehrbase_conformance_party_self` carries `…/originating_system_audit/subject\|_type: "PARTY_SELF"` and no other key there) and this codec accepts and emits it at exactly those two positions. The suffix is exclusive: any other `\|_type` value is refused (every other subtype is implied by the party keys themselves, and re-emitting a redundant discriminator would put a key on the wire the reference never writes), as is a `\|_type` standing beside party keys that contradict it, and a PARTY_SELF carrying an `external_ref` — which the suffix set cannot spell beside the discriminator. | landed (REQ-140 Phase C3, 2026-08-05) |
| Underscore-prefixed RM attributes — **rest deferred**: FEEDER_AUDIT_DETAILS' `other_details` (an ITEM_STRUCTURE), named by the spec and **unexercised by the pinned corpus**: no fixture supplies a decodable value grammar for it. `_wf_definition` (INSTRUCTION) was in this row until 2026-11-10: ITS-REST 1.1.0 *Simplified Formats* § INSTRUCTION types it DV_PARSABLE and the corpus spells it, so it is carried now (the landed row above). `_instruction_details` (ACTION) was in it until 2026-11-16: EHRbase writes it on every ACTION and the corpus spells it, so it is carried now (the landed row above). | Refused loudly on both sides, in every mode, and therefore visible in the PROBE-086 census: each key resolves but has no carrier (REQ-170). `other_details` is refused through a typed refusal naming the key and the deferral. `ism_transition/_reason:N` left this row on 2026-11-11: the Web Template now gives every ACTION the in-context `ism_transition` node, and the family is carried at any ISM transition node (the landed row above). **`_identifier:N` is deliberately not a router family**: every position that reaches a party reaches its identifier list through the party grammar, so `<entry>/_identifier:N` names no family and is unmatched content (`ErrUnknownPath` under `WithStrict`). Since Phase C3 every other underscore family the corpus writes is carried. | Deferred |
| An `ELEMENT` with **value types**: one with two or more value alternatives other than the coded-text and free-text pair, or none, which the Web Template gives a node with one child per alternative, `<type>_value` ([REQ-053 § ELEMENT value types](../../../docs/specifications/wire.md#element-value-types)). | Both directions, FLAT and STRUCTURED. The value is spelled under the child of its type, in that datatype's grammar, its value decorations included (`<element>/quantity_value/_normal_range/…`). The ELEMENT's own `_uid`, `_link:N`, `_feeder_audit`, `_null_flavour` and `_null_reason` are spelled at the ELEMENT; under a child they are unmatched content. Encode writes the value under the first child whose type is the value's own, else a DV_CODED_TEXT under the first DV_TEXT child in the coded-text suffixes, and an interval whose bounds name no type (one open at both ends) under the first interval child, else as `\|raw` under the first child. That last one is a **deviation**: the reference writes no key for a value whose type matches no child. Decode reads a key at the ELEMENT itself (bare, suffixed, a sub-path, `\|raw` or a value decoration) as the same key under its first child: earlier releases gave such an ELEMENT one leaf of its first type and spelled it there. Keys that reach two children of one ELEMENT, or the ELEMENT itself and a child, are refused with `ErrUnknownPath` naming both, never merged; only keys the decode reads count, so a null key or an unmatched one reaches no child. A child id the Web Template does not give the ELEMENT is unmatched content: an interval child is read as `interval_of_<type>_value` alone, and the reference code's `interval<dv_…>_value` resolves nothing. The children share the ELEMENT's `/value` path by design and are not reused siblings (§ Conformance). **This changed decoded and emitted bytes.** Before 2026-11-11 such an ELEMENT was one leaf of its first type: a value of another type rode `\|raw`, the reference's and the CNF data's `<type>_value` keys were unmatched content, and an ELEMENT constraining no value had no node, so its keys were unmatched too. Pinned by `element_alternatives_test.go`. | landed (issue 425, 2026-11-11) |
| `\|raw` escape hatch (canonical fragment for exotic/decorated datatypes) | Supported both directions: encode emits `\|raw` for non-core or decorated `DV_*`; decode accepts a `\|raw` fragment that carries a string `_type` and is not combined with any other suffix; encode stamps the fragment with the value's **dynamic** type when it can classify it. On decode, `\|raw` is **not** checked against the leaf's Web Template constraint (an explicit bypass) — a documented relaxation. It **is** checked against the RM attribute it fills (REQ-053, a value must fit its attribute): its `_type` must name that attribute's declared type or an RM subtype of it, so a collapsed ELEMENT's value admits any `DATA_VALUE` and an interval bound the RM holds as an interface any `DV_ORDERED`, while `_name\|raw` admits a `DV_TEXT` or a `DV_CODED_TEXT` only; and canonical JSON must decode the fragment as that `_type`, so a member of the wrong kind (`"magnitude": "abc"` in a `DV_QUANTITY`), or a class no value can be (an abstract one, or one spelled with parameters), does not fit either. A fragment that does not fit is refused, wrapping `ErrUnsupportedDatatype` and naming its `\|raw` key, never a member's value or its path inside the fragment. Before 2026-10-15 a fragment whose `_type` fitted but whose members did not failed in canonical JSON, naming a canonical path and quoting the value. A `\|raw` key that resolves to a node with children (the composition root, the `EVENT_CONTEXT`, a SECTION, an ENTRY, an EVENT, a CLUSTER, an ACTIVITY, an ISM_TRANSITION) is refused the same way in every mode, whatever its `_type`, since `\|raw` carries a datatype; a null one is absent. An ELEMENT with value types is the one node with children where a `\|raw` is read: as one under its first value type (§ ELEMENT value types row). Before 2026-10-15 a fragment there that fitted was placed at the node and then dropped without a word once the node's own keys rebuilt it, and failed in canonical JSON naming no FLAT key where the node had none. | landed (Task 6); attribute check 2026-10-15 |
| `\|other` open-value-set free text for `DV_CODED_TEXT` | Supported: an **undecorated** `DV_TEXT` at a `DV_CODED_TEXT` leaf whose Web Template input is `listOpen` encodes to `\|other`; decode maps `\|other` back to `DV_TEXT`, rejecting `\|other` combined with **any** other suffix (`ErrUnsupportedDatatype`), and then a lone `\|other` where no input is `listOpen` (`ErrTemplateConstraint`). `\|other` carries the value alone, so a decorated `DV_TEXT` (a `formatting`, a `hyperlink`, …) is not expressible in this form and rides `\|raw` instead. | landed (Task 6) |
| `.schema`-suffixed media types on input | **Landed 2026-09-05** (REQ-053 SHOULD): [`ParseMediaType`](mediatype.go) classifies one media-type token under the § REQ-053 contract (the two canonical strings and the deprecated `.schema`-suffixed variants — retired from the specification, still served by EHRbase — accepted; anything else refused with `ErrUnknownMediaType`); `Format.MediaType` emits the canonical strings only, never `.schema`. The codecs still take bytes — negotiation is the one call before them. | Landed |
| `CODE_PHRASE` leaves (ENTRY `language` / `encoding`, and REQ-140's `_charset` / `_language` / `_encoding` members) — the reference emits these as leaves in their own right, under the `\|code` + `\|terminology` pair a `DV_CODED_TEXT`'s `defining_code` uses, **plus** a `\|preferred_term` that nested spelling has no channel for. | Supported both directions. The `\|preferred_term` suffix landed with REQ-140 Phase C3, because the corpus writes it at `dv_text/_language\|preferred_term`; **this narrows the `\|raw` boundary** for a standalone CODE_PHRASE, and the asymmetry with the nested form is deliberate — a `defining_code` carrying a `preferred_term` still rides `\|raw`, since `\|code`+`\|value`+`\|terminology` has nowhere to put it. The **all-zero** value writes nothing (the field is non-pointer at the ENTRY leaves, so "unset" and "zero" coincide and an unconditional emit would put blank leaves on every `ctx/`-decoded composition); a decorated `TERMINOLOGY_ID` rides `\|raw`, and it is the only shape that still does. A **partly-populated** value — an empty `code_string` beside a non-empty `TERMINOLOGY_ID` or a `preferred_term` — also rides `\|raw`: the empty-code skip would otherwise drop it silently, so it is deliberately not treated as captured (PR #86 review round 3). At the REQ-140 *member* positions the field is a **pointer**, so an empty code there is a typed error instead (§ DataValue-member families). | landed (PROBE-086 ratchet; `\|preferred_term` REQ-140 Phase C3) |
| ENTRY `subject` (PARTY_PROXY) | **Landed 2026-08-05** (REQ-053 amendment, on REQ-140's party grammar). Both directions, byte-exact: PARTY_SELF is spelled by the **absence** of every party key — which is what keeps the `WithTemplate` PARTY_SELF completion byte-identical on re-encode — PARTY_IDENTIFIED emits `\|id` / `\|id_scheme` / `\|id_namespace` / `\|name` plus the nested `_identifier:N`, and PARTY_RELATED adds `/relationship`. Decode siphons the whole leaf as one party group before the `_` router, because those three key shapes address one RM value and the concrete subtype is only known once all three are in hand. `rmpath` resolves `subject` on the five ENTRY subtypes (REQ-121) and the `TestInContextLeavesResolveViaRmpath` exemptions are gone. | landed (REQ-140 Phase C2, 2026-08-05) |
| `STRING` leaf (ACTIVITY `action_archetype_id`) | Supported both directions: a bare JSON string at the leaf's key, the RM `String` as written (the corpus writes `…/current_activity/action_archetype_id: "/openEHR-EHR-CLUSTER.conformance_action.v0/"`). Any suffix there, `\|raw` included, is outside the leaf's suffix set: unmatched content (REQ-170), ignored by default and refused with `ErrUnknownPath` under `WithStrict`. A value that is not a JSON string does not fit the RM `String` and is refused in every mode with `ErrUnsupportedDatatype` naming the key (REQ-053); a null one is absent. An empty string is refused in every mode, with a plain wrapped error and no gap sentinel: it fits the `String`, but the payload breaks ACTIVITY's `Action_archetype_id_valid` invariant, which is a defect in the body rather than a datatype the codec declines to model, and encode writes nothing for one. `rmpath` resolves the attribute to the String itself. **Fail-closed elsewhere:** the Web Template builder makes this one STRING leaf, so a STRING leaf on an attribute `rmpath` does not resolve to an RM String (from a Web Template built elsewhere) is `ErrUnsupportedDatatype` whenever its owner is in the composition, because whether it holds a value cannot be told; with no owner it is skipped. It was the last non-`DV_` leaf type encode skipped; with it gone, a populated value at a leaf type the codec does not map is refused, not skipped. | landed (REQ-053 *Leaf datatypes* STRING row) |

## Deviations

- **`LOCATABLE.name` on decode** — the FLAT/STRUCTURED formats carry no node's name but the
  composition's own, and the Web Template collapses the HISTORY / ITEM_STRUCTURE wrappers, so
  decode cannot name every node from the WT alone. Passing
  [`WithTemplate(compiled)`](simplified.go) repopulates the mandatory `name` on every
  reconstructed node below the root from the archetype terminology (keyed by the compiled
  aqlPath): the term the node's own archetype, its nearest enclosing archetype root, defines for
  its node id, so a node whose archetype does not define it stays unnamed even where an enclosing
  archetype defines the same code; without it, those nodes are unnamed and the round-trip is merely
  **format-idempotent**. Their names never leak into FLAT, so idempotence is preserved either
  way. **A coded node name:** where the template constrains a node's name as a `DV_CODED_TEXT`
  (one child, or alternatives that agree) whose `defining_code` it constrains through one
  `C_CODE_PHRASE`, or one `C_CODE_REFERENCE` read as its code phrase, or leaves unconstrained,
  decode gives the node, in place of the `DV_TEXT` one, the coded name the generator writes there
  under `ExampleFill`. Its code is the phrase's first listed code, else the placeholder `at0000`
  in the terminology the phrase, or the reference set's `terminology:` URI, names, else in
  `local`. A `defining_code` with no attribute, no child, or one child that constrains nothing
  gives the placeholder `at0000` in `local`, as the generator writes it. Its text is the code's
  term text where the `C_STRING` on the name's value admits it, the first alternative the
  template allows there, which the generator judges the text by: a `local` code's archetype term, an
  external code's term under `<terminology>::<code>` or the bare code, or an `openehr` code's
  rubric where every terminology group that holds the code gives the same one; the placeholder
  names no term. Where that `C_STRING` rejects the term text of a code outside `openehr`, the
  first listed code whose term text it admits takes its place, with that text. Otherwise the
  name keeps the text the generator writes under that `C_STRING`, or `example` where there is
  none. Reused siblings that share a bare path and disagree on the coded name leave the bare
  path with none, as they do with a pinned name; decode reads each node's own under its
  compiled path, every pinned name kept (§ Archetype-reuse siblings). Before 2026-11-17
  (issue 453) decode gave a coded name only where the template determined its code and text, so
  a name the template leaves open came back as `DV_TEXT`: the `Referral Request.v1` annotation's,
  whose code comes from an external reference set, and the `Vital signs monitoring` pulse
  interpretation's, which lists two local codes and pins no text.
  **Registered format limit:** FLAT has no key for a node's name below the root, so a coded name
  whose alternatives disagree, or whose `defining_code` has alternatives or constrains the code
  other than through a code phrase, comes back as `DV_TEXT`, which the template refuses when the
  round trip is validated: decode does not choose among the alternatives, nor read a code from
  the attributes of a `CODE_PHRASE` node. No corpus template writes one. **The
  composition's own name** travels as `<root>/_name` (REQ-140, since 2026-10-15), in both modes: decode sets the COMPOSITION's `name` from it, in the DV_TEXT leaf grammar
  (`\|formatting` beside a bare name, a coded name in the `\|code` + `\|value` +
  `\|terminology` substitution form, a name the suffixes cannot carry as `_name\|raw`), and a
  body without it names the composition after the Web Template root, or after the template id
  where the root has no name. `WithTemplate` never replaces a decoded `_name`. Encode writes
  `<root>/_name` unless the name is a plain DV_TEXT, one that is no coded text and sets
  nothing but its value, whose value is that root name, so a composition named after its
  template writes no extra key and every other name round-trips. `_name` at any other node is
  unmatched content (REQ-170). Until then decode reported a renamed composition's
  `<root>/_name` as unmatched and named the composition after the template, and encode wrote
  no name at all (the PROBE-105 census recorded it for `consult_record` and `ehrn_abdm`).

- **An ordinal's terminology, value and text on `WithTemplate` decode.** A `DV_ORDINAL` leaf,
  and each bound of a `DV_INTERVAL<DV_ORDINAL>` leaf, carries `\|code`, `\|value` and
  `\|ordinal`, and its symbol's terminology only where the body gives `\|terminology`, which
  another CDR writes and the reference reads (issue 456; decode reads it since 2026-11-16, and
  reported it as unmatched content before). Without one the reference rebuilds the symbol in
  `local` whatever the template says (its
  `DvOrdinalRMUnmarshaller`); decode without the template does the same. With `WithTemplate`,
  the symbol takes the terminology of the template's `C_DV_ORDINAL` pair with its code and
  ordinal value, where the pairs at its path agree on one, so a template whose ordinals are coded
  outside `local` decodes to the value it lists rather than one its validation refuses as
  `primitive_not_in_list`. A `\|terminology` the body gives is kept as written, and refused with
  `ErrTemplateConstraint`, naming its key, where those pairs give the code and value another:
  the template contradicts it. A leaf or a bound that carries `\|code` and leaves out `\|ordinal` or
  `\|value`, which ITS-REST 1.1.0 *Simplified Formats* § DV_ORDINAL allows "if symbol is
  defined in template", takes them from the same pairs (since 2026-11-10): the ordinal value where the pairs at its
  path give its code exactly one, and the code's term text in the pair's terminology, read as for
  a coded name. Pairs that give the code two values give it neither, and pairs that give it two
  texts give it no text. What they do not give stays a missing required suffix, refused naming
  the key of the leaf or the bound, except for a code the pairs there do not hold, a value the
  template refuses (`ErrTemplateConstraint`) unless an alternative there is a `DV_ORDINAL` no
  `C_DV_ORDINAL` constrains or one that lists no pair; pairs that hold the code only in another
  terminology than the body's `\|terminology` complete nothing. A
  `\|raw` ordinal keeps its own terminology, encode still writes a
  non-local ordinal as `\|raw`, since it cannot know the decode will have the template, and a
  `DV_SCALE` symbol takes its `\|terminology` and is otherwise `local`: the compiled template
  holds no pairs for it. **Round-trip
  limit:** encode writes a `local` ordinal in the suffix form, so a `local` symbol where the
  template's pair for that code and value names another terminology, a value the template
  refuses, comes back in the template's terminology. No corpus template codes an ordinal outside
  `local`; `TestREQ053WithTemplateOrdinalTerminology` and
  `TestREQ053WithTemplateOrdinalIntervalTerminology` pin it, and `template_completion_test.go`
  the completed value and text.

- **A coded text's terminology and text on `WithTemplate` decode.** ITS-REST 1.1.0 *Simplified
  Formats* § DV_CODED_TEXT requires `\|value` and `\|terminology` "only for external
  terminologies", and the Web Template leaves a local list's `local` terminology out
  (`webtemplate/deviations.md` § Input-level), so a client may send `\|code` alone. With
  `WithTemplate`, a `DV_CODED_TEXT` leaf, the `\|code` substitution at a `DV_TEXT` leaf included,
  that carries no `\|terminology` takes the terminology its `defining_code` constraint names
  (`local` for a local code list, an external terminology id with no code list), where the
  alternatives at its path agree on one. A reference set (`C_CODE_REFERENCE`) whose code phrase
  names no terminology names the one its `terminology:` URI names:
  `terminology:<name>[/<version>]`, with any query or fragment, names `<name>`, or
  `<name>(<version>)` where it gives a version, the `TERMINOLOGY_ID` form, so `test_all_types`'
  `terminology:SNOMED-CT` gives `SNOMED-CT`. The openEHR specifications do not say which
  terminology id such a URI names: this reading is the SDK's. A terminology the code phrase names is kept, whatever the URI says. One that carries no `\|value` takes its
  code's term text, read as for a coded node name, where that constraint lists the code and the
  coded text is in its terminology. A value or terminology the body gives is kept as written,
  for validation to judge. **Still refused**, as a missing required suffix naming the key: a
  `\|terminology` the template does not determine (a reference set whose URI is of another
  scheme or names no terminology, a `DV_TEXT` node, alternatives that disagree), except at an
  ISM transition's current state, transition or careflow step, which take `openehr`,
  `openehr` and `local` (§ Fail-loud posture), and a `\|value` it does not determine (a
  constraint that lists no code, an alternative that lists none, alternatives that disagree, a
  listed code with no text). A
  `\|value` left out where the constraint lists codes and not the body's code in the body's
  terminology is a value the template refuses (`ErrTemplateConstraint`), naming the key. Until 2026-11-10 `\|code` alone was
  refused for want of `\|value`, and a coded text without `\|terminology` decoded with an empty
  terminology that validation then refused as `required`. Without the template decode is
  unchanged: a coded text needs `\|code` and `\|value` and takes no terminology it does not
  carry. No corpus body moves (PROBE-086, PROBE-105); `template_completion_test.go` pins it.

- **`archetype_details` is rebuilt on decode, not carried.** FLAT has no key for it, because
  the Web Template already holds the archetype id of every archetype root and the template id.
  Decode gives every node the Web Template identifies by an archetype id an `ARCHETYPED` whose
  `archetype_id` is that id and whose `rm_version` is `rm.Release`, and adds the
  Web Template's `templateId` as `template_id` on the COMPOSITION root only. The Web Template
  identifies a node by its node id or, for a structural wrapper it folds away (an archetyped
  `ITEM_TREE` under an `ACTIVITY` description, for instance), by the predicate its children's
  paths carry for the wrapper. Neither value
  needs `WithTemplate`, so both decode modes do it. The placement matches the reference
  (observed on EHRbase 2.36.0 with openEHR SDK 2.35.0, 2026-10-01). The `rm_version` value
  does not: the reference writes a fixed `1.0.4`, and the SDK writes the RM release it is
  generated from. Encode writes nothing for `archetype_details`, so a round trip rebuilds it:
  an `archetype_id` that differs from its node id takes the node id, any other `rm_version`
  becomes `rm.Release`, and a `template_id` below the root is dropped (`wire.md` § REQ-140,
  the second out-of-scope class).

- **RM-mandatory attributes not carried by FLAT — completed on `WithTemplate` decode.** The
  formats omit several RM-mandatory attributes that are neither clinical-data leaves nor names
  (`HISTORY.origin`, `EVENT.time`, `ENTRY.language`/`.encoding`/`.subject`,
  `EVENT_CONTEXT.setting`, `COMPOSITION.category`/`.composer`, `INTERVAL_EVENT.math_function`/
  `.width`). With `WithTemplate`, decode now completes them from `ctx/` defaults + RM
  conventions (`rminfo.RequiredAttributes` drives the walk), so the decoded composition
  **validates against the OPT** (verified over the vendored corpus by PROBE-076's conformance
  leg and `names_test.go`). These are **synthesised defaults**, not recovered data — the
  formats never carried them, so e.g. a `HISTORY.origin` takes the earliest time its own
  events carry, compared as instants, else the context `start_time`; an `EVENT.time` the
  body leaves out takes its HISTORY's origin; and `subject` becomes `PARTY_SELF`. Until
  2026-11-10 every `EVENT.time`/`HISTORY.origin` took the context `start_time`; the
  earliest event time now comes first, as the reference orders the two, and an explicit
  `<observation>/history_origin` comes before both (above). Since 2026-11-10
  `COMPOSITION.category`
  is the code the template's category constraint fixes (one `openehr` code, such as
  `431|persistent`), and `433|event` only where the template fixes none; until then every
  such decode wrote `433|event`, so a persistent template's composition failed validation.
  Since 2026-11-10 an ACTIVITY with no `action_archetype_id` takes the one the instance
  generator writes on its own template node, an unnamed one beside a twin that pins a
  name included (`TestREQ053ActivityTakesItsOwnNodesActionArchetypeID`): a value the first
  `C_STRING` there accepts, or the RM default `/.*/` where that `C_STRING` has neither a
  list nor a pattern or the node allows none. Decode still leaves it out where that
  `C_STRING` accepts no value the generator builds (pinned by
  `TestREQ053ActivityTakesNoActionArchetypeIDTheTemplateDoesNotSettle`). Until then decode
  left out every one, and the ACTIVITY failed validation.
  **Qualifier:** `EVENT.time` and `HISTORY.origin` have no source other than the event
  times the body gives, its start time (`ctx/time` or `<root>/context/start_time`) and,
  since 2026-11-10, `WithDefaultTime`; `ACTION.time` has its own `<action>/time` key, since
  2026-11-11, and the last two. The format gives a missing `ctx/time` the server's
  current time;
  decode reads no clock, so the caller passes one, and the body then decodes as if its
  `ctx/time` held it, except that on a persistent composition the default builds no
  `EVENT_CONTEXT`. Without any of them, a payload decodes successfully but does not
  validate when the template carries HISTORY/EVENT or ACTION nodes (pinned by `names_test.go`).
  **A required structure with no member is rebuilt too**
  (since 2026-10-26, issue 311). Where a rebuilt node lacks a single-valued attribute that
  the template's existence, or the RM, requires of it, and the template gives there one
  concrete `ITEM_STRUCTURE` it lets hold no member (or alternatives that agree on its
  subtype and node id), decode adds that structure as the generator writes it: subtype,
  node id and template name, no member, and its `items` (an `ITEM_TABLE`'s `rows`) present
  and empty where the template requires that list by its existence (since 2026-11-01,
  issue 341). Until then the `vital_signs` blood-pressure event
  `state` and observation `protocol`, and the event `data` of `sdk_crosscheck_structure.v1`
  and `cluster-slot.ehrbase.org.v0`, came back absent from a round trip of their skeletons,
  which then failed `ValidateComposition` with `required`. It is a **synthesised empty structure**, not recovered data: FLAT has no key
  for a structure with no member, so decode cannot tell a body whose composition held one
  from a body that left it out. Decode builds no parent node, member or value for it,
  nothing for a slot or an archetype root, nothing where the template nodes sharing the
  parent's path disagree on it, and nothing where the template asks the structure for a
  member (the body then lacks data, and `required` is the right report).
  A structure with no member that nothing requires is still dropped. Pinned by
  `TestREQ053WithTemplateRebuildsEmptyRequiredStructure`,
  `TestREQ053WithTemplateRebuildsRequiredEmptyList` and
  `TestREQ053EmptyStructureRebuildRules`.
  **Registered format limit:** an `ITEM_SINGLE` always holds a member, its RM-mandatory
  `item`, so decode rebuilds none. Where the template leaves that `item` unconstrained, the
  Web Template has no node for it, and FLAT and STRUCTURED have no key for the `ELEMENT`
  the generator writes there. The round trip then loses the `ITEM_SINGLE` and reports
  `required` at the attribute that held it. The corpus instance is
  `clinical_content_validation`, whose EVALUATION `validation_evaliation_test.v0`
  constrains its `data` as an `ITEM_SINGLE` and nothing below it.
  Without `WithTemplate`, decode omits names,
  defaults and empty structures entirely (format-idempotent only). **One completion is
  visible on re-encode** (since
  2026-08-05, the amended REQ-053): the synthesised `EVENT_CONTEXT.setting` default
  (`238 other care`) re-encodes as `ctx/setting\|code` + `\|value` like any populated
  setting, so a `WithTemplate` decode of a body that carried no setting re-encodes with
  exactly those two keys gained — a *faithful* encoding of the completed composition, not
  drift; an OPT-free decode synthesises nothing and stays byte-identical (both pinned by
  `TestSettingWithTemplateDefaultRoundTrip`). The ACTIVITY `action_archetype_id` default
  (since 2026-11-10) is visible too: encode writes the in-context leaf, so a body that left
  it out re-encodes with `…/action_archetype_id` gained. So are the times a body left out:
  a completed `EVENT.time` re-encodes at its event's `…/time` key, and a `WithDefaultTime`
  start time as `ctx/time`, except on a persistent composition, where the default builds no
  context to carry it. The other completions stay invisible on
  re-encode: the names it gives the nodes below the root never leak into FLAT, and
  origin/encoding have no emitted
  surface. `subject` acquired one on 2026-08-05 (Phase C2) and stays invisible anyway,
  because the completion's default is a `PARTY_SELF` and the party grammar spells
  PARTY_SELF by the **absence** of every party key — the symmetry
  `TestSubjectLeafPartySelfEmitsNothing` pins. (The former deviation here —
  "`EVENT_CONTEXT.setting` is dropped on encode",
  once the one in-context attribute this codec lost outright, and the PROBE-086 census's
  one documented waiver — was closed by that same amendment: encode emits the pair, decode
  accepts either spelling, and the real path `…/context/setting` stays deliberately
  unresolvable in `rmpath` so the value cannot double-spell.)

- **Empty repeat instances are not representable in FLAT** — an instance of a repeatable
  node whose subtree contributes no FLAT keys (all leaves below it absent) is omitted on
  encode and does **not** consume an `:index`; later instances close ranks. Stamping the
  index by RM list position instead would emit a sparse sequence (`:0`,`:2`) that the
  decoder rejects as phantom gap-fill, breaking `MarshalFlat → UnmarshalFlat` on a valid
  composition. Consequence: a composition with such an empty instance round-trips
  **minus that instance**, because the format simply has no spelling for "an instance
  with no values". The fourth of the four narrowings listed at the top of this file;
  the other three are the folded structural wrappers, `archetype_details` and an ACTION
  transition's `transition` and `reason`. A required single-valued structure with no
  member is no repeat instance: a `WithTemplate` decode rebuilds it (the entry above),
  while an empty repeat instance stays lost in both decode modes.

- **`ITEM_TREE` vs `ITEM_LIST` on OPT-free decode** — the Web Template collapses
  `ITEM_STRUCTURE` nodes, so FLAT and STRUCTURED carry no structure's concrete subtype.
  With `WithTemplate`, decode takes it from the compiled template: the node at that path
  (the compiled-path convention the names use, predicate only on container attributes)
  names it, and decode builds that type where it is an `ITEM_STRUCTURE` declaring the
  attribute the path goes on through (since 2026-10-26, issue 311: BMI's `protocol`,
  `Episode.v2`'s ADMIN_ENTRY `data` and the `vital_signs` blood-pressure event `data` are
  `ITEM_LIST`s that decoded as `ITEM_TREE` and failed `ValidateComposition` with
  `rm_type_mismatch`). Where the template gives no single answer (no node there, or
  alternatives that disagree), and in every **OPT-free** decode, the subtype is inferred
  from the child aqlPath attribute: `item` → `ITEM_SINGLE`, `rows` → `ITEM_TABLE`,
  `items` → `ITEM_TREE`. `ITEM_TREE` and `ITEM_LIST` both use `items` and are
  indistinguishable from the path alone, so `items` defaults to `ITEM_TREE`. This is
  round-trip-preserving (the leaf values and their paths are identical); it can differ
  from an upstream canonical that used `ITEM_LIST`. Pinned by
  `TestREQ053WithTemplateRoundTripValidatesBMI` and `TestREQ053OPTFreeDecodeKeepsTheInference`.

- **Distinct sibling nodes are placed in template order on decode** — FLAT orders only the
  instances of one node, by their `:index`; nothing in the format orders two distinct
  nodes under one list attribute (the ELEMENTs of one `ITEM_LIST`, the entries of a
  `SECTION`, the events of a `HISTORY`), and a STRUCTURED body is converted to that same
  FLAT map. Decode therefore places the members of each list in the Web Template's node
  order, which follows the template, and keeps the `:index` order among the instances of
  one node. In both decode modes, since the Web Template is always present, and whichever
  key reaches a node first: an ordinary leaf, a composite leaf (party, `DV_INTERVAL`) or
  an underscore attribute (`<entry>/_uid` alone). A member no Web Template node accounts
  for goes after the rest, in the order it was placed. A composition whose distinct
  siblings were in another order comes back in template order; one written in template
  order, as `instance.Generate` writes, comes back as written. Until 2026-10-26 decode
  appended them in sorted FLAT-key order (BMI's protocol: written `at0006`, `at0010`,
  `at0011`, decoded `at0011`, `at0010`, `at0006`). Pinned by
  `TestREQ053DecodePlacesMembersInTemplateOrder`.

- **A duplicate sibling's earlier spelling is read on decode** — the Web Template gives the
  second and later of siblings that share an `id` the format's `<id>_1`, `<id>_2`, where the
  reference writes `<id>2`, `<id>3` ([webtemplate deviations](../../template/webtemplate/deviations.md)
  § Duplicate sibling ids), and so did this SDK until 2026-11-11. Encode writes `<id>_1` alone.
  Decode, FLAT and STRUCTURED, reads both, so a body the reference or an earlier release wrote
  still decodes (the `test_all_types2`, `test_all_types3` and `time2` keys of the
  `test_all_types` corpus, the FLAT conformance corpus's `conformance_action/dv_text2`, and
  `transition2`, this SDK's earlier id of that ACTION's second per-step transition node). A
  segment `<id><M>`, M from 2 with no leading zero, reads as `<id>_<M-1>` where its parent
  has no child of that `id` of its own and has both `<id>` and `<id>_<M-1>`; an `id` that
  splits more than one way (`x12`) reads with the shortest `<id>`. The rename is one pass over the FLAT map before any
  key is read, after the bare-`|` fold, and the STRUCTURED member judge reads the same
  spelling. Both spellings of one key in one body are two spellings of one field (REQ-170):
  equal values, or one `null`, read once, and values that disagree are refused with
  `ErrUnknownPath` naming both keys. An unmatched key is reported as written, and a refusal
  names a key the body wrote as written, one of `x|` as `x`; only a path that is no key the
  body wrote, or a lone `id`, keeps the Web Template's `id` of a node spelled both ways, judged
  at the path's instance where the body writes below it. **Where it
  misreads:** the reference numbers a duplicate by its place among the siblings of its `id`,
  with no check that the number is free, while the builder takes the next free `<id>_N`.
  Beside a sibling whose own `id` is `<id>_1` ("Blood Pressure 1"), the reference's
  `blood_pressure2` is the builder's `blood_pressure_2`, and decode reads it as
  `blood_pressure_1`. No reference Web Template golden has such siblings. Pinned by
  `TestREQ053DuplicateSibling*`, `TestREQ053EarlierSpelledSibling`,
  `TestREQ053RefusalNamesDuplicateSiblingAsWritten` and `TestREQ053RespellRefusal`.

## Implementation notes (not deviations, but worth recording)

- **Integer precision** — FLAT/STRUCTURED JSON is decoded with `json.Number`
  (`UseNumber`), so a `DV_COUNT` magnitude above 2^53 is preserved exactly through
  decode and through OPT-free interconversion rather than being rounded via `float64`.
- **Zero-valued mandatory in-context attributes emit empty leaves** — an in-context RM
  attribute that is RM-**mandatory** and value-typed (a non-pointer struct, e.g.
  `COMPOSITION.category`) always resolves, so a composition that left it at its zero value
  emits the leaf with an empty value rather than omitting it: the encoder cannot tell "unset"
  from "set to the zero value" for a non-pointer field. Only reachable with RM-invalid input — a
  valid composition populates it, and a `WithTemplate` decode synthesises it (§ Deviations,
  RM-mandatory attributes). A DV_DATE_TIME, DV_DATE, DV_TIME, DV_DURATION, DV_URI or
  DV_EHR_URI is the exception since 2026-11-10: one whose value is the empty string and that
  carries nothing else writes no key at any Web Template leaf, so an `EVENT.time` or an
  `INTERVAL_EVENT.width` left at its zero value, which a template-free decode of a body with no
  event time or width gives, re-encodes without the `…/time: ""` or `…/width: ""` key the body
  never carried, and an ELEMENT value spelled `""` at such a leaf is absent from the output. One
  carrying a decoration, such as a `\|magnitude_status`, keeps its `""` key, since decode
  refuses a decoration with no value, and an interval bound keeps its refusal of an empty value.
  Decode reads a lone `""` at such a leaf, one beside no other suffix and no `_`-attribute key
  of its value, as absent, as it reads a `null`, so a decode, encode and decode keeps the
  composition. A `""` at `ctx/time` is absent the same way as one at `<root>/context/start_time`,
  the other spelling of that DV_DATE_TIME, so either beside the other is no second spelling of the
  time; every other `ctx/` field keeps its reading of `""`. The reference refuses an empty
  date-time: its `DvDateTimeRMUnmarshaller` passes `""` to
  `OpenEHRDateTimeParseUtils.parseDateTime`, which fails. Reading it as absent is the SDK's,
  more lenient.

- **`:index` strictness** — a FLAT `:index` must be canonically spelled (`0`, `1`, …;
  negative, `+`, or zero-padded spellings are rejected — they would collide with other
  keys), must not be sparse (a gap would fabricate a phantom empty instance), and is capped
  at `maxRepeatIndex` (see `flat_decode.go`) with a total decoded-node budget on top, so a
  hostile key cannot force an unbounded allocation. Violations are `ErrUnknownPath`.

- **OPT-free `FlatToStructured` → `StructuredToFlat` normalises `:index`** — STRUCTURED is
  arrays-always (spec), and interconversion has no OPT, so the back-conversion cannot tell
  a single-cardinality leaf (no `:index` in FLAT) from a one-element repeatable (`:0`); it
  emits `:0` on both. The result is valid-but-verbose FLAT that decodes to the same
  composition (the redundant `:0` on a max=1 node is ignored on decode), so interconversion
  is **semantics-preserving, not byte-identical**. PROBE-076 asserts the semantic form
  (decode + re-encode equals the original FLAT). Since REQ-140 the normalisation reaches a
  *sub-path* segment inside an underscore family too (`_normal_range/lower` → `…/lower:0`),
  which decode folds back the same way; `:1` or higher there is refused, since no attribute
  of a DataValue is a list at that position.

- **Interval boundary flags are asymmetric** (REQ-140) — each of the four DV_INTERVAL
  Booleans is written only where it differs from its bounded-side default, and decode reads
  an absent one back by side.
  BASE `Interval` declares all four mandatory (`1..1`); the Simplified Formats specification
  gives each a default (`false` for `\|*_unbounded`, `true` for `\|*_included`), and the
  reference omits each one's default. `\|lower_unbounded` / `\|upper_unbounded` are omitted when `false`, and
  only `true` is emitted. Absent, they follow the side's bound (wire.md § REQ-169, amended
  2026-10-13): `false` beside a bound, `true` where the side's bound keys are absent or all
  null, so an interval that spells only an upper bound is open below. A side marked
  `\|*_unbounded: false` with no bound names a closed end with no value: decode refuses it with
  `ErrUnsupportedDatatype` where the RM holds the bound by value (the `_normal_range` of a
  DV_COUNT, DV_QUANTITY or DV_PROPORTION), and reads it as written, with no bound, where the RM
  holds it as an interface (every other `_normal_range`, every `_other_reference_ranges` range,
  a DV_INTERVAL leaf). `\|lower_included` / `\|upper_included`
  default by side. On a bounded side they are omitted when `true`, the **closed** endpoint:
  absent decodes as `true`, and only `false` is emitted. On an open side absent decodes as
  `false`, the only value BASE `Lower_included_valid` / `Upper_included_valid` permit there.
  An included open side, an explicit `\|*_included: true` beside `\|*_unbounded: true`,
  breaks that invariant, but a typed value can still be built from it, so decode reads it
  as written (wire.md § REQ-169) and RM validation reports it (clinical-modeling.md
  § REQ-112). Encode refuses, with a typed error, to write an interval side both unbounded
  and included into the interval keys (a `\|raw` fragment carries it as canonical JSON
  writes it), so the pair decodes but does not re-encode. An open end is spelled by its
  `\|*_unbounded: true` flag alone. Encode refuses a side not marked unbounded that has no
  bound to spell (written without either, it would read back as open), and a missing bound is
  never emitted as a zero-valued one. Consequences, deliberate: a redundant
  `\|lower_included: true` on a bounded side is **normalised away** on re-encode, and an
  absent `\|*_included` on an open side re-encodes as an explicit `false`. Each denotes the
  same RM value as the other spelling, so these are canonical-spelling normalisations like
  the `:0` one above, not a loss.
  The bounded-side defaults are the specification's, and the corpus agrees: `dv_count`
  omits both flags on a bounded interval, and `dv_quantity` spells both `false`. On a side
  with no bound, or an open one, the reading goes further than the specification's literal
  defaults (wire.md § REQ-169 *Where this goes further than FLAT*): an absent
  `\|*_unbounded` with no bound reads `true`, not `false`, and an absent `\|*_included` on
  an open side reads `false`, not `true`. Every open end in the corpus (`dv_ordinal`,
  `dv_quantity`, `interval_dv_quantity`) spells `\|*_included: false`, as the
  specification's examples do, and BASE `Lower_included_valid` / `Upper_included_valid` fix
  that default (wire.md § REQ-140).

## Conformance

**PROBE-076** (landed) exercises the codec over the vendored EHRbase `Test_dv_*` corpus
(OPT + canonical composition) — 25 pass, 0 skip. It asserts **round-trip idempotence**
(FLAT/STRUCTURED/interconversion) **and OPT-conformance**: when the source composition is
itself OPT-valid, a `WithTemplate` decode must also validate against the OPT. The conformance
leg catches dropped/mistyped leaves that idempotence alone (a symmetric omission) would miss.
Its **skeleton leg** builds the `instance.Required` and `instance.Medium` skeletons of every
COMPOSITION OPT in the corpus (80 templates, 160 pairs) and requires each to validate again
after a FLAT and a STRUCTURED round trip under `WithTemplate` and `WithStrict`, except two
named exclusions:

- the encode refusal of reused siblings no name tells apart (§ Archetype-reuse siblings
  below, residual);
- the `ITEM_SINGLE` whose item a template leaves unconstrained (§ RM-mandatory attributes not
  carried by FLAT, registered format limit).

Over the same templates, under `Medium` and `Large`, `coded_name_corpus_test.go` requires every
coded node name the skeleton writes to come back unchanged at its node (§ `LOCATABLE.name` on
decode, a coded node name).
PROBE-076 does **not** compare emitted FLAT/STRUCTURED against vendored upstream simplified
output — that comparison is **PROBE-086** (Implemented, Sandbox): its harness at
`testkit/conformance/webtemplate/` round-trips the corpus vendored at
`testkit/corpus/flat-conformance/` over the modelled subset, with the refusal
inventory in that package's `SKIPPED.md`.

**PROBE-089** (Implemented, Sandbox — `testkit/probes/serialize/probe_089_underscore_round_trip.go`)
is the per-family view of the REQ-140 grammar, where PROBE-086 is the aggregate one: eighteen
SDK-authored fixtures, one per grammar-table row and one per shape of the composer at its real path, each asserting a byte-exact whole-body
round-trip, an encode leg that takes the decoded composition out through **canonical JSON and
back** before re-encoding (so an underscore value the canonical form does not model cannot
survive), the deliberate refusals with the sentinel each boundary declares, and the STRUCTURED
vocabulary as array-valued members.

**A bare leaf value beside the same leaf's members: the `|value` STRUCTURED member — closed
2026-08-05 (REQ-140 Phase C3), respelled 2026-11-16 (issue 454), DV_MULTIMEDIA's `""` since
2026-12-02 (issue 532).** STRUCTURED gives one array
element per FLAT segment, and that element is *either* the leaf's bare value or an object
holding the segment's members — so a leaf spelled bare that also carries a `|suffix`
(`…/dv_text` + `|formatting`), an underscore family (`…/dv_count/_normal_range/lower`, C0's
`…/dv_count/_uid`) or a sub-path needs both at once, and `FlatToStructured` used to
**refuse**, loudly. Phase C3 forced a spelling, since a DV_MULTIMEDIA leaf always carries a
bare uri *and* RM-mandatory `|mediatype` / `|size`, and chose the `"|"` member, the
`"|"+suffix` convention with the empty suffix. No reference CDR reads it: the reference
implementation's template examples write `|value`, and another CDR writes `""`. Encode now
writes `|value`, the reference's spelling ([ADR 0014](../../../docs/adr/0014-webtemplate-reference-implementation-lock.md)),
except at a DV_MULTIMEDIA, whose uri it writes as `""`: the reference's STRUCTURED reader
refuses `|value` there (400 "Could not consume Parts"), and so does the other CDR (422), while
both read `""` and keep the uri. Encode tells a DV_MULTIMEDIA by its element's `|mediatype`,
a suffix no other datatype has. It keeps `"|"` in two places: beside a `|value` of the leaf's own, so two values never share
a member, and for a null bare value. Decode reads `|value`, `"|"` and `""` as the bare value
at every datatype that has one, and refuses two that disagree. OPT-free FLAT → STRUCTURED
keeps `"|"` for every bare value beside its leaf's members: without a template it cannot tell
whether the leaf's datatype has a bare value, and a `|value` where it has none changes what
the body means. A bare DV_QUANTITY beside a null `|normal_status`, refused in FLAT, would
come back as a `|value` a default decode sets aside, dropping the quantity, and a bare text
beside a coded text's `|code` as that coded text's `|value`. OPT-free STRUCTURED → FLAT writes
`"|"` and `""` as the bare key and `|value` as `x|value`, which the FLAT decode reads as the
bare value of every datatype that has one and as the own `|value` of DV_CODED_TEXT,
DV_ORDINAL and DV_SCALE. So both OPT-free round trips give a bare value back as written, and
every document encode writes comes back exactly, except a DV_MULTIMEDIA's `""`, which comes
back as `"|"`, the same value. A leaf carrying nothing but a bare value
stays a bare scalar. Pinned in `structured_bare_value_test.go` against the
`Test_dv_parsable_open_constraint` and `Test_dv_multimedia_open_constraint` corpus templates,
in `bare_value_internal_test.go` at every datatype with a bare value and beside every suffix,
and round-tripped both ways in `structured_test.go`
(`TestBareLeafBesideMembersThroughStructured`, `TestBareStructuredMemberIsThePipe`).
wire.md § REQ-053 states it normatively.

**DV_SCALE takes the DV_ORDINAL suffix set — CLOSED 2026-08-06 (PR #89 review).** DV_SCALE
is DV_ORDINAL with a Real `value`, and was the one `DV_*` with no `capturedKeys` and no
`allowedSuffixes` entry: it rode `|raw` on encode and its suffix form was *refused* on decode,
an unregistered gap rather than a decision. It now takes `|code` + `|value` + `|ordinal`,
`|ordinal` carrying the Real. **Not corpus-pinned:** no vendored body and no reference sample
spells a DV_SCALE, so this is this codec's choice within the format's conventions; reusing the
sibling's spelling for the sibling's attribute is the same move the party `|type` suffix makes.
Should a reference sample later spell it otherwise,
[ADR 0014](../../../docs/adr/0014-webtemplate-reference-implementation-lock.md) means the
reference wins. No census movement: DV_SCALE appears in no fixture.

**Interval bound vs `|*_unbounded`.** wire.md § REQ-140 now states the rule for both
directions: a bound standing beside its own `|*_unbounded: true` is a typed error on decode
and on encode. Encode can only report it where the instantiation distinguishes the bound from
absence — see `boundContradictsUnbounded`; a concrete `Interval[DVCount]` cannot, and that
limit is stated there.

**A null-flavoured instance of a *repeating* collapsed ELEMENT is not emitted — CLOSED
2026-08-06 (PR #89 review).** Encode resolved a leaf by its `…/value` path, so an ELEMENT
whose `value` is Void was invisible to that resolution: for a `Max == 1` leaf the owner walk
ran anyway and wrote the `_null_flavour` / `_null_reason` keys (REQ-140 Phase C1), but a
**repeating** leaf took its `:index` from the value-list enumeration, and an instance
contributing no value contributed no slot — so its null flavour had nowhere to go. The fix is
the one this entry predicted: `repeatingLeafOwners` / `emitRepeatingLeafOwners` enumerate the
**ELEMENT** list rather than the value list, so each instance keeps its own `:index` and its
own underscore attributes, and a mid-sequence null-flavour-only instance round-trips. The
same change closed a hard encode failure — the unindexed owner path matched every instance at
once (`ErrPathAmbiguous`) and failed the whole document. Pinned by
`TestMarshalFlatRepeatingElementNullFlavourOnlyInstance` and
`TestRepeatingNullFlavourOnlyInstanceRoundTrips`.

**Folded structural wrappers carry no underscore RM attributes.** The Web Template builder
drops the pure structural LOCATABLEs — `ITEM_TREE`, `ITEM_LIST`, `ITEM_TABLE`, `ITEM_SINGLE`,
`HISTORY`, and an event it lifts, of any event type, its HISTORY's only event at `max == 1`
(issue 452) — so none of them is a Web Template node and none has a FLAT key. § REQ-140 gives
`_uid`, `_link:N` and `_feeder_audit` to any LOCATABLE the template *models*, and these are
the ones it does not: a `uid` or a gateway-stamped `feeder_audit` sitting on one of them is
**dropped on encode**, with no error.

This is a drop rather than the typed refusal the grammar uses elsewhere, and the reason is
the reference's own spelling: FLAT has no key for a folded wrapper, so there is nothing to
emit and nothing for decode to read back. Refusing instead was measured — EHRbase mints a
`uid` on the `ITEM_TREE` of essentially every composition it writes, and **24 of the vendored
PROBE-076 bodies** carry one, so a refusal would make the reference implementation's own
output unencodable. The composer's `external_ref` and `identifiers` were dropped on the same
trade, for the same reason, until ADR 0015 gave them the composer's real path as a carrier.

Closing it needs a FLAT spelling for a folded wrapper — a reference-side change (ADR 0014:
the reference spelling wins), not a codec one. PROBE-086 cannot see the gap at all, because
its input is FLAT and a folded wrapper never appears there.

**Archetype-reuse siblings (REQ-111).** Template-level node names (REQ-111) made templates that reuse one archetype
among siblings *exportable*: distinct WebTemplate `id`s via the pinned template-level name,
and name-predicated `aqlPath`s. Siblings are the nodes under one parent that share an
attribute and a node id. The codec resolves each node by its *resolution path*: the
`aqlPath` with only the names that tell siblings apart (`reusedSiblings`,
`reused_siblings.go`).

- **Named siblings round-trip.** Where two or more siblings are spelled differently and each
  pins a name, a sibling stands for the instances carrying its name. Encode resolves it with
  that name predicate, and decode places a key through it into the instance of that name,
  creating it with the name when absent. Corona's four `SECTION.adhoc.v1` and a pair of
  `EVENT`s named *First event* and *Second event* round-trip this way
  (`flat_pinned_test.go`, `reused_siblings_test.go`).
- **One sibling may pin no name.** It stands for every instance whose name no other sibling
  pins, the binding
  [REQ-102](../../../docs/specifications/clinical-modeling.md#req-102--composition-validation)
  gives such an item. Encode leaves the others' instances out of its resolution, and decode
  keeps its keys out of them. A template name decode would give its instance is withheld
  where it equals a name a sibling pins.
- **Siblings on one single-valued attribute are never merged.** Two siblings that stand on
  one single-valued attribute, such as an OBSERVATION's `protocol`, cannot both be in a
  composition. Decode refuses a body with keys under both (`ErrUnknownPath`,
  "single-valued"), whichever key sorts first, and whether both pin a name or one pins none.
- **Each ACTION sibling's transition settles against its own node.** Reused ACTION siblings
  have ISM transition nodes whose paths differ by the siblings' names alone. Decode infers,
  completes or refuses a transition's careflow step against the node it placed the
  transition under, never a sibling's (`ism_transition_merged_test.go`). Until 2026-11-11
  the last sibling's node answered for all of them.
- **An instance no sibling claims is refused.** Where every sibling pins a name, an instance
  carrying none of them would be dropped without a word. Encode refuses the composition
  instead (`refuseUnclaimedItems`, wrapping `rmpath.ErrPathAmbiguous`), naming the path and
  not the name.
- **Other names stay out of resolution.** A name on a node alone at its bare path, such as
  every pinned node in `GECCO_Diagnose`, is removed. Resolving by it would drop an instance
  whose stored name differs from the modelled one, and `WithTemplate` decode repopulates the
  pinned name (`flat_pinned_test.go`).
- **Decode reads each sibling as its own.** It puts named siblings in template order. Under
  `WithTemplate` it takes each node's name, coded name and RM type from its compiled path,
  every name the template pins on the way kept, and falls back to the bare alias only where
  that path is not indexed. A node below a sibling, an empty structure decode rebuilds
  included, so takes the name its own template node pins, even where its namesake below the
  other sibling pins another.

**Residual: siblings no name tells apart.** Siblings spelled alike share one resolution path,
as the two unnamed OBSERVATIONs and the two ELEMENTs `at0002` of `sdk_crosscheck_siblings.v1`
do. Nothing in the composition says which instance is whose, so the codec stays
**fail-loud** there:

- **Encode** refuses data that resolves at such a node (`refuseReusedSibling`, wrapping
  `rmpath.ErrPathAmbiguous`), since one instance would be written under every sibling's
  FLAT id. A composition with no data there still encodes (`flat_pinned_test.go`).
- **Decode** refuses any key through such a node (`ErrUnknownPath`, "reused siblings"),
  since the siblings' instances would collapse onto one list slot.

Closing it needs a rule the template does not give, such as the validator's binding by room
and by trial
([REQ-102](../../../docs/specifications/clinical-modeling.md#req-102--composition-validation)
*Structural — binding items*).

The children of an ELEMENT with value types also share one path, the ELEMENT's `/value`, by
design: they are the value types of one single-valued attribute, not reused siblings, and a
body that reaches two of them is refused as two values of one ELEMENT (§ ELEMENT value types
row).
