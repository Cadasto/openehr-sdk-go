---
kind: adr
id: ADR-0028
title: "Generated attribute access replaces the hand-written RM readers"
status: accepted
date: 2026-10-13
---

# ADR 0028 — Generated attribute access replaces the hand-written RM readers

- **Status:** Accepted, 2026-10-13 — maintainer decision. It took effect with the generated access of REQ-171 *Structural access*, which replaced the hand-written readers.
- **Amended:** 2026-12-13: the Context is told in the past tense, as the state before the generated access landed.
- **Strand:** none — a direct decision: validation serves any archetypable root and any node, so its coverage of RM classes comes from generated code, never from a hand-maintained list.
- **Amends:** [REQ-101](../specifications/clinical-modeling.md#req-101--generic-opt-driven-composition-builder) (its dependency list: the builder navigates paths through the readers), [REQ-102](../specifications/clinical-modeling.md#req-102--composition-validation) (*Building-block independence*, the dependency list; *Implementation*, the closed routing sets), [REQ-112](../specifications/clinical-modeling.md#req-112--template-less-reference-model-validation-floor) (*Driver*, and the known gap on the classes the hand-written readers did not model, removed with them), [REQ-013](../specifications/module-layout.md#req-013--building-block-independence) (the block list names `openehr/validation/rmread`). **Applies:** [REQ-171](../specifications/clinical-modeling.md#req-171--validation-engine) (*Structural access*), the no-reflection rule of [idiom.md § API conventions](../specifications/idiom.md#api-conventions), [REQ-040](../specifications/reference-model.md#type-registry-req-040), [REQ-041](../specifications/reference-model.md#req-041--pinned-bmm-sources) (the codegen drift gate).
- **Related:** [ADR 0002](0002-bmm-codegen-decisions.md) D4 and D6 constrain what the generator emits and where; [ADR 0013](0013-generated-locatable-identity-surface.md) is the precedent: a generated identity surface replaced about 200 hand-written switch arms once before; [ADR 0025](0025-template-validation-includes-the-rm-floor.md) is the walk this access is the foundation of.

## Context

Both validation layers read an instance's values through `openehr/validation/rmread`: 1,931 lines of type switches, one arm per class and attribute, written by hand. Its `Handles` pin counted 71 classes; the type registry decoded 110. Every class the readers did not cover was a leaf to both walks: its attributes were neither read for the required-set check nor entered, so an INSTRUCTION_DETAILS with no `activity_id` passed the floor, and LINK, FEEDER_AUDIT, DV_STATE, DV_PARAGRAPH and the time-specification types were never looked into. The readers also left out optional attributes of the classes they did model, LOCATABLE's `uid`, `links` and `feeder_audit` and DV_TEXT's `language` among them, and the walk did not go below an attribute it could not read. [§ REQ-112](../specifications/clinical-modeling.md#req-112--template-less-reference-model-validation-floor) recorded all of this as a known gap, and the gap was structural: each BMM bump grew the switches by hand, and each class added by hand was one more place for the two walks to disagree.

The generator already emits the forward registry (`typereg_gen.go`), per-type attribute metadata (`rminfo`), the identity surface of [ADR 0013](0013-generated-locatable-identity-surface.md) and the canonical JSON and XML codecs. What it did not emit was a way to list a value's attributes with their values. The no-reflection rule ([idiom.md § API conventions](../specifications/idiom.md#api-conventions)) rules reflection out, so the choice is between completing the hand-written readers to 110 classes and keeping them in step forever, or emitting the access.

The fork is irreversible on two counts. It changes what the generator emits, which [AGENTS.md](../../AGENTS.md) and [ADR 0002](0002-bmm-codegen-decisions.md) reserve for a decision with its rationale in the architecture narrative. And it retires `openehr/validation/rmread`, a public package, which is a break for any importer.

## Decision

The generator emits, for every concrete RM class the registry knows, the attribute access [REQ-171 *Structural access*](../specifications/clinical-modeling.md#req-171--validation-engine) specifies. The validators, and the composition builder where it navigates a path, read an instance through that access and through nothing else, and `openehr/validation/rmread` is retired. A test pins that the set of classes the access covers equals the set the registry decodes, so a BMM bump that adds a class fails `make codegen-check` until the generator is run.

The emitted access lives in a module-internal package, so it adds no API to the `rm` types; exposing it to consumers is a later decision, taken when one asks for it. Where the template reaches, the compiled node may hold what is resolved once per template rather than once per instance: the accessor for each declared attribute and the conformance answer for each alternative. That precomputation is an optimisation the implementing change measures, not part of this decision.

## Consequences

- Both layers reach every registered class, so coverage of the RM comes from generated code and the *Known gap — classes rmread does not model* paragraph of REQ-112 goes, with the gap it describes. Instances that passed because a class was a leaf are reported; the corpus ratchet shows each new finding and each is reviewed.
- `openehr/validation/rmread` is removed, with its `Handles` pin and reader tests; before 1.0 that ships as a minor version, named in the release notes as a break. Two other packages use it. The composition builder navigates a path through its readers and moves to the generated access with the validators; REQ-101's dependency list changes, its behaviour does not. The typed-nil predicate already delegates to `rm.IsTypedNil`.
- About 1,900 hand-maintained lines become generated code that is larger in total and smaller in what a person maintains, the trade [ADR 0013](0013-generated-locatable-identity-surface.md) made for identity.
- The walk visits more nodes per instance than before, so the visit limit of REQ-171 is reached earlier on a pathological value; the benchmark acceptance of the implementing change measures the cost on the largest corpus composition and on a synthetic one an order of magnitude larger.
- The REQ-013 import guard for `openehr/validation` is updated for the new internal dependency, and the block list in module-layout.md stops naming the reader package.

## Alternatives considered

- **Complete the hand-written readers to 110 classes.** Closes today's gap and reopens it at the next BMM bump; more lock-step, the opposite of what ADR 0013 chose.
- **Methods on each generated RM type**, as [ADR 0013](0013-generated-locatable-identity-surface.md) chose for identity. Rejected: the validators sit in another package, so the methods would have to be exported, and API added to every `rm` type cannot be withdrawn once a consumer calls it.
- **Reflection.** Rejected outright ([idiom.md § API conventions](../specifications/idiom.md#api-conventions)).
- **Read through the generated JSON encoders.** Wrong layer: it serialises to find attributes, allocates per node, and loses the Go value the rules need.
- **Generate Go types per template.** Useful tooling for a fixed application; unsuitable as the SDK's core, since templates are run-time data.

## Traceability

- **Amends:** REQ-101, REQ-102, REQ-112, REQ-013
- **Applies:** REQ-171, REQ-040, REQ-041
