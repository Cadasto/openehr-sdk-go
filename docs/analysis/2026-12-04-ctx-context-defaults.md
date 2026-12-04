---
kind: analysis
issue: "#539"
---

# The remaining `ctx/` keys of the Simplified Formats context chapter

Issue [539](https://github.com/Cadasto/openehr-sdk-go/issues/539) asks the FLAT and STRUCTURED decode to read the `ctx/` keys the *Simplified Formats* context chapter defines and the codec does not read yet.
This note records what the chapter and the reference say, what the codec already has, and the choices the draft makes.
The draft amends [wire.md § REQ-053](../specifications/wire.md#req-053) *Composition-level metadata* in place and [ADR 0015](../adr/0015-flat-metadata-spelling.md) decision 6; it adds no requirement.

## Problem

Today decode reads nine `ctx/` fields (language, territory, composer name and self, time, setting, end time, location, a facility's name) and three participation fields ([wire.md § REQ-053](../specifications/wire.md#composition-level-metadata)).
Every other `ctx/` key is unmatched content ([§ REQ-170](../specifications/wire.md#req-170--unmatched-content-on-decode)): ignored by default, refused under `WithStrict`.
A body that fills its context the way the chapter shows, such as `"ctx/composer_id": "123"` beside `"ctx/id_namespace": "HOSPITAL-NS"`, therefore loses data by default and is refused under strict.

## Findings

Sources: ITS-REST Release 1.1.0, `docs/simplified_formats/master06-context_information.adoc` (unchanged between the `Release-1.1.0` tag and the local clone's head); the EHRbase `openEHR_SDK` at the commit `testkit/corpus/UPSTREAM_PINS.txt` pins (`e07110a2`), `serialisation/…/walker/defaultvalues/`; the pinned BMM `resources/bmm/openehr_rm_1.2.0.bmm.json`.

1. **Every key has a carrier already.** Each target is an RM attribute the codec reads at its own key: the composer's real path, `_participation:N` and its inlined identifiers, `_provider`, `_work_flow_id`, `_link:N`, `_health_care_facility`, the ACTION `time` and `ism_transition` leaves, ACTIVITY `timing`, INSTRUCTION `narrative`, `<observation>/history_origin`. None needs the issue's `ErrNotModelled` fallback.
2. **The reference reads each key as a default**, applied where the target is empty (`DefaultValues`, the `*ValueInserter` classes). `ctx/action_time` comes before `ctx/time`, and `ctx/history_origin` before it too.
3. **`ctx/id_scheme` and `ctx/id_namespace`** give the scheme and namespace of the references the `ctx/` keys build. The reference also writes them into references the body spells without them (provider, ENTRY and EVENT_CONTEXT participations, `work_flow_id`); its `addSchemeNamespace` fills a missing scheme from `ID_NAMESPACE`, not `ID_SCHEME`.
4. **The codec reads an absent `|id_scheme` as a HIER_OBJECT_ID and refuses `|id` without `|id_namespace`** (`rmattr_party.go`, `partyExternalRef`; [§ REQ-140](../specifications/wire.md#req-140--underscore-prefixed-rm-attributes)). A scheme default would change what a body reference is; a namespace default fills only what is refused today.
5. **`ctx/namespace`** appears once in the chapter, as the fallback for `ctx/work_flow_id|namespace`. The reference does not read it and uses `ctx/id_namespace` there.
6. **`ctx/link:N`**: the chapter says "the default for `LOCATABLE.links`". The reference appends the links to every LOCATABLE its walker visits, after any the body gives. The issue names the COMPOSITION's links.
7. **`ctx/activity_timing`** carries the value only; DV_PARSABLE `formalism` is mandatory (`Formalism_valid`). The reference writes `timing`, and also gives `timing` to any ACTIVITY timing the body spells without `|formalism` (`ActivityValueInserter`), which the codec refuses today (`requireSuffix`). The chapter's own RM-mapping examples (`master05-rm_mapping.adoc`, *INSTRUCTION* and *ACTIVITY*) write `timing|formalism: "timing"`. The SDK's generator writes `ISO8601` for ACTIVITY timing ([clinical-modeling.md § REQ-107](../specifications/clinical-modeling.md#req-107--template-driven-rm-instance-example-generator)). No OPT in the corpus constrains ACTIVITY timing.
8. **`ctx/participation_identifiers`** has a compact form, `issuer::assigner::id::type` items joined by `;`, and an expanded form, `ctx/participation_identifiers:N|issuer:M` and its siblings.
9. **`ctx/health_care_facility|id`** is in the chapter but not in the issue's table; the title asks for the remaining keys, so the draft reads it.
10. **Encode.** Each new key is a default a reader spreads over every target the body leaves empty, as [ADR 0015](../adr/0015-flat-metadata-spelling.md) decision 6 found for participations. Writing `ctx/id_scheme` would also turn every scheme-less reference into a GENERIC_ID on read-back. So the issue's "where the encode can write it back" holds for none of them.

## Options and recommendation

- **Read every key as the reference's default, where the body gives the target none** (recommended). Callers stop rewriting keys into real paths.
- **Refuse the keys with `ErrNotModelled`.** Simpler, but every key has a carrier, so the refusal would only move the caller's work.

The maintainer settled three points, asked as headless questions on this branch (2026-12-04):

- **Reference defaults (findings 3, 4).** `ctx/id_namespace` fills every party reference and `work_flow_id` the body gives without a namespace, refused today; `ctx/id_scheme` fills only the references `ctx/` keys build, so a body's HIER_OBJECT_ID stays one.
- **`ctx/link` (finding 6).** The COMPOSITION's links, where the body gives the root no `_link`, as the issue says; a recorded departure from the reference.
- **Timing formalism (finding 7).** `timing`, what the chapter's RM-mapping examples and the reference write, so a body round-trips the same against the reference. The reference's wider fill, `timing` for a body ACTIVITY timing spelled without `|formalism`, was not part of the question: that body stays refused.

`ctx/namespace` (finding 5) is read as the chapter says, the `work_flow_id` namespace ahead of `ctx/id_namespace`; the reference ignores it, so the deviation register records it.

## Delivery notes

- The package deviation register, `openehr/serialize/simplified/deviations.md`, in its row for the `ctx/` EVENT_CONTEXT optionals, lists these keys as deferred; delivery rewrites it (it is outside `docs/`).
- `REQ-053` moves to `implementation: partial` until delivery lands the keys.
- Tests: the issue's reproduction (`ehrbase_conformance_data_types_dv_coded_text.json` with the two keys, `WithStrict`) and the chapter's full example under strict.

## Other repositories

- **openehr-kb**: the EHRbase findings register could note that the reference's `addSchemeNamespace` fills a missing GENERIC_ID scheme from `ctx/id_namespace` rather than `ctx/id_scheme`, and that `ctx/link` lands on every LOCATABLE; to confirm against a running EHRbase first.
- **openEHR specifications-ITS-REST**: the context chapter names `ctx/namespace`, which the reference does not read, says `LOCATABLE.links` without saying which LOCATABLEs, and gives no formalism for `ctx/activity_timing`; candidates for a problem report.
