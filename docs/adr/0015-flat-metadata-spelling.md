---
kind: adr
id: ADR-0015
title: "FLAT composition metadata: `ctx/` for the respelled fields, real paths for what `ctx/` cannot carry"
status: accepted
date: 2026-08-03
---

# ADR 0015 — FLAT composition metadata: `ctx/` for the respelled fields, real paths for what `ctx/` cannot carry

- **Status:** Accepted, 2026-08-03 — maintainer decision.
- **Amended:** 2026-11-25: six respelled fields, not five; decision 5 gives the composer its real path, an exception to decision 2; decision 6 takes in the underscore spelling of the EVENT_CONTEXT optionals; 2026-12-02: decision 6 writes ctx/ where its default lands only on EVENT_CONTEXT, and reads ctx/ participations with the reference's fan-out; 2026-12-04: decision 6 also reads `ctx/participation_id`, `ctx/participation_identifiers` and `ctx/health_care_facility|id`, and decision 7 reads the context chapter's other `ctx/` keys, most of them as defaults, and writes none of them.
- **Amends:** [REQ-053](../specifications/wire.md#req-053) (*Composition-level metadata*, *The composer*), [REQ-140](../specifications/wire.md#req-140--underscore-prefixed-rm-attributes) (the composer leaves its out-of-scope classes), [REQ-170](../specifications/wire.md#req-170--unmatched-content-on-decode) (the `ctx/` keys no field carries). **Applies:** the round-trip comparison of [REQ-052](../specifications/wire.md#req-052), PROBE-086, PROBE-089, PROBE-105.
- **Related:** [ADR 0014](0014-webtemplate-reference-implementation-lock.md) pins the reference whose spellings this admits; the package deviation register is [`simplified/deviations.md`](../../openehr/serialize/simplified/deviations.md).

## Context

Composition-level metadata has two spellings in circulation, carrying the same information on different surfaces.
The ITS-REST *Simplified Formats* specification puts it under the `ctx/` prefix; the reference implementation writes it at the real paths under the template root (`<root>/language|code`, `<root>/composer|name`, `<root>/context/start_time`).
Both are in the wild, and a codec that refuses one blocks adoption, while one that lets a real path through ordinary leaf placement bypasses the check that two spellings agree.

Two families do not fit a one-to-one respelling:

- **The composer.** `ctx/composer_name` carries a name and `ctx/composer_self` the fact that the composer is the subject, and nothing else.
  A composer's `identifiers` and a PARTY_RELATED composer's `relationship` have no `ctx/` carrier, and its `external_ref` only an id, `ctx/composer_id` (decision 7); no `ctx/` form is written.
  The reference and the *Simplified Formats* example write them at the composer's real path, `<root>/composer|id`, `|id_scheme`, `|id_namespace`, beside `<root>/composer|name`.
- **The EVENT_CONTEXT optionals** (`health_care_facility`, `participations`, `end_time`, `location`).
  The *Simplified Formats* specification lists `ctx/` forms for them with a partial suffix vocabulary (the facility's `|name` and `|id`, the participation identifiers' parts); the reference writes `<root>/context/_health_care_facility`, `_participation:N`, `_end_time` and `_location`, the underscore grammar of [REQ-140](../specifications/wire.md#req-140--underscore-prefixed-rm-attributes).
  The reference also reads `ctx/end_time`, `ctx/location`, `ctx/health_care_facility|name` and `ctx/participation_*` as request defaults, each applied only where its field is empty, and applies the participations to every ENTRY without `other_participations` as well.
  Measured on 2026-12-01, EHRbase refuses the underscore keys on a template that does not constrain EVENT_CONTEXT, and both EHRbase and FerroEHR keep the `ctx/` forms.

The carrier chosen for each field fixes what decode accepts and encode writes, so it fixes the FLAT a caller stores, and cannot be taken back without breaking stored FLAT on one side.

## Decision

**Respelled fields: read both spellings, write `ctx/`. The composer, and the EVENT_CONTEXT optionals `ctx/` cannot carry, ride their real paths.**

1. **Decode accepts either spelling** of language, territory, composer name, composer self, time, setting, end time and location: the `ctx/` short form or the reference's real path.
   A real path is normalised onto its `ctx/` field before any Web Template resolution, so the rest of decode sees one vocabulary; one alias table holds the respellings, so adding one is a reviewed edit.
2. **Encode writes the fields of decision 1 in their `ctx/` form only,** except a composer that the `ctx/` forms cannot carry whole (decision 5).
3. **A `|terminology` witness is checked, then discarded.**
   The `ctx/` form carries only the code and implies its terminology, so a real path carrying another terminology is refused, not rewritten.
4. **Two spellings that disagree are an error, not a precedence rule.**
   They are refused, naming both: silently preferring either would corrupt composition metadata.
5. **The composer's real path carries the whole composer.**
   Decode reads it, in the party grammar of [REQ-140](../specifications/wire.md#req-140--underscore-prefixed-rm-attributes), beside the `ctx/` forms, `ctx/composer_id` among them (decision 7), and a field given in both spellings must agree.
   Encode writes a composer that one `ctx/` form carries whole in that form, and any other composer whole at its real path with no `ctx/` composer key, so one body spells its composer one way.
6. **The EVENT_CONTEXT optionals ride `ctx/` where its default lands on EVENT_CONTEXT alone,** and the underscore grammar under the real `context` segment otherwise.
   Encode writes `ctx/end_time`, `ctx/location`, and `ctx/health_care_facility|name` for a facility that is a name alone.
   It writes any other facility, and every participation, in the underscore grammar: a `ctx/` participation also fills every ENTRY in the reference, which adds data.
   Decode reads both spellings of each, and a `ctx/` facility name beside the underscore facility must be its name, which is then kept whole.
   Decode reads `ctx/participation_name`, `_function` and `_mode` as the reference does, as defaults that fill the EVENT_CONTEXT's participations and each ENTRY's `other_participations` where the body leaves them empty.
   Decode reads `ctx/participation_id` and `ctx/participation_identifiers` the same way, as defaults.
   It reads `ctx/health_care_facility|id` as it reads the facility's `ctx/` name: beside the underscore facility, it must be that facility's reference id.
7. **The context chapter's other `ctx/` keys are read on decode and never written.**
   A key with one target is one more spelling of it: `ctx/composer_id` must agree with the composer's real-path `|id`.
   A key with many targets is a default that fills only what the body leaves empty: `ctx/id_scheme` and `ctx/id_namespace`, and the keys for each ENTRY, ACTION, ACTIVITY, INSTRUCTION, the OBSERVATION's histories and the COMPOSITION's links.
   An id a `ctx/` key gives is always a GENERIC_ID, in the scheme `ctx/work_flow_id|id_scheme` gives for the work flow id, else `ctx/id_scheme`, else `ctx/id_namespace`, as the reference has it.
   `ctx/id_namespace` also fills the namespace a real-path reference leaves out; `ctx/id_scheme` qualifies only the references `ctx/` keys build.
   Encode writes each value at its own key: a default reaches every target the body leaves empty, and `ctx/id_scheme` and `ctx/id_namespace` qualify every reference a `ctx/` key builds.
   Every `ctx/` key the chapter does not define stays unmatched content ([REQ-170](../specifications/wire.md#req-170--unmatched-content-on-decode)).

The mechanics are [wire.md § REQ-053](../specifications/wire.md#req-053) *Composition-level metadata*, *The composer*, *Reference defaults* and *Entry defaults*.

## Consequences

- **Interop.** FLAT whose only unmodelled surface was the metadata spelling decodes, the reference's composer keys round-trip, and its EVENT_CONTEXT keys decode; PROBE-086 and PROBE-105 compare them or hold them out as respellings.
  Encode writes end time, location and a facility that is a name alone in the `ctx/` forms both CDRs keep on any template; participations and any other facility stay in the underscore grammar, which EHRbase refuses on a template that does not constrain EVENT_CONTEXT.
- **One vocabulary per field.** A FLAT author linter can state its required keys in `ctx/` terms with the real paths as accepted aliases.
- **The alias table shadows Web Template paths.** A template that constrains a COMPOSITION-level `language` node has that key routed to `ctx/language`; it is the same RM attribute, which is why the table holds only attributes that are composition metadata.
- **Two output spellings of the composer across bodies.** A bare-name composer writes `ctx/composer_name`; a referenced one writes `<root>/composer|name` and its reference.
  A consumer that reads only `ctx/composer_name` misses the second kind.
  A PARTY_IDENTIFIED composer with nothing to write, or with an empty name, is refused: written as nothing, it would read back as PARTY_SELF.
- **`ctx/` participations reach every ENTRY on input.** A body with `ctx/participation_name`, `_function` or `_mode` decodes, as in the reference, with those participations on every ENTRY that has none of its own; a caller who wants them on the context alone writes `<root>/context/_participation:N`.
- **A body written to the context chapter decodes whole.** Its `ctx/` defaults land where the reference puts them, but for the departures [wire.md § REQ-053](../specifications/wire.md#req-053) *Entry defaults* lists, the links landing on the COMPOSITION alone among them.
  Re-encoding writes the same data at its own keys, never the `ctx/` defaults.

## Alternatives considered

- **`ctx/` only.** Rejected: it refuses reference-written FLAT and leaves a linter unable to state its contract.
- **Real paths only.** Rejected: `ctx/` is what the ITS-REST specification describes and what the SDK writes; dropping it breaks every stored body for no interop gain.
- **Accept both and write both.** Rejected: two keys for one value invite divergence and make the codec non-idempotent unless always written in step.
- **Write the reference's real paths for every field.** Rejected: a breaking output change that contradicts the specification's `ctx/` guidance; parity on those keys, if ever wanted, belongs behind an output-dialect option.
- **Prefer one spelling silently when both appear.** Rejected: a body carrying two languages is defective, and guessing corrupts metadata invisibly.
- **The underscore grammar for every EVENT_CONTEXT optional, the decision until 2026-12-02.** Rejected: EHRbase refuses those keys on a template that does not constrain EVENT_CONTEXT.
  Writing `ctx/` forms for the participations and for the whole facility or the composer's reference is rejected too: the participations would add data to every ENTRY, and the reference keys are defaults as well, `ctx/id_namespace` reaching every reference the body spells without a namespace.

## Traceability

- Amends: REQ-053, REQ-140, REQ-170
- Applies: REQ-052
