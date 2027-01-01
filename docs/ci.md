---
kind: guide
---

# Continuous integration

How `openehr-sdk-go` is checked on GitHub and how to reproduce those checks locally. CI is operational process. It is not part of the normative `docs/specifications/` contract, which holds the wire semantics and conformance probes.

## Workflows

| Workflow | File | When it runs |
|---|---|---|
| **CI** | [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) | Every pull request; every push to `main`; `workflow_dispatch`. The changed paths decide which jobs run ([§ Which jobs run](#which-jobs-run)) |
| **CodeQL** | GitHub [default setup](https://docs.github.com/en/code-security/code-scanning/enabling-code-scanning/configuring-default-setup-for-code-scanning) (no in-repo workflow) | Every pull request and every push to `main` (plus GitHub's periodic re-scan), for Go and Actions. Findings appear under **Security → Code scanning** |
| **Codegen drift** | [`.github/workflows/codegen-drift.yml`](../.github/workflows/codegen-drift.yml) | Mondays 06:00 UTC; `workflow_dispatch` |
| **Release** | [`.github/workflows/release.yml`](../.github/workflows/release.yml) | Push of a `v*` tag; `workflow_dispatch` dry-run. Process in [releases.md](releases.md) |
| **Docs CI** | [`.github/workflows/docs-ci.yml`](../.github/workflows/docs-ci.yml) | A pull request into `main` that changes a file `make docs-check` reads; `workflow_dispatch`. Runs `make docs-check`. The workflow lists those files |
| **Docs site** | [`.github/workflows/docs-site.yml`](../.github/workflows/docs-site.yml) | A push to `main` that changes a file `make docs-check` reads; Mondays 06:00 UTC; `workflow_dispatch`. Builds the MkDocs site and deploys it to GitHub Pages, at <https://cadasto.github.io/openehr-sdk-go/> |

### CI jobs (`ci.yml`)

**Changed paths** runs first, and the other jobs run in parallel after it. The Go jobs use Go 1.27.x (`actions/setup-go@v7` with module cache).

| Job | Makefile targets | Purpose |
|---|---|---|
| **Changed paths** | `spec-check` | Checks the specifications on every run, then lists the changed paths and decides which jobs below run ([§ Which jobs run](#which-jobs-run)) |
| **Verify** | `fmt-check`, `mod-tidy-check`, `codegen-check`, `aqlgen-check`, `termgen-check`, `vet`, `spec-check`, `bmm-check`, `its-xml-check`, `flat-check`, `corpus-pins-check`, `terminology-check`, `build` | Static checks and compile-all without running tests |
| **Test** | `test` | Unit tests; `test` already depends on `codegen-check`, `aqlgen-check` and `termgen-check` |
| **Test (fused multiply-add)** | `test-fused` | The unit tests again with `GOAMD64=v3`, so the compiler fuses a multiply and an add into one rounding as it always does on arm64 (Apple Silicon). A result whose last bits differ there, such as a seeded random draw, fails here instead of only on a contributor's Mac |
| **Lint** | (via `golangci-lint-action@v10` running golangci-lint v2.16.0, config [`.golangci.yml`](../.golangci.yml)) | Same rules as `make lint` |
| **Race** | `test-race` | Runs on a push to `main` that changes code, and on `workflow_dispatch`. Catches data races in `typereg` and codecs. The runner has a C compiler, so the race run uses the host `go` |

Pull requests do not run the **Race** job. A merge that changes code runs it on the push to `main`.

CI does not run `operational-template-schema-check`, [PROBE-111](specifications/conformance.md#probe-111--operational-template-corpus-round-trip)'s schema leg, which `make ci` runs. It needs `xmllint`, which the runner lacks, and installing it from the Ubuntu package mirrors failed whole CI runs while those mirrors were unreachable. Run it locally (`make operational-template-schema-check`, or `make ci`) on a change to the canonical XML codec, the operational template types or the corpus OPTs. The **Release** workflow still runs it, through `make ci`.

### Which jobs run

**Changed paths** sorts the changed paths into code and docs-only. A docs-only path is one that no Go test and no `make` check of the Go jobs reads. The patterns are in the **Detect code changes** step of `ci.yml`, and every path outside them is code. Some documents count as code because a Go test reads them: the module README, the quick start, the examples catalogue, the probe catalogue and the site's pages. A document added to or removed from `docs/specifications/` or `docs/adr/` is code as well, because `TestGodocCarriesNoSpecProcessIdentifiers` reads the file names there.

| Event | Verify, Test, Test (fused multiply-add), Lint | Race |
|---|---|---|
| Pull request | When a changed path is code | Never |
| Push to `main` | When the push changes `go.mod` or `ci.yml`, the files the cache keys hash | When the push changes code |
| `workflow_dispatch` | Always | Always |

A docs-only pull request runs **Changed paths** alone, and its `make spec-check` still checks the documents. A push to `main` runs the Go jobs only to refresh the caches that pull requests restore, because the pull request's last run already tested its merge result. To check `main` itself, dispatch the workflow on `main` (`gh workflow run ci.yml --ref main`). Do that after a Go patch release too: it moves the Go cache key without changing a file. When the changed paths cannot be listed, for example after a forced push, every job runs.

### CodeQL (default setup)

CodeQL runs through GitHub's [default setup](https://docs.github.com/en/code-security/code-scanning/enabling-code-scanning/configuring-default-setup-for-code-scanning), enabled in **Settings → Code security**, not from an in-repo workflow. It scans Go and GitHub Actions on every PR and every push to `main`, and its extractor handles the `go 1.27.0` module. Results land under **Security → Code scanning**.

An in-repo advanced workflow was tried and dropped: an advanced configuration and the default setup cannot both publish results, and the default setup already covers Go and Actions. If per-repo control is ever needed, disable the default setup first, then add a pinned `github/codeql-action` workflow that keeps the `actions` language alongside `go`.

### Codegen drift bot

The weekly workflow re-runs `make codegen-check` on a clean checkout. On failure it opens or comments on a single tracking issue labelled `bmm-drift`, then fails the workflow run. Follow the bump procedure in [`resources/bmm/README.md` § Updating](../resources/bmm/README.md#updating) when triaging. The workflow complements PR CI by catching generator-template drift between human-driven PRs.

## Local reproduction

```bash
make doctor      # toolchain diagnosis
make ci          # full PR gate (fmt, mod tidy, vet, test, lint, spec-check, fixture integrity, build)
make test-race   # optional; matches main-branch Race job (needs a C compiler, else Docker)
make docs-serve  # documentation site on http://127.0.0.1:8000 (needs Docker)
make docs-check  # strict MkDocs build plus the published-output assertions
```

Run `make help` for the full grouped list. Common targets:

| Group | Target | What it does |
|---|---|---|
| CI | `make ci` | Full PR gate (fmt, mod tidy, vet, test, lint, spec-check, bmm-check, its-xml-check, operational-template-schema-check, flat-check, corpus-pins-check, terminology-check, build) |
| Test | `make test` | Unit tests; depends on `codegen-check`, `aqlgen-check` and `termgen-check` |
| Test | `make test-fused` | Unit tests with `GOAMD64=v3`, which fuses multiply-add on amd64 as arm64 always does; on arm64, which fuses by default, it equals `go test`. On amd64 it needs an x86-64-v3 CPU, which Rosetta does not emulate |
| Test | `make test-race` | `-race` detector (main-branch job only). The detector needs cgo, so it runs on host Go 1.27.x only when the C compiler `go env CC` names is on `PATH`. Otherwise it runs in the dev container with cgo turned on for that run only (`make build-dev` builds the image) |
| Format | `make fmt-check` | Fail if `golangci-lint fmt --diff` (gofumpt + goimports) would change any file |
| Modules | `make mod-tidy-check` | Fail if `go mod tidy` would change `go.mod` / `go.sum` |
| Codegen | `make codegen-check` | BMM-generated tree matches `resources/bmm/` |
| Codegen | `make aqlgen-check` | Committed AQL parser matches `resources/aql/grammar/active/` (needs Docker) |
| Codegen | `make termgen-check` | `openehr/terminology/openehr_gen.go` matches the pinned `resources/terminology/openehr_terminology.xml`, `openehr_external_terminologies.xml` and `PropertyUnitData.xml`; regenerate with `make termgen` |
| Specs | `make spec-check` | `docs/specifications/traceability.yaml` paths and probes match the tree, and the generated REQ.md registry and `tests:` lists are current; also runs the vendored `sdd-check` gate (`scripts/sdd-check.py`) |
| Specs | `make sdd-check` | Prints the vendored gate's full report, warnings included (`spec-check` runs it too) |
| Specs | `make spec-kwdiff BASE=<ref>` | Per-file RFC 2119 keyword counts at `BASE` (default `origin/main`) and in the working tree, then each base keyword sentence no longer there word for word, beside the closest new sentence; `FILES="wire.md auth.md"` narrows it, `CHECK=1` fails when a file's counts change. Opt-in, not part of `make ci` |
| Specs | `make spec-generate` | Regenerate the REQ.md registry and the map's `tests:` lists (not a gate; `spec-check` fails until it is run) |
| Docs | `make docs-check` | Strict MkDocs build plus published-output assertions (needs Docker; fetches docs-theme). The `go get` tag it asserts on the install and landing pages is read from the first release heading in [`CHANGELOG.md`](../CHANGELOG.md); `DOCS_SYNC=docs-sync-offline` builds from the cached brand layer instead of refetching |
| Docs | `make docs-serve` | Live preview on `http://127.0.0.1:8000` |
| Fixtures | `make flat-check` | Offline `sha256` integrity of the pinned upstream FLAT corpus against its `MANIFEST.txt`; no network and no `curl`/`jq` needed, so it is safe in the gate. Catches a hand-edit to a vendored fixture whose whole value is being byte-identical to upstream. `make crossformat-check`, `make ehrbase-service-check` and `make reference-content-check` do the same for the PROBE-105 cross-format sets, the EHRbase server test templates and the openehr-reference-content templates, whose integrity also runs in `make test` |
| Fixtures | `make flat-drift` | The above **plus** a best-effort upstream-drift report (needs network; degrades with a note when offline). Dev helper, not a CI gate |
| Fixtures | `make corpus-pins-check` | Fails when an EHRbase corpus provenance file (the FLAT, cross-format and EHRbase server-template manifests, `AQL_SOURCE.txt`, `ROBOT_SOURCE.txt`) records a commit other than the one [`testkit/corpus/UPSTREAM_PINS.txt`](../testkit/corpus/UPSTREAM_PINS.txt) names for its repository. Offline |
| Fixtures | `make corpus-pins-drift` | The above **plus** how far each pin is behind its upstream branch (`git ls-remote`; needs network). Dev helper, not a CI gate |
| Fixtures | `make bmm-check` | Offline `sha256` integrity of the pinned BMM schemas against `resources/bmm/MANIFEST.txt`; also fails on a `*.bmm.json` the manifest does not list |
| Fixtures | `make bmm-drift` | The above **plus** a best-effort report of pinned files changed on ITS-BMM `master` and of newer schema versions (needs network). Dev helper, not a CI gate |
| Fixtures | `make its-xml-check` | Offline `sha256` integrity of the pinned ITS-XML schemas against `resources/its-xml/MANIFEST.txt` |
| Fixtures | `make its-xml-drift` | The above **plus** a best-effort report of whether ITS-XML `master` has moved past the pin and whether any vendored file changed there (needs network). Dev helper, not a CI gate |
| Fixtures | `make operational-template-schema-check` | [PROBE-111](specifications/conformance.md#probe-111--operational-template-corpus-round-trip)'s schema leg. Validates every `.opt` under `testkit/corpus/`, as written and as the SDK re-encodes it, against the pinned `AM/Release-1.4/Template.xsd`, read with its `targetNamespace` as `http://schemas.openehr.org/v1` from a temporary copy under the gitignored `.tmp/`. An OPT the schemas refuse as written is listed, with its reason, in the ratchet [`probe_111_schema_ratchet.txt`](../testkit/probes/template/probe_111_schema_ratchet.txt) and is not re-encoded; the target fails on an unlisted refusal and on a stale entry. Uses the host `xmllint` when there is one, else the dev image's (`make build-dev` after a Dockerfile change) |
| Fixtures | `make terminology-check` | Offline `sha256` integrity of the pinned openEHR Terminology against its `MANIFEST.txt` |
| Fixtures | `make terminology-drift` | The above **plus** a best-effort report of a newer upstream TERM release (needs network). Dev helper, not a CI gate |
| Specs | `make spec-context REQ=NNN` | Assemble the SDD context bundle for a REQ (dev/agent helper; not a CI gate) |
| Specs | `make probe-status` | Each PROBE's status and whether its test file exists (dev helper; not a CI gate) |
| Test | `make cdr-crosscheck` | Opt-in, and `make ci` does not run it: cross-checks the SDK's generated documents and the CDRs' own template examples against live CDRs ([§ REQ-082 *The CDR cross-check tool*](specifications/conformance.md#the-cdr-cross-check-tool)). Reads `OPENEHR_XC_TEMPLATES` (a directory of OPTs), `OPENEHR_LIVE_EHRBASE` and `OPENEHR_LIVE_FERROEHR` with their `_BASIC` credentials, and `OPENEHR_LIVE_ALLOW_MUTATING`. Without `OPENEHR_XC_TEMPLATES` it prints that it skipped and exits 0; with templates but no CDR, or without `OPENEHR_LIVE_ALLOW_MUTATING`, it generates and validates offline and skips the CDR stages. `-only REGEXP` in `ARGS` checks only the templates whose id matches, and the summary of such a run says it was filtered. Writes to a directory outside the repository that no other run has claimed (`-out` in `ARGS`, or `OPENEHR_XC_OUT`; by default a new one under the system temp directory), each record as it completes, so an interrupted run keeps them and writes a partial summary |
| Lint | `make lint` | `golangci-lint` on host if the binary was built with Go 1.27, else Docker (`LINT_IMAGE`) |

**Policy:** extend the [Makefile](../Makefile), not ad-hoc shell in workflows. CI and contributors share the same entry points ([AGENTS.md § Tooling & workflow](../AGENTS.md#tooling--workflow)).

### Lint configuration

- Config: [`.golangci.yml`](../.golangci.yml)
- Pin: `golangci/golangci-lint:v2.16.0-alpine` (Makefile `LINT_IMAGE` and the Dockerfile's `GOLANGCI_IMAGE`), and `v2.16.0` as the GitHub Action `version`. The oldest release this config works with is v2.15.0: `.golangci.yml` sets the `exhaustive` options `ignore-types` and `ignore-constants`, which v2.14.0 does not read, so it reports every `reflect.Kind` switch. Releases before v2.14.0 also fail every package with `could not load export data` against Go 1.27.2. `make lint` / `make fmt-check` use a host `golangci-lint` only when it is the pinned version and was built with Go 1.27 (a binary built with an older Go cannot load this module); otherwise they fall back to the pinned image.
- Generated files (the `// Code generated … DO NOT EDIT.` set) are skipped via `exclusions: generated: lax` in `.golangci.yml`

## Dependency updates

[`.github/dependabot.yml`](../.github/dependabot.yml) opens one pull request a week for the Go modules and one for the GitHub Actions. Each groups that week's version updates.

## Future CI (not yet wired)

| Check | When |
|---|---|
| `govulncheck ./...` | Before v1.0.0 or when non-stdlib deps land |
| Conformance probe runner (`testkit/probes/…`) | Dedicated job when live-backend modes are needed |

## See also

- [docs/releases.md](releases.md): version policy, tag checklist, `v1.0.0` gate
- [docs/ai-workflow.md § The loop](ai-workflow.md#the-loop), and [AGENTS.md § Before you hand back](../AGENTS.md#before-you-hand-back): what an agent checks before a change is done
- [resources/README.md](../resources/README.md): BMM pin and update procedure
- [docs/specifications/conformance.md](../docs/specifications/conformance.md): PROBE-NNN definitions (tests run via `make test` today)
