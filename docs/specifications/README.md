---
kind: guide
---

# Specifications

Normative, addressable specifications for `github.com/cadasto/openehr-sdk-go`.
This tree is **the source of truth** for the SDK's contract: requirements, idioms, wire format, auth flow, conformance.
It is **self-contained** — implementing or reviewing the SDK does not require access to the Cadasto architecture sources.

`docs/architecture.md` carries the structural / design *narrative* (mermaid diagram, package map, "why it's shaped this way").
This `docs/specifications/` tree carries the *normative* statements every plan, PR, code change, and test is measured against.

## How to read these specs

Each file uses **RFC 2119 keywords** to mark normative statements:

| Keyword | Force |
|---|---|
| `MUST` / `SHALL` / `REQUIRED` | absolute requirement — non-conformant implementations are buggy |
| `MUST NOT` / `SHALL NOT` | absolute prohibition |
| `SHOULD` / `RECOMMENDED` | strong recommendation — exceptions need a documented reason |
| `SHOULD NOT` / `NOT RECOMMENDED` | strong discouragement |
| `MAY` / `OPTIONAL` | truly optional — no conformance impact |

Statements without these keywords are **informative** — context, rationale, examples.
Do not implement informative text as a requirement; do not relax normative text as a suggestion.

## Document kinds

Every document declares its kind in its frontmatter (`kind:`), from the vocabulary in [`docs/.sdd.yaml`](../.sdd.yaml) `doc_kinds`.
The kinds this repository uses:

| Kind | Answers | Normative? | Where it lives |
|------|---------|------------|----------------|
| `specification` (this tree) | How must the system behave / be structured? | Yes (`MUST` / `SHALL` / `SHOULD` / `MAY`) | [`docs/specifications/`](.) — topic specs + REQ.md registry + traceability.yaml + conformance.md (PROBE-NNN) + research-strands.md (STRAND-NN) |
| `adr` | Which irreversible architectural fork did we take? | Decision record | [`docs/adr/`](../adr/) |
| `reference` | A lookup that binds nothing | No | [retired-requirements.md](retired-requirements.md), [`docs/licensing.md`](../licensing.md) |
| `guide` | How do I work in this repo, and what is still open? | No | [`docs/architecture.md`](../architecture.md), [`docs/development-process.md`](../development-process.md), [`docs/ai-workflow.md`](../ai-workflow.md), [`docs/roadmap.md`](../roadmap.md), [`docs/ci.md`](../ci.md) and the other pages under `docs/` |
| `analysis` | What did a measurement or a study find? | No (evidence, dated) | [`docs/analysis/`](../analysis/) |
| `plan` | What exact work implements a slice? | No (working note) | [`docs/plans/`](../plans/) |

**Boundaries between kinds:**

- **Topic specs** carry RFC 2119 prose only — no checkbox task lists, no implementation file paths, no PR-style summaries (use a plan for those).
- **`REQ.md`** is registry-only — one row per REQ-NNN, generated from `traceability.yaml` by `make spec-generate` — canonical prose lives in the topic spec linked from each row.
- **`traceability.yaml`** is an index only: ids, links and paths, with no notes or comments (`make spec-check` refuses them).
  Its `tests:` lists are generated from the tests' REQ citations ([development-process.md § The ladder](../development-process.md#the-ladder-full-lane)).
  A fact worth keeping goes in its canonical spec; history stays in git, plans and ADRs.
- **Plans** are working notes outside the traceability chain: no rule here binds them and no gate reads them ([plans/README.md](../plans/README.md)).
- **ADRs** cover one decision each — long flows or invariants stay in the topic spec; ADRs cite the STRAND-NN they resolve plus any REQ-NNN they amend.
- **Guides** describe how we work — they're informative, not normative; when a guide disagrees with a spec, the spec wins and the guide is updated.

## Source of truth

What wins when code, a request or the maintainer disagrees with a spec is [AGENTS.md § Source of truth](../../AGENTS.md#source-of-truth).
Which changes owe spec edits, and in what order, is [development-process.md § Two lanes](../development-process.md#two-lanes) and [§ The ladder](../development-process.md#the-ladder-full-lane).

## Status header

Every spec file starts with a `Status:` line:

| Status | Meaning |
|---|---|
| **Draft** | **normative and binding for implementation now**; wording may still change before v1 (no deprecation cycle) |
| **Stable** | frozen contract; changes go through a deprecation cycle |
| **Deprecated** | scheduled for removal; new code does not depend on it |

**`Draft` is binding, not provisional.** Pre-v1.0, every topic spec is `Draft` — that marks the *stability promise* (the text may still change), **not** the authority.
A `Draft` REQ is normative **right now**; it is not "planned" or "optional."
Whether it is *built* is the separate `Impl.` column in [REQ.md](REQ.md) / `implementation:` in [traceability.yaml](traceability.yaml).
Promotion `Draft → Stable` happens at v1.

## Traceability

The chain that drift detection works against:

```
docs/specifications/traceability.yaml (the index: packages, probes, tests, status)
    ├─→ docs/specifications/REQ.md (registry, generated from the map)
    └─→ canonical topic spec (module-layout.md, wire.md, transport.md, …)
                    └─→ code (Go package)
                            └─→ tests (*_test.go)
                                    └─→ docs/specifications/conformance.md (PROBE-NNN)
```

**Single canonical home:** normative `MUST`/`SHALL` prose lives in exactly one topic spec per REQ (see [REQ.md](REQ.md) registry `Canonical` column).
REQ.md is an index only — do not duplicate requirement bodies there.

Cite identifiers when crossing the chain:

- A test cites the REQ-ID, and the PROBE-ID if any, that it pins; that citation lists it under its REQ ([development-process.md § The ladder](../development-process.md#the-ladder-full-lane)).
  Godoc on exported API cites none ([AGENTS.md § Spec-driven workflow](../../AGENTS.md#spec-driven-workflow-agents)).
- Every ADR in `docs/adr/` cites the STRAND-ID it resolves (from `research-strands.md`) and any REQ-IDs it amends.
- The map lists no ADRs: an ADR names its REQs in its header, and `make spec-context` finds it from there.
  Plans are not part of the chain.

`make spec-check` catches the drift a machine can see: a cited path, probe or anchor that does not exist, a landed requirement with no packages or tests, and a generated block that no longer matches its source.

## Identifier scheme

| Prefix | Meaning | Lives in |
|---|---|---|
| `REQ-NNN` | Enumerated SDK requirement (index) | `REQ.md` (registry); canonical prose in topic specs |
| `PROBE-NNN` | Conformance probe | `conformance.md` |
| `STRAND-NN` | Open research strand | `research-strands.md` |
| `ADR-NNN` | Resolved architectural decision | [`../adr/`](../adr/) |

Identifiers are stable once published ([REQ.md § Numbering policy](REQ.md#numbering-policy)).

## Index

| File | Scope |
|---|---|
| [REQ.md](REQ.md) | Requirement registry (generated index) — links to canonical topic specs |
| [traceability.yaml](traceability.yaml) | Machine-readable REQ → package / probe / test map |
| [../.sdd.yaml](../.sdd.yaml) | SDD project descriptor — identifier style, document paths, `make` targets (read by `sdd-*` skills) |
| [../development-process.md](../development-process.md) | The two lanes, the delivery ladder, the superpowers boundary |
| [../probe-harness.md](../probe-harness.md) | How probes are written, run and kept; the CDR cross-check tool; the vendored fixtures |
| [scope.md](scope.md) | What is in and out of v1 scope, and the use cases that justify it |
| [glossary.md](glossary.md) | openEHR, SMART, Cadasto, and SDK-internal terms |
| [module-layout.md](module-layout.md) | Module path (REQ-001), package taxonomy, dependency direction, building-block independence and each block's import rule (REQ-013), Datamap V2 (REQ-058), boundary rules, the `internal/` boundary, semantic versioning (REQ-004) |
| [idiom.md](idiom.md) | Idiomatic Go surface — `context.Context`, `*http.Client` injection, errors and no-panic, concurrency (REQ-020, REQ-021, REQ-025, REQ-026), and the informative API conventions (options, surface shape, generics without reflection, naming) |
| [reference-model.md](reference-model.md) | openEHR Reference Model in Go — the shape of the generated types, the terminology vocabulary (REQ-034), the type registry (REQ-040), the pinned BMM sources and generator (REQ-041), the BMM loader (REQ-045), RM meta-model introspection (REQ-048), and the RM behavioural functions (REQ-120, REQ-121, REQ-123) |
| [transport.md](transport.md) | Transport layer — retry, TLS posture, error-envelope mapping, `Prefer` negotiation, the request observer, path-segment validation, typed 2xx failures, bearer challenges, caller attribution |
| [telemetry-spec.md](telemetry-spec.md) | Telemetry — the client span each request opens, its attributes, what never reaches it, trace-context propagation and no-op safety (REQ-090) |
| [auth.md](auth.md) | `auth.TokenSource` contract, the SMART-on-openEHR provider flow and the other providers, and service discovery (REQ-070 to REQ-072) |
| [wire.md](wire.md) | openEHR REST 1.1.0 pin and its OpenAPI files, the openEHR headers, canonical JSON / XML, FLAT / STRUCTURED, AQL wire, the REST leaf operations and the Admin client |
| [clinical-modeling.md](clinical-modeling.md) | Clinical-modeling artefacts — the operational template model, the compiled template and its paths, primitive constraints, validation, the instance generator and composition builder, the Web Template export |
| [aql.md](aql.md) | AQL above the wire boundary — the parsed query tree, canonical emission, the builder's write-side parity, the static lint, the containment relation and the semantic lint |
| [conformance.md](conformance.md) | openEHR wire-conformance probe catalog |
| [research-strands.md](research-strands.md) | Open strands awaiting resolution (each becomes an ADR) |
| [retired-requirements.md](retired-requirements.md) | Lookup of retired `REQ-NNN`: where each rule went (binds nothing, so the gate's keyword rules skip it) |

## Editing rules

- New normative statements get a new `REQ-NNN`/`PROBE-NNN` — take the next free number ([REQ.md § Numbering policy](REQ.md#numbering-policy)); do not silently re-letter existing ones.
- A spec section states the current contract.
  A change amends the sentence that already holds its topic, with no paragraph, note or second document beside it; a new ADR records only a decision no ADR or spec section covers ([adr/README.md § Status](../adr/README.md#status)).
  When and how it got there belongs in git, the plan or an ADR, not in the spec.
- A status transition (`Draft` → `Stable`) is recorded where that status lives: a requirement's in its [`traceability.yaml`](traceability.yaml) `status:`, a spec file's in its [Status header](#status-header).
  The PR that makes it names it in its body, and the CHANGELOG follows the rule in [AGENTS.md § Code style and conventions](../../AGENTS.md#code-style-and-conventions).
- Removing a normative statement from a `Stable` spec goes through a documented cycle: mark it `Status: Deprecated` first, then remove it in the next major version.
  A `Draft` spec has no such cycle ([§ Status header](#status-header)): a retired requirement moves its entry to [retired-requirements.md](retired-requirements.md), which points to where its rule went, and its row leaves [`traceability.yaml`](traceability.yaml); its identifier is never reused.
- **Where a keyword goes.** An RFC 2119 keyword binds only behaviour a caller can observe and would break on: the public API, wire and file formats, the error contract, the refusals a caller sees, and security invariants.
  A default or a recommended path is a `SHOULD`, with its reason in the same sentence.
  How the code does it — algorithms, visit and precedence orders, internal structure, dependency choices, examples — is prose with no keyword, so the code can change it without an amendment.
  Specs carry no paths into the code, no test names, no PR numbers and no phase labels.
  Probe entries and Acceptance lists carry no keywords: they state what a test checks.
  A lower-case-modal warning from the gate (`make sdd-check` shows it) is fixed by rephrasing ("is", "does", "never", "only"), not by capitalising the modal.
- **Layout for reading in parts.** In every specification here, each sentence of prose stands on its own line, which renders as one paragraph, so a search hit or a `file:line` names one sentence.
  A named rule long enough to read alone is a heading, so it has an anchor and `make spec-context REQ=NNN RULE=<name>` prints it alone (`OUTLINE=1` lists a requirement's rules); a short one may stay a bold bullet.
  An edit keeps that layout, and a sentence over about 60 words that it touches is split ([AGENTS.md § Spec-driven workflow](../../AGENTS.md#spec-driven-workflow-agents)).
- The specifications source-of-truth is **this tree**.
  Cadasto architecture sources may inform it, but a divergence between this tree and any external source is resolved by editing this tree, not by handwaving "see external".
