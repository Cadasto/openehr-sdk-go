---
kind: analysis
issue: "#538"
---

# A sentinel for a FLAT or STRUCTURED value the template refuses

FLAT and STRUCTURED decode return `simplified.ErrUnsupportedDatatype` both for input the format refuses and for well-formed input the template refuses.
A caller that must answer the two differently, such as an ITS-REST server answering `400` or `422`, can only read the message.
This note proposes one new sentinel, `simplified.ErrTemplateConstraint`, drafted as an amendment of [wire.md § REQ-053](../specifications/wire.md#a-value-the-template-refuses).

## Findings

- **The status codes.** The pinned ITS-REST OpenAPI (`resources/its-rest/ehr-validation.openapi.yaml`) answers `400` to content that is "syntactically invalid", and `422` when content "could be converted to a resource, but there are semantic validation errors, such as the underlying template is ... not validating the supplied resource".
- **The `|other` rules.** The *Simplified Formats* specification (§ *Open Value-Sets and the `|other` Suffix*) has two separate rules: `|other` is mutually exclusive with `|code`, `|value` and `|terminology`, and a server rejects `|other` where the constraint is closed (`listOpen: false`).
  The first is a format rule; the second depends on the template.
- **Check order.** The decode runs the closed-value-set check before the mutual-exclusion check (`dvFromSuffixesWith`, `flat_decode.go`), so `|other` beside `|code` on a closed leaf reports the template rule, as the issue's third row shows.
- **Completion.** With `WithTemplate`, a coded value without `|value` (or an ordinal without `|value` or `|ordinal`) takes it from the template (*What the compiled template supplies*, fifth fact).
  Where the template has no text for the body's code, `completeCodedText` and `completeOrdinal` return "missing required |value".
  That message covers two cases the specification does not tell apart: the template lists codes and not this one, which is a template refusal, and the template lists no codes at all, which is a missing suffix.
- **Every decode refusal that depends on the template**, found by reading the functions that consult the Web Template or the compiled template:
  - `|other` on a closed leaf: Web Template `listOpen`, in every template-driven decode;
  - a coded text or ordinal with no `|value` (or `|ordinal`) whose code the template does not list: `WithTemplate` only;
  - a careflow step with no `|value` at the merging `ism_transition` node, coded with a code the node does not list: every template-driven decode, since the list comes from the Web Template;
  - an ordinal `|terminology` other than the one the template's pairs give its code and value (`settleOrdinalTerminology`): `WithTemplate` only;
  - a careflow step at an archetyped `ism_transition` node coded with another node's id (`settleIsmTransition`).
  
  The index bound (`maxRepeatIndex`) is a decode budget, not a template bound, and strict refusals of unmatched keys already have `ErrUnknownPath`; neither is in scope.
- **Precedent.** `ErrNotModelled` ([PR 435](https://github.com/Cadasto/openehr-sdk-go/pull/435), issue 428) is a sentinel type whose `Unwrap` returns `ErrUnknownPath`, specified by amending REQ-170 in place.
  The same shape keeps every existing `errors.Is(err, ErrUnsupportedDatatype)` check working.

## Options

1. **One sentinel wrapping `ErrUnsupportedDatatype`, format rule first (recommended).** This is the issue's proposal and needs no new type beyond a copy of the `notModelledError` pattern.
2. **A typed error with a kind field.** This would let a caller switch on every refusal class, but it adds a public type for one yes-or-no question.
3. **Leave template refusals to `validation.ValidateComposition`.** This is not possible: the decode has no value to build from `|other` on a closed leaf, or from a code it cannot complete.

## Recommendation

Option 1, as drafted in wire.md § REQ-053 *A value the template refuses*.
The sentinel applies to the five refusals above.
A missing `|value` stays a plain format refusal where the template lists no code at that position, or where its alternatives there disagree.
Where one leaf breaks a format rule and a template rule, the format rule is reported.
That covers `|other` beside `|code`, and a `|code` that is not a string, which the decode already refuses as a value that does not fit its attribute.
Which refusal comes first across different leaves stays unspecified, as the issue asks only for one key.

The delivery would also touch:

- the doc comments of `ErrUnsupportedDatatype` and the new sentinel, and `doc.go` § *Unmatched content*;
- `docs/examples.md`, which names `ErrNotModelled` for callers;
- the PROBE-086 census label set, if it classifies these refusals.

## Decisions

- **Encode (maintainer, 2026-12-04).** Encode refuses a `DV_TEXT` at a closed `DV_CODED_TEXT` leaf, and a leaf value of a type the Web Template does not give that leaf (`emitText`, `emitLeafValue` in `datatypes.go`), both with `ErrUnsupportedDatatype`.
  The sentinel stays decode only, as the issue names it, since it serves the ITS-REST `400`/`422` split of a received body: encode refusals stay plain `ErrUnsupportedDatatype`, and REQ-053 says so, with an acceptance item for the closed leaf.

## Other repositories

- **openEHR ITS-REST specifications:** none required.
  The *Simplified Formats* specification already separates the two `|other` rules but says nothing about which status code a server returns for each; a clarifying sentence there is optional.
- **A downstream ITS-REST server built on this SDK:** after upgrading, it can map `simplified.ErrTemplateConstraint` to `422` and the rest of `ErrUnsupportedDatatype` to `400`.
  It is not named here, as the repository's public documents do not name consuming projects.
