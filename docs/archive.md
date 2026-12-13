---
kind: reference
---

# Archive — retired requirements and withdrawn decisions

Where a retired requirement or a withdrawn ADR went, one row each, moved here by `/sdd-scaffold --tidy`.
Nothing here binds; the full text is in git history, and each identifier stays reserved. Cite what
replaced it.

## Requirements

| ID | Title | Archived | Why | Replaced by |
|---|---|---|---|---|
| REQ-002 | Go version | 2026-10-26 | rule moved to prose | [releases.md § Minimum Go version](releases.md#minimum-go-version) |
| REQ-003 | License | 2026-10-26 | rule moved to prose | [licensing.md](licensing.md) |
| REQ-005 | Internal boundary | 2026-11-07 | rule moved to prose | [module-layout.md § The `internal/` boundary](specifications/module-layout.md#the-internal-boundary) |
| REQ-010 | `cadasto/` cut line | 2026-10-26 | rule moved to prose | [module-layout.md § Boundary rules](specifications/module-layout.md#boundary-rules) |
| REQ-011 | No sideways `cadasto/` imports | 2026-10-26 | rule moved to prose | [module-layout.md § Boundary rules](specifications/module-layout.md#boundary-rules) |
| REQ-012 | Auth layering | 2026-10-26 | rule moved to prose | [module-layout.md § Boundary rules](specifications/module-layout.md#boundary-rules) |
| REQ-014 | Dependency direction | 2026-10-26 | rule moved to prose | [module-layout.md § Boundary rules](specifications/module-layout.md#boundary-rules) |
| REQ-022 | Functional options | 2026-10-26 | rule moved to prose | [idiom.md § API conventions](specifications/idiom.md#api-conventions) |
| REQ-023 | Package-level functions | 2026-10-26 | rule moved to prose | [idiom.md § API conventions](specifications/idiom.md#api-conventions) |
| REQ-024 | Generics, no reflection | 2026-10-26 | rule moved to prose, the no-reflection rule included | [idiom.md § API conventions](specifications/idiom.md#api-conventions) |
| REQ-030 | Concrete RM structs | 2026-10-26 | folded into one section | [reference-model.md § The shape of the RM in Go](specifications/reference-model.md#the-shape-of-the-rm-in-go) |
| REQ-031 | Embedded base structs | 2026-10-26 | folded into one section | [reference-model.md § The shape of the RM in Go](specifications/reference-model.md#the-shape-of-the-rm-in-go) |
| REQ-032 | Interfaces for abstract RM | 2026-10-26 | folded into one section | [reference-model.md § The shape of the RM in Go](specifications/reference-model.md#the-shape-of-the-rm-in-go) |
| REQ-033 | No inheritance emulation | 2026-10-26 | folded into one section | [reference-model.md § The shape of the RM in Go](specifications/reference-model.md#the-shape-of-the-rm-in-go) |
| REQ-042 | Generated code, drift-detected | 2026-10-26 | generation and its drift check folded into REQ-041 | [REQ-041](specifications/reference-model.md#req-041--pinned-bmm-sources) |
| REQ-043 | P_BMM → Go mapping rules | 2026-10-26 | folded into REQ-041; the rules are in its *Mapping rules* | [REQ-041](specifications/reference-model.md#req-041--pinned-bmm-sources), [§ Mapping rules](specifications/reference-model.md#mapping-rules) |
| REQ-044 | Hand-written extensions isolated | 2026-10-26 | folded into REQ-041 | [REQ-041](specifications/reference-model.md#req-041--pinned-bmm-sources) |
| REQ-046 | Primitive type mapping | 2026-11-07 | folded into REQ-041 *Primitive types* | [REQ-041](specifications/reference-model.md#req-041--pinned-bmm-sources), [§ Primitive type mapping](specifications/reference-model.md#primitive-type-mapping) |
| REQ-047 | BMM authoritative on divergence | 2026-10-26 | folded into REQ-041 | [REQ-041](specifications/reference-model.md#req-041--pinned-bmm-sources) |
| REQ-049 | RM class-universe absence reasons | 2026-10-26 | folded into REQ-048 | [REQ-048 § Absence reasons](specifications/reference-model.md#absence-reasons) |
| REQ-051 | Cadasto spec-version header | 2026-10-26 | folded into REQ-050 *The Cadasto spec-version header* | [REQ-050](specifications/wire.md#req-050) |
| REQ-065 | Per-client tenant binding | 2026-10-26 | replaced by the one-Platform catalog and the audience default | [REQ-070](specifications/auth.md#req-070), [REQ-061](specifications/auth.md#req-061--pkce-flow) |
| REQ-067 | Platform principal claims | 2026-11-07 | folded into REQ-064 | [REQ-064 *Platform principal claims*](specifications/auth.md#platform-principal-claims) |
| REQ-073 | Discovery trust posture | 2026-11-25 | folded into REQ-072 | [REQ-072 *Trust posture*](specifications/auth.md#trust-posture) |
| REQ-080 | openEHR wire conformance | 2026-10-26 | test-writing rules moved to the probe guide; the round-trip comparison it restated is REQ-052's | [probe-harness.md § Writing a probe](probe-harness.md#writing-a-probe), [REQ-052](specifications/wire.md#req-052) |
| REQ-081 | Wire-level parity | 2026-06-15 | withdrawn; [scope.md § Out of scope](specifications/scope.md#out-of-scope-v1) says what the SDK checks instead | — |
| REQ-095 | OpenAPI authoritative source | 2026-11-07 | folded into REQ-050 *The OpenAPI files are authoritative*; path-parameter encoding into REQ-150 | [REQ-050](specifications/wire.md#the-openapi-files-are-authoritative), [REQ-150](specifications/transport.md#encoding) |
| REQ-096 | Unambiguous "disable retry" | 2026-10-26 | folded into REQ-091 *Disabling retries* | [REQ-091](specifications/transport.md#req-091--retry-policy) |
| REQ-097 | First-class `Idempotency-Key` | 2026-05-21 | withdrawn: the SDK sends no `Idempotency-Key` header, which Cadasto openEHR services do not accept | — |
| REQ-100 | ADL 1.4 operational template (OPT) parse and paths | 2026-11-05 | path grammar, resolution and path errors folded into REQ-111 *Path lookup*; the operational template model replaced the parser | [REQ-111](specifications/clinical-modeling.md#req-111--public-compiled-template-bridge), [REQ-176](specifications/clinical-modeling.md#req-176--adl-14-operational-template-model) |
| REQ-104 | Slot assertion grammar | 2026-10-26 | folded into REQ-103 *Slot assertions* | [REQ-103](specifications/clinical-modeling.md#req-103--primitive-constraint-introspection) |
| REQ-105 | Terminology bindings | 2026-10-26 | folded into REQ-111 *Term definitions and bindings* | [REQ-111](specifications/clinical-modeling.md#req-111--public-compiled-template-bridge) |
| REQ-110 | Template-driven validation beyond COMPOSITION | 2026-10-26 | folded into REQ-102 *Roots beyond COMPOSITION* | [REQ-102](specifications/clinical-modeling.md#req-102--composition-validation) |
| REQ-116 | Template-level node naming and name-predicated paths | 2026-11-07 | folded into REQ-111 | [REQ-111 *Node names and name predicates*](specifications/clinical-modeling.md#node-names-and-name-predicates) |
| REQ-117 | AQL expression-catalogue completion | 2026-10-26 | split: the read-side catalogue and its residual to REQ-113, alias resolution in the lint to REQ-109, the builder's containment algebra and in-text paging to REQ-055 | [REQ-113](specifications/aql.md#req-113--execution-oriented-parsed-aql-ast), [REQ-109](specifications/aql.md#req-109--aql-static-lint), [REQ-055](specifications/aql.md#req-055--aql-builder) |
| REQ-118 | Deprecated `SELECT TOP` clause and literal source text | 2026-10-26 | split: the `TOP` carrier and literal source text to REQ-113, the builder's `TOP` and the row-bound channels to REQ-055, the `TOP` lint codes to REQ-109 | [REQ-113](specifications/aql.md#req-113--execution-oriented-parsed-aql-ast), [REQ-055](specifications/aql.md#req-055--aql-builder), [REQ-109](specifications/aql.md#req-109--aql-static-lint) |
| REQ-122 | Version-control derived helpers | 2026-11-07 | folded into REQ-120 | [REQ-120 *Version-control derived helpers*](specifications/reference-model.md#version-control-derived-helpers) |
| REQ-142 | Contribution read | 2026-10-26 | folded into REQ-174 *The contribution read* | [REQ-174](specifications/wire.md#req-174--versioned-object-reads) |
| REQ-143 | Template list filters | 2026-11-16 | a template operation: folded into REQ-177 | [REQ-177 *List filters*](specifications/wire.md#list-filters) |
| REQ-162 | Builder containment verification | 2026-10-26 | folded into REQ-161 | [REQ-161 § Builder adapter](specifications/aql.md#builder-adapter) |
| REQ-163 | AQL write-side expressivity parity | 2026-10-26 | carriers and their canonical spellings folded into the AQL builder | [REQ-055](specifications/aql.md#req-055--aql-builder) |
| REQ-164 | AQL path-shape and paging lint | 2026-11-07 | folded into REQ-161 | [REQ-161 *Path-shape checks*](specifications/aql.md#path-shape-checks) |
| REQ-167 | Token revocation | 2026-11-25 | folded into REQ-063 | [REQ-063 *Revocation*](specifications/auth.md#revocation) |
| REQ-172 | Typed 2xx body-read failure | 2026-10-26 | folded into REQ-151; its retry rule into REQ-091 | [REQ-151](specifications/transport.md#req-151--typed-2xx-decode-failure), [REQ-091](specifications/transport.md#req-091--retry-policy) |
| REQ-178 | Generic templates shipped with the SDK | 2026-11-20 | withdrawn; [scope.md § Out of scope](specifications/scope.md#out-of-scope-v1) says where the generic templates live | — |
| REQ-114 | Reserved for an OPT author validator or a FLAT author linter, never started | 2026-11-25 | number released unused | — |
| REQ-115 | Reserved for an OPT author validator or a FLAT author linter, never started | 2026-11-25 | number released unused | — |
| REQ-124 | Reserved for the RM-function stubs [reference-model.md](specifications/reference-model.md) records as out of scope | 2026-11-25 | number released unused | — |
| REQ-125 | Reserved for the RM-function stubs [reference-model.md](specifications/reference-model.md) records as out of scope | 2026-11-25 | number released unused | — |
| REQ-141 | — | 2026-11-25 | number released unused | — |

## Decisions

| ID | Title | Archived | Why | Replaced by |
|---|---|---|---|---|
| ADR-0001 | BMM version-bump runbook | 2026-11-25 | folded into ADR-0002 D11, the version-bump rule; the steps are in [`resources/bmm/README.md` § Updating](../resources/bmm/README.md#updating) | [ADR-0002 § D11](adr/0002-bmm-codegen-decisions.md#d11--a-bmm-version-bump-is-one-pull-request) |
| ADR-0003 | Codec polymorphism for abstract generic RM classes | 2026-11-25 | folded into ADR-0002 D4 | [ADR-0002](adr/0002-bmm-codegen-decisions.md) |
| ADR-0004 | Strict-encode, permissive-decode for BMM `Real` and `Integer` | 2026-11-25 | folded into ADR-0022 § Numbers | [ADR-0022](adr/0022-canonical-json-encoding-json-v2.md) |
| ADR-0005 | Compiled OPT foundation (rminfo + internal templatecompile) | 2026-11-25 | folded into ADR-0035; its rules are now REQ-048 and REQ-111 | [ADR-0035](adr/0035-compile-step-reads-operational-template-model.md), [REQ-048](specifications/reference-model.md#req-048--rm-meta-model-introspection-surface), [REQ-111](specifications/clinical-modeling.md#req-111--public-compiled-template-bridge) |
| ADR-0006 | Composition validation walker package placement | 2026-11-25 | folded into ADR-0025 clause 5 | [ADR-0025](adr/0025-template-validation-includes-the-rm-floor.md) |
| ADR-0008 | SMART discovery: canonical `services` map shape | 2026-11-25 | folded into ADR-0023 decisions 1 and 2 | [ADR-0023](adr/0023-smart-platform-base-url-and-oidc-issuer.md) |
| ADR-0010 | Public compiled-template bridge placement | 2026-11-25 | folded into ADR-0035 decision 4 | [ADR-0035](adr/0035-compile-step-reads-operational-template-model.md) |
| ADR-0012 | Retire SDK-GAP as a durable identifier; REQ/PROBE is the feature register | 2026-11-25 | its rule, "No `SDK-GAP` identifier", moved to AGENTS.md | [AGENTS.md § Spec-driven workflow](../AGENTS.md#spec-driven-workflow-agents) |
| ADR-0016 | EVENT_CONTEXT optionals ride the underscore grammar, not new `ctx/` short forms | 2026-11-25 | folded into ADR-0015 decision 6 | [ADR-0015](adr/0015-flat-metadata-spelling.md) |
| ADR-0021 | Encoded JSON member order is not part of the canonical JSON contract | 2026-11-25 | folded into ADR-0022 § Member order | [ADR-0022](adr/0022-canonical-json-encoding-json-v2.md) |
| ADR-0024 | A contribution deletion built without a payload carries no data, departing from the pinned UpdateVersion schema | 2026-11-25 | its reason moved to the owning section | [wire.md § Keyed exceptions](specifications/wire.md#keyed-exceptions) |
| ADR-0026 | Stored-query execution sends offset and fetch only when the caller sets them, departing from the pinned Query schema | 2026-11-25 | its reason moved to the owning section | [wire.md § Keyed exceptions](specifications/wire.md#keyed-exceptions) |
| ADR-0027 | Template admission precedes the RM rules at every node | 2026-11-25 | folded into ADR-0025 clauses 1, 2 and 4 | [ADR-0025](adr/0025-template-validation-includes-the-rm-floor.md) |
| ADR-0029 | FLAT: the composer rides its real path when the `ctx/` short forms cannot carry it | 2026-11-25 | folded into ADR-0015 decisions 2 and 5 | [ADR-0015](adr/0015-flat-metadata-spelling.md) |
| ADR-0030 | Composition calls send the format query parameters only when the caller opts in, departing from the pinned composition operations | 2026-11-25 | its reason moved to the owning section | [wire.md § Keyed exceptions](specifications/wire.md#keyed-exceptions) |
| ADR-0031 | The composition and EHR_STATUS version reads refuse an IMPORTED_VERSION, departing from the pinned version schemas | 2026-11-25 | its reason moved to the owning section | [wire.md § Keyed exceptions](specifications/wire.md#keyed-exceptions) |
| ADR-0032 | The composition and EHR_STATUS version reads accept an ORIGINAL_VERSION without data, the RM's logical deletion, departing from the pinned version schemas | 2026-11-25 | its reason moved to the owning section | [wire.md § Keyed exceptions](specifications/wire.md#keyed-exceptions) |
| ADR-0036 | Web Template ids: a duplicate sibling takes the format's `_1` suffix and an interval alternative the IPS spelling, departing from the reference's code | 2026-11-25 | folded into ADR-0014 decision 2 | [ADR-0014](adr/0014-webtemplate-reference-implementation-lock.md) |
