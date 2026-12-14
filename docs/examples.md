---
kind: guide
---

# Examples

If you are new to the SDK, run `go run ./cmd/examples/canonical_json` and then follow the [suggested learning order](#suggested-learning-order). Every example works offline. The REST ones run against a fake backend in the same process, so none needs a clinical data repository (CDR). [REST client](#rest-client) says which use an `httptest` server on a loopback address and which use a `sandbox` backend that opens no listener at all.

The 22 runnable programs under [`cmd/examples/`](../cmd/examples/) cover the major offline clinical-modeling and AQL workflows. They also cover REST calls for EHRs, compositions, demographic parties, AQL queries, templates and contributions, and two ways to authenticate: a SMART launch for an app with a signed-in user, and client credentials for a service with no user. They are **reference shapes**, not production tools. Each entry below ends with a **What to copy into your app** note. If you are here to build something, read that part.

Each entry says what the program shows, which packages it uses, how to run it, and what the output means. A program finds its bundled fixtures from anywhere in a clone, and a file path you pass it resolves from the working directory. Build them all with `make build` (or `go build ./cmd/examples/...`).

A few openEHR terms recur throughout. A **COMPOSITION** is the top-level clinical document. An **OPT** (operational template) is the deployable form of a template: every archetype it uses, flattened into one XML file with the template's constraints applied; it fixes which archetypes, nodes and value constraints a composition may contain. **Canonical JSON** is the openEHR REST wire format for those documents. **AQL** (Archetype Query Language) is the openEHR query language. A **Web Template** is the JSON form of a compiled OPT that form renderers and the FLAT / STRUCTURED simplified formats work from. The **RM floor** is the check against the Reference Model's own rules. The template-driven validators (`validation.ValidateComposition` and its siblings) include it; `validation.ValidateRM` runs it alone, for a root no template applies to.

The examples that read an OPT read it with `aom14.ReadOperationalTemplate` (package `openehr/aom/aom14`) into the operational template model, then compile it with `templatecompile.Compile`. The reader has two modes. By default it reads the shapes that templates in use write and their schema does not allow. A node type it does not know becomes a leaf with its subtree left out, which `canxml.WithUnmatched` reports, and a missing `xsi:type` is defaulted. It refuses, in every mode, four shapes: an integer past 32 bits, a `match_negated` of true, an infinite integer bound that admits no integer, and a `<definition>` typed as a slot or a primitive constraint. With `canxml.WithStrict()` it refuses those shapes and unmatched content. `templatecompile.WithStrict()` does the same for the compile step, which by default reads a blank `CONSTRAINT_REF`, a date bound that is not ISO 8601 and a `C_PRIMITIVE_OBJECT` with no item in a weaker form, and skips a default value it cannot place. Every example keeps the default mode, which suits reading real-world templates; a validator or code generator that must not see a node silently reduced passes both options. [opt-parse](#opt-parse) walks the steps from the file to a path lookup.

---

## At a glance

The Packages column lists the SDK packages each program imports, by short name (`canjson` is `openehr/serialize/canjson`, `discovery` is `smart/discovery`); each section below gives the full import paths. The `testkit/fixtures` helper that locates the bundled files is left out.

| Example | Network | Packages | Demonstrates |
|---|---|---|---|
| [canonical_json](#canonical_json) | No | `rm`, `canjson` | Decode canonical JSON → typed `Composition` |
| [canxml_roundtrip](#canxml_roundtrip) | No | `rm`, `canjson`, `canxml` | JSON ↔ XML cross-format round-trip |
| [opt-parse](#opt-parse) | No | `aom14`, `templatecompile`, `template` | Read and compile an ADL 1.4 OPT, look paths up |
| [primitive-validate](#primitive-validate) | No | `aom14`, `templatecompile`, `template`, `constraints` | Single values against one OPT leaf constraint |
| [validate-composition](#validate-composition) | No | `aom14`, `templatecompile`, `validation`, `rm`, `terminology` | In-memory composition vs the RM and an OPT |
| [validate-from-json](#validate-from-json) | No | `aom14`, `templatecompile`, `validation`, `rm` | Wire bytes → decode and validate in one call |
| [generate-example](#generate-example) | No | `aom14`, `templatecompile`, `instance`, `canjson`, `rm` | OPT → generated RM instance → JSON |
| [aql-build](#aql-build) | No | `aql`, `aql/contain` | Struct + verb builders → byte-identical AQL; nested CONTAINS + in-text paging; opt-in RM containment check |
| [aql-parse-structured](#aql-parse-structured) | No | `aql`, `aql/parse` | Parse AQL → structured tree, print each clause, emit canonical text back |
| [lint-aql](#lint-aql) | No | `aql`, `aom14`, `templatecompile`, `validation`, `aqlvalidation` | AQL lint through `aqlvalidation.Validate`: syntax, shape, RM, template |
| [compile-build-validate](#compile-build-validate) | No | `aom14`, `templatecompile`, `composition`, `validation`, `canjson`, `rm` | Compile → build → round-trip → validate, public imports only |
| [template-explore](#template-explore) | No | `aom14`, `template`, `templatecompile` | Walk a compiled OPT: structure tree + leaf paths |
| [webtemplate-export](#webtemplate-export) | No | `aom14`, `templatecompile`, `template/webtemplate` | Compiled OPT → Web Template JSON |
| [flat-roundtrip](#flat-roundtrip) | No | `serialize/simplified`, `aom14`, `template/webtemplate`, `templatecompile`, `canjson`, `validation`, `rm` | COMPOSITION ↔ FLAT / STRUCTURED simplified formats + template-aware `WithTemplate` decode |
| [ehr_create](#ehr_create) | Fake (`httptest`) | `discovery`, `transport`, `client/ehr` | Smallest REST create path |
| [contribution-build](#contribution-build) | Optional fake (`-commit`) | `client/ehr/contribution`, `client`, `client/ehr`, `canjson`, `rm`, `discovery`, `transport` | Multi-version `Contribution_create` assembly, optionally committed |
| [definition-lifecycle](#definition-lifecycle) | Fake (`sandbox`) | `client/definition`, `aom14`, `templatecompile`, `discovery`, `transport`, `sandbox` | Upload, list, download and compile a template; the server's copy vs the local compiled handle |
| [composition-crud](#composition-crud) | Fake (`sandbox`) | `client/ehr/composition`, `client`, `client/ehr`, `rm`, `rmpath`, `canjson`, `discovery`, `transport`, `sandbox` | Save, read, update; a stale `If-Match` refused with 412 |
| [demographic-crud](#demographic-crud) | Fake (`sandbox`) | `client/demographic`, `client`, `rm`, `canjson`, `canxml`, `discovery`, `transport`, `sandbox` | PERSON create, read in JSON and XML, update; item tags; an earlier version read back |
| [query-execute](#query-execute) | Fake (`sandbox`) | `aql`, `client/query`, `rm`, `typereg`, `discovery`, `transport`, `sandbox` | Execute bound AQL, decode a RESULT_SET cell into a typed value, classify a refusal |
| [smart-launch](#smart-launch) | Fake (`httptest`) | `auth/smart`, `auth`, `discovery` | Standalone PKCE launch; **state + verifier persistence** across the redirect |
| [service-auth](#service-auth) | Fake (`sandbox`) | `auth/clientcreds`, `auth`, `client/system`, `discovery`, `transport`, `sandbox` | OAuth 2.0 client credentials for a backend service; the cached token reused |

---

## Building blocks

### canonical_json

**Purpose:** Decode an openEHR COMPOSITION from canonical JSON into the typed `rm.Composition` struct and print a few of its fields. This is the smallest useful program in the SDK: no HTTP, no auth, no discovery, just bytes in and Go structs out.

```bash
go run ./cmd/examples/canonical_json
go run ./cmd/examples/canonical_json composition.json
```

**Packages:** `openehr/rm`, `openehr/serialize/canjson` (plus `testkit/fixtures`, which locates the fixture)

**Fixture:** `testkit/corpus/compositions/body_weight.json` by default; name a canonical-JSON COMPOSITION file to decode that one instead

**Sample output:**

```text
composition: archetype_node_id=openEHR-EHR-COMPOSITION.encounter.v1
  name="body_weight"
  language=nl (terminology=ISO_639-1)
  territory=NL
  category=event
  content items=1
OK: canonical-JSON Composition decoded from body_weight.json
```

`archetype_node_id` names the archetype the document is built on. `language` and `territory` are CODE_PHRASE values: a code plus the terminology it comes from. `category` is the composition category from the openEHR terminology, and `content items` counts the entries (observations, evaluations, ...) the document carries.

**What to copy into your app:** `canjson.Unmarshal(body, &composition)` into an `rm.Composition`. The codec reads the `_type` discriminator on every object and fills the matching `rm` struct, polymorphic children included, so you never switch on `_type` yourself. A decode error means the bytes are not well-formed canonical JSON; report it before any template gets involved. A member held as an interface, such as `Name`, is nil when the document leaves it out, so check it before calling its methods.

---

### canxml_roundtrip

**Purpose:** Take one COMPOSITION through both canonical formats and back: JSON to structs, structs to canonical XML, XML back to structs, structs to JSON. The program then compares the JSON it started from with the JSON it ended with, which shows that the two codecs (`canjson` and `canxml`) describe the same document.

```bash
go run ./cmd/examples/canxml_roundtrip
```

**Packages:** `openehr/rm`, `openehr/serialize/canjson`, `openehr/serialize/canxml`

**Fixture:** same `body_weight.json` fixture as `canonical_json`.

**Sample output:**

```text
input JSON: 10947 bytes
canonical XML: 4961 bytes
  preview: <composition xmlns="http://schemas.openehr.org/v1" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" archetype_node_id="openEHR-EHR-COMPOSITION.encounter.v1"><name xsi:type="DV_TEXT"><value>body_w...
re-encoded JSON: 4626 bytes
OK: JSON ↔ XML cross-format round-trip preserves the Composition structurally
```

The byte counts differ because the fixture is pretty-printed and the SDK's encoders are compact; the comparison is on the decoded content, not on the bytes. In the XML, the JSON `_type` discriminator becomes `xsi:type` and the element names match the JSON keys. Before comparing, the program encodes its starting point through `canjson` too, so both sides are spelled the same way: `canjson` leaves out a member that holds no value instead of writing it as `null`.

**What to copy into your app:** `canxml.Marshal` / `canxml.Unmarshal` are drop-in counterparts of the `canjson` pair. When you compare documents that crossed formats, encode both sides through the same codec and compare the parsed trees rather than the bytes, as `sameJSON` in the program does.

---

### opt-parse

**Purpose:** Read an ADL 1.4 operational template (OPT), compile it, and look around inside it: identity, provenance metadata, the root node with its attributes, and path lookup. Nothing here needs a network.

```bash
go run ./cmd/examples/opt-parse
go run ./cmd/examples/opt-parse path/to/template.opt
```

**Packages:** `openehr/aom/aom14`, `openehr/templatecompile`, `openehr/template`

**Surfaces shown:**

- `aom14.ReadOperationalTemplate`, which reads the OPT into the operational template model, by default reading a node type it does not know as a leaf without its subtree, which `canxml.WithStrict()` refuses
- the model's `TemplateID`, `Concept`, `UID`, `Language`, `Description` and `Annotations`
- `templatecompile.Compile`, `Compiled.Root`, and the `CompiledNode` and `CompiledAttribute` of the compiled tree, declared and implicit attributes alike
- `template.ParsePath`, `Compiled.ValidatePath`, `Compiled.Resolve`, `templatecompile.WithStrictPaths`, `template.ErrAmbiguousPath`

**Default fixture:** `testkit/corpus/templates/vital_signs.opt`

**Sample output:**

```text
template_id : vital_signs
concept     : vital_signs
uid         : a4571722-13bb-43f2-b9a2-9d0e9aaa7745
language    : en
lifecycle   : Initial
authors     : map[Original Author:Not Specified]
root        : COMPOSITION [at0000]
archetype   : openEHR-EHR-COMPOSITION.encounter.v1
attributes  :
  category (single, children=1)
  content (multiple, children=4)
implicit    : name, archetype_node_id, language, territory, composer
Resolve(/content): OBSERVATION [at0000] archetype=openEHR-EHR-OBSERVATION.blood_pressure.v1
strict      : /content is ambiguous (multiple children)
strict      : Resolve(/content[openEHR-EHR-OBSERVATION.blood_pressure.v1]): OBSERVATION [at0000]
```

The identity and provenance lines come from the model; the rest comes from the compiled template. The root is the COMPOSITION archetype the template is built on. `content` is the attribute that holds its clinical entries and has four child nodes here. The `implicit` line names the attributes the Reference Model requires and the OPT leaves out: the compile adds them with no child, and a composition builder fills them. `Resolve(/content)` takes the first child by default. With `WithStrictPaths` the same lookup returns `ErrAmbiguousPath`, and a predicate such as `/content[openEHR-EHR-OBSERVATION.blood_pressure.v1]` says which child the caller means; the program builds that predicate from the child's archetype id and resolves it strictly. Given a template whose root has nothing under `/content`, such as a demographic one, the program looks up the root's first attribute with a child instead and prints a `lookup` line that says so.

**What to copy into your app:** `aom14.ReadOperationalTemplate` then `templatecompile.Compile`, once per template; by default the reader reads a node type it does not know as a leaf without its subtree, and `canxml.WithStrict()` on the reader with `templatecompile.WithStrict()` on `Compile` refuse such readings. Read identity and provenance from the model and the structure from the compiled tree. Call `template.ParsePath` once per path: it needs no template, so the same `Path` works on every compiled template. Then call `Compiled.ValidatePath` for a precondition check or `Compiled.Resolve` for the node itself. Validators and code generators should pass `templatecompile.WithStrictPaths()` and handle `template.ErrAmbiguousPath` with `errors.Is`, so a path never silently resolves to the wrong child.

---

### primitive-validate

**Purpose:** Validate single values (a `DV_QUANTITY` magnitude and units) against one leaf constraint of an OPT, without building a composition. The embedded OPT constrains a DV_QUANTITY to a magnitude of 0..300 in `mm[Hg]`; the program reads it with `aom14.ReadOperationalTemplate`, compiles it with `templatecompile.Compile`, resolves that leaf by path in the compiled template and checks three values against it, two of which fail on purpose.

```bash
go run ./cmd/examples/primitive-validate
```

**Packages:** `openehr/aom/aom14`, `openehr/templatecompile`, `openehr/template`, `openehr/template/constraints`

**Fixture:** none; the minimal OPT is embedded in the program.

**Sample output:**

```text
template_id : example_primitive
constraint  : constraints.DvQuantity at /content
  in-range               OK
  out-of-range magnitude 1 violation(s)
    [out_of_range] magnitude outside [0..300] for units "mm[Hg]" (submitted: 500)
  unknown unit           1 violation(s)
    [unit_unknown] units not in allowed [mm[Hg]] (submitted: psi)
summary     : 2/3 cases failed validation (expected for demo)
```

Each violation carries a `Code`, the stable identifier a program branches on, and a `Detail`, the explanation for people. `Detail` names the clause that failed and never repeats the submitted value, so it is safe to log or return to a client. The value sits in `Value`, which prints as `[redacted]` whenever it holds one; `Value.Reveal()` returns the value itself, and the demo calls it on its own input to print the `(submitted: …)` part.

**What to copy into your app:** read the OPT with `aom14.ReadOperationalTemplate` and compile it with `templatecompile.Compile`, resolve the leaf with `template.ParsePath` and `Compiled.Resolve`, and read the node's `PrimitiveConstraint()` (nil on a structural node). `constraint.Validate(constraints.QuantityValue{Magnitude: m, Units: u})` returns nil when every clause holds, otherwise one `Violation` per failed clause. Use this for field-level checks in a form; use the composition validators when you hold a whole document.

---

### validate-composition

**Purpose:** Build a composition in memory as plain Reference Model structs, compile an OPT, and validate the composition with one call, `validation.ValidateComposition`, which checks the template constraints and the RM floor together. This is the smallest validation path: no JSON, no HTTP, just typed RM values, a compiled template, and the list of issues the call returns. [validate-from-json](#validate-from-json) runs the decode-and-validate entry, `validation.ValidateJSON`, on a document and lists what each check covers.

```bash
go run ./cmd/examples/validate-composition
go run ./cmd/examples/validate-composition path/to/template.opt
go run ./cmd/examples/validate-composition -invalid   # clear a required attribute first
```

**Packages:** `openehr/rm`, `openehr/aom/aom14`, `openehr/templatecompile`, `openehr/terminology`, `openehr/validation`. **No `internal/` import.**

It uses the same public `templatecompile.Compile` bridge as [compile-build-validate](#compile-build-validate), so the program can be copied into another module unchanged.

**Default fixture:** `vital_signs.opt`, with a hand-built composition that is valid: an encounter holding one blood-pressure OBSERVATION with a systolic reading, the patient's position and the device used. Besides what the template asks for, it carries what the Reference Model requires: `archetype_details` on the COMPOSITION, the OBSERVATION and the device CLUSTER, a value rather than a null flavour on every ELEMENT, and at least one item in the CLUSTER.

**Sample output:**

```text
template             : vital_signs (vital_signs.opt)
compiled             : root COMPOSITION
validation           : OK, no issues
```

With `-invalid` the program clears the composition's category before validating, and exits 1. The Reference Model and the template both make `category` mandatory; both checks find it missing, and the result reports one `required` issue at `/category`. The RM floor also reports `code_not_in_value_set` at `/category/defining_code`, because an empty code is in no composition category of the openEHR terminology.

**What to copy into your app:** compile once (`templatecompile.Compile(opt)`) and reuse the `*Compiled` for every composition. Call `validation.ValidateComposition(comp, compiled)` and accept the composition when the result is OK: that one call checks the template constraints and the RM floor, and reports a defect both find once, so there is no second call to make. Validation collects every issue rather than stopping at the first; read `result.OK` for the verdict and `result.Issues` for the list, each with `Path` (where), `Code` (the stable identifier to branch on) and `Detail` (the explanation). Look coded labels up in `openehr/terminology` (`terminology.CompositionCategory.Rubric("433")`) instead of typing them next to the code, so the two cannot drift apart.

---

### validate-from-json

**Purpose:** Validate a COMPOSITION that arrives as canonical JSON, the way a CI check or an inbound gateway would: read the bytes, compile the OPT, and decode and validate the document with one call that lists every issue it finds.

```bash
go run ./cmd/examples/validate-from-json
go run ./cmd/examples/validate-from-json -corpus           # demo data with expected issues
go run ./cmd/examples/validate-from-json comp.json tmpl.opt # your own files
```

**What the call checks:** `validation.ValidateJSON(body, &composition, compiled)` decodes the bytes into an `rm.Composition`, reads the document for the members it leaves out, and applies two layers of checks in one walk over the composition, returning every finding in one result. `composition` holds the decoded value afterwards, so the program prints from it without decoding twice. A document that does not decode, such as malformed JSON or a root that is not a JSON object, is one `invalid_shape` issue at `/` and a failed result, with the decode error in the issue's `Value`.

| Check | What it checks |
|---|---|
| Template constraints | What the OPT declares, node by node: existence, cardinality, RM type, archetype identity and value constraints |
| RM floor | The openEHR Reference Model itself, over every part of the composition the template admits, the parts the OPT does not model included: the attributes the RM makes mandatory on every node, and the RM's own rules for each type, such as an ELEMENT carrying exactly one of a value or a null flavour, and every archetype root carrying `archetype_details` that names its archetype |
| Members the document leaves out | A mandatory number, boolean or value struct, such as `DV_QUANTITY.magnitude`, that the document leaves out or sends as `null`. It decodes to its zero value, so the decoded composition cannot show it absent; the call reads the document and reports it `required` at the member's path |

At each node the walk first asks whether the template admits the content there, then applies both layers, so the findings follow the document. Content the template refuses, such as an entry a slot does not allow, is reported once and not entered, so nothing inside it is checked; a rule of the node that holds it still reads it and reports at that node, as an ELEMENT carrying both a value and a prohibited null flavour shows. A missing attribute two checks find is reported once. An issue from the template or the Reference Model names its `Layer`; a guard such as `nil_root`, a walk condition such as `max_depth` and a document that does not decode carry none. A composition that passes is valid against the template and the Reference Model rules the floor checks. `validation.ValidateComposition` runs the two layers on a composition already in memory, where there is no document to read for the members it leaves out, and `validation.ValidateRM` runs the floor alone, for a root no template applies to.

**Flags:**

| Flag | Effect |
|---|---|
| `-corpus` | Validate `testkit/corpus/compositions/vital_signs.json`, demo data that reports issues, instead of the clean local fixture |
| `-cassette` | Deprecated spelling of `-corpus`, kept so older scripts keep working |

The exit status lets the command gate a pipeline. It is 0 when validation reports no error, and 1 when it does. A composition that does not decode is one of those outcomes: its `invalid_shape` issue prints under `validation` and the status is 1. The status is also 1 when the program cannot run: a missing or unreadable file, an OPT that does not read or compile, or the wrong number of file arguments. A bad flag exits with status 2. Both failure cases exit 1, but they print differently: a program error is logged on stderr and stops the run, while validation issues print on stdout under `validation`.

**Default JSON fixture:** `cmd/examples/validate-from-json/testdata/minimal_blood_pressure.json`, a hand-made composition that is valid against `vital_signs.opt`. Its generator, `gen_fixture.go` in the same directory, refuses to write a fixture that fails validation.

**Packages:** `openehr/rm`, `openehr/aom/aom14`, `openehr/templatecompile`, `openehr/validation`. **No `internal/` import.**

**Sample output:**

```text
json                 : minimal_blood_pressure.json (2928 bytes)
template             : vital_signs (vital_signs.opt)
composition          : archetype_node_id=openEHR-EHR-COMPOSITION.encounter.v1 content_items=1
validation           : OK, no issues
result               : valid, no error found
```

With `-corpus` validation reports 3 issues, one `path [code] detail` line each: a magnitude out of range (`primitive_out_of_range`) and two units the template does not allow (`primitive_unit_unknown`). All 3 come from the template constraints; the RM floor finds nothing wrong in this document, and it leaves out no member the Reference Model makes mandatory. The result line says the composition is not valid, and a note says the issues are expected. The two checks catch different things: the RM floor accepts those values, and the template does not. The reverse holds too: a composition with no `archetype_details` on its COMPOSITION or an ENTRY, or with an ELEMENT that has neither a value nor a null flavour, can meet the template constraints and fail on the RM floor. That is why the one call runs both.

**What to copy into your app:** the steps in order: read the bytes, `aom14.ReadOperationalTemplate` plus `templatecompile.Compile` once per template, then `validation.ValidateJSON(body, &composition, compiled)`, which decodes and validates in one call and leaves the decoded value in `composition`. A document that does not decode comes back as an `invalid_shape` issue at `/`, not as an error, so there is no separate decode step to handle. Accept the document when the result is OK, map that to your exit status, and print `result.Issues`. Decoding with `canjson.Unmarshal` and then calling `validation.ValidateComposition` would miss a mandatory number, boolean or value struct the document leaves out, because it decodes to its zero value. If you decode yourself, collect the `canjson.Pointer` values that `canjson.WithMissing` reports and pass them to `validation.Validate` through `validation.WithMissingPointers`, so those members are reported too. For canonical XML the same call is `validation.ValidateXML`. By default the reader reads a node type it does not know as a leaf without its subtree, so a validator that must not check against a template whose constraints were partly dropped passes `canxml.WithStrict()` to the reader and `templatecompile.WithStrict()` to `Compile`, which refuse such readings. The same compiled template also feeds the composition builder, the instance generator and the AQL lint.

---

### generate-example

**Purpose:** Generate an RM instance from an OPT and print it as canonical JSON. The template alone decides the shape of the document: the SDK creates every node the template requires and fills the leaves with placeholder values. Seeders and fixture generators use this shape.

```bash
go run ./cmd/examples/generate-example
go run ./cmd/examples/generate-example \
  -opt testkit/corpus/templates/vital_signs.opt \
  -territory NL \
  -composer-name "Test Composer" \
  -policy large
go run ./cmd/examples/generate-example \
  -opt testkit/corpus/webtemplate/language_test.opt \
  -language de
```

**Flags:**

| Flag | Default | Values |
|---|---|---|
| `-opt` | `vital_signs.opt` fixture | Path to an ADL 1.4 OPT |
| `-policy` | `medium` | `required`, `medium` or `large`, listed below; `minimal` is another name for `required`, and `complete` for `large`. Case does not matter |
| `-territory` | `NL` | ISO 3166-1 code; a COMPOSITION root requires one |
| `-composer-name` | `Example Composer` | Name recorded as the composition's composer |
| `-language` | the template's own language | ISO 639-1 code of the document's language; names, coded texts and ordinal symbols take the template's terms in it where the template translates them |

The policies:

- `required` builds the data points the template makes mandatory, a composition's context, and one member of each entry the content names, with the sections that lead to it, each with only its mandatory parts. Elsewhere it builds an optional list where the list holds a mandatory item, not where only the list's minimum item count asks for an item.
- `medium` also builds every attribute the template constrains, with a member of each optional archetype under it whose content the template describes, and of a further use of one archetype only where that use holds another archetype.
- `large` builds every attribute and a member of every optional archetype the template names, each of several uses of one archetype included, named or not. It builds two members of each node that may occur more than once, within the list's maximum item count. Where the template does not name them, it also writes a composition's `feeder_audit`, a context's `end_time`, `health_care_facility` and one participation, an entry's `provider` and one other participation, and an activity's `timing`.

`required` and `medium` are the ITS-REST template example's `detail_level` levels of those names. `large` is the SDK's `complete` level: the ITS-REST `complete` level shows every data point the template allows, as guidance, while every document `large` builds still meets the template and the RM. Under every policy:

- No optional node is built whose only content the template leaves undescribed, such as a cluster that holds nothing but an open slot.
- No optional structure is built that would hold no item, such as a protocol whose tree holds nothing but an open slot.
- No `uid` is written that the template does not require, on a composition, an entry or a party alike, so the server that stores the document gives it its id.
- Every primitive leaf holds its example value, or the default value the template sets, and a value the template leaves open gets one that carries a meaning, such as an element's name as its text.

**Packages:** `openehr/aom/aom14`, `openehr/templatecompile`, `openehr/instance`, `openehr/rm`, `openehr/serialize/canjson`. **No `internal/` import.**

The output is one line of JSON. Each run gets a wall-clock context start time, and fresh ids wherever it writes one, so two runs are never byte-identical; that is why this entry shows no sample block. Pipe the output to a file or into `validate-from-json` to see that generated data passes validation, the template constraints and the RM floor:

```bash
go run ./cmd/examples/generate-example -policy medium > /tmp/generated.json
go run ./cmd/examples/validate-from-json /tmp/generated.json testkit/corpus/templates/vital_signs.opt
```

**What to copy into your app:** `aom14.ReadOperationalTemplate` plus `templatecompile.Compile`, then `instance.Generate(ctx, compiled, instance.Options{Policy: ..., Language: ..., Territory: ..., Composer: ...})`; leave `Language` empty for the template's own language. By default the reader reads a node type it does not know as a leaf without its subtree, so the generated instance lacks that subtree; a generator that must not see a node reduced passes `canxml.WithStrict()` to the reader and `templatecompile.WithStrict()` to `Compile`, which refuse such readings. `Generate` returns the root as `any`, because a template can be rooted on any archetypeable type; `canjson.Marshal` encodes it as is, and `instance.AsComposition` (with siblings for the other root types) gives you the typed value. Optional RM strings are pointers, hence `new(name)` for the composer name. An unknown policy name is an error, so a typo on the command line does not silently pick a default. For two byte-identical runs, fix `Options.Now` and pass `UIDSource: instance.UIDsFrom(rand.NewPCG(1, 2))`; under `ValueFill: instance.RandomFill`, also pass a `ValueSource` built on a source of its own. `composition.NewSkeleton` takes the same through `WithNow`, `WithUIDSource` and `WithValueSource`.

---

### aql-build

**Purpose:** Build AQL queries with `openehr/aql` and print the text each one produces. The builder only produces text and never talks to a server; executing a built query is the job of `openehr/client/query`.

The program shows three things. First, the same query built two ways, with the chained `aql.Builder` and with free-standing verb functions, producing byte-identical text. Second, the containment algebra (`aql.Class` / `Contains` / `NotContains` / `ContainsOr`) for nested CONTAINS clauses, together with in-text paging (`LimitInline` / `OffsetInline`). Third, `Builder.VerifyContainment`, the opt-in check of whether the classes in a query can contain one another under the openEHR Reference Model (RM); `Build` never asks that question. The check runs over a clean containment tree and over one that is well-formed AQL but can never return a row.

```bash
go run ./cmd/examples/aql-build
```

**Packages:** `openehr/aql`, `openehr/aql/contain`

**Sample output:**

```text
struct-builder : SELECT o FROM EHR e CONTAINS COMPOSITION c CONTAINS OBSERVATION o[openEHR-EHR-OBSERVATION.body_temperature.v2] WHERE e/ehr_id/value = $ehr_id AND o/data[at0002]/events[at0003]/data[at0001]/items[at0004]/value/magnitude > 37.5
verb-functions : SELECT o FROM EHR e CONTAINS COMPOSITION c CONTAINS OBSERVATION o[openEHR-EHR-OBSERVATION.body_temperature.v2] WHERE e/ehr_id/value = $ehr_id AND o/data[at0002]/events[at0003]/data[at0001]/items[at0004]/value/magnitude > 37.5
byte-identical : true

containment algebra + in-text paging:
  SELECT c FROM EHR e CONTAINS COMPOSITION c CONTAINS ((OBSERVATION o[openEHR-EHR-OBSERVATION.body_temperature.v2] NOT CONTAINS CLUSTER cl) OR EVALUATION ev) WHERE e/ehr_id/value = $ehr_id ORDER BY c/context/start_time/value DESC LIMIT 20 OFFSET 40
  envelope paging unused — Fetch/Offset stay zero: 0 0

containment verification (opt-in; Build never runs it):
  == containment algebra ==
  SELECT c FROM EHR e CONTAINS COMPOSITION c CONTAINS ((OBSERVATION o[openEHR-EHR-OBSERVATION.body_temperature.v2] NOT CONTAINS CLUSTER cl) OR EVALUATION ev) WHERE e/ehr_id/value = $ehr_id ORDER BY c/context/start_time/value DESC LIMIT 20 OFFSET 40
  result : no findings — every containment step is admissible under the pinned RM

  == RM-impossible query ==
  SELECT ev FROM OBSERVATION o CONTAINS EVALUATION ev[openEHR-EHR-OBSERVATION.body_temperature.v2]
  aql_archetype_class_mismatch
    archetype openEHR-EHR-OBSERVATION.body_temperature.v2 does not conform to declared class EVALUATION, so this class expression can never match
  aql_impossible_containment
    no containment route under the pinned RM connects OBSERVATION to EVALUATION, so this CONTAINS can never match
```

In the first section the verb style gives its clauses in a different order on purpose; the emitter fixes the clause order, so the text still comes out identical. `$ehr_id` is a placeholder from `aql.Param` that is bound at execution time. In the second section the in-text `LIMIT 20 OFFSET 40` leaves the envelope fields `Fetch` and `Offset` at zero. In the third, each finding carries a stable `Code` and a `Detail`; the RM-impossible query builds and emits like any other, because `Build` only answers whether the AQL is well-formed.

**What to copy into your app:** compose with the style you prefer; bind caller data with `aql.Param` (never paste it into the query text), then hand the built `aql.Query` to `query.Execute`. Keep paging on one channel: the envelope (`Limit` / `Offset`) by default, or the in-text form only when the bound must survive registration as a stored query. Requesting both is a build-time error. `VerifyContainment` is opt-in and checks the query against the RM, which `Build` never does; dispatch on `contain.Finding.Code`. A nil relation uses the default RM relation, and `contain.Default().WithOverlay(...)` widens it for a CDR that admits more routes.

### aql-parse-structured

**Purpose:** Parse AQL text into the structured query tree (`parse.Query`) that `openehr/aql/parse` returns, print each clause of that tree, and emit the tree back to canonical text with `Query.Emit()`. It is the read-side mirror of `aql.Builder`: the builder goes from Go values to text, the parser from text to Go values. The tree covers the whole grammar the SDK accepts, including the deprecated `SELECT TOP n [FORWARD|BACKWARD]` clause. The one shape it cannot hold is a numeric literal outside the range of the Go value it maps to (an integer beyond `int64`, a real beyond `float64`); `ParseQuery` reports that with `aql.ErrIncompleteAST` rather than silently dropping a clause.

With no argument the program walks three queries: the representative one below; one that mixes `*` with column projections, a projected literal and function calls under a FROM-root `OR`; and one with the deprecated `SELECT TOP` clause plus two literals and a function call whose source text differs from their canonical rendering (`1.50` → `1.5`, `"quoted"` → `'quoted'`, `length( c/name/value )` → `LENGTH(c/name/value)`). The openEHR result set names an unaliased column by its expression text, so `parse.LiteralExpr.Raw` and `parse.FunctionCall.Raw` keep what was written while emission stays canonical. Pass your own query as the argument to walk that instead.

```bash
go run ./cmd/examples/aql-parse-structured
go run ./cmd/examples/aql-parse-structured "SELECT c FROM EHR e CONTAINS COMPOSITION c WHERE c/uid/value = \$id"
```

**Packages:** `openehr/aql`, `openehr/aql/parse`

**Sample output:**

```text
input AQL:
  SELECT
    c/uid/value,
    c/name/value
  FROM EHR e
    CONTAINS COMPOSITION c
  WHERE c/uid/value = $cid AND c/name/value LIKE 'Vital%'
  ORDER BY c/uid/value DESC
  LIMIT 50 OFFSET 100

structured AST:
  SELECT:
    [0] c/uid/value
    [1] c/name/value
  FROM EHR e
    CONTAINS COMPOSITION c
  WHERE:
    AND:
      c/uid/value = $cid (param)
      c/name/value LIKE 'Vital%' (string)
  ORDER BY:
    [0] c/uid/value DESC
  LIMIT 50 (int)
  OFFSET 100 (int)

canonical emission:
  SELECT c/uid/value, c/name/value FROM EHR e CONTAINS COMPOSITION c WHERE c/uid/value = $cid AND c/name/value LIKE 'Vital%' ORDER BY c/uid/value DESC LIMIT 50 OFFSET 100

--- mixed SELECT list, function calls, FROM-root junction ---

input AQL:
  SELECT *, 1 AS rank, LENGTH(c/name/value)
  FROM COMPOSITION c OR EHR e
  WHERE LENGTH(c/name/value) > $min AND c/uid/value = c/name/value

structured AST:
  SELECT:
    [0] *
    [1] 1 (int) AS rank
    [2] LENGTH(c/name/value)
  FROM OR (root junction, 2 operands):
    COMPOSITION c
    EHR e
  WHERE:
    AND:
      LENGTH(c/name/value) (func) > $min (param)
      c/uid/value = c/name/value (path)

canonical emission:
  SELECT *, 1 AS rank, LENGTH(c/name/value) FROM COMPOSITION c OR EHR e WHERE LENGTH(c/name/value) > $min AND c/uid/value = c/name/value

--- deprecated SELECT TOP and projection source text ---

input AQL:
  SELECT TOP 5 BACKWARD c/uid/value, 1.50, "quoted", length( c/name/value )
  FROM COMPOSITION c
  ORDER BY c/uid/value DESC

structured AST:
  SELECT TOP 5 BACKWARD:
    [0] c/uid/value
    [1] 1.5 (real) (source text: 1.50)
    [2] 'quoted' (string) (source text: "quoted")
    [3] LENGTH(c/name/value) (source text: length( c/name/value ))
  FROM COMPOSITION c
  ORDER BY:
    [0] c/uid/value DESC

canonical emission:
  SELECT TOP 5 BACKWARD c/uid/value, 1.5, 'quoted', LENGTH(c/name/value) FROM COMPOSITION c ORDER BY c/uid/value DESC
```

The type tags in parentheses (`(param)`, `(string)`, `(func)`, `(path)`) are added by the program to make the tree readable; the wire form of each value comes from `aql.FormatValue`, so quoting and escaping match what the emitter writes.

**What to copy into your app:** use `parse.ParseQuery(src)` when you need to look inside a caller-supplied query (highlight paths, swap a comparison value, audit alias bindings), and `errors.Is(err, aql.ErrIncompleteAST)` to branch on a shape the tree cannot hold. To read a WHERE path, take the `ParsedPath` of an `aql.Comparison`, `ExistsExpr`, `LikeExpr` or `MatchesExpr` rather than splitting `Path`. It holds the alias and the steps, and a step's parsed predicate decodes a node name, so `'O\'Brien'` reads `O'Brien`. Check it for nil: a predicate built in code has none. `Query.Emit()` turns the tree back into AQL for execution; it re-parses its own output first, so what it returns always parses. Type-switch over `parse.SelectExpr` / `aql.WhereExpr` / `aql.Value` and report an unrecognised case instead of panicking, because those sets grow. Check `From.Junction` before `From.Root`: a FROM-root junction leaves `Root` zero.

### lint-aql

**Purpose:** Check AQL queries for problems before they reach a server. The linter parses the text against the grammar the SDK accepts, then runs its checks in layers: syntax; shape (alias binding, parameter binding); FROM / CONTAINS against the openEHR Reference Model (RM) built into the SDK, which needs no template; path-shape and paging advisories over the query text, likewise template-free; and, when given a compiled OPT, the archetypes and paths against that template.

The program calls `aqlvalidation.Validate`; the underlying building block is `openehr/aql/lint` (`LintString` / `Lint`), which has no transport or auth. A lint-clean query is **not** proven spec-conformant, nor guaranteed to execute. The CDR remains the authority on paths.

```bash
go run ./cmd/examples/lint-aql
go run ./cmd/examples/lint-aql path/to/template.opt
```

**Packages:** `openehr/aql`, `openehr/aom/aom14`, `openehr/templatecompile`, `openehr/validation`, `openehr/validation/aqlvalidation` (`openehr/aql/parse` and `openehr/aql/lint` run underneath `aqlvalidation.Validate`)

**Sample output:**

```text
template : vital_signs (vital_signs.opt)

== clean query ==
SELECT o/data[at0001]/events[at0006]/data[at0003]/items[at0004]/value/magnitude AS magnitude FROM EHR e CONTAINS OBSERVATION o[openEHR-EHR-OBSERVATION.blood_pressure.v1] WHERE e/ehr_id/value = $ehr_id
result   : OK — no issues

== broken query ==
SELECT o FROM OBSERVATION o[openEHR-EHR-OBSERVATION.lab_result.v1] WHERE o/data/events/value/magnitude > $threshold
result   : not OK — 2 errors, 2 advisories
  [warning] aql_path_repeating_unpredicated (o/data/events/value/magnitude): segment "events" steps through the multi-valued HISTORY.events with no predicate; which occurrence is meant is engine-defined
  [warning] aql_select_no_alias (o): SELECT item 1 carries no AS alias; the result column's name is then engine-defined, and a stored-query contract depends on a stable one
  [error] aql_unbound_param (-): $threshold is referenced but not bound in Query.Parameters
  [error] aql_archetype_not_in_template (openEHR-EHR-OBSERVATION.lab_result.v1): archetype openEHR-EHR-OBSERVATION.lab_result.v1 is not in template vital_signs

== semantic finding (RM-impossible containment) ==
SELECT o FROM OBSERVATION o CONTAINS COMPOSITION c
result   : not OK — 1 error, 2 advisories
  [warning] aql_from_archetype (-): FROM/CONTAINS names no archetype, $param, VERSION, or EHR scope
  [error] aql_impossible_containment (COMPOSITION c): no containment route under the pinned RM connects OBSERVATION to COMPOSITION, so this CONTAINS can never match
  [warning] aql_select_no_alias (o): SELECT item 1 carries no AS alias; the result column's name is then engine-defined, and a stored-query contract depends on a stable one

== advisory only (OK, but not issue-free) ==
SELECT c FROM FOLDER f CONTAINS COMPOSITION c
result   : OK — no errors, 3 advisories
  [warning] aql_from_archetype (-): FROM/CONTAINS names no archetype, $param, VERSION, or EHR scope
  [warning] aql_containment_by_reference (COMPOSITION c): FOLDER reaches COMPOSITION only across a reference hop; whether that counts as containment is engine-specific, so verify this step against the target CDR
  [warning] aql_select_no_alias (c): SELECT item 1 carries no AS alias; the result column's name is then engine-defined, and a stored-query contract depends on a stable one
```

Four queries: a clean one; a broken one, where an archetype missing from the template and an unbound `$threshold` are errors while an unpredicated `events` step and a missing alias are advisories; a well-formed query that can never match, because under the RM an OBSERVATION never contains a COMPOSITION; and one that is OK yet not issue-free, because a FOLDER reaches a COMPOSITION only through a reference. `Result.OK` is false only when an error-severity issue is present, so an OK result can still carry warnings.

**What to copy into your app:** for CI or pre-flight checks call `lint.LintString(q, nil)` (syntax, shape and RM checks, no template needed); when you hold a compiled OPT, pass it via `lint.Options{Compiled: c}` (or call `aqlvalidation.Validate`) to add the archetype and path checks. Read that OPT with `aom14.ReadOperationalTemplate` and compile it, as the program does: by default the reader reads a node type it does not know as a leaf without its subtree, so the lint reports the archetypes and paths under such a node as not in the template; a lint that must not do so passes `canxml.WithStrict()` to the reader and `templatecompile.WithStrict()` to `Compile`, which refuse such readings. Dispatch on `Issue.Code` and treat only `Error`-severity issues as hard failures. Still read `Result.Issues`, not only `Result.OK`: OK means *no errors*, not *no issues*. Most of the portability codes and all of the path-shape codes are advisory (the last block above).

---

### compile-build-validate

**Purpose:** Drive the whole clinical pipeline through public packages only, as a program in another Go module would. Read an OPT with `aom14.ReadOperationalTemplate`, compile it with `openehr/templatecompile.Compile`, build a `*rm.Composition` with the builder, serialise it to canonical JSON and decode it again, and validate the result with `validation.ValidateComposition` against the same compiled template, which checks the template constraints and the RM floor in one call.

```bash
go run ./cmd/examples/compile-build-validate
go run ./cmd/examples/compile-build-validate path/to/template.opt
```

**Packages:** `openehr/aom/aom14`, `openehr/templatecompile`, `openehr/composition`, `openehr/serialize/canjson`, `openehr/validation`, `openehr/rm`. **No `internal/` import.**

**Sample output:**

```text
template             : vital_signs (vital_signs.opt)
composition          : 6009 bytes canonical JSON, round-tripped
validation           : OK, no issues
```

The builder starts from a skeleton generated from the compiled template, with the mandatory structure already in place, so the program sets only the one leaf it cares about (the systolic value, addressed by its template path). The builder also fills what the Reference Model requires beyond the template, such as `archetype_details` on the COMPOSITION and each ENTRY and a null flavour on an ELEMENT left without a value, so its output passes the RM floor as well as the template constraints. The program validates the decoded copy, the one a server would receive, and exits 1 if validation reports an error. [validate-from-json](#validate-from-json) lists what each of the two checks covers.

**What to copy into your app:** `templatecompile.Compile(opt)` once per template, then reuse the `*Compiled` across many `composition.NewBuilder` / `validation.ValidateComposition` calls; the compiled template is the single artefact the builder and the validator share, and `ValidateComposition` includes the RM floor. For a root that binds to no template, the RM floor alone applies: `validation.ValidateRM`, or a typed wrapper such as `ValidateRMEHRStatus` or `ValidateRMFolder`. Address leaves by template path with `SetQuantity`, `SetText`, `SetCodedText` or `Set`; the [template-explore](#template-explore) example prints every such path of a template.

---

### template-explore

**Purpose:** Walk a compiled OPT through its public introspection tree and print two views of it. The first is the node structure a form generator would render: RM type, archetype id or at-code, attribute cardinality, whether the Reference Model requires the attribute, the human label, and slot and primitive markers. The second is the list of primitive-leaf paths a composition builder can assign values to, which are the `composition.Builder.Set` targets.

```bash
go run ./cmd/examples/template-explore
go run ./cmd/examples/template-explore path/to/template.opt
```

**Packages:** `openehr/aom/aom14`, `openehr/template`, `openehr/templatecompile`. **No `internal/` import.**

**Sample output (abridged):**

```text
root     : COMPOSITION

structure (node → attribute → child node):
COMPOSITION [openEHR-EHR-COMPOSITION.encounter.v1]  "Encounter"
  .content [*]
    OBSERVATION [openEHR-EHR-OBSERVATION.blood_pressure.v1]  "Blood Pressure"
      ...
        ELEMENT [at0004]  "Systolic"
          .value [1]
            DV_QUANTITY  ·primitive

addressable primitive-leaf paths (6) — Builder.Set targets:
  /category/defining_code
  /content[openEHR-EHR-OBSERVATION.blood_pressure.v1]/data/events[at0006]/data/items[at0004]/value
  ...
```

In the structure view, `[1]` marks a single-valued attribute and `[*]` a multi-valued one; `required` means the Reference Model makes the attribute mandatory on that type. The bracketed identity is the archetype id where an archetype is plugged in, otherwise the at-code from the archetype's own definition; a data value such as DV_QUANTITY has neither. `(slot)` marks an opaque fill point another archetype plugs into, and `·primitive` marks a node with a value constraint, the editable leaf. The quoted text is the term the archetype defines for the node's at-code.

**What to copy into your app:** hold `*templatecompile.CompiledNode` / `*templatecompile.CompiledAttribute` in your own walker. `node.RMTypeName()` plus `attr.Cardinality()` / `Required()` drive widget choice and required markers, and `node.Term(code, "")` gives the label in the template's own language; `compiled.Languages()` lists the languages the template carries, and `node.Term(code, "de")` reads the German one, or the template's own text where it has no German term. `node.PrimitiveConstraint()` marks the editable leaves, and `node.AQLPath()` yields the `Builder.Set` path. The program reads the OPT with `aom14.ReadOperationalTemplate`, which by default reads a node type it does not know as a leaf without its subtree; a walker that must see every node passes `canxml.WithStrict()` to the reader and `templatecompile.WithStrict()` to `Compile`, which refuse such readings.

---

### webtemplate-export

**Purpose:** Export a compiled OPT as a Web Template, the JSON form that EHRbase-style form renderers and FLAT-format mappers consume (Web Template format 2.3, with the ids EHRbase's `openEHR_SDK` generates). The program prints a short summary (template id, version, default language, the languages the template carries, size of the JSON document) and the form-oriented tree (FLAT-path `id`, RM type, occurrences, input widgets); `-json` prints the full indented Web Template document instead.

```bash
go run ./cmd/examples/webtemplate-export
go run ./cmd/examples/webtemplate-export path/to/template.opt
go run ./cmd/examples/webtemplate-export -json path/to/template.opt
```

**Packages:** `openehr/aom/aom14`, `openehr/templatecompile`, `openehr/template/webtemplate`. **No `internal/` import.**

**Sample output (abridged):**

```text
template : vital_signs (vital_signs.opt)
version  : 2.3   defaultLanguage: en   languages: en
document : 9884 bytes deterministic JSON (application/openehr.wt+json)

form tree (id [rmType] occurrences — inputs):
encounter [COMPOSITION] 1..1
  category [DV_CODED_TEXT] 1..1 — code:CODED_TEXT(1 codes)
  blood_pressure [OBSERVATION] 0..*
    any_event [EVENT] 0..*
      systolic [DV_QUANTITY] 0..1 — magnitude:DECIMAL, unit:CODED_TEXT(1 codes)
      time [DV_DATE_TIME] 0..1 — DATETIME
    language [CODE_PHRASE] 0..1
    subject [PARTY_PROXY] 0..1 — id:TEXT, id_scheme:TEXT, id_namespace:TEXT, name:TEXT
  ...
```

Each line is one node as a form renderer reads it: the `id` is the segment a FLAT path is built from, then the RM type and the min..max occurrences (`*` for unbounded). After the dash come the inputs a data-entry client draws for a leaf, as `suffix:type` pairs; the suffix is the FLAT-path suffix the value is posted under (`|magnitude`, `|unit`, `|code`), and a coded input also reports how many codes its list offers. A hint to rerun with `-json` goes to stderr, so stdout stays the summary alone.

**What to copy into your app:** read the OPT with `aom14.ReadOperationalTemplate` and compile it; by default the reader reads a node type it does not know as a leaf without its subtree, which the export then lacks; an export that must not lose a node passes `canxml.WithStrict()` to the reader and `templatecompile.WithStrict()` to `Compile`, which refuse such readings. Then `webtemplate.Marshal(compiled)` for the bytes (`application/openehr.wt+json`), or `webtemplate.Build(compiled)` for the typed tree, which is read-only: for a different tree, change the template and build again. `WebTemplate.Languages` lists every language the template carries; a node's `LocalizedNames` and `LocalizedDescriptions` hold its text in each of them that has a term, and so, in a template with more than one language, do the `LocalizedLabels` of a coded input's list items. Each `Node.ID` is the FLAT-path segment consumers bind to, and each leaf's `Inputs` (`suffix` / `type` / `list` / `validation`) drives the widget. Both fail loudly (`ErrEmptyTemplate` / `ErrNoDefaultLanguage` / `ErrIDCollision`) instead of emitting ambiguous output. Where two siblings would share an id, the second takes `<id>_1` (`blood_pressure_1`), as the id-generation table of the Simplified Formats specification spells it. An ELEMENT whose value can take several types has one child per type, such as `quantity_value`, except a coded text paired with a free text, which stays one leaf. The package's `deviations.md` lists the accepted reference deltas.

---

### flat-roundtrip

**Purpose:** Convert a canonical COMPOSITION to the FLAT and STRUCTURED simplified formats and back. These formats address values by short Web Template ids instead of full RM paths, so converting between a COMPOSITION and FLAT or STRUCTURED needs the composition's Web Template. The program builds that from the OPT, encodes a vendored composition as FLAT, restructures it as STRUCTURED (no template needed for that step), decodes the FLAT back into a composition, and finally shows the template-aware decode (`WithTemplate`) whose result is valid against the OPT's constraints and the RM floor. No transport or auth is involved.

```bash
go run ./cmd/examples/flat-roundtrip
```

**Packages:** `openehr/serialize/simplified`, `openehr/aom/aom14`, `openehr/template/webtemplate`, `openehr/templatecompile`, `openehr/serialize/canjson`, `openehr/validation`, `openehr/rm`. **No `internal/` import.**

**Sample output (abridged, keys sorted):**

```text
FLAT (application/openehr.wt.flat+json):
  ctx/composer_name = Max Mustermann
  ctx/language = en
  ctx/territory = DE
  ctx/time = 2022-02-03T04:05:06.000
  test_dv_quantity_open_constraint.v0/category|code = 433
  test_dv_quantity_open_constraint.v0/test123/any_event:0/my_dv_quantity|magnitude = 130
  test_dv_quantity_open_constraint.v0/test123/any_event:0/my_dv_quantity|unit = mmHg
  ...

STRUCTURED (application/openehr.wt.structured+json): 1517 bytes

OK: FLAT -> COMPOSITION -> FLAT round-trips for Test_dv_quantity_open_constraint.v0
OK: WithTemplate decode passes the template constraints and the RM floor
```

Every FLAT key is a path of Web Template ids, with an optional `|suffix` naming the part of a value it carries (`|magnitude`, `|unit`, `|code`); composition-level metadata sits under `ctx/`. Without a compiled template the decode keeps exactly what the format carries, so encoding the result reproduces the first document key for key. The formats carry no node names and omit attributes the Reference Model requires (HISTORY.origin, EVENT.time, ...). `WithTemplate` takes from the compiled template the node names, the category it fixes, and the parts of a coded text or an ordinal the body leaves out; it fills the other required attributes with synthesised defaults (from `ctx/` values and RM conventions, not recovered data). That is why only that decode passes validation. It needs `ctx/time` in the input when the template has HISTORY or EVENT nodes, or `simplified.WithDefaultTime(time.Now())` beside `WithTemplate` to give a body without it the caller's time; this fixture carries it. The program checks the result with `validation.ValidateComposition`, which covers the template constraints and the RM floor ([validate-from-json](#validate-from-json) lists what each checks).

**What to copy into your app:** build the Web Template once (`templatecompile.Compile` plus `webtemplate.Build`), then `simplified.MarshalFlat(comp, wt)` / `UnmarshalFlat(data, wt)` (and the `…Structured` pair) for template-driven conversion, or `FlatToStructured` / `StructuredToFlat` for template-free interconversion. Pass `simplified.WithTemplate(compiled)` to `Unmarshal*` when you need a composition that passes validation (names restored from the template, other RM-mandatory attributes synthesised as defaults) rather than a format-idempotent one, and validate it with `validation.ValidateComposition`, which includes the RM floor. Composition-level metadata rides `ctx/`; decorated or exotic datatypes ride `|raw`. On decode, a path, suffix or `ctx/` field the Web Template does not know is ignored by default; pass `simplified.WithUnmatched` to be told which keys were ignored, or `simplified.WithStrict` to refuse them. Keys the codec cannot carry, wrong-typed values, an index past its bound and malformed input always return an error instead of dropping data. Test `errors.Is(err, simplified.ErrNotModelled)` to tell a key the format defines and the SDK does not model yet, such as a `transition` leaf the reference implementation writes under a careflow step whose archetype constrains none, from a key `WithStrict` refuses because the template has no place for it. Test `errors.Is(err, simplified.ErrTemplateConstraint)` to tell a well-formed value the template refuses, such as `|other` at a closed code list, from a body the format refuses: both match `simplified.ErrUnsupportedDatatype`. Decode also reads `blood_pressure2`, the reference implementation's spelling of a second sibling the Web Template calls `blood_pressure_1`. See the package's `deviations.md`.

---

## REST client

The REST and auth examples run against a fake backend in the same process, built one of two ways. `ehr_create`, `contribution-build` (under `-commit`) and `smart-launch` start an `httptest` server on a loopback address. `definition-lifecycle`, `composition-crud`, `demographic-crud`, `query-execute` and `service-auth` build their fake on the public [`sandbox`](../sandbox/doc.go) package instead: a `sandbox.Backend` is an `http.RoundTripper`, plugged into the `*http.Client` as its transport, so no listener is opened and the host in the base URL is never dialled. These five keep the fake in its own file (`fake_cdr.go` or `fake_server.go`), and only that file imports `sandbox`. Either way, the rest of the program wires the SDK as it would for a real server. To point it at one, inject your own `*http.Client` and put your deployment's base URL in the service catalog.

### ehr_create

**Purpose:** Create an EHR through the SDK's REST client path. Three layers take part: a static service catalog says where the openEHR REST API lives, a transport client carries the injected `*http.Client`, and the typed `ehr.Create` call sends `POST /ehr` and decodes the answer. A throwaway `httptest` server plays the backend, so nothing needs a CDR. Every other REST call in the SDK is wired the same way.

```bash
go run ./cmd/examples/ehr_create
```

**Packages:** `smart/discovery`, `transport`, `openehr/client/ehr`

**Sample output:**

```text
created EHR: id=f0e1d2c3-b4a5-6789-0123-456789abcdef
  system_id=example.system
  metadata: VersionUID="f0e1d2c3-b4a5-6789-0123-456789abcdef" Location="/openehr/v1/ehr/f0e1d2c3-b4a5-6789-0123-456789abcdef"
OK: end-to-end EHR creation against in-process httptest backend
```

The fake backend answers the way an openEHR server does: `201 Created`, a `Location` header for the new EHR, and the EHR itself in the body (because `ehr.Create` sends `Prefer: return=representation` by default). `Location` is the new resource's path as the server sent it. For an EHR, `VersionUID` is its last path segment, the ehr_id. For versioned resources such as compositions, `VersionUID` is the version uid, taken from the first `ETag` value that is a well-formed object_version_id, and from `Location` otherwise.

**What to copy into your app:**

1. Build a `discovery.ServiceCatalog` (static, or resolved from a Platform base URL).
2. `transport.New(catalog, transport.WithHTTPClient(yourClient))`; the SDK never allocates an `*http.Client`, so connection pooling, TLS and timeouts stay under your control.
3. Call leaf clients (`ehr.Create`, `query.Execute`, …) with a `context.Context` that carries a deadline (`context.WithTimeout`), so a server that stops answering cannot hold your program.

To hit a real backend, swap the catalog base URL and add `transport.WithTokenSource`. See [quick-start.md](quick-start.md#path-b--rest-client-live-or-mocked-backend).

---

### contribution-build

**Purpose:** Assemble a CONTRIBUTION with `contribution.Builder` and print the `Contribution_create` request body the builder produces. A CONTRIBUTION is the openEHR unit of commit: several versions written to one EHR in a single atomic request. Two vendored canonical compositions go in, one as a first version and one as an amendment of a version that already exists. `-commit` additionally POSTs the body through `contribution.Commit` to an in-process fake CDR and checks that the request it received is byte-identical to what was built.

```bash
go run ./cmd/examples/contribution-build
go run ./cmd/examples/contribution-build -commit
```

**Packages:** `openehr/client/ehr/contribution`, `openehr/client`, `openehr/rm`, `openehr/serialize/canjson`, `testkit/fixtures` (`openehr/client/ehr`, `smart/discovery` and `transport` are used only under `-commit`)

**Sample output** (body elided):

```text
batch audit change_type: creation (249) — declared, not derived
versions[0]: ORIGINAL_VERSION<COMPOSITION> change_type=creation/249 lifecycle_state=complete/532 preceding=(none — a first version)
versions[1]: ORIGINAL_VERSION<COMPOSITION> change_type=amendment/250 lifecycle_state=complete/532 preceding=8849182c-82ad-4088-a07f-48ead4180515::cdr.example::1
```

The indented JSON body is printed first; the summary lines pick out the fields worth noticing so you need not scan it. The builder derives each version's `change_type` from the operation (`Creation`, `Amendment`, ...) and copies the committer and system id from the batch audit into every version. The batch audit's own `change_type` describes the contribution as a whole and is never derived from the versions, so the caller declares it. Under `-commit`, two more lines follow:

```text
committed: 11889 bytes reached the wire; Location="/openehr/v1/ehr/f0e1d2c3-b4a5-6789-0123-456789abcdef/contribution/8849182c-82ad-4088-a07f-48ead4180515::cdr.example::1"
OK: the captured request body is byte-identical to the built body
```

**What to copy into your app:**

1. `contribution.NewBuilder()`, then declare the batch audit once: committer, system id (a server such as EHRbase refuses a commit without one), and the batch `change_type` (which is *never* derived from the versions).
2. Accumulate one `Change` per version: `contribution.Creation(payload)`, or `Amendment` / `Modification` / `Deletion` with the preceding version uid. Each is generic over the four versionable RM types, so a wrong payload type is a compile error.
3. `Build()` once. It returns a `*contribution.Submission` that has already passed `Validate`, or every accumulated error joined.
4. `contribution.Commit(ctx, client, ehrID, submission)`, with a deadline on `ctx` (`context.WithTimeout`).

Per-version overrides (`WithLifecycleState`, `WithVersionCommitter`, `WithVersionDescription`, `WithVersionSystemID`, `WithVersionUID`) refine what a version would otherwise inherit from the batch audit.

---

### definition-lifecycle

**Purpose:** Take one template through the Definition REST client. The program uploads an ADL 1.4 OPT, finds its metadata in the server's template listing, downloads the stored OPT, compiles those bytes into a local template handle, and asks the server for an example composition. Two things are called "the template" here. The copy stored on the server is what the CDR checks every composition write against. The compiled handle is what this process's builder, validator and generator use. The SDK does not keep the two in step: when a template changes, upload it and compile it again. A fake CDR built on `sandbox` answers the four ADL 1.4 template routes.

```bash
go run ./cmd/examples/definition-lifecycle
```

**Packages:** `openehr/client/definition`, `openehr/aom/aom14`, `openehr/templatecompile`, `smart/discovery`, `transport`, `sandbox` (plus `testkit/fixtures`, which locates the fixtures)

**Fixtures:** `testkit/corpus/templates/body_weight.opt` (uploaded), `testkit/corpus/compositions/body_weight.json` (the fake's example composition)

**Sample output:**

```text
uploaded template    : body_weight
listed metadata      : id=body_weight concept=body_weight
downloaded OPT       : 84789 bytes, identical to the upload: true
compiled handle      : template=body_weight root=openEHR-EHR-COMPOSITION.encounter.v1
example composition  : openEHR-EHR-COMPOSITION.encounter.v1 with 1 content item(s)
OK: template uploaded, listed, downloaded and compiled; example received
```

`definition.UploadTemplate` sends no `Prefer` header, and the fake answers the way ITS-REST describes for that case: `201 Created`, a `Location` header naming the template, and an empty body. `UploadTemplate` then takes the template id from the last segment of `Location`; a server that sends a JSON body with a `template_id` works as well. The SDK has no call that returns the metadata of one template, so the program filters `definition.ListTemplates` by the id. The server matches that filter as a pattern and may list other templates too, so the program picks the entry whose `TemplateID` is exactly the id. This fake stores the OPT unchanged, so the download is identical to the upload. A real server may store a template in another form, so the program only reports the comparison; the check is that the download reads with `aom14.ReadOperationalTemplate` and compiles. For the example, the fake ignores the `type` and `detail_level` parameters and returns a composition recorded against the same template; a real server generates the example from the template.

**What to copy into your app:**

1. Bound the work with `context.WithTimeout`, give your `*http.Client` a `Timeout` of its own, and pass it to `transport.New` with `transport.WithHTTPClient`.
2. `definition.UploadTemplate(ctx, client, definition.FormatADL14, body)`, then read the id from the returned metadata's `TemplateID`. A body over `definition.MaxUploadBytes` (32 MiB) is refused before anything is sent, with an error matching `definition.ErrUploadTooLarge`, so you can check a file's size against the constant before you read it.
3. `definition.ListTemplates(ctx, client, definition.FormatADL14, definition.WithTemplateID(id))` to read one template's metadata. ITS-REST makes the filter a wildcard pattern, matched by the server, so take the entry whose `TemplateID` equals the id, not the first entry.
4. To compile exactly what the server holds, download it with `definition.GetOperationalTemplate`, then run `aom14.ReadOperationalTemplate` and `templatecompile.Compile`. The download may differ from the bytes you uploaded. Compile once per template and reuse the handle.
5. `definition.ExampleComposition` gives a starting payload for a template. `WithExampleType` and `WithExampleDetailLevel` choose the kind of example; without them the server applies the ITS-REST defaults, `input` and `required`.

---

### composition-crud

**Purpose:** Save, read and update a COMPOSITION through the REST client, then handle the refusal a stale update meets. The steps follow the openEHR optimistic-concurrency loop: save a first version, read the latest version together with its version uid, update with that uid in `If-Match`, and then send a second update that still carries the old uid. A fake CDR built on `sandbox` answers the three composition routes and keeps every version in memory.

```bash
go run ./cmd/examples/composition-crud
```

**Packages:** `openehr/client/ehr/composition`, `openehr/client`, `openehr/client/ehr`, `openehr/rm`, `openehr/rm/rmpath`, `openehr/serialize/canjson`, `smart/discovery`, `transport`, `sandbox` (plus `testkit/fixtures`, which locates the fixture)

**Fixture:** `testkit/corpus/compositions/body_weight.json`

**Sample output:**

```text
save: composition returned=false (Prefer: return=minimal)
  VersionUID=8f14e45f-ceea-467a-9575-4e1a8b2c3d4e::sandbox.local::1
  Location=https://sandbox.local/openehr/v1/ehr/5a8c6f2e-1b3d-4c7e-9f0a-2d4b6c8e0f1a/composition/8f14e45f-ceea-467a-9575-4e1a8b2c3d4e::sandbox.local::1
  ETag=8f14e45f-ceea-467a-9575-4e1a8b2c3d4e::sandbox.local::1
get: latest of 8f14e45f-ceea-467a-9575-4e1a8b2c3d4e is openEHR-EHR-COMPOSITION.encounter.v1
  VersionUID=8f14e45f-ceea-467a-9575-4e1a8b2c3d4e::sandbox.local::1
update: composition returned=true (Prefer: return=representation)
  VersionUID=8f14e45f-ceea-467a-9575-4e1a8b2c3d4e::sandbox.local::2
stale update: If-Match=8f14e45f-ceea-467a-9575-4e1a8b2c3d4e::sandbox.local::1 refused, status=412
  server's latest VersionUID=8f14e45f-ceea-467a-9575-4e1a8b2c3d4e::sandbox.local::2
OK: composition saved, read, updated, and a stale update refused, against an in-process fake CDR
```

A version uid has three parts, `<versioned object id>::<system id>::<version>`. `composition.Save` sends the default `Prefer: return=minimal`, so the server sends no body and the returned composition is nil; the version uid, `Location` and `ETag` come from the response metadata. `composition.Get` with `client.LatestOf` asks for the newest version of the family the versioned object id names. The program then corrects the weight value, found by its path with `rmpath.ItemAtPath`, and `composition.Update` sends the uid it read as `If-Match` with `Prefer: return=representation`, so version 2 comes back. The last update still carries the version 1 uid. The server refuses it with `412 Precondition Failed` and names its latest version in the `ETag`. `Update` maps that status to `transport.ErrPreconditionFailed` and returns the metadata beside the error.

The fake answers as the pinned ITS-REST contract describes. A create answers `201 Created`, with the new version uid in `ETag` and its URL in `Location`. An update answers `200 OK` with a body when `Prefer` asks for one, and `204 No Content` otherwise. For a stale `If-Match`, the `composition_update` operation lists `412` and no `409`.

**What to copy into your app:**

1. Inject your own `*http.Client` with a `Timeout`, and pass a context with a deadline to every call.
2. Take the version uid from the write's metadata (`meta.VersionUID`), not from the body. With the default `return=minimal` there is no body. When a 2xx body cannot be read, the call still returns that metadata, beside a `*transport.BodyReadError`: the write committed, so do not send it again.
3. Update with the version uid you last read as `If-Match`. On `errors.Is(err, transport.ErrPreconditionFailed)`, the metadata returned beside the error names the server's latest version: read it again, reapply your change, and update again.
4. Use `errors.AsType[*transport.WireError](err)` only when you need the status code. Branch on the sentinel, not on the number.

---

### demographic-crud

**Purpose:** Create, read and update a PERSON through the Demographic REST client, tag it, and read an earlier version back. The program creates a first version, reads it in canonical JSON and then in canonical XML, and changes the family name in an update that carries the version uid it read in `If-Match`. It then sets two item tags on the versioned party and finds one by its key. Last, it reads version 1 from the `versioned_party` routes. A fake demographic server built on `sandbox` answers the six routes the program calls and keeps every version in memory. The Demographic API is marked `DEVELOPMENT` in ITS-REST Release-1.1.0, so this client may change between minor releases.

```bash
go run ./cmd/examples/demographic-crud
```

**Packages:** `openehr/client/demographic`, `openehr/client`, `openehr/rm`, `smart/discovery`, `transport`, `sandbox` (`openehr/serialize/canjson` and `openehr/serialize/canxml` are used by the fake only)

**Sample output:**

```text
create: VersionUID=3e5d7a9c-4b1f-4e2a-8c6d-0f9b8a7e6d5c::sandbox.local::1
  Location=https://sandbox.local/openehr/v1/demographic/person/3e5d7a9c-4b1f-4e2a-8c6d-0f9b8a7e6d5c::sandbox.local::1
get JSON: family name Doe, VersionUID=3e5d7a9c-4b1f-4e2a-8c6d-0f9b8a7e6d5c::sandbox.local::1
get XML: family name Doe, Content-Type=application/xml
update: family name Smith, VersionUID=3e5d7a9c-4b1f-4e2a-8c6d-0f9b8a7e6d5c::sandbox.local::2
set tags: 2 stored
list tags with key verified: verified=passport on PERSON /identities[openEHR-DEMOGRAPHIC-PARTY_IDENTITY.person_name.v0]
version 1: family name Doe, change type creation
OK: PERSON created, read in JSON and XML, updated, tagged, and version 1 read back, against an in-process fake server
```

The PERSON is built in code after the CKM archetypes `openEHR-DEMOGRAPHIC-PERSON.person.v0` and `openEHR-DEMOGRAPHIC-PARTY_IDENTITY.person_name.v0`, cut down to one name identity. `demographic.Create` takes the route from the value's type, so a `*rm.Person` goes to `POST /demographic/person`. Each read names the class it expects, here `demographic.Person`, and returns an `rm.Party` that holds a `*rm.Person`. The first read asks for the latest version with `client.LatestOf`. The second asks for that one version with `client.VersionOf`, in canonical XML through `demographic.WithGetFormat(demographic.FormatXML)`. `demographic.WithRawBody` keeps the `Content-Type` and the body as the server sent them. The program reaches the family name through the Go fields, because `rmpath` does not walk a PARTY yet.

`demographic.SetTags` on `client.LatestOf(voID)` tags the versioned party, so the tags stay with it as new versions arrive; `client.VersionOf(uid)` would tag one version. The call replaces the whole list and commits no new version. One tag marks the whole PERSON, and the other marks only the name identity, through its `TargetPath`. With `demographic.WithTagsPrefer(transport.PreferRepresentation)` the server returns the stored list, where each `client.StoredItemTag` names its target and its owner. `demographic.ListTags` searches the tags of every party, and `WithTagKey` narrows the search. `demographic.GetVersionByID` returns a `demographic.PartyVersion`: the party as it was in that version, with its commit audit and lifecycle state.

The fake answers as the pinned ITS-REST contract describes. A create answers `201 Created` and an update `204 No Content`, each with the new version uid in `ETag` and its URL in `Location`. A tags write answers `204` unless `Prefer` asks for the list. Of the three tag filters, the fake reads `tag_key` only.

**What to copy into your app:**

1. Pass the concrete party to `demographic.Create` (`*rm.Person`, `*rm.Organisation`, `*rm.Group`, `*rm.Agent` or `*rm.Role`), and take the version uid from the returned metadata. The returned party is an interface, so test it with `client.HasResource`, not `== nil`.
2. Read with `demographic.Get` and the `demographic.Type` you expect; a body that names another class does not decode. For canonical XML, pass `demographic.WithGetFormat` on a read and `demographic.WithFormat` on a write. A raw body kept with `WithRawBody` is personal data, so keep it out of logs.
3. Update with the version uid you last read as `If-Match`, and handle `transport.ErrPreconditionFailed` as [composition-crud](#composition-crud) shows.
4. `SetTags` replaces the whole list. To change one tag, read the list with `demographic.GetTags`, edit it (`StoredItemTag.ItemTag` gives the part a write sends), and write it back.
5. For history, use the `versioned_party` reads: `GetVersionByID`, `GetVersion`, `GetVersionAtTime`, `GetRevisionHistory` and `GetVersionedParty`.

---

### query-execute

**Purpose:** Execute an AQL query and read its result, picking up where [aql-build](#aql-build) stops. The program builds the query with `aql.Builder` and binds the caller's data with `Bind`, so the values travel in `query_parameters` and the text carries only the `$ehr_id` and `$min_temp` placeholders. It sends the query with `query.Execute`, prints the RESULT_SET columns and rows, turns the RM-valued temperature cell into a typed `rm.DVQuantity`, and then classifies a query the server refuses. A fake CDR built on `sandbox` answers `POST /query/aql` with two fixed readings. It is stricter than a real CDR: it answers 400 unless the EHR id and the threshold arrive as parameters and the text holds only their placeholders.

```bash
go run ./cmd/examples/query-execute
```

**Packages:** `openehr/aql`, `openehr/client/query`, `openehr/rm`, `openehr/rm/typereg`, `smart/discovery`, `transport`, `sandbox`

**Sample output:**

```text
query: SELECT o/data[at0002]/events[at0003]/time/value AS measured, o/data[at0002]/events[at0003]/data[at0001]/items[at0004]/value AS temperature FROM EHR e CONTAINS COMPOSITION c CONTAINS OBSERVATION o[openEHR-EHR-OBSERVATION.body_temperature.v2] WHERE e/ehr_id/value = $ehr_id AND o/data[at0002]/events[at0003]/data[at0001]/items[at0004]/value/magnitude >= $min_temp
bound parameters: ehr_id, min_temp
fetch: 10
columns:
  measured     /data[at0002]/events[at0003]/time/value
  temperature  /data[at0002]/events[at0003]/data[at0001]/items[at0004]/value
rows: 2
  2026-05-17T08:00:00Z  38.1 Cel
  2026-05-17T20:00:00Z  37.6 Cel
query without Bind calls:
  refused by the CDR, AQL error code AQL_PARAMETER_MISSING
  HTTP status 400
```

`fetch: 10` is the row count `Limit` sets in the request body; the text gets no `LIMIT`. Columns come in SELECT order, and so do the cells of each row. A cell decodes with `encoding/json` into `any`: text arrives as a string, a JSON number in a plain cell as `float64`, and an RM value as a `map[string]any` carrying its `_type`. `json.Marshal` followed by `typereg.DecodeAs[*rm.DVQuantity]` turns that map into the typed value, and refuses a cell of any other RM type.

The second query is the same query without its `Bind` calls. Its text still names the placeholders, but no value travels with them, so the fake answers 400 with an openEHR error envelope. `errors.AsType[*query.AQLError]` exposes the server's code, here `AQL_PARAMETER_MISSING`, a code the fake makes up. `errors.AsType[*transport.WireError]` still reaches the HTTP status. By default the transport drops the server's message, which can quote patient data; `transport.WithRawErrorBodies(true)` keeps it. A `501` also matches `errors.Is(err, aql.ErrEngineCapability)`: valid AQL that the deployment does not implement.

**What to copy into your app:** give each call a deadline with `context.WithTimeout`, and inject your own `*http.Client` with a `Timeout` through `transport.WithHTTPClient`. Put caller data in with `Bind`, never by pasting it into the text, and set the row count with `Limit`. To scope a query to one EHR, pass an `aql.Param` to `FromEHR`, as here. Read cells by column position, and decode an RM-valued cell with `typereg.DecodeAs` instead of walking the map. Branch on `*query.AQLError` and the `aql` error values (`aql.ErrPathResolution`, `aql.ErrEngineCapability`), and log a fixed text with the code, never the server's message or the body.

---

### smart-launch

**Purpose:** Walk through a standalone SMART-on-openEHR launch for a public client: the OAuth 2.0 authorization-code flow with PKCE, which is how a browser-based or native app that cannot keep a client secret obtains an access token. The program plays every party in turn (the app, the user's browser, and the authorization server) against an in-process stub, so it needs no account, no secret and no network. `go test ./cmd/examples/smart-launch` runs the same flow and the stub's PKCE refusals.

The one thing to take away is where the `AuthorizationRequest` lives. It carries the CSRF `state` and the PKCE `code_verifier`, both created before the redirect and both needed after it, as well as the nonce and the issuer the answer is checked against, so your app has to store it across the redirect and look it up again on the callback. Everything else is one SDK call per step.

```bash
go run ./cmd/examples/smart-launch
```

**Packages:** `auth/smart`, `auth` (scope constants), `smart/discovery`

**Sample output:**

```text
step 1: Source built (public client, PKCE, standalone)
step 2: BeginAuthorization → state="…"  verifier="…"
step 3: authorize URL built (len=391)
step 4: AuthorizationRequest stored in session map (key="…")
step 5: redirect received  code="stub-code-1"  state="…"
step 6: AuthorizationRequest retrieved from session map (state validated)
step 7: authorization completed, code exchanged for tokens
  access_token : stub-acc…
  token_type   : Bearer
  scope        : openid launch/patient offline_access
  expires_at   : …
  refresh_token: stub-ref…
  ehrId        : 00000000-0000-0000-0000-000000000001
OK: standalone SMART PKCE launch flow completed (in-process stub)
```

The `state`, the verifier and `expires_at` differ on every run (shown as `…` above), so this block is not compared verbatim. The authorize URL carries the client id, the redirect URI, the scopes, the audience, the state and the PKCE challenge, plus a nonce because the scopes include `openid`. It never carries the verifier. SMART requires the audience (`aud`); `NewFromCatalog` sets it to the catalog's Platform base URL, and a static catalog stands in for discovery here because the stub publishes no discovery document. The stub skips the login screen and grants at once, but it checks the PKCE proof as a real server does. On `/authorize` it requires a `code_challenge` made with the `S256` method and keeps it with the code it issues. On the token endpoint it hashes the `code_verifier` (SHA-256, then unpadded base64url) and compares the result with that challenge. A missing or wrong verifier gets an OAuth2 `invalid_grant` error. For a wrong one, `CompleteAuthorization` returns an error that `errors.AsType[*auth.OAuth2Error]` unwraps to that code.

**What to copy into your app:**

1. Build the `Source` with `NewFromCatalog` from the catalog that discovery resolved, so the `aud` it sends is the Platform base URL; pass `WithAudience` only when the authorization server expects another value.
2. Call `BeginAuthorization("")` to get an `AuthorizationRequest` with a random `state` and PKCE pair.
3. Persist the `AuthorizationRequest` in a session store keyed by `state` **before** redirecting the user.
4. On the redirect callback, retrieve the stored `AuthorizationRequest` by the `state` in the callback query and delete it in the same operation (the program's `sessionStore.take`), so a replayed callback finds nothing.
5. Pass the whole callback query (`r.URL.Query()` in your handler) and the stored request to `CompleteAuthorization`. Before any token-endpoint call it checks the `state` again (CSRF guard), checks an RFC 9207 `iss` parameter against the server the user was sent to, and turns an `error` parameter into `ErrAuthorizationRejected`. It then sends the code with the `code_verifier` to the token endpoint (PKCE proof).

The program stops once it holds the tokens. In your app, the `Source` now holds them and is an `auth.TokenSource`, so hand it to the REST transport for your CDR with `transport.WithTokenSource` and `transport.WithReauthOn401`, as [service-auth](#service-auth) does with its own source. Every call then carries the access token. After a 401 that reports `invalid_token`, or names no error, the transport fetches a fresh token and sends the call once more.

The source refreshes the access token before it expires only when the server issued a refresh token, which this program asks for with the `offline_access` scope. Without one, a call after the token expires fails with `auth.ErrReauthRequired`, and the user has to launch again.

The [`auth/smart` package documentation](https://pkg.go.dev/github.com/cadasto/openehr-sdk-go/auth/smart) describes the PKCE flow in full.

---

### service-auth

**Purpose:** Authenticate a backend service to an openEHR server with the OAuth 2.0 client credentials grant: the flow for a batch job, a data loader or a gateway that runs with no user present. For an app that acts for a signed-in user, see [smart-launch](#smart-launch) instead. The program reads its client id and secret from the environment and describes the deployment in a static service catalog that names the token endpoint. From that catalog it builds a `clientcreds.Source` with a system scope, and hands the source to the REST transport. Two `system.Capabilities` calls (`OPTIONS /`) then show the bearer token reaching the server and the cached token being reused. A fake built on `sandbox` plays both the authorization server and the openEHR server, so nothing needs a network, an account or a real secret.

```bash
go run ./cmd/examples/service-auth
OPENEHR_CLIENT_ID=... OPENEHR_CLIENT_SECRET=... go run ./cmd/examples/service-auth
```

**Packages:** `auth/clientcreds`, `auth` (scope syntax), `openehr/client/system`, `smart/discovery`, `transport`, `sandbox`

**Sample output:**

```text
call 1: Example CDR 1.4.2, openEHR REST 1.1.0
call 2: Example CDR 1.4.2, openEHR REST 1.1.0
token requests: 1 for 2 calls
OK: both calls carried a client credentials token
```

Without the variables the program falls back to two marked placeholders, `example-client` and `example-secret`. The fake accepts whatever credentials the program reads, so the output is the same either way. Nothing prints the secret, the token or the `Authorization` header. The requested scope is `system/composition-*.rs`: the client itself, not a user or a patient, may read and search every composition. The fake's token lives 300 seconds, so the second call reuses it and the token endpoint is called once. The fake token endpoint is scaffolding for the example: the SDK only ever acts as a client of an authorization server.

**What to copy into your app:**

1. Read the client id and secret from the environment, filled from your secret store. Never take them from command-line flags, which other users on the host can read in the process list, and never log them or the token. The SDK's own values are safe to log: an `auth.Token`, a token source and a transport client print and log without the credential they hold, but the strings your program reads are plain text.
2. Build one `*http.Client` with its own `Timeout`, bound each run with `context.WithTimeout`, and pass the same client to the token source and to the transport.
3. `clientcreds.NewFromCatalog(catalog, id, secret, clientcreds.WithHTTPClient(hc), clientcreds.WithScope(scope))`. It takes the token endpoint and the issuer from the catalog. At startup, it refuses a grant or a client authentication method that the catalog says the server does not accept. With only a token URL and no catalog, use `clientcreds.New(id, secret, tokenURL, ...)`. Build openEHR scopes with `auth.OpenEHRScope{...}.Token()`, which checks the syntax.
4. `transport.New(catalog, transport.WithHTTPClient(hc), transport.WithTokenSource(src), transport.WithReauthOn401(src))`. The source keeps a token until it is within 30 seconds of expiry, and `clientcreds.WithRefreshThreshold` changes that window. A token whose response names no `expires_in` is kept until a 401; when your authorization server leaves it out, `clientcreds.WithMaxTokenLifetime` sets the longest time a token is trusted. `WithReauthOn401` fetches a fresh token once when the server answers 401 to a token it no longer accepts.
5. Check the wiring with `system.Capabilities`, not `system.Health`: `Health` never sends a token.

---

## Suggested learning order

```text
1. canonical_json          ← RM + canjson basics
2. opt-parse               ← understand templates and paths
3. validate-from-json      ← wire bytes + validation (CI pattern)
4. generate-example        ← generate data from templates
5. ehr_create              ← REST wiring (fake first, then real CDR)
6. definition-lifecycle    ← get a template onto the server
7. composition-crud        ← write data, with optimistic concurrency
8. aql-build               ← build an AQL query in code
9. query-execute           ← run it and read the data back
10. smart-launch           ← SMART PKCE auth (standalone, public client)
11. service-auth           ← client credentials for a backend service
```

Optional depth: `canxml_roundtrip` (multi-format), `primitive-validate` (leaf constraints), `validate-composition` (in-memory RM construction), `contribution-build` (batched atomic writes), `demographic-crud` (parties and item tags).

---

## Fixtures and testkit

Examples depend on [`testkit/fixtures`](../testkit/fixtures/) and fixtures under `testkit/corpus/`. These are stable, checked-in artefacts, not generated at runtime. The exception is `validate-from-json/testdata/`, which is checked in but generated: `gen_fixture.go` in that directory writes it. Regenerate it whenever the generator changes, with `go run gen_fixture.go` from `cmd/examples/validate-from-json/`; the generator refuses to write a fixture that fails validation.

When writing your own tests, prefer importing fixtures from `testkit` rather than copying paths by hand.

---

## Maintaining this catalog

When you add or change an example, [ai-workflow.md § Examples](ai-workflow.md#examples) lists the documents to keep in step and the tests that hold them to real runs.

---

## Related documentation

- [quick-start.md](quick-start.md): install, idioms, REST wiring
- [architecture.md](architecture.md): package map and dependency rules
- [roadmap.md](roadmap.md): what is landed vs planned
