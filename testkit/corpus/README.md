# testkit/corpus

Vendored fixture documents for codec, validation, and probe tests: OPTs, compositions, RM samples, wire bodies, and reference goldens. They are checked in so CI does not need a sibling clone. Licences and provenance: [`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md); repository-wide inventory: [`LICENSING.md`](../../LICENSING.md).

**These are not REQ-082 Cassette-mode recordings.** Everything here is a request or response *body*: it carries no method, URL, header, or status code, so none of it can be replayed as an HTTP exchange. The Cassette mode that [REQ-082](../../docs/specifications/conformance.md#req-082--runnability) mandates records whole exchanges and lands under `testkit/recordings/`. Code reaches the fixtures through [`testkit/fixtures`](../fixtures/paths.go).

## Layout

```
corpus/
  UPSTREAM_PINS.txt                   # one commit per EHRbase upstream repository
  ROBOT_SOURCE.txt                    # commit the curated Robot fixtures came from
  templates/{template-id}.opt
  compositions/{template-id}.json
  compositions/{template-id}.xml      # when vendored
  rm/{name}.json | {name}.xml         # RM probe samples (ehrbase, leaf XML, …)
  submissions/{name}.json             # CONTRIBUTION POST wire (inline ORIGINAL_VERSION)
  its_rest/                           # ITS-REST / discovery wire
  webtemplate/{template-id}.opt       # OPT + EHRbase reference WebTemplate
    | {template-id}.webtemplate.json  #   golden (PROBE-075 / REQ-111 oracles)
  flat-conformance/                   # pinned upstream FLAT corpus (PROBE-086)
    MANIFEST.txt                      #   commit pin + per-file sha256
    templates/{name}.opt
    compositions/{name}.json          #   upstream-authored FLAT bodies
  crossformat/                        # pinned upstream cross-format sets (PROBE-105)
    MANIFEST.txt                      #   commit pins, per-file sha256, OPT pointers
    {set}/template.opt                #   absent when the OPT is vendored elsewhere
    {set}/canonical.json | canonical.xml | flat.json | structured.json
  ehrbase-service/                    # pinned EHRbase server test templates
    MANIFEST.txt                      #   commit pin + per-file sha256
    templates/{template-id}.opt       #   OPT only, no compositions
  reference/                          # pinned openehr-reference-content templates
    MANIFEST.txt                      #   commit pin (a released tag) + per-file sha256
    templates/{template-id}.opt       #   OPT only: generic EHR_STATUS, FOLDER, demographic parties
  aql/lint/{name}.aql                 # hand-written AQL lint inputs
  aql/suites/                         # pinned upstream AQL suites + their CSVs (PROBE-107)
    AQL_SOURCE.txt                    #   commit pin (authoritative — byte copies)
    EXCLUDED.txt                      #   generated: what upstream is not carried
    AQL/**/{suite}.robot              #   at its path under upstream tests/robot/
    _resources/test_data_sets/aql/fields_and_results/**/combinations/{name}.csv
```

Everything under `flat-conformance/` is a pinned subtree, machine-synced from
upstream at a recorded commit, so do not hand-edit it. Refresh with
`make flat-sync` and verify integrity with `make flat-check`
(an offline `sha256` check that `make ci` runs as a gate). `make flat-drift`
adds an upstream-drift report; it needs network and is a dev helper, not a gate. Resolve paths via
[`fixtures.FlatConformanceOpt`](../fixtures/paths.go) /
`fixtures.FlatConformanceFlat` / `fixtures.ListFlatConformance`. The rest of
this directory is curated by hand and is not covered by that manifest. The
EHRbase Robot integration-test subset records the upstream commit it was
ingested from in [`ROBOT_SOURCE.txt`](ROBOT_SOURCE.txt). That file is a
provenance pin, not a per-file `sha256` lock.

`aql/suites/` is a second pinned subtree, and the tree's one AQL corpus; do not
hand-edit it either. It mirrors upstream `tests/robot/`: the Robot AQL suites
sit under `AQL/` and the combination CSVs they read under `_resources/`, each a
byte copy at its upstream path, so its pin
([`AQL_SOURCE.txt`](aql/suites/AQL_SOURCE.txt)) fully determines their content.
Refresh with [`scripts/ingest-robot-aql.sh`](../../scripts/ingest-robot-aql.sh),
which also regenerates `EXCLUDED.txt`.

`crossformat/` is a third pinned subtree; do not hand-edit it either. See
[Cross-format sets](#cross-format-sets) below. `ehrbase-service/` is a fourth;
see [EHRbase server test templates](#ehrbase-server-test-templates).

Every corpus vendored from one EHRbase repository comes from one commit, the
line [`UPSTREAM_PINS.txt`](UPSTREAM_PINS.txt) holds for that repository; the
vendoring scripts read it, so none carries a pin of its own. `make
corpus-pins-check`, part of `make ci`, fails when a provenance file
(`flat-conformance/MANIFEST.txt`, `crossformat/MANIFEST.txt`,
`ehrbase-service/MANIFEST.txt`, `aql/suites/AQL_SOURCE.txt`,
`ROBOT_SOURCE.txt`) records another commit, and
`make corpus-pins-drift` reports how far each pin is behind its branch. To
re-pin, change the line and re-run every script the file lists for it.

Resolve paths via [`testkit/fixtures`](../fixtures/) (`TemplateOpt`, `CompositionJSON`, `CompositionXML`, `RMJSON`, `RMXML`, `SubmissionJSON`, `WebTemplateOpt`, `WebTemplateReference`, `AQLSuitesRoot`, `ListCrossFormatSets`).

Composition JSON uses template ids **without** `::{uuid}` suffixes.

**Probe vs on-disk.** Every vendored `*.json` under `compositions/` is in [`ListCompositionJSON`](../fixtures/discover.go) and PROBE-030. A file whose content carries a genuine RM-floor finding is held out of the `validation.ValidateRM` leg only (see Conventions). Vendored `*.xml` may be omitted from [`ListRMXML`](../fixtures/discover.go) via `compositionXMLExcluded` when canxml cannot round-trip it yet; the file stays for template and instance work.

## Cross-format sets

Each directory under [`crossformat/`](crossformat/) is one upstream composition given in two or more of canonical JSON, canonical XML, FLAT and STRUCTURED, with the OPT of its template. They are the input to PROBE-105. Both upstreams are Apache-2.0 (see [`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md)).

| Set | Template id | Formats | Source |
|---|---|---|---|
| `alternative_events` | `AlternativeEvents` | JSON, FLAT | openEHR_SDK |
| `consult_record` | `EHRN-ABDM-OPConsultRecord.v2.0` | JSON, XML, FLAT, STRUCTURED | integration-tests |
| `corona` | `Corona_Anamnese` | JSON, FLAT, STRUCTURED | openEHR_SDK |
| `ehrn_abdm` | `EHRN-ABDM-OPConsultRecord.v2.0` | JSON, FLAT | openEHR_SDK |
| `family_history` | `family_history` | JSON, XML | integration-tests |
| `multi_list` | `Multi_list` | FLAT, STRUCTURED | openEHR_SDK |
| `multi_occurrence` | `ehrbase_multi_occurrence.de.v1` | JSON, FLAT | openEHR_SDK |
| `nested` | `nested.en.v1` | XML, FLAT | integration-tests |
| `persistent_minimal` | `persistent_minimal.en.v1` | XML, FLAT | integration-tests |
| `test_all_types` | `test_all_types.en.v1` | JSON, FLAT | openEHR_SDK |

JSON and XML here are the canonical formats. Inside a set the files have fixed names: `template.opt`, `canonical.json`, `canonical.xml`, `flat.json` and `structured.json`. Three sets have no `template.opt`, because their OPT is already vendored in this tree byte for byte. `corona` uses `webtemplate/Corona_Anamnese.opt`, `nested` uses `templates/nested.en.v1.opt` and `persistent_minimal` uses `templates/persistent_minimal.en.v1.opt`; the manifest records each pointer and its `sha256`. `consult_record` and `ehrn_abdm` share a template id but not an OPT: the two upstreams carry different copies of it, and each set keeps its own.

A set holds at least two formats a PROBE-105 leg compares: canonical JSON and canonical XML, a canonical document and FLAT, or FLAT and STRUCTURED.

Only files that describe the same instance form a set, such as one file converted from the other, or both from one source. A value an upstream conversion lost or changed does not make two files different instances; the probe records it as a difference. The Robot canonical JSON for `nested` and `persistent_minimal`, and the Robot FLAT and STRUCTURED for `family_history`, are other instances of those templates, so they are not vendored.

Each set is at its source's commit in [`UPSTREAM_PINS.txt`](UPSTREAM_PINS.txt). [`crossformat/MANIFEST.txt`](crossformat/MANIFEST.txt) records both commits, and for every file its source, upstream path and `sha256`. To refresh, check out those commits in local clones of both upstreams, point `CROSSFORMAT_SDK_CLONE` and `CROSSFORMAT_ROBOT_CLONE` at them, and run `make crossformat-sync`. It refuses a clone that is not at its pin. `make crossformat-check` checks the vendored bytes offline. The tests in [`crossformat_test.go`](../fixtures/crossformat_test.go) check the same integrity under `make ci`. Resolve the sets with [`fixtures.ListCrossFormatSets`](../fixtures/crossformat.go).

## EHRbase server test templates

[`ehrbase-service/templates/`](ehrbase-service/templates/) holds ten operational templates from the tests of the EHRbase server, [`ehrbase/ehrbase`](https://github.com/ehrbase/ehrbase), under `service/src/test/resources/knowledge/`. Each is a byte copy named after its template id, and none comes with a composition. Three start with a byte-order mark, kept as upstream has it. The upstream is Apache-2.0 (see [`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md)).

| Template id | Upstream file, under `service/src/test/resources/knowledge/` |
|---|---|
| `careplan.v1` | `operational_templates/careplan.v1.opt` |
| `DiADeM Assessment.v0` | `operational_templates/DiADeM Assessment.v0.opt` |
| `IDCR  - Generic MDT Output Report.v0` | `opt/IDCR  - Generic MDT Output Report.opt` |
| `IDCR  - Laboratory Order.v0` | `operational_templates/IDCR  - Laboratory Order.opt` |
| `IDCR - End of Life Patient Preferences.v0` | `opt/IDCR - End of Life Patient Preferences.v0.opt` |
| `IDCR - Immunisation summary.v0` | `IDCR - Immunisation summary.v0.opt` |
| `IDCR - Medication List.v0` | `operational_templates/IDCR - Medication List.v0.opt` |
| `IDCR - Procedures List.v1` | `opt/IDCR - Procedures List.v1.opt` |
| `IDCR - Relevant contacts.v0` | `operational_templates/IDCR - Relevant contacts.v0.opt` |
| `IDCR - Service Request.v0` | `operational_templates/IDCR - Service Request.v0.opt` |

Two template ids have two spaces before the dash, as upstream writes them. [`fixtures.ListAllOPTs`](../fixtures/paths.go) lists the templates under the `ehrbase-service/` label, so the tests that read the whole corpus through it cover them: the generator's corpus ratchet (PROBE-027) and the compiled-path guards among them. PROBE-111 and its schema check walk the tree and cover them too.

The templates are at the `ehrbase/ehrbase` commit in [`UPSTREAM_PINS.txt`](UPSTREAM_PINS.txt). [`ehrbase-service/MANIFEST.txt`](ehrbase-service/MANIFEST.txt) records that commit, and for every file its upstream path and `sha256`. To refresh, check out that commit in a local clone of the upstream, point `EHRBASE_SERVICE_CLONE` at it, and run `make ehrbase-service-sync`. It refuses a clone that is not at the pin, and a file whose template id is not the one the table in [`scripts/ingest-ehrbase-service.sh`](../../scripts/ingest-ehrbase-service.sh) names for it. To add a template, add its line to that table and run the sync again. `make ehrbase-service-check` checks the vendored bytes offline, and the tests in [`ehrbase_service_test.go`](../fixtures/ehrbase_service_test.go) run the same check under `make ci`.

## Index by vendor

### Benchmark (internal)

| Template id | OPT | JSON | XML |
|---|---|:---:|:---:|
| `vital_signs` | yes | yes | — |
| `clinical_notes.v0` | yes | yes | — |
| `blood_pressure_strict_existence` | yes | — | — |

`clinical_notes.v0` was made by Medblocks together with CODE24; its OPT names its Medblocks author, and it is credited under CODE24 here.

`vital_signs` is an Ocean Template Designer export, edited here.
The export gave each OBSERVATION's `protocol`, each event's `state` and their `items` an existence of 1..1: the ADL 1.4 default where an archetype states none.
A document then had to carry those structures, and an empty `items` list, even with nothing to record, which some CDRs refuse.
This copy gives them the Reference Model's existence, 0..1.
`blood_pressure_strict_existence` keeps the export's reading: it is the export's blood pressure OBSERVATION alone, each existence as exported, so the generator, validator and codec tests of a list required by its existence alone still have a corpus template.

### CaboLabs (openEHR-SDK)

**License:** Apache 2.0 — [`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md), which pins the commit and each file's git blob.

| Template id | OPT | JSON | XML |
|---|---|:---:|:---:|
| `Vital signs monitoring` | yes | yes | — |

An Ocean Template Designer export from another author than `vital_signs`, on the current CKM archetypes: blood_pressure.v2, body_temperature.v2, pulse.v2, pulse_oximetry.v1 and respiration.v2 directly under the COMPOSITION's `content`, with a local `COMPOSITION.vital_signs_monitoring.v1`. Its composition holds all five OBSERVATIONs, and the protocol of its respiration OBSERVATION carries a present, empty `items`.

### openEHR CKM

**License:** CC-BY-SA, as CKM content — [`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md), which records the export and the rename.

| Template id | OPT | JSON | XML |
|---|---|:---:|:---:|
| `Vital signs CKM` | yes | — | — |

CKM's own *Vital signs* template, on the current archetypes: body_temperature.v2, blood_pressure.v2, body_mass_index.v2, height.v2, body_weight.v2, pulse.v2, respiration.v2 and pulse_oximetry.v1, each 0..1 directly under the COMPOSITION's `content`. Renamed here so its template id and its Web Template id, `vital_signs_ckm`, differ from `vital_signs`.

### Ripple (IDCR)

**License:** Apache 2.0 — [`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md), which pins the commit and the file's git blob.

| Template id | OPT | JSON | XML |
|---|---|:---:|:---:|
| `IDCR - Vital Signs Encounter.v1` | yes | — | — |
| `IDCR - Vital Signs Encounter - updated.v1` | yes | — | — |

The original Ocean Template Designer export: a `SECTION.vital_signs.v1` holding the earlier revisions of the vital-sign OBSERVATIONs (respiration.v1 with `CLUSTER.ambient_oxygen.v0`, pulse.v1, body_temperature.v1, avpu.v1, blood_pressure.v1, indirect_oximetry.v1, news_uk_rcp.v1) and `EVALUATION.clinical_synopsis.v1`. It constrains `is_integral` on a DV_PROPORTION, a function in the Reference Model.

`IDCR - Vital Signs Encounter - updated.v1` is the same template on the current CKM archetypes, assembled for this SDK from the original and the published archetypes: respiration.v2 with `CLUSTER.inspired_oxygen.v1`, pulse.v2, body_temperature.v2, acvpu.v1, blood_pressure.v2, pulse_oximetry.v1 and news2.v1, under the original `SECTION.vital_signs.v1`, with `EVALUATION.clinical_synopsis.v1`. It keeps the data points the original keeps, mapped by meaning, except the NEWS confounding factors, which news2.v1 does not carry.

### CODE24 (Cadasto)

**License:** MIT — [`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md).

| Template id | OPT | JSON | XML | Probes |
|---|---|:---:|:---:|---|
| `body_weight` | yes | yes | yes | round-trip |
| `BMI` | EHRbase (see below) | yes | yes | round-trip |
| `alternative_types.en.v1` | EHRbase (see below) | yes | yes | round-trip |
| `test_template_rename_node` | yes | yes | yes | round-trip |
| `test_template_rename_node_2` | yes | yes | yes | round-trip |
| `Episode.v2` | yes | yes | yes | round-trip |
| `Address.v2` | yes | yes | yes | round-trip |
| `Demonstration.v1` | yes | yes | yes | JSON and XML round-trip, RM floor held out (inverted `DV_INTERVAL` bounds) |
| `TestPerson.v2` | yes | yes | yes | JSON and XML round-trip, RM floor held out (null `CODE_PHRASE.code_string`) |
| `SocialeAnamnese.v1` | yes (`social.opt`) | — | — | no patient data |
| `Referral Request.v1` | yes | — | — | OPT only: instance generation (PROBE-027) and the polymorphic round trip in `openehr/instance` |

Two OPTs in this table are not CODE24's. `alternative_types.en.v1` is byte-identical to the EHRbase Robot `valid_templates/alternative_types/alternative_types.opt`, and `BMI` is the EHRbase server's `service/src/test/resources/knowledge/operational_templates/BMI.opt` with its byte-order mark and CRLF line endings removed. Both are Apache 2.0 and in EHRbase since 2019, before the CODE24 copies. Their compositions are CODE24's.

`social.opt` is an SDK-normalised Code24 export, not a byte-identical upstream pin. The normalisation rewrites the root element to `<template>`, leaves `xsi:type="OPERATIONAL_TEMPLATE"`, declares the `xsd` prefix that three `EXPR_LEAF` items use in `xsi:type="xsd:string"` but the export never declared, and rewrites the document language element, `T_ARCHETYPE_ROOT`, the wrapper template-id suffix, and the top-level archetype id. The SDK itself reads `T_ARCHETYPE_ROOT` as `C_ARCHETYPE_ROOT` ([REQ-176](../../docs/specifications/clinical-modeling.md#req-176--adl-14-operational-template-model)). The normalised file uses the `C_ARCHETYPE_ROOT` spelling because openEHR [`Template.xsd`](https://github.com/openEHR/specifications-ITS-XML/blob/master/components/AM/Release-1.4/Template.xsd) defines only that type, and because the SDK's alias tests rewrite it back to `T_ARCHETYPE_ROOT` in memory and compare the two parses.

### ehrbase (openEHR_SDK)

**License:** Apache 2.0 — [`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md) (pin `e07110a2d969d6971ff157b93288f64ee30764af`, the `ehrbase/openEHR_SDK` line of [`UPSTREAM_PINS.txt`](UPSTREAM_PINS.txt)).

**RM-only** (`rm/`, no OPT):

| File | RM root | Probes |
|---|---|---|
| `minimal_evaluation.json` | COMPOSITION | JSON round-trip, RM floor held out (`EVALUATION` without `archetype_details`) |
| `compo_with_nested_party_related.json` | COMPOSITION | JSON round-trip, RM floor held out (nested `SECTION` and `EVALUATION` without `archetype_details`) |
| `ehr_status_other_details_simple.json` | EHR_STATUS | JSON round-trip, RM floor held out (`EHR_STATUS` and its `other_details` without `archetype_details`) |
| `nested_folder.json` | FOLDER | JSON round-trip |
| `test_all_types.v1.xml` | COMPOSITION | XML round-trip |
| `simple_empty_folder.xml` | FOLDER | XML round-trip |

**Template triplets** (`templates/` + `compositions/`; `nested.en.v1` from openEHR_SDK test-data, the other four from its validation test resources, three of them under different upstream file names, listed in [`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md)):

| Template id | OPT | JSON | XML | Probes |
|---|---|:---:|:---:|---|
| `cluster-slot.ehrbase.org.v0` | yes | yes | — | round-trip |
| `nested.en.v1` | yes | yes | — | round-trip |
| `IDCR Problem List.v1` | yes | — | yes | XML round-trip |
| `IDCR - Laboratory Test Report.v0` | yes | — | yes | XML round-trip |
| `IDCR -  Adverse Reaction List.v1` | yes | — | yes | XML round-trip (upstream double space in id) |

**WebTemplate oracles** (`webtemplate/`, from commit `e07110a2d969d6971ff157b93288f64ee30764af`, the openEHR_SDK line of [`UPSTREAM_PINS.txt`](UPSTREAM_PINS.txt), as [`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md) records; file stems match `template_id`, and each OPT sits beside its reference WebTemplate golden except `test_all_types.en.v1`'s, which the cross-format set already vendors):

| Template id | Role | Size (OPT + golden) |
|---|---|---|
| `constrain_test` | PROBE-075 parity oracle (104/104). Pins **no** node name, so its golden carries **0** name predicates | 444 KB + 139 KB |
| `Corona_Anamnese` | REQ-111 oracle. It was the loud mode (`Build` → `ErrIDCollision`: four `SECTION.adhoc.v1` siblings; eight reused screening OBSERVATIONs under Symptome). Its golden carries 350 name-predicate segments over 213 `aqlPath`s. Since REQ-111 Phase 4 it builds and holds **230/230** structural parity | 1.2 MB + 230 KB |
| `GECCO_Diagnose` | REQ-111 oracle, silent mode. It always built, but it emitted bare paths where its golden carries 30 name-predicate segments over 24 `aqlPath`s (its three `/content` children have **distinct** archetype ids and are all predicated). Since REQ-111 Phase 4: **34/34** structural parity. The residuals are the golden's own `min=1` outlier (14 nodes) and one `DV_TEXT` leaf for a free-text and coded-text pair, which the export merges into a `DV_CODED_TEXT` leaf as the reference's code does (its `rmType` and inputs), both documented | 210 KB + 73 KB |
| `test_all_types.en.v1` | PROBE-075 oracle for an ACTION and for an ELEMENT with value types: the golden alone, its OPT being `crossformat/test_all_types/template.opt`. Parity is checked on two subtrees: the ACTION, where it pins the in-context `time` and the merged `ism_transition` node, its other deltas counted by category; and the EVALUATION's `choice` ELEMENT, exact | — + 62 KB |
| `language_test` | PROBE-075 oracle for a template in several languages: written in German, with English, Finnish and Syrian Arabic in its ontologies and description details. Parity on all **45** nodes, plus `languages` and every node's localized names and descriptions and every list item's localized labels; its 12 label deltas (two openEHR codes, ten units) are pinned by name | 236 KB + 108 KB |

The Corona pair is the largest fixture in the repo. That size is the cost of guarding the archetype-reuse-under-slot class with the real reference fixture instead of a synthetic cut-down.

### ehrbase (Robot integration-tests)

**License:** Apache 2.0 — [`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md). Ingest script: [`scripts/ingest-robot-fixtures.sh`](../../scripts/ingest-robot-fixtures.sh).

**Minimal entry** (`valid_templates/minimal/` + `xml_compositions/`):

| Template id | OPT | JSON | XML | Probes |
|---|---|:---:|:---:|---|
| `minimal_evaluation.en.v1` | yes | yes | yes | round-trip |
| `minimal_observation.en.v1` | yes | — | yes | XML only upstream |
| `minimal_admin.en.v1` | yes | — | yes | XML only upstream |
| `minimal_instruction.en.v1` | yes | yes | yes | round-trip |
| `minimal_action_2` | yes | yes | yes | round-trip (`minimal_action.en.v1` OPT does not compile) |

**Persistent:** `persistent_minimal.en.v1` (OPT + JSON + XML, round-trip).

**Constraint templates:** `clinical_content_validation` (OPT + JSON, round-trip; its OPT has the `ITEM_TABLE.rotated` constraint removed here, an attribute RM 1.2.0 does not define, and an ELEMENT `at0005` removed with its term definition: hand-added upstream directly under the `ITEM_SINGLE` with no `item` attribute, it was read by no parser and kept the OPT from validating against openEHR `Template.xsd`); `Test_dv_*` (28 OPT+JSON pairs, all round-trip in PROBE-030; the two `Test_dv_interval_*_open_constraint` samples have the RM floor held out for inverted bounds). Not vendored: `cardinality_of_section`, `composition_evaluation_test` (duplicate AQL on compile).

**Added at the `b4625fc` pin** (valid OPT + canonical JSON only): `family_history.v.1.2.3`, `my_spanish_template_v0`, `terminology_test.ehrbase.org.v1`, `terminology_test2.ehrbase.org.v1`.

**RM JSON** (`rm/`, flat names): 8 `ehr_status_valid_*` in PROBE-030/033 (excludes ECIS alternate wire), all with the RM floor held out (`EHR_STATUS` without `archetype_details`); 11 `ehr_status_invalid_*` on disk for client/validation work but excluded from probe discovery (`ehr_status_invalid_*` prefix); 19 `folder_*` including `folder_update_*`, all with the RM floor held out (a `FOLDER` whose `archetype_node_id` is an archetype id without `archetype_details`).

**Submissions** ([`submissions/`](submissions/README.md)): 47 CONTRIBUTION create payloads from `contributions/` (bulk `create_multiple_compositions` omitted). Decode them with `contribution.UnmarshalSubmission`, not into `rm.Contribution`.

**AQL suite corpus** ([`aql/suites/`](aql/suites/)), the tree's one AQL corpus: all 133 Robot AQL suites under upstream `tests/robot/AQL/` (`__init__.robot` included) and all 116 combination CSVs under `tests/robot/_resources/test_data_sets/aql/fields_and_results/**/combinations/`, every clause family's (27 of them are read by no suite), copied byte-exact to their paths relative to upstream `tests/robot/`. A suite's data file `${PROJECT_ROOT}/tests/robot/<rest>` is therefore `aql/suites/<rest>`, and PROBE-107 takes each query template from the suite that sends it. A probe over a subset, such as one clause family, reads it from here. Its own ingest, [`scripts/ingest-robot-aql.sh`](../../scripts/ingest-robot-aql.sh), vendors it on its own cadence, so it carries its own pin: [`AQL_SOURCE.txt`](aql/suites/AQL_SOURCE.txt). That pin is authoritative for the bytes, where `ROBOT_SOURCE.txt` above is best-effort. [`EXCLUDED.txt`](aql/suites/EXCLUDED.txt) is generated beside it and names all 1021 upstream files under `tests/robot/AQL/` and `tests/robot/_resources/test_data_sets/aql/fields_and_results/` that the corpus does not carry, each with a reason tag (`execution-semantics` for the expected-result JSON files, `not-a-suite` for the one non-suite file under `AQL/`). Both files are generated; do not hand-edit them.

### ehrbase (server tests)

**License:** Apache 2.0 — [`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md) (the `ehrbase/ehrbase` line of [`UPSTREAM_PINS.txt`](UPSTREAM_PINS.txt)). The ten OPT-only templates under `ehrbase-service/` ([EHRbase server test templates](#ehrbase-server-test-templates)), and the `BMI` OPT in `templates/`, whose compositions are CODE24's (see above).

### SDK (`rm/`)

| File | Role |
|---|---|
| `composition_minimal.xml` | Minimal COMPOSITION XML |
| `dv_quantity.xml` | Leaf `DV_QUANTITY` XML |

### SDK (`templates/`)

**License:** MIT, as the rest of the SDK ([`LICENSING.md`](../../LICENSING.md)). These OPTs were written for this SDK, in the layout Ocean Template Designer exports, and carry no third-party or clinical content: their archetype ids, codes and texts are synthetic. Each holds shapes that the CDR cross-check ([§ REQ-082 *The CDR cross-check tool*](../../docs/specifications/conformance.md#the-cdr-cross-check-tool)) found and that the generator and the validators now handle, so the corpus ratchet (PROBE-027) and the cross-check exercise them. They are OPT only: no composition is vendored for them. All five are COMPOSITION-rooted and compile, every generated document passes both validators under every policy and value fill, and none of them holds an ELEMENT under `Required`.

| Template id | Shapes it carries |
|---|---|
| `sdk_crosscheck_values.v1` | A C_STRING list with `list_open`. A C_DV_QUANTITY constrained by `property` alone. Date, time and date-time patterns that forbid a field (`yyyy-??-XX`, `HH:MM:XX`) or leave one optional. A mandatory and a disallowed `timezone_validity`. Date, time, date-time and duration ranges, the duration's excluding zero. A duration pattern in weeks alone. `DV_INTERVAL<DV_QUANTITY>` bounds with one side left without units, and with two unit lists that share one unit. SNOMED-CT codes whose terms the archetype defines under the bare code. A coded name whose text a C_STRING pins to its second code's term. |
| `sdk_crosscheck_structure.v1` | A 1..1 OBSERVATION under an optional `content`, whose HISTORY leaves its `events` optional. An optional `protocol` and `other_context` whose ITEM_TREE holds no item. `participations`, a SECTION's `items` and an INSTRUCTION's `activities` at existence 1..1 over optional children. A SECTION whose required `items` can hold only an ADMIN_ENTRY the OPT names no archetype for. An ACTIVITY `action_archetype_id` as a C_STRING with neither pattern nor list, and as a list. |
| `sdk_crosscheck_unwritten.v1` | Two ISM_TRANSITION alternatives of one ACTION, each constraining `name`, which the RM class does not have. An ELEMENT's `null_flavor`, spelt as in US English. An optional `feeder_audit` and `links`, which the generator has no writer for. |
| `sdk_crosscheck_siblings.v1` | Two uses of one OBSERVATION archetype under `content` that pin no name. Two ELEMENTs of one node id that pin no name and whose values differ in type. |
| `sdk_crosscheck_padded.v1` | `rm_type_name` and `rm_attribute_name` values broken onto a second line, as a pretty-printer that wraps long lines writes them. |

`reference/` holds the operational templates of [openehr-reference-content](https://github.com/Cadasto/openehr-reference-content), byte for byte at the released tag's commit `UPSTREAM_PINS.txt` names: the generic EHR_STATUS and FOLDER templates, `openEHR-EHR-EHR_STATUS.t_ehr_status.v1.0.0` and `openEHR-EHR-FOLDER.t_folder.v1.0.0`, and templates for the parties a demographic service holds (PERSON, ROLE, AGENT, ORGANISATION, GROUP). That repository holds the archetypes they are built from and checks each template with this SDK; here they reach the corpus ratchet (PROBE-027), PROBE-111 and the compiled-tree goldens through [`fixtures.ListAllOPTs`](../fixtures/paths.go), under `reference/`. `make reference-content-sync` re-vendors them from a local clone (`REFERENCE_CONTENT_CLONE`) after the pin moves, and `scripts/ingest-reference-content.sh verify`, which `make test` runs, holds them to their manifest. Every template took a new id upstream in v0.4.0, and in v0.5.0 the patient, care provider and organisation templates moved to a smaller v2.0.0 and the group to v1.0.1; none has been uploaded to EHRbase or FerroEHR under its current id. Neither checks an EHR_STATUS or a FOLDER against its template, FerroEHR checks a party against its template only where its configuration maps that template, and EHRbase serves no demographic API, so the SDK's own validator is what holds such an instance to them.

### ITS-REST

See [`its_rest/README.md`](its_rest/README.md).

## Conventions

- Fixtures are immutable inputs. Fix the codec or refresh from upstream; do not patch fixtures to make tests pass.
- New template: add `templates/` + `compositions/` files; update this table. A composition is never skipped wholesale to keep probes green. If its vendored content carries a genuine RM-floor finding independent of the round trip, it still joins the corpus. It is held out of PROBE-030's `validation.ValidateRM` leg only, and named with its finding in `probe030SkipFloor` in [`probe_030_canjson_round_trip.go`](../probes/serialize/probe_030_canjson_round_trip.go). Composition XML the canxml round trip does not exercise goes in `compositionXMLExcluded`, and an alternate-wire or deliberately invalid `rm/` sample in `rmJSONExcluded` / `rmJSONExcludedPrefixes`, both in [`discover.go`](../fixtures/discover.go).
