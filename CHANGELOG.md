# Changelog

All notable changes to `github.com/cadasto/openehr-sdk-go` are recorded here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html). The release policy is in [`docs/releases.md`](docs/releases.md).

`v0.x` minors *may* break the public API, so **pin to the exact tag**. Each release below calls out its breaking changes.

## [Unreleased]

## [0.60.0] - 2026-12-20

Sixtieth `v0.x` minor: the Demographic API gains a contribution client, which commits several parties in one atomic contribution and reads one back. **Breaking:** a contribution builder fails on a nil or unusable per-version committer, and the EHR contribution's `Validate` refuses an imported version whose item holds another class than its wrapper.

### Added

- **`openehr/client/demographic/contribution`** commits PERSON, ORGANISATION, GROUP, AGENT and ROLE versions in one atomic contribution through `Commit` and a `Builder` of its own, refusing an imported version, and reads a contribution back through `Get` (REQ-130, REQ-174).
- **`testkit/probes`** adds PROBE-113, a Sandbox probe of the demographic contribution routes' wire, and PROBE-091 now checks the demographic `Get`'s path segment.

### Changed

- **Breaking: contribution builders** fail `Build` on a nil or unusable `WithVersionCommitter` instead of falling back to the batch committer, and the EHR `Submission.Validate` refuses an imported version whose item's payload class differs from its wrapper's (REQ-130).
- **Contribution `Submission.Validate`** refuses a nil `Submission` instead of panicking, and names a version of a foreign type by its Go type without calling its methods (REQ-130).
- **`testkit/corpus`** re-pins EHRbase's openEHR_SDK after its 2.37.0 release, its integration tests, and its server after the 2.39.0 and 2.40.0 releases, with no vendored file changed.

## [0.59.1] - 2026-12-15

First `v0.59` patch: the test corpus follows two upstream releases, with no change to the SDK's packages.

### Changed

- **`testkit/corpus`** re-pins reference content v0.5.0, whose patient, care provider and organisation templates move to v2.0.0 and group template to v1.0.1, and EHRbase integration tests at `e8183a7`, adding one AQL `WHERE` suite (PROBE-027, PROBE-107).

## [0.59.0] - 2026-12-14

Fifty-ninth `v0.x` minor: canonical XML reads and writes the ITS-XML 2.0.0 namespace beside `/v1`, and an operational template's other languages reach the compiled template, the example generator and the web template. **Breaking:** canonical XML refuses a document that mixes the `/v1` and `/v2` namespaces, and `canxml.Marshal` and `MarshalIndent` take a trailing options list.

### Added

- **Canonical XML** reads, and through `canxml.WithNamespace(canxml.NSv2)` writes, the ITS-XML 2.0.0 namespace `/v2` beside `/v1`, reports a document's namespace through `canxml.WithDocumentNamespace`, and reads ENTRY's old `work_flow_id` (REQ-056).
- **An operational template's other languages** reach `CompiledNode.Term`, the new `Compiled.Languages()`, the example generator's `Options.Language` and the web template's `languages` (REQ-111, REQ-107, REQ-106).

### Changed

- **Breaking: canonical XML decode** refuses a document whose elements mix the `/v1` and `/v2` namespaces, and `canxml.Marshal` and `MarshalIndent` take a trailing `...EncoderOption`, which breaks their use as function values (REQ-056).
- **The web template** of a template in more than one language fills `localizedNames`, `localizedDescriptions` and `localizedLabels` in each language; a single-language template's output is unchanged (REQ-106).
- **`testkit/corpus`** re-pins reference content v0.4.0, whose nine operational templates take structured ids such as `openEHR-EHR-EHR_STATUS.t_ehr_status.v1.0.0` (PROBE-027).
- **The minimum `go-oidc/v3` and OpenTelemetry** move to v3.22.0 and v1.48.0, routine upstream releases; the auth, SMART and transport layers behave as before.
- **Toolchain pins.** The Go dev image moves 1.27.4 → 1.27.5 and golangci-lint v2.15.0 → v2.16.0; the `go.mod` floor stays `1.27.0`.

## [0.58.0] - 2026-12-04

Fifty-eighth `v0.x` minor: FLAT and STRUCTURED decode read the rest of the *Simplified Formats* `ctx/` keys, and tell a value the template refuses from one the format refuses. **Breaking:** decode refuses a malformed `ctx/` key it used to ignore, and an ordinal whose code the template lists only in another terminology.

### Added

- **`simplified.ErrTemplateConstraint`** marks a decode value the template refuses, as against one the format refuses, and still matches `ErrUnsupportedDatatype`, so existing `errors.Is` checks keep working (REQ-053).
- **FLAT and STRUCTURED decode** read the reference ids, participation identifiers, provider, work flow id, ACTION, ACTIVITY, INSTRUCTION, history-origin and link `ctx/` keys, filling only what the body leaves empty (REQ-053).

### Changed

- **Breaking: FLAT and STRUCTURED decode** refuse a malformed `ctx/` key they used to ignore, such as an id with no `ctx/id_namespace`, and an ordinal whose code the template lists only in another terminology, and admit any code where a coded alternative lists none (REQ-053).

## [0.57.0] - 2026-12-03

Fifty-seventh `v0.x` minor: the request span follows the OpenTelemetry HTTP client conventions and masks the request's path and query values and the server's error code. **Breaking:** the span's attribute names change, so queries and dashboards on `http.method`, `http.url`, `http.route`, `http.status_code` or `http.response_content_length` must move to the new names.

### Changed

- **Breaking: the request span** takes the OpenTelemetry HTTP client attribute names, masks path and query values in `url.full` and a failed call's error code, and breaks queries on the old `http.*` names (REQ-090).

## [0.56.0] - 2026-12-02

Fifty-sixth `v0.x` minor: FLAT and STRUCTURED write the DV_MULTIMEDIA and EVENT_CONTEXT spellings EHRbase and FerroEHR both keep, an AQL result set decodes in one pass, and AQL parsing does less discarded work. **Breaking:** FLAT and STRUCTURED decode refuse a `ctx/` facility or field that disagrees with its other spelling.

### Added

- **`aql.ResultSet.UnmarshalJSONFrom` and `aql.ResultMeta.UnmarshalJSONFrom`** decode a result set in one pass that follows the decoder they are handed, so the query client reads 10,000 rows in about 40% of the time (REQ-052).

### Changed

- **Breaking: FLAT and STRUCTURED decode** refuse a `ctx/health_care_facility|name` that is not the name of the underscore facility beside it, and a STRUCTURED `ctx` field whose two spellings give different values (REQ-053).
- **The FLAT and STRUCTURED codecs** write a STRUCTURED DV_MULTIMEDIA's bare value as `""` and EVENT_CONTEXT's end time, location and name-only facility as `ctx/` keys, and give `ctx/participation_*` to each ENTRY lacking one (REQ-053, REQ-140).
- **`aql.ResultSet` and `ResultMeta`** keep a member whose name differs from a documented one only by letter case in `Extras` alone through the query client, and a v1 decoder's `UseNumber` now reaches the cells (REQ-052).
- **`parse.ParseQuery`, `Emit`, the date and time constraint checks and `transport.Client.Do`** skip work they discarded: `ParseQuery` allocates 20% less on the AQL suite corpus and an unconstrained date check nothing (REQ-113, REQ-103).

## [0.55.0] - 2026-11-29

Fifty-fifth `v0.x` minor: a validator can cap the issues one call keeps, and `RandomFill` writes plausible names, dates and identifiers where a template leaves a value open.

### Added

- **`validation.Limits.Issues` and `Result.Omitted`** keep the first N issues of a call and count the rest, so a body that breaks one rule in many places no longer grows the result without bound (REQ-171).

### Changed

- **`instance.RandomFill`** gives an open text, date or identifier a value that fits its ELEMENT's name and party, such as a person's name or a birth date, so every `RandomFill` body changes for a given seed (REQ-107).

## [0.54.0] - 2026-11-27

Fifty-fourth `v0.x` minor: ROLE.performer is optional, canonical JSON and XML leave out an empty mandatory member held by value, canonical XML encodes with fewer allocations, and a Web Template is read-only once made. **Breaking:** `rm.Role.Performer` is a pointer.

### Added

- **`canxml.EncodeString` and `EncodeText`** write a string or text member as `EncodeElement` writes it, without copying the value into an interface, and the generated `MarshalXML` methods use them (REQ-056).

### Changed

- **Breaking: `rm.Role.Performer`** is a `*rm.PartyRef`, as ROLE.performer is optional for a generic role (SPECRM-134), so canonical JSON and XML leave an absent performer out and the RM floor reports none missing (REQ-041).
- **`canjson` and `canxml`** leave out a mandatory member held by value as a struct when it is its type's zero value, so only a document the RM floor already refuses re-encodes to different bytes (REQ-052, REQ-056).
- **`canxml.Marshal`** writes the same bytes with fewer allocations, 73 in place of 132 on a body-weight composition (REQ-056).
- **The `canxml` codec helpers and the interval classes' JSON decoders** return `typereg.ErrNilArgument` for a nil encoder or decoder, where they panicked (REQ-025).
- **`webtemplate.WebTemplate`** is read-only once made: `Build` allocates 38% fewer objects, and the FLAT and STRUCTURED codecs keep their tables per Web Template, so one changed in place reads through the old tables (REQ-053, REQ-106).

## [0.53.0] - 2026-11-26

Fifty-third `v0.x` minor: the demographic client gains item tags and canonical XML, the types every REST client shares move to `openehr/client`, the composition builder refuses early the paths it cannot write, and canonical XML types a generic member's class value. **Breaking:** the demographic repository gains methods and checks the party class, the reads refuse a caller's embedded Ref, probe 073 takes a format, and `Set` and `canxml.Marshal` refuse inputs they accepted.

### Added

- **`demographic.GetTags`, `SetTags`, `DeleteTag` and `ListTags`** read, replace and delete the ITEM_TAGs on a party, or search the tags of every party by key, value or target path (REQ-059).
- **`demographic.WithFormat` and `WithGetFormat`** let the PARTY writes and reads, the versioned_party reads included, use canonical XML as well as canonical JSON, and `WithRawBody` hands back a read's body as received (REQ-173, REQ-174).
- **`openehr/client`** now holds the types every REST client shares, such as `Ref`, moved from the EHR client package; its new `ValidateRef` refuses a nil Ref, a nil pointer or an empty id with `transport.ErrInvalidConfig` (REQ-025).
- **`rminfo.BoundTypeReporter` and `AttrMeta.BoundTypeName`** give an attribute's type with the generic parameters its BMM declaration binds, such as `DV_INTERVAL<DV_DATE>` for PARTY_RELATIONSHIP's `time_validity`, where the plain RM type is DV_INTERVAL (REQ-048).
- **`cmd/examples/demographic-crud`** runs the demographic client offline: it creates a PERSON, reads it in canonical JSON and XML, updates and tags it, and reads an earlier version.

### Changed

- **Breaking: `demographic.Repository`** gains the four item-tag methods, and its `Get` and versioned reads take options, so an implementation outside the module must add them (REQ-059, REQ-173).
- **Breaking: `demographic.Get`** fails with a `*transport.DecodeError` when the body names a PARTY class other than the one the call asks for, instead of returning that party (REQ-173).
- **Breaking: `composition.Get` and `demographic.Get`** refuse with `transport.ErrInvalidConfig` a caller's own type that embeds one of the SDK's Ref types, which they accepted before, and a nil pointer, which panicked (REQ-025).
- **Breaking: `demographicprobes.Probe073DemographicRoundTrip`** takes the `demographic.Format` to round-trip the party in, canonical JSON or canonical XML (REQ-173, PROBE-073).
- **Breaking: `composition.Builder.Set`** refuses with `ErrInvalidPath` the root, a path ending in one list member and an ambiguous positional `[@N]` path, which before `Build` refused or, for `[@N]`, wrote into the list's first item (REQ-101).
- **Breaking: `canxml.Marshal`** writes `xsi:type` on a class value in a member typed by a generic parameter, such as ORIGINAL_VERSION data or an Interval bound, and refuses a value that is neither RM class nor primitive (REQ-056).
- **`demographic.Create` and `Update`** report a party the codec cannot serialise as a `*demographic.EncodeError`, before any request, in place of a plain error (REQ-173).
- **`testkit/corpus`** re-pins the EHRbase integration tests and reference content v0.3.0, where `PERSON-PatientIdentity.v1` folds into `PERSON-Patient.v1`, and two FOLDER samples join the round-trip hold-out set (PROBE-030).

### Deprecated

- **The shared names in `openehr/client/ehr`** keep working as deprecated aliases of the same names in `openehr/client`, and the item-tag header and no-representation error texts start `client:` instead of `ehr:`.

## [0.52.0] - 2026-11-20

Fifty-second `v0.x` minor: the reference templates move to their own repository, AQL parsing refuses nesting past 128 levels, AQL lint reads names in any letter case and every archetype a class bracket names, and validation checks codes, quantities and ordinals typed, allocating less. **Breaking:** `openehr/template/generic` is removed, `parse.Parse` and `Emit` refuse deeper nesting, and AQL lint fails an upper-case path attribute.

### Added

- **`CodePhrase.ValidateCode`, `DvQuantity.ValidateQuantity` and `CDvOrdinal.ValidateOrdinal`** in `openehr/template/constraints` check a typed value and return what `Validate` returns for it (REQ-103).
- **`aql.ErrLimitExceeded`** matches the error for a query `parse.Parse` refuses as nested too deep and for a `CONTAINS` chain `Emit` cannot write (REQ-109, REQ-119).
- **`parse.ClassExpr.Archetypes`** lists every literal archetype HRID a class bracket names, structured or not; `ClassExpr` and `FromClause` can no longer be compared with `==` (REQ-113).

### Changed

- **Breaking: `parse.Parse`** refuses a query whose parentheses and path-predicate brackets nest more than 128 levels, before parsing it, and `Emit` refuses a `CONTAINS … AND` chain more than 64 levels deep (REQ-109, REQ-119).
- **Breaking: AQL lint** fails an upper-case letter in a path attribute with the Error `aql_path_attribute_case`, and reads keywords, functions and class names, the `EHR` root included, in any letter case (REQ-109).
- **AQL lint** reads the archetypes of a class bracket the parser leaves unstructured, such as `[hrid and archetype_node_id=at0001]`, checking them against the template instead of warning `aql_from_archetype` (REQ-109, REQ-113).
- **Template validation** allocates 42 to 63% fewer objects per walk, reading list items into reused buffers, and reports the same issues (REQ-171).
- **A long-lived `canxml` stream decoder and a kept compiled template** hold less memory: the decoder gives back a large value's buffer, and the template no longer keeps its source document's text (REQ-056, REQ-111).

### Removed

- **Breaking: `openehr/template/generic`** is removed; its EHR_STATUS and FOLDER templates, unchanged, ship with demographic templates in [Cadasto/openehr-reference-content](https://github.com/Cadasto/openehr-reference-content) (REQ-178 retired).

## [0.51.0] - 2026-11-18

Fifty-first `v0.x` minor: ID-token verification can trust a named project, validating compositions no longer links the AQL parser, the generic EHR_STATUS and FOLDER templates ship in a package, the instance generator writes representative magnitudes, and the FLAT codec and canonical JSON encode are faster. **Breaking:** the AQL entry points of `openehr/validation` move to `aqlvalidation`, the RM floor reads `is_integral` as a precision of 0, and `rminfo`'s class lists are shared.

### Added

- **ID-token verification in `auth/smart` and `smart`** can trust a named project, accepting every audience of a token whose `aud` lists that project and whose `azp` is the client ID (REQ-062, REQ-064).
- **`openehr/template/generic`** ships the generic `EHR_STATUS` and `FOLDER` templates as operational template XML and compiled once, under ids that never start refusing an instance they accepted (REQ-178).

### Changed

- **Breaking: the AQL entry points of `openehr/validation`** move to the new `openehr/validation/aqlvalidation` as `Validate` and `ValidateWithTypeRelation`, so validating compositions no longer links the AQL parser (REQ-013, REQ-109).
- **Breaking: the RM floor** reads `DV_PROPORTION.is_integral` as a precision of 0 where one is set, so a fraction with another precision now fails `Fraction_validity`, its `Issue.Value` the precision (REQ-112, REQ-168).
- **Breaking: `rminfo.RequiredAttributes` and `ConcreteDescendants`** return one list per class, shared by every call, which a caller must not modify (REQ-048).
- **Template validation** reports an omitted or `null` data value part once, as `required` with no `primitive_*` finding beside it, and admits any value under a primitive constraint with no item (REQ-102, REQ-171).
- **The instance generator** gives quantity and count magnitudes a representative value, writes each performer as a `PARTY_IDENTIFIED` named `example`, prefers an ordinal pair with a code and writes no fraction the RM floor refuses (REQ-107).
- **`instance.Generate`** resolves each node's built type once and sizes its lists up front, running about 28% faster on a large template with the same output (REQ-107).
- **The FLAT codec** allocates less on encode and decode, reading each leaf's canonical JSON in place, and writes the same bodies (REQ-053).
- **Canonical JSON encode** of RM and AOM 1.4 values writes the same bytes faster, from generated code that writes each member, and a binary that encodes it grows by about 14% (REQ-052).

## [0.50.0] - 2026-11-17

Fiftieth `v0.x` minor: the generator builds each detail level as ITS-REST names it, FLAT and STRUCTURED read the spellings EHRbase and FerroEHR write, the RM floor checks archetype roots per node, and parsed AQL class brackets carry their predicate. **Breaking:** Web Template ids and FLAT and STRUCTURED keys change for sole events and code-fixed names, `MarshalStructured` writes `|value`, and the RM floor and time constraints refuse more.

### Added

- **`parse.ClassExpr.ParsedPredicate` and `aql.IdentifiedPath.ParsedPredicate`** give a `FROM` / `CONTAINS` class bracket and a path's alias-root bracket the parsed predicate a path step has, a name's escapes resolved (REQ-113, PROBE-095).

### Changed

- **Breaking: Web Template ids and FLAT and STRUCTURED keys** drop a sole event's segment, whatever its type, and follow a name fixed by one code, `heart_rate` for `rate` (REQ-106, REQ-111, REQ-053).
- **Breaking: `MarshalStructured`** writes a bare value beside a leaf's members as the reference's `|value`, and decode reads the bare-value, proportion, ordinal, folded-event and instruction-details spellings EHRbase and FerroEHR write (REQ-053, REQ-140).
- **Breaking: the RM floor** decides `LOCATABLE.Archetyped_valid` per instance, so a FOLDER or nested root without `archetype_details`, or naming another archetype than its node id (`archetype_root_id`), now fails (REQ-112).
- **Breaking: `CTime.Validate`, `CDateTime.Validate` and the RM floor's interval order** compare a zoned value with a zoneless one as XML Schema does, refusing one over 14 hours outside a zoneless bound (REQ-103, REQ-112).
- **The instance generator** builds each detail level as the ITS-REST template example names it, `Large` as the complete level, with leaf values that carry a meaning; `NewBuilder`'s skeleton keeps its shape (REQ-107).
- **A FLAT or STRUCTURED decode with `WithTemplate`** reads a coded name the template leaves open as the `DV_CODED_TEXT` the generator writes, where it gave the archetype's `DV_TEXT` (REQ-053).
- **`parse.ClassExpr.Archetype`** also carries the archetype of a named class bracket, `[archetype-id, name]`, and AQL lint reads every archetype a class names, inside an `AND` / `OR` bracket too (REQ-113, REQ-109).
- **Validation with a missing-member report** writes each absent member's path once, allocating less with identical results (REQ-112).

## [0.49.1] - 2026-11-15

First `v0.49` patch: a seeded `RandomFill` gives the same values on Apple Silicon as on amd64, the Makefile and scripts run on a stock Mac, and the auth dependencies take upstream bug-fix releases.

### Added

- **The Makefile and scripts** run under macOS's make 3.81 with Homebrew bash and GNU sed, `make doctor` names the make, bash and sed in use, and `make test-fused` runs the tests with arm64's rounding.

### Changed

- **A seeded `RandomFill`** gives the same reals on Apple Silicon as on amd64, where 0.49.0 and earlier differed in a real's last bits for the same `ValueSource` (REQ-107).
- **The minimum `golang.org/x/oauth2` and `go-jose/v4`** move to v0.38.0 and v4.1.9, upstream bug-fix releases; the `auth/` and `smart/` layers sign and verify as before.

## [0.49.0] - 2026-11-14

Forty-ninth `v0.x` minor: FLAT and STRUCTURED gain sample counts, history origins, interval attributes and workflow definitions, and complete coded values from the template; the Web Template matches the EHRbase reference for ACTION transitions, multi-type ELEMENTs and node names; FLAT decode and validation do less work per call. **Breaking:** a duplicate sibling's id and keys become `<id>_1`, ACTION and multi-type ELEMENT values move to the reference's keys, and FLAT decode, canonical XML and the operational template reader refuse more malformed input.

### Added

- **`validation.WithMissingPointers`** takes the missing-member pointers canjson and canxml report as they are, through the pointers' new `Parent` and `Token`, without writing their text (REQ-112, REQ-175).
- **FLAT and STRUCTURED** carry `|sample_count`, `history_origin`, an abstract EVENT's interval attributes and an INSTRUCTION's workflow definition, and read the format's input shorthands (REQ-053, REQ-140).
- **`simplified.WithDefaultTime` and `ErrNotModelled`** give a body without a start time the caller's clock and mark a key the format defines and the SDK does not model, still matching `ErrUnknownPath` (REQ-053, REQ-170).
- **The AQL EXISTS, LIKE and MATCHES expressions** carry `ParsedPath` as a comparison does, so two parsed ones no longer compare equal with `==` (REQ-113, PROBE-082).
- **`constraints.CodePhraseWithTerminologyOf` and `CodeReference.ReferenceSetTerminology`** read the terminology a `terminology:` reference set names, which decode, the generator and the Web Template builder now use (REQ-103, REQ-106, REQ-107).
- **`definition.MaxUploadBytes` and `ErrUploadTooLarge`** export the template upload ceiling and its size refusal, which still matches `transport.ErrInvalidConfig` (REQ-108).

### Changed

- **Breaking: Web Template ids and FLAT and STRUCTURED keys** of a duplicate sibling become `<id>_1`, `<id>_2`, such as `dv_text_1` for `dv_text2`; decode still reads the earlier spelling and names it in a refusal (REQ-053, REQ-106).
- **Breaking: the Web Template** adds an ACTION's in-context `time` and merged `ism_transition` and a multi-type ELEMENT's `<type>_value` children, keyed in FLAT and STRUCTURED as the reference keys them; decode reads the earlier keys (REQ-053, REQ-106).
- **Breaking: FLAT and STRUCTURED decode** refuses a malformed key such as `a//b|` and, with `WithTemplate`, a coded text whose terminology neither body nor template gives; an unplaceable underscore sub-path wraps `ErrUnknownPath` (REQ-053, REQ-170).
- **Breaking: canonical XML and the operational template reader** refuse, in every mode, CDATA and character references outside the root element, a markup declaration inside it and a malformed document type declaration (REQ-056, REQ-176).
- **The Web Template** names a node by the name its template pins and an in-context leaf by its lower-case RM attribute, so FLAT writes no `_name` for a pinned composition name (REQ-106, REQ-053).
- **A FLAT or STRUCTURED decode with `WithTemplate`** completes a coded value from the template, takes the composition category and an ACTIVITY's `action_archetype_id` from it, and orders `HISTORY.origin` as the reference does (REQ-053).
- **The instance generator** writes `/.*/` for an `action_archetype_id` its pattern does not list and a non-empty value for a pattern-only string, and refuses, with `ErrConstraintUnsatisfiable`, a `DV_EHR_URI` whose constraint admits no ehr value (REQ-107).
- **`transport.BodyReadError.Complete`** is true for an over-long indented first trailer line, a trailer cut after the last chunk and `flate.InternalError` (REQ-151).
- **FLAT decode, `ValidateJSON` and `ValidateXML`** do less work per call with identical results, FLAT decode allocating about a quarter less (REQ-053, REQ-112).

## [0.48.0] - 2026-11-08

Forty-eighth `v0.x` minor: the definition client reads both forms of an ADL 1.4 template, a lost body says whether it arrived whole, tokens take a maximum lifetime, and the contribution docs say what EHRbase needs on a commit audit. **Breaking:** object version ids parse strictly, signers refuse RSA keys under 1024 bits, and `definition.Repository` gains two methods.

### Added

- **`definition.GetOperationalTemplate` and `GetWebTemplate`** read the two forms ITS-REST serves for an ADL 1.4 template, chosen by `Accept`, and return the body verbatim with its metadata (REQ-177, PROBE-112).
- **`transport.BodyReadError.Complete`** says whether a lost 2xx body arrived whole, so a caller no longer matches net/http's error text (REQ-151).
- **`WithMaxTokenLifetime`** on `auth/clientcreds` and `auth/jwtbearer`, and `Config.MaxTokenLifetime`, give a token without `expires_in` an expiry and cap a later one (REQ-063).
- **The testkit recordings** gain EHRbase 2.37.1 answering contribution commits with and without a system id and as `UPDATE_AUDIT`, and the `contribution` docs say such a server needs a system id (REQ-130, REQ-082).

### Changed

- **Breaking: `rm.ParseObjectVersionID`** refuses an object id or creating system id that is no UID form, and `rm.ParseVersionTreeID` refuses `+1`, `01` and parts past 64 bits (REQ-120).
- **Breaking: `jwtbearer.NewClaimsSigner` and `NewClientAssertion`** refuse an RSA key under 1024 bits at construction, an opaque signer included (REQ-068).
- **Breaking: `definition.Repository`** gains `GetOperationalTemplate` and `GetWebTemplate`, so an implementation outside the module must add them (REQ-177).

### Deprecated

- **`definition.GetTemplate`** remains as an alias of `GetOperationalTemplate`, and its errors now carry the `definition.GetOperationalTemplate:` prefix (REQ-177).

## [0.47.0] - 2026-11-07

Forty-seventh `v0.x` minor: canonical XML keeps empty strings as canonical JSON does and marks input that is not well-formed, FLAT and STRUCTURED handle reused siblings told apart by their names, operational templates read faster, and the testkit corpus gains sixteen templates. **Breaking:** the canjson and canxml report options pass `Pointer` and `Path` values written on demand, and canonical XML refuses white space before the XML declaration.

### Added

- **Canonical XML** gains `WithStringText`, which keeps a string sent empty or as white space as canonical JSON does, and `ErrNotWellFormed`, which marks input that is not well-formed XML (REQ-056, REQ-175).
- **The testkit corpus** gains ten EHRbase server test templates, four vital-signs templates (CaboLabs with its own composition, CKM, Ripple, and IDCR on current CKM archetypes) and generic FOLDER and EHR_STATUS templates (PROBE-111, REQ-056).

### Changed

- **Breaking: the report options** of canjson and canxml pass a `Pointer` or `Path` value written on demand instead of a string, so a report's memory no longer grows with the document's depth (REQ-170, REQ-175).
- **Breaking: canonical XML** refuses white space before the XML declaration, as the operational template reader does in strict mode, and no longer reports a one-space TERM_MAPPING `match` as missing or empty (REQ-056, REQ-111, REQ-175).
- **FLAT and STRUCTURED** encode and decode reused siblings that differ only by their template names, such as two named events, where encode failed on a path resolving to both (REQ-053, REQ-111, REQ-140).
- **The corpus template `vital_signs`** takes the RM's 0..1 existence on its protocol, state and their items, and its exported 1..1 form stays as `blood_pressure_strict_existence`.
- **The operational template reader** decides on its second, tolerant reading from the tokens its first decode reads instead of scanning the document's bytes, so a read takes 4% to 12% less time (REQ-111).
- **The minimum `go-jose/v4`** moves to v4.1.8, which adds ML-DSA signatures; the `auth/` and `smart/` layers sign and verify as before.

## [0.46.0] - 2026-11-06

Forty-sixth `v0.x` minor: canonical XML reports what a document sends nilled or empty and decodes as canonical JSON does, generated documents pass the template validator again, and FLAT and the Web Template take values and labels as the reference does. **Breaking:** the deprecated OPT parser is removed, auth discovery and token documents decode with `encoding/json/v2`, and canonical XML, the operational template reader and `templatecompile.Compile` refuse input they accepted.

### Added

- **`canxml.WithPresence`** reports each member a document sends nilled or empty, by its JSON Pointer and how it was sent, and `WithMissing` names a list item after a foreign-namespace sibling at its decoded position (REQ-175).
- **The Web Template** gives a TEXT input a non-blank `C_STRING` pattern as `validation.pattern`, and takes names and labels from the node's own archetype, as the reference does (REQ-106).

### Changed

- **Breaking: auth discovery and token documents** (SMART and OpenID configurations, token responses, RFC 6749 errors) decode with `encoding/json/v2`, so a case-variant or repeated member now fails instead of replacing the real one (REQ-062, REQ-063, REQ-071).
- **Breaking: canonical XML** refuses over-deep primitives, repeated attributes and misplaced XML declarations, keeps a repeated child's first value, reads nilled or empty members as absent, and fills a reused value as JSON does (REQ-056, REQ-175).
- **Breaking: the operational template reader** refuses a misplaced XML declaration in strict mode and reads a white-space `list_open` as empty, and `templatecompile.Compile` refuses an excluded interval end past the 32-bit `Integer` (REQ-103, REQ-111).
- **`transport.New` and `Do`** refuse a typed-nil token source, reauthentication hook or tracer provider, where they panicked at first use (REQ-025).
- **The openEHR error envelope** decodes with `encoding/json/v2`, so member names match exactly and a body with a repeated member is left undecoded (REQ-093).
- **Template validation** reads a node with no `rm_type_name` as its attribute's type, as the compile step does, and `Coverage.External` lists a `C_CODE_REFERENCE` leaf naming only a reference set (REQ-102, REQ-171).
- **The instance generator** writes a primitive the template names with no child, gives an `openehr`-coded name its agreed rubric, and reads a typed-nil `ValueSource`, `Composer` or `UIDsFrom` as absent, where it panicked (REQ-107).
- **A FLAT or STRUCTURED decode with `WithTemplate`** gives an ordinal the terminology the template codes it in, where it wrote `local`, and a node's name from its own archetype (REQ-053).
- **The vendored EHRbase corpora** move to newer upstream commits, recorded in `UPSTREAM_PINS.txt`, where `test_all_types` writes its partial date as `2019-01` (PROBE-105).

### Removed

- **The deprecated OPT parser**, `template.ParseOPT` with its node tree and path walk, and `fixtures.ParseOPTBytes`: read an OPT with `aom14.ReadOperationalTemplate` and compile it with `templatecompile.Compile` (REQ-111).

## [0.45.0] - 2026-11-05

Forty-fifth `v0.x` minor: the ADL 1.4 operational template model, a compile step that reads it in place of the deprecated OPT parser and reads every template the parser read, and typed failures for contribution and composition writes. **Breaking:** `templatecompile.Compile` takes the model, the `aom14` types follow the AOM 1.4 schema, canonical XML reads `Real` text and a repeated `Hash` key differently, `Accreditaton` is renamed, slot includes give patterns, and five template shapes no longer compile.

### Added

- **The `aom14` package** models the ADL 1.4 operational template: `ReadOperationalTemplate` reads an OPT within bounds, both canonical codecs write it back with nothing dropped, and `CQuantityItem` carries its units system and display name (REQ-176, PROBE-111).
- **The compiled template** carries the template's default values (`CompiledNode.DefaultValue`) and a `C_CODE_REFERENCE` as `constraints.CodeReference`, which validation, generation, FLAT and the Web Template read as its code phrase constraint (REQ-111, REQ-103).
- **The operational template reader and compile step** read every OPT `template.ParseOPT` read, as it read it, and refuse its weaker readings given `canxml.WithStrict` or the new `templatecompile.WithStrict` (REQ-111).
- **`canxml.WithMaxDepth`** bounds a decode's element depth, and a document past it, or past encoding/xml's own limit, fails with a short error wrapping `canxml.ErrLimitExceeded` (REQ-108).
- **`contribution.UnmarshalSubmission`** decodes a canonical-JSON Contribution_create body into a `Submission`, and a composition save or update the format cannot carry fails before any request with a typed `*composition.EncodeError` (REQ-130, REQ-173).

### Changed

- **Breaking: `templatecompile.Compile`** takes an `*aom14.OperationalTemplate`, path lookup runs on the compiled template through `Compiled.Resolve`, and `template.NewMultiplicity` takes interval bounds (REQ-111, REQ-100).
- **Breaking: `CompiledNode.SlotIncludes` and `SlotExcludes`**, and a slot's AQL path predicate, give each assertion's archetype-id pattern rather than its raw text (REQ-111).
- **Breaking:** an OPT holding an integer past 32 bits, a `match_negated` of true, an infinite bound no integer meets, or a definition typed as a slot or constraint, or with no RM type, no longer compiles (REQ-111).
- **Breaking: the `aom14` types** follow the AOM 1.4 schema: `CCodedText`, `COrdinal` and `CQuantity` take the schema's class names, an archetype's definition and ontology become interfaces, and a quantity item's magnitude a pointer (REQ-176).
- **Breaking: canonical XML** reads `Real` text in the `xs:double` lexical space, keeps a repeated `Hash` key's first entry, refuses an `xsi:type` prefix other than XML Schema's, and writes archetype term codes as attributes (REQ-056, REQ-170).
- **Breaking: `rm.TranslationDetails.Accreditaton`** is renamed `Accreditation`, which canonical XML now writes before `other_details`, in ITS-XML order (REQ-041).
- **Canonical JSON** writes a present empty `ITEM_LIST.items`, `ITEM_TREE.items` or `ITEM_TABLE.rows` as `[]`, the instance generator writes one the template requires by existence, and template validation reports it required when absent (REQ-052, REQ-102, REQ-107).
- **`CDate`, `CTime` and `CDateTime`** compare a value and a range bound at the precision both share, as do the RM floor's interval check and the generator's interval ordering (REQ-103, REQ-112, REQ-107).
- **`template.ParseOPT`** reads `timezone_validity` as a `VALIDITY_KIND` word, which strict mode refused and lenient mode misread for two words, or as the code 1001 to 1003 (REQ-103).
- **A stored query's `Location`** decodes each name and version segment once, so a name holding a literal `%` comes back as stored (REQ-057).
- **`bmm.LoadAll`** settles a class that several includes reach whatever their order, the schema descending from the others winning, and otherwise returns `ErrSchemaConflict` (REQ-045).
- **The minimum `go-jose/v4`** moves to v4.1.7, which fixes five security advisories, among them denial of service and panics on crafted JOSE input.

### Deprecated

- **`template.ParseOPT` and its tree:** read an OPT with `aom14.ReadOperationalTemplate` and compile it with `templatecompile.Compile`; a later release removes them (REQ-100, REQ-111).

## [0.44.0] - 2026-10-30

Forty-fourth `v0.x` minor: failed health probes carry their HTTP status, a parsed AQL query locates each clause in its source, the openEHR error envelope reads the coded `errors` list, and error text carries no payload values or requirement ids. **Breaking:** the VERSIONED_PARTY version reads refuse an empty 2xx body.

### Added

- **`admin.StatusError`** carries a failed probe's path and HTTP status, and `admin.ErrUnexpectedStatus` matches the statuses no `transport` sentinel covers, 600 to 999 included (REQ-083).
- **`parse.Query.Spans`** gives the byte offsets of each clause, and of the WHERE expression, in the source text (REQ-113).
- **The openEHR error envelope** reads the coded `errors` list beside `coded_text`, keeps the code when a member has the wrong JSON type, and fills `CodedTextItem.Value` under `WithRawErrorBodies(true)` (REQ-093).

### Changed

- **Breaking: the VERSIONED_PARTY version reads** return `ErrInvalidShape` on an empty or `null` 2xx body, 204 included, as the composition and EHR_STATUS reads do (REQ-174).
- **Error text** names no requirement id, FLAT refusals name keys instead of composition values, and a `cadasto/admin` probe's request failure leaves out net/http's text (REQ-093, REQ-053).
- **Canonical JSON decode**, the `WithMissing`, `WithStrict` and `ValidateJSON` reports, and AQL lint do less work per call, with identical results (REQ-052, REQ-108, REQ-175).

## [0.43.0] - 2026-10-29

Forty-third `v0.x` minor: the instance generator builds the template shapes it used to refuse, SMART auth checks key use and token lifetimes, zoned date-times order as instants, and decoding and validation do less work per call. **Breaking:** `rm.Real` decode refuses lossy literals, SMART auth refuses keys and member spellings it accepted, zoned `DV_DATE_TIME` values order by UTC, and `rmpath` and `aql.Compare` refuse inputs they accepted.

### Added

- **`smart.JWKS.MinRefreshInterval`** limits how often a verification miss refetches the key set, 30 s from `NewJWKS`, and `smart.TokenResponse.HasExpiresIn` tells a missing `expires_in` from a zero one (REQ-062, REQ-063).

### Changed

- **Breaking: `rm.Real` decode refuses a lossy literal, one a float64 cannot hold at its written precision, replacing the 17-digit budget (REQ-052, REQ-056).** Canonical JSON and XML refuse `9007199254740993` and accept `18446744073709551616`.
- **Breaking: SMART auth verifies an ID token only with a signing key for its `alg`, reads JOSE member names case-sensitively, and takes `expires_in` 0 as a zero lifetime (REQ-062, REQ-063).** `jwtbearer` refuses a negative lifetime.
- **Breaking: zoned `DV_DATE_TIME` values** compare and order as UTC instants, so the interval checks on them change, and the `DV_URI` and `DV_EHR_URI` functions answer instead of panicking (REQ-120, REQ-123).
- **Breaking: `rmpath`** refuses the predicates outside its grammar it used to misread, and `composition.Builder` builds a path through a class held by value, such as `ism_transition/current_state` (REQ-121, REQ-101).
- **Breaking: `aql.Compare`** refuses a literal or parameter as its left operand, and the AQL linter accepts `content[<archetype id>]` paths it warned on (REQ-119, REQ-109).
- **`instance.Generate` and `composition.NewSkeleton`** build untyped and abstract children and intervals over abstract ordered types they used to refuse, and a list topped up to its lower bound takes the first child with room (REQ-107).
- **Canonical JSON decode**, FLAT decode with a template, AQL parsing and template validation do less work per call, with identical results (REQ-052, REQ-053, REQ-171).
- **`cmd/cdrcheck`** redacts percent-encoded credentials and refuses a template rename onto another input's id (REQ-082).

## [0.42.0] - 2026-10-27

Forty-second `v0.x` minor: the canonical decoders report the mandatory members a document leaves out and the validators read that report, the RM floor evaluates three more invariants, canonical XML follows the ITS-XML schemas, and auth values print and log without their credentials. **Breaking:** `Validate`, `Validator.Validate` and `ValidateRM` take variadic options, the RM floor and canonical XML refuse inputs they accepted, and `transport` retries PUT and DELETE only under `RetryNonIdempotent`.

### Added

- **The canonical JSON and XML decoders report the mandatory members a document leaves out with `WithMissing`, and `validation.ValidateJSON`, `ValidateXML` and `WithMissing` read that report (REQ-175, ADR 0033).** The default decode is unchanged.
- **`parse.FunctionCall.Raw`** keeps an AQL function call's source text, as paths and literals already do (REQ-113).
- **The ITS-XML schemas** are vendored under `resources/its-xml/`, and every vendored upstream resource has a sha256 manifest that `make ci` checks offline (REQ-041).
- **Replay recordings** of error envelopes and composition updates from EHRbase and FerroEHR, with two new `make probe-record` scenarios (REQ-082).

### Changed

- **Breaking: `validation.Validate`, `Validator.Validate` and `ValidateRM`** take variadic options, so a caller that stores one in a function value of the old type no longer compiles (REQ-175).
- **Breaking: the RM floor**, and so template validation, refuses an empty `links` or `location` and a `DV_EHR_URI` without the `ehr` scheme (REQ-112).
- **Breaking: canonical XML writes children in the ITS-XML schema order, and refuses text before the root and, under `WithStrict`, stray text inside elements (REQ-056).** A primitive that does not decode fails with a value-free `*canxml.DecodeError`.
- **Breaking: `transport` retries PUT and DELETE only under `RetryNonIdempotent` (REQ-091).** `WireError.Error` quotes the openEHR code.
- **`simplified.WithTemplate` decodes what `MarshalFlat` and `MarshalStructured` wrote to a composition that validates against the template, with members in template order (REQ-053).** An ACTION with no archetyped transition writes its `current_state` terminology.
- **Auth, SMART, discovery and transport values print and log without their credentials (REQ-060).** Two `StaticTokenSource` values from equal tokens no longer compare equal.
- **A SMART refresh** outlives the call that started it, and on a transient renewal failure the token sources serve the still-valid token, with backoff (REQ-063).
- **Service discovery** honours the cache lifetime a response declares, so `max-age=0`, `no-store` and `no-cache` refetch on the next use (REQ-071).
- **Contribution bodies** leave a typed-nil RM slot out instead of writing `null`, and `definition.UploadTemplate` strips a leading UTF-8 byte-order mark (REQ-052, REQ-130).

### Deprecated

- **`validation.ValidateRMEHRStatusBytes`**, which `ValidateJSON` now covers (REQ-175).

## [0.41.0] - 2026-10-26

Forty-first `v0.x` minor: template validation and the OPT parser check what a live CDR cross-check showed they missed, the instance generator writes documents EHRbase and FerroEHR accept, and the composition and EHR_STATUS clients read a record's version history. **Breaking:** `ValidateComposition` and the strict OPT parse refuse inputs they passed, `Generate` refuses more templates, and `composition.Repository` and `ehrstatus.Repository` each gain five methods.

### Added

- **`composition` and `ehrstatus` read a record's version history: the versioned object, its revision history, and a version, latest, at a time or by id (REQ-174, PROBE-109).** A logically deleted version reads with no payload.
- **The OPT parser reads open string lists, quantity property units and ADL 1.4 temporal patterns and ranges (REQ-100, REQ-103, REQ-034).** `terminology.QuantityPropertyByCode` and `QuantityProperties` look up the openEHR property-unit table.
- **`make cdr-crosscheck`** checks generated documents and the CDRs' own examples against live CDRs, opt-in through environment variables (REQ-082).

### Changed

- **Breaking: template validation and the strict OPT parse are tighter (REQ-102, REQ-103, REQ-100).** Quantity property units, temporal patterns and ranges, attributes the RM class lacks, sibling occupancy and the RM's non-empty lists are now checked.
- **Breaking: the instance generator writes what EHRbase and FerroEHR accept (REQ-107).** `Large` writes every use of an archetype, entries and parties carry no uid the template does not ask for, and more templates draw `ErrConstraintUnsatisfiable` or `ErrArchetypeIDMissing`.
- **Breaking: `composition.Repository` and `ehrstatus.Repository` gain the five version reads (REQ-174).** A type implementing either interface must add them.
- **Every `version_at_time` the SDK sends keeps its fraction of a second, in UTC (REQ-174).** A time whose UTC year RFC 3339 cannot write fails with `transport.ErrInvalidConfig` before the request.
- **Auth dependency upgraded to `go-jose/v4` v4.1.6.** A routine upstream release for the `auth/` and `smart/` layers, with no SDK API change.

## [0.40.0] - 2026-10-25

Fortieth `v0.x` minor: the composition client writes and reads canonical XML, FLAT and STRUCTURED as well as canonical JSON. **Breaking:** `composition.Repository.Get` takes a trailing `...GetOption`, so a type that implements the interface must add it.

### Added

- **`composition.Save`, `Update` and `Get` handle canonical XML, FLAT and STRUCTURED through `WithFormat`, `WithGetFormat` and `WithRawBody` (REQ-173, PROBE-108).** Opt-in `WithFormatQuery` and `WithGetFormatQuery` send the `format` and `templateId` query form instead.

### Changed

- **Breaking: `composition.Get` and `Repository.Get` take trailing `...GetOption` (REQ-173).** Existing calls compile unchanged; a type implementing `composition.Repository` must add the parameter.

## [0.39.0] - 2026-10-24

Thirty-ninth `v0.x` minor: the instance generator writes every attribute an OPT can constrain and can reproduce seeded uids, a list's existence asks only for its container, and `admin.ReadyBody` returns the readiness body. **Breaking:** `Generate` now refuses an OPT whose constraint, once an RM rule narrows it, admits no value.

### Added

- **`admin.ReadyBody` returns the 2xx readiness body, read up to `DefaultMaxReadyBody` (1 MiB) or `WithMaxReadyBody` (REQ-083).** A longer body fails with `transport.ErrResponseTooLarge`, and the read-failure text carries no server bytes.
- **Seeded skeletons are reproducible with `instance.UIDsFrom` and `composition.WithUIDSource` (REQ-107, REQ-101).** A `math/rand/v2` source yields version-4 uids, so seeded `NewSkeleton` and `NewBuilder` calls return equal roots.

### Changed

- **Breaking: the instance generator writes every attribute an OPT can constrain (REQ-107).** Participations, term mappings, transitions, references and ranges take RM defaults, and an OPT leaving an RM rule no value draws `ErrConstraintUnsatisfiable`.
- **A list's existence asks only for its container (REQ-102, REQ-107).** `ValidateComposition` stops reporting `required` on an empty or absent list whose counts allow none, and `Generate` adds no placeholder ELEMENT there.
- **Health probes bound the drain of a discarded body (REQ-083).** `Live` and `Ready` stop after 256 KiB or 50 ms, so an endless or stalled body costs the connection instead of holding the probe.

## [0.38.0] - 2026-10-21

Thirty-eighth `v0.x` minor: the RM floor evaluates the DV_PROPORTION kind rules, generated compositions pass the Cadasto, FerroEHR and EHRbase CDRs, and PROBE-107's suite corpus replaces PROBE-100's. **Breaking:** the floor refuses a DV_PROPORTION that breaks its kind's rules, and `aqlprobes.Probe100ConformanceCorpus`, `ReadConformanceCorpus` and `fixtures.AQLConformanceRoot` are removed.

### Added

- **Each answered PROBE-107 query carries the declines that cover it (REQ-160, REQ-109).** `aqlprobes.SuiteDecline` and `SuiteQuery.Declines` give a consumer gating queries through the same lint each Error code, construct and reason.

### Changed

- **Breaking: the RM floor evaluates the DV_PROPORTION kind rules (REQ-112, REQ-171).** A proportion whose type, denominator or operands break its kind's invariants draws `rm_invariant`, and five invariants leave `Coverage.Unevaluated`.
- **Generated compositions pass the Cadasto, FerroEHR and EHRbase CDRs (REQ-107).** A COMPOSITION carries no uid unless its template requires one, DV_MULTIMEDIA data its byte size, and no optional node only undescribed content.

### Removed

- **The PROBE-100 reader and its FROM-family corpus: `aqlprobes.Probe100ConformanceCorpus`, `ReadConformanceCorpus` and `fixtures.AQLConformanceRoot` (REQ-160).** PROBE-107's suite corpus is the one vendored AQL corpus.

## [0.37.0] - 2026-10-19

Thirty-seventh `v0.x` minor: the instance generator builds at three levels named after the ITS-REST template example's `detail_level`, and a `DV_COUNT` magnitude decodes a whole number however it is written. **Breaking:** `instance.Example` is removed, `instance.Minimal` names the new `Required` level, `Generate` and `NewSkeleton` build `Medium` by default, `NewBuilder` refuses every level but `Large`, and `DVCount.Magnitude` is an `rm.Integer64`.

### Added

- **The instance generator builds at `instance.Required`, `Medium` and `Large`, after the ITS-REST template example's `detail_level`, with `Minimal` and `Complete` as aliases (REQ-107, REQ-101).** `instance.ParsePolicy` reads the five names in any case, `composition.WithPolicy` picks the level, and `generate-example --policy` takes them.

### Changed

- **Breaking: with no policy, `Generate` and `NewSkeleton` build `Medium`, v0.35's `Minimal`, and `instance.Minimal` now names `Required`, which builds only what the template makes mandatory (REQ-107, REQ-101).** A vital_signs skeleton holds 189 values where v0.36 gave 519; pass `instance.Large` for v0.36's tree.
- **Breaking: `composition.NewBuilder`** builds on `Large` and refuses `Medium` and `Required`, and every entry point refuses an undefined level with an error matching `instance.ErrUnsupportedPolicy` (REQ-101, REQ-107).
- **Breaking: `DVCount.Magnitude` is an `rm.Integer64`, which reads `2.0`, `2e0` or `"2"` as 2 in canonical JSON, FLAT and STRUCTURED, as `Integer` does (REQ-052, REQ-053).** A non-zero fraction is refused with `strconv.ErrSyntax`, and a number outside `int64` with `strconv.ErrRange`.
- **A generated `PARTY_RELATED`** carries a `relationship`, `openehr 253|unknown|` unless the template sets one, and a pinned openEHR code takes its rubric only where the template's text constraint admits it (REQ-107).

### Removed

- **`instance.Example` (REQ-107).** `instance.Large` builds the same tree.

## [0.36.0] - 2026-10-18

Thirty-sixth `v0.x` minor: canonical JSON, validation and the template-driven paths run much faster with the same results, canonical JSON decode errors carry no document values, `Minimal` builds every optional archetype, the template's temporal validators accept what the RM accepts, and a shared token refresh survives a caller that gives up. **Breaking:** every canonical JSON decode failure is a `*DecodeError`, `Minimal` output and generated names change, the temporal validators accept and refuse different strings, and `Builder.Set` refuses a sibling name the template does not pin.

### Added

- **PROBE-107 holds the AQL lint and the containment relation to the queries the upstream AQL integration suites send (REQ-109, REQ-160).** `fixtures.AQLSuitesRoot` and `aqlprobes.ReadSuiteCorpus` expose the vendored suites and the queries rebuilt from them.
- **`*smart.Source`, `smart.LaunchContext` and `smart.PrincipalIdentity` print and log without their secret or tokens, and `discovery.AuthEndpoints.Clone` returns an unshared copy (REQ-063, REQ-064, REQ-070).** `Source` gains `String`, `GoString` and `Format`; the other two implement `slog.LogValuer`.

### Changed

- **Breaking: every canonical JSON decode failure is a `*canjson.DecodeError` whose text carries no value from the document (REQ-052).** The refused literal sits in the redacted `Value` field; classify a polymorphic dispatch failure by the `typereg` sentinels.
- **Breaking: the `Minimal` policy builds a member for each optional archetype under an attribute, and generated locatables are named by their node's term (REQ-107).** A vital_signs skeleton now holds all four observations, and both compile modes give the same instance.
- **Breaking: the template's date, time, date-time and duration validators accept exactly the ISO 8601 forms the RM accepts (REQ-103, REQ-123).** Offsets such as `+0100` and `-P1D` now pass; `10:30:00.+01` and `P1DT` are refused.
- **Breaking: `composition.Builder.Set` writes to the sibling a name predicate picks, and refuses a name no sibling pins (REQ-101, REQ-116).** It used to write into the first same-id sibling; a zero-value `Builder` returns an error instead of panicking.
- **`DvQuantity.Validate`** admits a value any same-units range admits, and a slot lists each include pattern once (REQ-103, REQ-104).
- **Canonical JSON, validation and the template-driven paths are faster with identical results (REQ-052, REQ-171, REQ-107).** Decoding is 44% and encoding 25% faster, validation 51% faster with 76% less memory, and `Generate` and `NewBuilder` about 77% faster.
- **The AQL containment relation reaches a composition version through a FOLDER (REQ-160).** `FOLDER CONTAINS VERSION` draws `aql_containment_by_reference` instead of `aql_impossible_containment`; `EVENT_CONTEXT` as an operand stays an engine extension.
- **A token refresh or key-set fetch that callers share no longer fails or hangs the others when the caller running it gives up or panics (REQ-062, REQ-063).** This holds in `auth/smart`, `auth/clientcreds`, `auth/jwtbearer` and `smart/discovery`.
- **A failed reauth keeps the 401 in the error chain, a request that cannot be built is not retried, and the observer sees a call refused before any attempt (REQ-063, REQ-091, REQ-098).** Error texts no longer cite requirement ids.
- **The zero `discovery.MemoryCache` and a `JWKS` literal** no longer panic, and a negative refresh threshold counts as 0 (REQ-025, REQ-063).

## [0.35.0] - 2026-10-16

Thirty-fifth `v0.x` minor: validation runs as one walk and reports each defect once, a response with an unreadable body keeps its status, canonical JSON omits an absent mandatory member, `composition.Builder.Set` binds a value as the validator does, and FLAT carries a referenced composer, a renamed composition and nulls. **Breaking:** validation reports nil list items, mismatched ordinal symbols and shared values at each path with fewer findings, `query.Repository` gains `RunStoredVersion`, `Set` refuses a value its attribute cannot hold, and FLAT encode and null handling change.

### Added

- **A 2xx with an unreadable body keeps its status and headers (REQ-172).** `Do` returns the response beside a new `*transport.BodyReadError`, and `errors.Is` reaches the cause, including the new `transport.ErrResponseTooLarge`.

### Changed

- **Breaking: validation reports each defect once (REQ-171, REQ-102, REQ-112).** Content the template refuses is not entered, and an empty mandatory list, reference part, temporal value, code string or units draws one `required` finding alone.
- **Breaking: validation reports a nil list item and a Go value shared by two attributes at each path (REQ-112, REQ-102).** A nil item counts as one visit; both used to be skipped or reported once.
- **Breaking: template validation checks a DV_ORDINAL's symbol against its value (REQ-102, REQ-103).** A pair the template does not list draws `primitive_not_in_list`; a listed symbol naming no terminology admits any.
- **Validation issues follow the document, and validation with a template is faster (REQ-171).** An item bound to a 0..0 child is reported once; benchstat measured 2.1 to 2.8 times faster than the two-walk version.
- **Breaking: `composition.Builder.Set` binds a value as the validator does (REQ-101).** It accepts a subtype, a concrete value at an abstract or untyped node and any listed alternative, and refuses with `ErrTypeMismatch` what the attribute cannot hold.
- **Breaking: `query.Repository` gains `RunStoredVersion`, and a stored-query GET accepts an AQL parameter named `q` (REQ-057).** Code that implements the interface must add the method; only the ad hoc GET sends `q`.
- **A 2xx with an unreadable body is retried only for GET, HEAD and OPTIONS, and never over the size limit (REQ-172, REQ-091).** An ended context stops every retry, and a non-2xx with an unreadable body is its status's `*WireError`.
- **The request span carries the response size, and `system.Health` keeps the status of a 2xx it cannot read (REQ-090).** `http.response_content_length` holds the bytes read; `HTTPStatusCode` is 0 only when no response arrived.
- **A failed call's span carries `http.status_code`, and `WithMaxResponseBody(math.MaxInt64)` reads the whole body (REQ-090, REQ-093).** The limit used to overflow into an empty body.
- **A request with a `Cookie`, `Cookie2` or `Proxy-Authorization` header refuses an https-to-http redirect (REQ-092, REQ-021).** It fails with `transport.ErrInsecureRedirect` and is not retried.
- **A fresh discovery cache hit runs the resolver's own checks (REQ-071 to REQ-073).** A refused hit fails as a new document would, keeps its entry, and a catalog for another base URL is a miss.
- **Canonical JSON omits an absent mandatory member instead of writing `null` (REQ-052, REQ-043).** A present empty mandatory list or map is still written.
- **An `Integer` accepts a whole number written `1.0` or `1e0` (REQ-052, ADR 0004).** A fraction is still refused, and an out-of-range value carries `strconv.ErrRange`.
- **A bounded `constraints.NumericRange` contains no NaN, and its zero value is unbounded (REQ-103).** A NaN magnitude draws `CodeOutOfRange`, and the zero value reads as `(*..*)`, not `(0..0)`.
- **Breaking: FLAT carries the whole composer and a renamed composition (REQ-053, REQ-140, ADR 0029).** A composer the `ctx/` forms cannot carry travels at `<root>/composer`, and a name unlike the template's as `<root>/_name`.
- **Breaking: FLAT and STRUCTURED read a `null` as absent (REQ-053).** `|magnitude: null` beside a unit is refused as a missing magnitude instead of decoding as 0.
- **FLAT refuses a value that does not fit, naming its key (REQ-053, REQ-140).** The error wraps `simplified.ErrUnsupportedDatatype`; a misplaced `|raw`, an empty composer name and a PARTY_RELATED without relationship are refused too.

## [0.34.0] - 2026-10-14

Thirty-fourth `v0.x` minor: validation findings name their layer and rule, a reusable `Validator` takes limits and lists what it did not check, both validators read every RM class through generated access, and the openEHR REST pin moves to `1.1.0`. **Breaking:** `openehr/validation/rmread` is removed, the validators report prohibited attributes and findings on classes and attributes they never read (a nil RM-mandatory list is now `required`), FLAT and STRUCTURED decode the multimedia algorithm codes in their code sets, and discovery refuses a deployment that advertises `1.1.0-development` unless the caller widens the accepted versions.

### Added

- **Validation findings name their layer and rule (REQ-171).** Each `Issue` from the instance validators carries `Layer`, template or RM, and `Rule`, the BMM invariant or template clause it evaluates, so callers need not parse `Detail`.
- **A reusable validator with limits as options (REQ-171).** `validation.New` with `WithLimits` sets the depth and visit limits, and `Result.Coverage` lists where a limit stopped the walk and which leaves need an external value set.
- **`Coverage.Unevaluated` names the RM invariants the validator skips (REQ-171).** It lists, as `CLASS.Invariant`, those of the visited classes; `openehr/validation/invariants.json` classifies every pinned BMM invariant, and codegen fails on an unclassified one.

### Changed

- **Template validation reports an attribute the OPT prohibits (REQ-102).** A present attribute with existence 0..0, or whose children all have occurrences 0..0, draws `prohibited` (`ErrProhibited`), also where the instance generator writes one the RM requires.
- **The RM floor reports `max_depth` once per walk and its nil guards at an empty path (REQ-112).** A deep Go-built value no longer yields one issue per node at the limit.
- **Validation reads every RM class through generated access (REQ-171, ADR 0028).** The floor and template walk now check LINK, FEEDER_AUDIT, INSTRUCTION_DETAILS, DV_PARAGRAPH, LOCATABLE `uid`, `links` and `feeder_audit` and other attributes they never read.
- **`rminfo.IsNonStorableAttr` names RESOURCE_DESCRIPTION `parent_resource` (REQ-112).** No serialization carries that back-reference and no Go value can hold it, so the validators and the instance generator leave it out.
- **A nil RM-mandatory list is `required` (REQ-112).** The floor reported it as `cardinality`; an empty list still is, and the template walk counts only a present list's items.
- **A set but empty optional string pointer is present (REQ-171).** EVENT_CONTEXT `location` and CODE_PHRASE `preferred_term` set to `""` now read as present, not absent.
- **Optional text and partly filled references are entered (REQ-171).** An optional DV_TEXT with an empty value and a by-value object reference missing a part report what they lack, and a Go-built version's payload is walked.
- **The floor orders every strictly comparable interval (REQ-112).** `DV_INTERVAL` bounds of dates, times, durations, ordinals, scales and proportions are now checked for `lower` ≤ `upper`, not only counts and quantities.
- **FLAT and STRUCTURED decode the multimedia algorithm codes in their openEHR code sets (REQ-140).** `|compression_algorithm` and `|integrity_check_algorithm` gain the code set's terminology id, and encode keeps that terminology on the bare suffix.
- **The pinned openEHR REST version is `1.1.0` (REQ-050).** `discovery.SpecVersionPin` follows the ITS-REST Release-1.1.0 tag; a deployment that still advertises `1.1.0-development` needs `discovery.WithAcceptedSpecVersions`.

### Removed

- **The public package `openehr/validation/rmread` (REQ-171).** The hand-written readers are gone; the validators and the composition builder read through module-internal generated access instead.

## [0.33.0] - 2026-10-13

Thirty-third `v0.x` minor: template validation includes the RM floor and binds reused archetypes by name, the codecs ignore content they do not model unless asked to report or refuse it, and interval flags read alike in every format. **Breaking:** `canjson.Unmarshal` and `canxml.Unmarshal` take options, template validation reports RM-floor findings with new issue paths, FLAT and STRUCTURED ignore unmatched keys, interval flags take new defaults, canonical XML refuses per-byte DV_MULTIMEDIA and trailing content, and `ToTime` refuses a leap second.

### Added

- **Decode options for unmatched content (REQ-170).** The canonical JSON, canonical XML and FLAT/STRUCTURED codecs gain `WithUnmatched`, which passes each unmatched member, element or key to a function by path, and `WithStrict`, which refuses the first.
- **Closed-interval constructors (REQ-169).** `rm.NewClosedInterval` and `rm.NewClosedDVInterval` build an interval that includes both bounds, which a Go zero value does not.
- **OPT `CONSTRAINT_REF` is modelled (REQ-100, REQ-103).** Both parse modes read it as `constraints.ConstraintRef`; strict mode refuses one with no reference, and the validator checks the constrained code's required attributes but not its external value set.

### Changed

- **`canjson.Unmarshal` and `canxml.Unmarshal` take options (REQ-170).** Each now has a trailing `...DecoderOption`, so code that holds either as a `func([]byte, any) error` value needs a wrapper.
- **Template validation includes the RM floor (REQ-102, ADR 0025).** `ValidateComposition` and the other template-driven entry points also return the floor's findings, each defect once, so an RM-invalid instance no longer passes.
- **Template validation binds by name and BMM conformance (REQ-102, REQ-116).** Items reusing one archetype bind to the node pinning their name, and a value conforms to any OPT type it descends from.
- **One issue path rule (REQ-102).** Both validators write `[atNNNN]` for an unshared id, `[atNNNN, 'name']` where siblings share it, else a 1-based `[n]`; `ValidateRM` was 0-based and template validation named every pinned node.
- **The RM floor checks interval flags and bounds its walk (REQ-112).** An included open side is reported, a Go-built cycle gets `cyclic_value`, and a walk stops at 100,000 visits with `max_nodes`.
- **FLAT and STRUCTURED decode ignore unmatched keys (REQ-170, REQ-053).** An unresolved key is dropped unless `WithStrict` is set, RM data the codec cannot carry still fails, and `:0`-indexed metadata reads as unindexed.
- **Interval flags default by REQ-169.** A missing `*_included` reads true on a closed side, a missing `*_unbounded` follows its bound, a by-value closed side without a bound is refused, and OPT excluded ends count.
- **Canonical XML follows the ITS-XML schema (REQ-056, REQ-170).** DV_MULTIMEDIA bytes are one base64 element, `original_language` and `ORIGINAL_VERSION<any>.data` decode, and foreign-namespace elements are ignored.
- **Canonical XML refuses what it used to skip (REQ-056).** Per-byte DV_MULTIMEDIA XML, content after the root and an empty interface-typed member without `xsi:type` now fail.
- **`ToTime` refuses a leap second (REQ-123).** It returns `rm.ErrTemporalConversion` for second 60 instead of converting silently.
- **The transport sends a query-string space as `%20` (REQ-095).** An AQL GET with a space reaches an RFC 3986 server intact, a base URL's own query pairs are kept, and form bodies keep `+`.

## [0.32.0] - 2026-10-08

Thirty-second `v0.x` minor: the RM floor checks party proxies, participations and coded values against the openEHR terminology, validation diagnostics stop quoting the submitted value, and credential-bearing requests no longer follow an unsafe redirect. **Breaking:** `demographic.Delete` drops its `ifMatch` parameter, token, refresh and revocation requests stop following redirects, a request with an `Authorization` header refuses an https-to-http redirect, and the RM floor reports party proxies, participations and coded values it accepted.

### Added

- **The RM floor checks party proxies and participations (REQ-112).** `ValidateRM` walks PARTY_SELF, PARTY_IDENTIFIED, PARTY_RELATED and PARTICIPATION, and reports a party with no name, identifier or external ref and a participation with no function or performer.
- **The RM floor checks coded values against the openEHR terminology (REQ-112, REQ-034).** A code outside its group or code set gets the new issue code `code_not_in_value_set`, and `openehr/terminology` adds ISO and IANA code sets.
- **`contribution.Deletion` builds the RM's deletion without data (REQ-130).** `Deletion[rm.Composition](uid, nil)` sends a version with no `data` member, which a server that enforces the pinned ITS-REST schema refuses.

### Changed

- **`demographic.Delete` takes no `If-Match` (REQ-054).** The `ifMatch` parameter is gone, from the repository method too, and a 409 returns `ErrVersionConflict` with the latest version uid beside it.
- **Token, refresh and revocation requests never follow a redirect (REQ-060).** `auth/smart`, `auth/clientcreds` and `auth/jwtbearer` return a 3xx answer as an `ExchangeError` instead of re-sending the form to another URL.
- **A request with an `Authorization` header refuses an https-to-http redirect (REQ-092, REQ-021).** `transport.Client.Do` fails with `transport.ErrInsecureRedirect`, before the caller's `CheckRedirect` can allow the hop, and does not retry.
- **A restored session keeps its scope on refresh (REQ-064).** After `SetTokens`, a refresh response that omits `scope` gives an access token with the held token's scope, not an empty one.
- **One cancelled or panicking caller no longer fails the others (REQ-071).** In `smart/discovery`, a waiter whose own context is live fetches again when the fetching caller's context ends or its fetch panics.
- **Validation diagnostics stop quoting the submitted value (REQ-168).** `Detail` names the clause that failed, and the value moves to the new `Value` field, a `constraints.Redacted` that prints as redacted until `Reveal` is called.
- **A deletion's lifecycle state defaults to `deleted` (REQ-130).** A `contribution.Deletion` given a payload sends 523 where it sent `complete` (532); `WithLifecycleState` restores the old value.
- **Template validation no longer reports `slot_fill` for a list item that is not locatable (REQ-102).** A PARTICIPATION or other such item is matched to an OPT child by its RM type.

## [0.31.0] - 2026-10-06

Thirty-first `v0.x` minor: offline REST examples and pkg.go.dev Examples, generated instances that pass the RM floor for more templates, and composition deletes and error bodies that follow ITS-REST Release-1.1.0. **Breaking:** `composition.Delete` drops its `ifMatch` parameter, `instance.Generate` refuses an archetype root with no archetype id, the validators check party references and ROLE and CAPABILITY validity intervals they skipped, and PROBE-011 fails a server that answers a stale `If-Match` with 409.

### Added

- **Offline REST examples and pkg.go.dev Examples.** Four programs save and query compositions, manage templates and authenticate a service against a `sandbox` fake, and the validation examples now run the RM floor and the template check.
- **Transport reads every ETag and more error bodies (REQ-054, REQ-093).** `Metadata.ETags` lists them in wire order, `VersionUID` takes the first well-formed one, and an error body with a numeric `code` or `validationErrors` decodes.
- **OPT parsing reads `T_ARCHETYPE_ROOT` exports (REQ-100).** Both parse modes read it as `C_ARCHETYPE_ROOT`, `ArchetypeRoot.TemplateID` returns a root's optional template id, and an empty C_BOOLEAN flag element reads as omitted.
- **The instance generator covers more templates (REQ-107).** Party roots, required slot fills and a PARTY's uid pass the RM floor, new defaults fill `current_state`, `math_function` and a DV_MULTIMEDIA, and PARTY_RELATIONSHIP ids come from `Options.UIDSource`.
- **`Source.Revoke` ends the session at once (REQ-063, REQ-167).** A `Token` call right after `Revoke` returns `auth.ErrReauthRequired` without waiting on the token exchange that was still in flight.

### Changed

- **`composition.Delete` takes no `If-Match` (REQ-054).** The version in its path is the precondition, as in ITS-REST Release-1.1.0, and a 409 returns `ErrVersionConflict` with the latest version uid beside it.
- **`instance.Generate` refuses an archetype root with no archetype id (REQ-107).** It returns `instance.ErrArchetypeIDMissing` where it used to emit a hollow object, and a pinned category or null flavour now carries its openEHR rubric.
- **Generated instances follow the template and the RM more closely (REQ-107).** A prohibited attribute is skipped unless an RM rule needs it, RM defaults yield to the template, and `Minimal` leaves a silent ITEM_TREE empty.
- **The validators check more (REQ-102, REQ-112).** The template validator now checks `ROLE.performer`, PARTY_REF and OBJECT_ID values, the RM floor walks ROLE and CAPABILITY `time_validity`, and a `DATA_VALUE` node admits every concrete type.
- **Two probes are stricter (PROBE-011, PROBE-106).** PROBE-011 expects 412 for a stale `If-Match`, so a 409 now fails it, and PROBE-106 compares the revocation request's client authentication with the token request's.

## [0.30.0] - 2026-10-05

Thirtieth `v0.x` minor: the SMART client completes the authorization itself, verifies ID tokens, manages tokens up to revocation and builds backend services from discovery, which now keeps the Platform base URL apart from the OIDC issuer. **Breaking:** `auth/introspect` is removed; `auth/smart` and `smart/discovery` refuse configurations, ID tokens and redirects they accepted; confidential clients stop sending `client_id` and form-encode Basic credentials; `WithReauthOn401` retries only an `invalid_token` challenge; `VersionUID` prefers the `ETag`; and an over-long duration returns an error.

### Added

- **A SMART launch completes inside the SDK (REQ-061, REQ-062, REQ-064).** `CompleteAuthorization` checks the redirect's state, RFC 9207 `iss` and error before spending the code, `ParseEHRLaunch` reads an embedded launch, and ID tokens are verified at the exchange and on every refresh.
- **SMART token lifecycle (REQ-063, REQ-068, REQ-167, PROBE-106).** `WithTokenChange` reports each new token in order, `Source.Revoke` signs out at the RFC 7009 revocation endpoint, and `jwtbearer.NewClientAssertion` builds the HL7 SMART asymmetric client assertion.
- **SMART Backend Services from discovery (REQ-063, REQ-068, REQ-166).** `clientcreds.NewFromCatalog` builds a source from a resolved catalog and checks what it advertises, backend sources re-authenticate on a 401, and `WireError.Challenge` carries the RFC 6750 Bearer challenge.
- **openEHR scope syntax (REQ-165).** `auth.OpenEHRScope` builds SMART on openEHR resource scopes and `auth.ParseOpenEHRScope` reads them; a malformed scope fails with `auth.ErrInvalidScope`.
- **Discovery keeps the Platform base URL apart from the OIDC issuer (REQ-070, REQ-073, ADR 0023).** A Platform whose authorization server lives elsewhere now resolves, and its issuer is checked against the issuer's own OpenID configuration unless the caller passes `WithoutOpenIDConfigurationCheck`.
- **Cross-format parity probe (REQ-080, PROBE-105).** Ten vendored upstream sets give one composition in canonical JSON, canonical XML, FLAT and STRUCTURED, and PROBE-105 runs the SDK codecs across them and records each difference with its cause.
- **Fixture corpus provenance corrected.** The vendored fixtures' sources, pins, counts and licence notes are corrected, and one upstream fixture is refreshed.

### Changed

- **`auth/smart` asks more of a source and of an ID token (REQ-061, REQ-062, REQ-064).** A source needs an audience and S256 PKCE; an ID token needs a `sub`, a JWKS and issuer to check it, and no untrusted audience or foreign `azp`.
- **SMART client authentication follows HL7 SMART (REQ-068).** A confidential client no longer sends `client_id` beside its credential, `client_secret_basic` form-encodes the id and secret, and `WithClientAssertionKey` refuses an empty key id or an algorithm the server does not advertise.
- **SMART session state follows the token responses (REQ-064).** A refresh keeps the launch context and `scope` its response omits, a code exchange without a `refresh_token` drops the previous one, and `LaunchContext.User` comes only from a verified ID token.
- **SMART requests keep the server's URLs as advertised (REQ-060, REQ-061, REQ-070).** Discovery keeps a path on the Platform base URL, the authorize URL keeps the endpoint's own query, and a `bearer` token type in any letter case becomes the `Bearer` scheme.
- **Discovery re-checks renewals and refuses unsafe redirects (REQ-071, REQ-073).** A `304 Not Modified` renewal runs the full checks, an https-to-http redirect and a port without a host are refused, and `DiscoveryError.Error()` labels the base URL `base_url=`.
- **`WithReauthOn401` follows the Bearer challenge (REQ-063, REQ-166).** A 401 whose challenge names `insufficient_scope`, or any error other than `invalid_token`, is no longer retried.
- **A versioned resource's `VersionUID` comes from the `ETag` (REQ-054).** The `Location` tail is used only when the `ETag` holds no well-formed version id, and after a 409 or 412 the value is the server's current version.
- **Temporal helpers no longer panic on a nil receiver (REQ-123).** A definite duration too long for `time.Duration` returns `ErrTemporalConversion` instead of a wrapped value.

### Removed

- **`auth/introspect` (REQ-062).** Token introspection is a resource-server operation and the SDK is a client of authorization servers; discovery still surfaces `introspection_endpoint`.

## [0.29.0] - 2026-10-02

Twenty-ninth `v0.x` minor: generated and built compositions now pass the RM floor, the floor checks far more, and FLAT decode rebuilds archetype details. **Breaking:** `ValidateRM`, `CString.Validate`, FLAT decode and interval type names refuse input they accepted, canonical AOM 1.4 interval output changes shape, and a JWKS outage in `smart.ValidateIDToken` no longer matches `ErrJWKSValidationFailed`.

### Added

- **Generated and built values pass the RM floor (REQ-107, PROBE-027).** Times, languages, encodings, ordinals and ELEMENTs are RM-valid, constrained optional text is filled, seeded `RandomFill` differs, `ARCHETYPED` carries `rm.Release`, and validation checks STRING leaves and `ism_transition`.
- **Generated and built intervals are self-consistent (REQ-107, REQ-140).** A bounded side is closed and included, random bounds are ordered, the builder clears the open flag when it writes a bound, and `instance.Generate` supports `DV_DURATION`, `DV_ORDINAL` and `DV_SCALE` intervals.
- **FLAT and STRUCTURED decode rebuild `archetype_details` (REQ-053, REQ-121).** Decoded compositions pass `ValidateRM`, and ACTION transitions map onto their archetyped `ism_transition` nodes.
- **Probe Live snapshots and scenario recordings (REQ-082, PROBE-027).** PROBE-060, 065 and 104 gain opt-in Live snapshots, `cmd/probe-record` captures EHR-status, minimal-composition and stored-query HARs, and the corpus census compiles the normalised Code24 social OPT.

### Changed

- **The RM floor checks archetype roots, typed intervals and four more classes (REQ-112).** `ValidateRM` now fails a root without `archetype_details`, an empty `rm_version`, an invalid temporal value, and an ELEMENT with both or neither of `value` and `null_flavour`.
- **FLAT and STRUCTURED follow the BASE interval rules (REQ-053, REQ-140).** An absent `|*_included` defaults by side, an included open side is refused both ways, a second placement on a single-valued attribute fails with `ErrUnknownPath`, and an unset coded text writes no keys.
- **Canonical JSON and XML encode AOM 1.4 constraint intervals with a generated codec (REQ-052, REQ-056).** An open side omits its zero bound, XML uses snake_case names while still decoding the v0.28.0 PascalCase, and `rm.IsEmptyIntervalBound` is exported.
- **A malformed generic type name is no longer an interval (REQ-100, REQ-102).** `DV_INTERVAL<DV_QUANTITY>>` and unclosed names are refused, a padded name reads as the canonical one, and a compiled interval node carries four more implicit attributes.
- **A C_STRING pattern must match the whole string (REQ-103).** `CString.Validate` now refuses a value the pattern matches only in part, and the generator and validator read the pattern the same way.
- **Temporal parsing accepts ISO 8601 basic layouts, comma fractions and `±hhmm` zones, and refuses malformed durations (REQ-123).** An unparseable value reads as zero.
- **`smart.ValidateIDToken` refuses an allowlist with no supported algorithm before fetching the JWKS (REQ-062, REQ-064).** Missing trust anchors return `auth.ErrInvalidConfig`, and a JWKS fetch failure no longer matches `auth.ErrJWKSValidationFailed`.

### Deprecated

- **`fixtures.CassettesRoot` gives way to `fixtures.CorpusRoot` (REQ-082).** The fixture tree moved from `testkit/cassettes` to `testkit/corpus`; the old function still works and returns the new path.

## [0.28.0] - 2026-09-25

Twenty-eighth `v0.x` minor: canonical JSON moves to `encoding/json/v2`, stricter and faster on decode, and the vendored ITS-REST contract is pinned to a tagged release. One source break: the generated RM and AOM types drop their v1 JSON methods.

### Added

- **Canonical JSON moves to `encoding/json/v2` (REQ-052, ADR 0021/0022).** Decode is stricter (duplicate members and invalid UTF-8 refused, names case-sensitive) and faster than the v1 codec; member order is no longer a contract, and `<`/`>`/`&` are left unescaped.
- **Generated RM and AOM types implement `encoding/json/v2`'s `MarshalerTo`/`UnmarshalerFrom` (ADR 0002 D8, ADR 0022).** Their v1 `MarshalJSON`/`UnmarshalJSON` pair and exported wire types are gone and `contribution.CommitVersion` now requires `json.MarshalerTo` (full surface delta in ADR 0022).
- **RM floor validation reads `ACTION.time`, `ism_transition` and `instruction_details` (REQ-112).** `ValidateRM` no longer reports the two mandatory ACTION attributes as missing on a well-formed composition.
- **Vendored openEHR REST API (ITS-REST) specs pinned to `Release-1.1.0`.** `resources/its-rest/` moves from the `master` tip to the tagged release (commit `2405899`), and only the upstream amendment record differs, so no client behaviour changes.
- **Auth dependencies upgraded to `go-jose/v4` v4.1.5 and `golang.org/x/oauth2` v0.37.0.** Routine upstream releases for the `auth/` and `smart/` layers, with no SDK API change.
- **Public documentation site (MkDocs).** `pages/` builds an install, packages, examples and workflow site on the pinned `Cadasto/docs-theme` brand layer (v0.4.0), and `make docs-check` gates its output.

## [0.27.0] - 2026-09-09

Twenty-seventh `v0.x` minor: the probe catalog gains Live snapshots against a real CDR and dedicated Sandbox witnesses for the ITS-REST binding, so conformance claims rest on runnable probes rather than unit assertions. Purely additive: no existing signature or answer changes.

### Added

- **Cassette capture harness and a second recording (REQ-082).** `cmd/probe-record` (`make probe-record`) captures a scenario against a live CDR and publishes it only after validating and replaying it in memory, so a leaked credential never reaches disk.
- **Template upload interoperates with XML-only deployments (REQ-144).** `definition.UploadTemplate` accepts `application/json, application/xml` and derives the template id from the `Location` header, so a deployment serving the ADL 1.4 template surface only as XML (EHRbase) no longer answers `406`.
- **Live conformance snapshots against a real CDR (REQ-082, REQ-057).** Opt-in, CI-skipped snapshots cover the core EHR lifecycle, a per-run template and composition, and the stored-AQL path, witnessing PROBE-066 and PROBE-079.
- **Sandbox conformance probes for composition minimal-return and verb-aware query scoping (REQ-094, REQ-055).** PROBE-065 drives the default `return=minimal` composition write and its read-back; PROBE-078 holds every query endpoint and verb to the spec's scope channel.
- **ITS-REST binding conformance probes (STRAND-09 item 1; REQ-059, REQ-095, REQ-099).** A `testkit/probes/rest` suite ratifies in Sandbox the System, Admin, Definition-example, audit-details header and EHR-creation wire shapes previously held only by unit tests.
- **Vendored resources trimmed and inventoried (REQ-095).** The EHRbase OpenAPI copy gives way to upstream documentation links so the ITS-REST contract is the only vendored OAS, each corpus declares its licence, and the EHRbase cassette pins are refreshed.

## [0.26.0] - 2026-09-08

Twenty-sixth `v0.x` minor: the openEHR Terminology is vendored and generated as the single home for every `openehr` code, and the probe catalog becomes runnable through a Sandbox/Cassette runner. **Breaking:** `testkit/probes/*` `Result` is now an alias of `probe.Result` with a typed `Status` (was a per-package struct with `Status string`), `contribution.Builder.Build` refuses an off-spec batch `audit.change_type` on every path including `WithAudit`, `ChangeType.IsValid` / `LifecycleState.IsValid` widen to full group membership, and the `ctx/` `math_function` default is `640|actual` (was `146|actual`).

### Added

- **Go 1.27.0 module floor (REQ-002).** The module floor, Docker/Make tooling, and CI now require Go 1.27.0 or newer, and equivalent 1.27 standard-library helpers replaced hand-written code.
- **Simplified-Formats media-type negotiation (REQ-053).** `simplified.ParseMediaType` classifies a single media-type token (a Content-Type value or one Accept media range) as FLAT or STRUCTURED, accepting the deprecated `.schema`-suffixed variants on input, while `Format.MediaType` emits only the two canonical strings.
- **RM floor: DV_PROPORTION precision invariants (REQ-112).** `ValidateRM` and its typed sugars now report a `DV_PROPORTION.precision` below -1 and a precision of 0 on a non-integral numerator or denominator (the RM `Precision_validity` invariant), as they already did for `DV_QUANTITY.precision`.
- **One empty-body predicate across every 2xx decode arm (REQ-151, REQ-094, REQ-144).** `transport.IsNoRepresentationBody` is the single empty-body predicate across every 2xx decode arm, so a JSON `null` body no longer decodes as an all-zero resource.
- **Nil-receiver guard on every generated decoder (REQ-025).** Every generated `UnmarshalJSON` and the hand-written primitive codecs return an error carrying `typereg.ErrNilReceiver` instead of dereferencing a nil receiver, pinned by a registry-wide census.
- **Quoted-literal parse errors name the literal once (REQ-052).** `rm.Real` and `rm.Integer` stop repeating a value their wrapped `strconv` cause already quotes, and the top-level primitive decode-failure shape is documented in `canjson`.
- **Probe runner, in-memory sandbox, and Cassette replay (REQ-082, partial).** `testkit/probe` is the fail-closed runner over Sandbox, Cassette, and Live modes, with a HAR recorder, replayer, and first vendored recording; `sandbox.Backend` fakes openEHR REST with no listener.
- **openEHR terminology vocabulary (REQ-034, REQ-130).** The openEHR Terminology (TERM Release-3.0.0) is vendored and generated into the stdlib-only `openehr/terminology` accessor, making group membership the single home for every `openehr` code and rubric the SDK emits.

## [0.25.0] - 2026-09-03

Twenty-fifth `v0.x` minor: REQ-052 lands as the SDK's own canonical-JSON output contract, `TERM_MAPPING.match` becomes a character string, and empty `ehr.Create` 2xx bodies type as no-representation. **Breaking:** `TermMapping.Match` is `rm.Character` not `rune`, and an empty stored-query version no longer falls back to latest.

### Added

- **Canonical-JSON field order is the SDK's output contract (REQ-052).** The deterministic encode profile is the SDK's guarantee; the decoder accepts members in any order, `_type` included, and no order is expected of other implementations.
- **`TERM_MAPPING.match` is `rm.Character` (REQ-046, REQ-052).** The named primitive encodes the RM's one-character JSON string; `TermMapping.Match` is `rm.Character` not `rune`, and an unset `Match` now fails encode.
- **Canonical-JSON precision and presence pins (REQ-052).** `Real` decode refuses a literal past 17 significant digits instead of rounding silently; `DV_TEXT.mappings` and `DV_MULTIMEDIA` inline-data presence collapse are documented and pinned.
- **Canonical-JSON decode shape sentinel (REQ-052).** Every generated RM/AOM `UnmarshalJSON` now classifies a JSON-shape failure with `canjson.ErrInvalidShape` so `errors.Is` matches, with message and unwrapped cause unchanged.
- **RM-floor `TERM_MAPPING` invariants (REQ-112).** `ValidateRM` and its typed sugars now report a `match` outside `{'>','=','<','?'}` and a present-but-empty `DV_TEXT.mappings` as invariant violations.
- **`ehr.Create` empty-2xx typing (REQ-094).** An empty, whitespace-only, or JSON-`null` 2xx body from `ehr.Create` now returns `*NoRepresentationError` with the commit metadata, matching the versioned-write family.
- **Stored-query `version` path hygiene (REQ-057).** The `version` path parameter is trimmed before the wire and an explicit empty version is refused (**breaking:** an empty version no longer falls back to latest).
- **Value-free diagnostics for unrouted requests (REQ-093).** Transport error strings render `(unrouted)` instead of a resolved path or URL when a request carries no route template, including the URL a wrapped `*url.Error` reports.
- **Nil-safe AQL/decode error inspection (REQ-025).** The AQL-parse and type-registry error inspection sites now guard against a typed-nil `errors.AsType` match, and report no position where none is known.
- **No-panic decode on hand-written primitives (REQ-025).** `Character`, `Real` and `Integer` refuse a nil receiver with an error instead of panicking; the generated types are unchanged.
- **Discriminating PROBE-099 relation row (REQ-164).** A new near-miss row makes containment-relation threading mutation-detectable at probe level, where the prior supplied-relation row stayed inert.

## [0.24.0] - 2026-08-30

Twenty-fourth `v0.x` minor: a 2xx body that will not decode is a typed error carrying the raw bytes, Definition catalogs tolerate timestamp layouts and re-emit unknown keys, and AQL gains write-side parity, path-shape lint and a 501 capability sentinel. **Breaking:** `aql.SelectField` is no longer usefully `==`-comparable.

### Added

- **Typed 2xx decode failure (REQ-151, PROBE-101).** A 2xx body that will not decode now fails with `transport.DecodeError` carrying the raw bytes; the non-2xx and empty-body arms are unchanged, and the message no longer echoes the codec's text, so unwrap the error or read `Body`.
- **Canonical-JSON encode sentinel (REQ-052).** A value the canonical-JSON encoder refuses now carries `canjson.ErrInvalidValue`, `errors.Is`-distinguishable from the decode-side shape sentinel and from the transport one (the encode side had none of its own).
- **Catalog descriptor decode and re-encode.** Definition catalog timestamps decode against a closed tolerant layout set and an empty 2xx list body yields a non-nil empty slice (REQ-144); the Definition and System descriptors re-emit unknown keys, documented fields winning a collision.
- **Nil-receiver tolerance on the error axis (REQ-025).** Typed-nil error values left behind by a failed `errors.As` answer instead of panicking across the transport, query, auth, discovery, AQL-parse and type-registry error types, and the SDK sites that dereferenced such a match are guarded.
- **Reserved stored-query name refused client-side (REQ-057).** Store and execute refuse the query-name `aql` before the wire: store any case variant (`transport.ErrInvalidConfig`), execute the exact name (`query.ErrInvalidConfig`); stored-path diagnostics name the invoked operation.
- **AQL 501 capability sentinel (REQ-055, PROBE-021).** HTTP 501 from query execution is `aql.ErrEngineCapability`, a capability gap classified from the status alone, never from message text, and never also path resolution.
- **AQL containment evidence under CI (REQ-160, PROBE-100).** The vendored EHRbase FROM-combination corpus runs under `go test` as PROBE-100's admissibility ratchet over the REQ-160 relation (purely additive, no SDK behaviour change).
- **AQL path-shape and paging lint (REQ-164, PROBE-099).** A third additive `lint` Layer-2 group: five Warning codes for unpredicated repeating segments, unordered row bounds, unaliased projections, path fan-out and provably inert containment steps.
- **AQL `TOP` plus envelope `fetch` lint (REQ-109, REQ-118).** Lint raises Error `aql_top_with_fetch` when a `TOP` query also carries the request envelope's row limit, the read-side twin of the existing `Build()` refusal.
- **AQL write-side expressivity parity (REQ-163, PROBE-088/097).** The builder spells the `VERSION` predicate bracket, a class-position standing comparison and a typed projection its read side already modelled, and `Build()` verifies what it emitted, refusing a construction that changes the recorded query (semver-minor on REQ-119's footing). *Breaking:* `aql.SelectField` is no longer usefully `==`-comparable: `==` compiles but panics at run time on a call-shaped field, map insertion included, so compare built query strings.
- **Dependency pins.** OpenTelemetry 1.45 → 1.46 (`otel` / `otel/trace`); the `go.mod` floor stays `1.26.0`.

## [0.23.0] - 2026-08-26

Twenty-third `v0.x` minor: `rminfo` now answers why a name is *not* in its class universe, so a caller can tell a real openEHR class this SDK does not ship from a name openEHR never defines. Purely additive: no existing signature or answer changes.

### Added

- **RM class-universe absence reasons (REQ-049, PROBE-098).** `rminfo` now reports why a name is *not* in the class universe, as a closed `AbsenceReason` on an optional `AbsenceReporter` backed by a generated table; existing answers are unchanged.

## [0.22.0] - 2026-08-25

Twenty-second `v0.x` minor: AQL gains a semantic layer that tells an RM-impossible query apart from one that merely returns no rows, on the read and write sides alike, and the contribution builder and write-result contract land. **Breaking:** `lint.Options` gains a field, so positional struct literals no longer compile, and `contribution.Commit` stops reporting an empty 2xx representation as success.

### Added

- **Builder containment verification (REQ-162, PROBE-097).** `(*Builder).VerifyContainment` walks the builder's own containment algebra opt-in, reporting REQ-161's codes at read/write parity with the linter; `Build()` and its emitted text are unchanged.
- **AQL semantic and portability lint (REQ-161, PROBE-097).** `lint` gains REQ-160-backed containment checks and spec-gap portability advisories, supplied a relation at every entry point including the validation seam; adding the field breaks positional struct literals.
- **AQL containment admissibility relation (REQ-160, PROBE-097).** `aql/contain` answers whether a containment route connects two AQL class expressions, derived from the pinned BMM plus a cited overlay table and extensible per deployment.
- **Contribution builder (REQ-130, PROBE-084).** `contribution.Builder` assembles a `Contribution_create` body from per-operation changes; write-side version bodies stop emitting the server-assigned `contribution` and an empty `uid`.
- **Write-result contract (REQ-094).** Callers distinguish a successful write with no body from a committed write whose representation is empty or unusable, via `HasResource` and `NoRepresentationError`; `contribution.Commit` no longer treats an empty 2xx representation as success.
- **Toolchain pins.** golangci-lint v2.12.2 → v2.13.0, which carries the `modernize` analyzers forward with `golang.org/x/tools` 0.44 → 0.48, and the Go dev image 1.26.5 → 1.26.6; the `go.mod` floor stays `1.26.0`.

## [0.21.0] - 2026-08-20

Twenty-first `v0.x` minor: the client now fails closed on hostile path segments, nil caller input and typed-nil committers before anything reaches the wire, and the contribution read, template list filters and RM meta-model introspection land. **Breaking:** `contribution.Repository` and `definition.Repository` each grow a member and `parse.Clause` gains four (compile-time breaks for out-of-tree implementers and exhaustive switches).

### Added

- **Path-parameter segment validation (REQ-150).** The transport refuses a traversal, empty, backslash-bearing or control-character path segment, and a path whose segment count contradicts its `Route` template, before any request is issued.
- **Template list filters (REQ-143).** `ListTemplates` takes the ITS-REST list filters as trailing options; `definition.Repository` grows the same variadic, a compile-time break for external implementers.
- **Probe runnability specified (REQ-082, STRAND-11).** The three-mode mandate gains mode selection, a shared probe-result contract, per-mode rules, and write-probe semantics; the `v1.0.0` gate now cites the per-REQ `Impl.` axis.
- **Value-free AQL diagnostics (REQ-113, REQ-109, PROBE-096).** `parse.Document.Dropped()` and `lint.Issue.Span` report a finding's kind, clause and position with no query text in any structured field; `parse.Clause` gains four members, so a consumer's exhaustive switch gains unhandled cases.
- **Structured AQL node predicates (REQ-113, PROBE-095).** `aql.PathSegment.Parsed` types every bracketed path-segment predicate beside its verbatim text (node ids, names, `$param`, comparisons, regex and junctions), with `aql.EqualPredicates` for comparison.
- **RM meta-model introspection (REQ-048, PROBE-094, STRAND-12/13).** `rminfo` gains a compiled-in class graph (abstractness, parents, ancestors, conformance, concrete-descendant expansion, attribute declaration site), and `KnownRMTypes` widens to every emitted class.
- **Contribution read (REQ-142, PROBE-092).** `contribution.Get` reads a persisted contribution by uid and `contribution.Repository` grows the same read, a compile-time break for external implementers.
- **Library code fails closed instead of panicking (REQ-025).** Constructors, client entry points and variadic options refuse nil, typed-nil and zero-value caller input (including `PartyProxy` committers that leaked `"committer":null`), with a `Must`-prefix carve-out.

## [0.20.0] - 2026-08-18

Twentieth `v0.x` minor: REQ-119 closes AQL emission under re-parsing, so every value and predicate the SDK writes it can read back as what it meant. **Breaking:** the AQL write paths refuse text they once emitted, and predicate and path text now emits verbatim.

### Added

- **Re-parseable, verified canonical AQL emission (REQ-119, PROBE-090).** Every emitted value and predicate round-trips, which **changes emitted AQL** for escaped strings, whole-valued reals, and verbatim predicate/path text. *Breaking:* the AQL write paths now return `ErrInvalidQuery` where they once wrote structure-changing or unparseable text.

## [0.19.0] - 2026-08-06

Nineteenth `v0.x` minor: REQ-140's underscore-prefixed RM attribute grammar takes upstream FLAT parity from 19.7% to 80.4% of the EHRbase corpus, and AQL gains the deprecated `SELECT TOP` carrier. No public API removals; `instance.Generate` changes the `subject` of every generated ENTRY.

### Added

- **FLAT DV_TEXT substitution and `ctx/setting` emission (REQ-053, PROBE-086).** A captured `DV_CODED_TEXT` at a `DV_TEXT` leaf rides the coded suffix form, `EVENT_CONTEXT.setting` round-trips, and encode refuses a setting it cannot carry (coverage 19.5% → 19.7%).
- **Generated compositions satisfy `Setting_valid` and `Basic_validity` (REQ-107).** `instance.Generate` now pins an openEHR-coded `setting` default and fills an unconstrained `PARTY_PROXY` with `PARTY_SELF`, changing the `subject` of every generated ENTRY.
- **AQL `SELECT TOP` carrier and literal source text (REQ-118, PROBE-087/088).** The deprecated `SELECT TOP n` clause now parses, emits and builds, a projected literal carries its source text, and two lint codes flag `TOP` + `LIMIT`.
- **Underscore-prefixed RM attributes in FLAT/STRUCTURED (REQ-140, REQ-053, ADR 0016, PROBE-089).** The simplified codecs carry the whole `_`-prefixed RM attribute grammar and the remaining datatype leaves, DV_SCALE included, taking upstream FLAT parity from 19.7% to 80.4%.
- **Go idiom modernization (no API or spec change).** A tree-wide pass onto current stdlib idioms, fixing an XML prologue scan that could pick the wrong root type and a nondeterministic FLAT encode diagnostic.
- **Toolchain and dependency pins.** golangci-lint v2.12.2 and the Go 1.26.5 dev image; OpenTelemetry 1.44 → 1.45, whose breaking changes are confined to modules this SDK does not import.

## [0.18.0] - 2026-08-05

Eighteenth `v0.x` minor: the upstream FLAT conformance ratchet nearly doubles PROBE-086 coverage (10.5% → 19.5%) and the AQL expression catalogue closes to the full SDK grammar profile. **Breaking:** `aql.Containment` is no longer `==`-comparable (REQ-117).

### Added

- **CODE_PHRASE FLAT leaves (REQ-053, REQ-121, PROBE-086).** `openehr/serialize/simplified` round-trips standalone `CODE_PHRASE` leaves as `|code` + `|terminology` (the larger half of the 10.5% → 19.5% PROBE-086 coverage ratchet), and **encode emits four new keys per ENTRY**.
- **Reference metadata spellings accepted on decode (REQ-053, REQ-025, ADR 0015).** FLAT decode accepts the reference's real-path composition metadata alongside the `ctx/` short forms (still the only emitted spelling), and a malformed composite context value reports a typed error instead of panicking.
- **Optional datatype suffixes in FLAT (REQ-053, PROBE-086).** Optional `DV_ORDERED` / `QUANTIFIED` / `AMOUNT` decorations round-trip as suffixes instead of `|raw`, and a decorated `DV_TEXT` at an open coded leaf keeps its decoration rather than flattening to a bare `|other`, now refused beside other suffixes.
- **AQL expression-catalogue completion (REQ-117, PROBE-087/088).** The structured AST covers the whole SDK grammar profile, the lint gate accepts two over-rejected shapes, and the builder gains a containment algebra plus opt-in in-text paging. *Breaking:* `aql.Containment` is no longer `==`-comparable.

## [0.17.0] - 2026-08-03

Seventeenth `v0.x` minor: the simplified-formats stack lands, with a WebTemplate JSON export and the bidirectional FLAT/STRUCTURED codecs built on it, plus template-level node naming and the first upstream FLAT conformance slice. **Breaking:** REQ-116 changes compiled-path and FLAT-key shapes for templates that pin a node name; read [`webtemplate/deviations.md`](openehr/template/webtemplate/deviations.md) before upgrading.

### Added

- **WebTemplate JSON export (REQ-106, ADR 0014).** New building block `openehr/template/webtemplate` projects a compiled OPT into EHRbase `openEHR_SDK` v2.3 WebTemplate JSON, pinned by structural parity (PROBE-075) against vendored reference fixtures.
- **FLAT / STRUCTURED simplified-format codecs (REQ-053, PROBE-076).** New building block `openehr/serialize/simplified`: bidirectional, Web-Template-driven Flat/Structured codecs with OPT-free interconversion, strict fail-loud decode, and an OPT-validatable `WithTemplate` decode mode.
- **Template-level node naming and name-predicated paths (REQ-116, PROBE-075).** Paths gain `[archetype_id,'Name']` predicates, WebTemplate `id`s derive from pinned names, and single-occurrence abstract EVENTs are lifted; **compiled-path and FLAT-key shapes change** (details: `webtemplate/deviations.md`).
- **In-context RM attribute path resolution (REQ-121).** `openehr/rm/rmpath` now resolves the `EVENT_CONTEXT`, `ACTIVITY.timing` and `ACTION.time` attributes the Web Template synthesizes, fixing a silent FLAT encode drop of template-constrained `other_context` data, with a guard test pinning the class.
- **Ordinal symbol-code parse (REQ-103).** `openehr/template` now also accepts the `symbol/defining_code` nesting the AOM 1.4 XSD mandates, so a `CDvOrdinal`'s coded term is populated instead of silently empty.
- **Upstream FLAT serialisation conformance (REQ-080, PROBE-086).** `testkit/conformance/webtemplate` round-trips the pinned EHRbase FLAT corpus through the REQ-053 codec, exact on the modelled subset (10.5% of upstream keys) with the rest counted per fixture and zero coverage failing.

## [0.16.0] - 2026-07-13

Sixteenth `v0.x` minor, closing two consumer-filed gaps: REST path parameters are now percent-encoded exactly once (fixing a real 404 for ids containing a space, e.g. a spaced template id) and a class standing predicate exposes its relative path as structured segments. Additive API: the only integrator-visible change is the corrected single-encoded wire URL for an id carrying a percent-encodable character; safe to upgrade.

### Added

- **Single-encoded REST path parameters (REQ-095).** Every `openehr/client` leaf client now interpolates the raw id and lets the transport (the single canonical path encoder) escape it once, fixing a double-encode that 404'd template ids containing a space; guarded tree-wide against re-introduction.
- **Structured class-predicate path (REQ-113).** A class standing predicate's `Comparison.ParsedPath` is now populated with an empty alias and structured segments, mirroring the WHERE side, so a consumer reads the relative path's segments without re-splitting the raw `Path`.

## [0.15.0] - 2026-07-12

Fifteenth `v0.x` minor, an internal consolidation onto generated and shared surfaces: a generated LOCATABLE identity surface + reverse type registry (ADR 0013; REQ-031/040), the `rm.ObjectIDValue` lexical helper (REQ-120), and shared versioned-write client plumbing (REQ-094). Additive only: no integrator-visible behaviour or API break from v0.14.0; safe to upgrade.

### Added

- **Generated LOCATABLE identity surface (ADR 0013; REQ-031, REQ-040).** `bmmgen` emits `Get*/Set*` identity accessors widening the sealed `rm.Locatable` plus `rm.MutableLocatable`, and the reverse registry (`rm.RMTypeName`, `rm.IsTypedNil`, `typereg.Names`), retiring the hand-maintained identity switches.

- **`rm.ObjectIDValue` lexical helper (REQ-120).** Public `(string, bool)` accessor for any concrete `OBJECT_ID` (value or pointer), alongside the existing `UIDValue`; retires the private, behaviourally-identical switch in `openehr/client/ehr`.

- **Shared versioned-write client plumbing (REQ-094).** `openehr/client/ehr` gains exported generic write-result, write-config, and delete-tail helpers consolidating the four leaf clients' duplicated Prefer-decode and write-option internals; leaf public APIs and error strings unchanged.

## [0.14.0] - 2026-07-02

Fourteenth `v0.x` minor, closing two consumer-driven gaps on the RM-floor and AQL-parse surfaces: presence-aware EHR_STATUS validation (REQ-112) and structured access to AQL standing-predicate + WHERE paths (REQ-113). Additive new public API; one minor source break: `parse.IdentifiedPath` now embeds the relocated `aql.IdentifiedPath`, so field reads are unchanged but composite-literal construction must wrap the embedded struct.

### Added

- **Presence-aware EHR_STATUS RM-floor entry (REQ-112).** New `validation.ValidateRMEHRStatusBytes` flags an omitted value-typed mandatory `subject` via JSON-key presence, which the value-based `ValidateRMEHRStatus` cannot (a bare `PARTY_SELF` decodes identically to an absent one).
- **Structured AQL path access (REQ-113).** `parse.ClassExpr.PredicateComparison` exposes a class standing predicate as a structured `aql.Comparison`, and `aql.Comparison.ParsedPath` exposes a WHERE path's alias+segments; the shared `aql.IdentifiedPath`/`PathSegment` vocabulary moved into `openehr/aql` (parse-side names preserved); emission/round-trip unchanged.

## [0.13.0] - 2026-07-01

Thirteenth `v0.x` minor, raising the minimum Go toolchain to the current stable line (Go 1.26, `go 1.26.0` floor; REQ-002). Toolchain, build, and docs only: no openEHR API, wire, or behaviour change from v0.12.0; upgrade once your build runs Go ≥ 1.26.

### Added

- **Go toolchain minimum raised to Go 1.26 (`go 1.26.0` floor) (REQ-002).** `go.mod`, the Docker/Make toolchain, and CI now track the current stable Go line (N) instead of N-1; consumers must build with Go ≥ 1.26.0.

## [0.12.0] - 2026-07-01

Twelfth `v0.x` minor, closing three inbound CDR-dossier gaps: template-less RM validation (REQ-112), stored-query / query REST conformance (REQ-055/057), and the execution-oriented parsed AQL AST (REQ-113), plus the repo-wide modernization sweep. Additive across the board: no integrator-visible behaviour changes from v0.11.0; the WHERE / Value vocabulary types are now exported on `openehr/aql` so a parsed query is introspectable.

### Added

- **Template-less RM validation floor (REQ-112).** `validation.ValidateRM` + typed sugars (`ValidateRMFolder`/`EHRStatus`/`EHRAccess`/`Demographic`) walk any RM root with the BMM as sole driver and report RM-mandatory absences plus a per-type invariant catalogue (CODE_PHRASE, DV_QUANTITY, DV_INTERVAL bounds, OBJECT_REF type/namespace); template-driven path unchanged.
- **Stored-query/query REST conformance (REQ-055/057).** POST query execution now scopes via the spec's `openehr-ehr-id` request header (verb-aware: GET still uses the `ehr_id` query parameter); `PutStoredQuery` recovers the assigned `{name, version}` from the `Location` response header before falling through to body decode then synthesised metadata.
- **Execution-oriented parsed AQL AST (REQ-113).** Read-side `parse.Query` AST mirrors `aql.Builder`; `WhereExpr`/`Value` vocabulary unified across read and write sides; `Emit` closes the round-trip loop. Out-of-catalogue shapes surface as `aql.ErrIncompleteAST`.
- **Modernization sweep (lint, tests, idioms).** `.golangci.yml` enables `revive` with a curated rule set; tests across `auth/`, `smart/`, `transport/`, `openehr/client/*` and `testkit/probes/*` adopt `t.Context()` instead of `context.Background()`; benchmark loops adopt `b.Loop`; `sort.*` replaced with `slices.Sort`/`SortFunc`. No public-API change.

## [0.11.0] - 2026-06-24

Eleventh `v0.x` minor: polymorphic `_type` round-trip stability (REQ-052) and seeded synthetic value generation (REQ-107), plus the ITS-REST conformance remediation. Additive new `instance`/`composition` value-fill API; one integrator-visible change: `composition.Get` returns the typed `ErrDeletedAtTime` on a 204 deleted read. Safe to upgrade from `v0.10.0` after that note.

### Added

- **ITS-REST conformance remediation (REQ-059/093/095/099).** Corrected wire-level deviations in the landed REST clients against the vendored OpenAPI contract (headers, verbs, paths, status mapping) and vendored the EHRbase specs (`resources/ehrbase/`, Apache-2.0); see [PR 53](https://github.com/Cadasto/openehr-sdk-go/pull/53). Integrator note: `composition.Get` now returns the typed `ErrDeletedAtTime` (not a nil error) on a 204 deleted-at-time read.
- **Polymorphic `_type` round-trip stability (REQ-052/102).** Value-in-interface RM fields now emit `_type` on encode (new `openehr/internal/jsonpoly`) and a round-tripped `DV_INTERVAL<T>` re-validates from its bounds' runtime types, restoring strict round-trip template validation. [PR 55](https://github.com/Cadasto/openehr-sdk-go/pull/55).
- **Seeded synthetic value fill (REQ-103/107).** New orthogonal `instance.ValueFill` (`RandomFill`) + `ValueSource` seam (surfaced as `composition.WithValueFill`/`WithValueSource`) draws in-constraint, varying, reproducible leaf values; `medium` detail_level deferred. [PR 55](https://github.com/Cadasto/openehr-sdk-go/pull/55).

## [0.10.0] - 2026-06-19

Tenth `v0.x` minor: RM behavioural functions (REQ-120..123) and real-world OPT synthesis/validation coverage (REQ-102/107/110). Additive; one minor `ehr.VersionUID` partial-segment change. Safe to upgrade from `v0.9.0`.

### Added

- **RM behavioural functions (REQ-120..123).** Hand-written `Parse*` identifiers, `VERSION.is_branch`, temporal `DV_*` read/compare/convert, and locatable-path reads (new `openehr/rm/rmpath`) replace the `bmmgen` panic stubs ([ADR 0011](docs/adr/0011-rm-behavioural-functions-surface.md)); `ehr.VersionUID` now returns `""` for non-canonical uids.
- **Real-world OPT synthesis & validation coverage (REQ-102/107/110).** Synthesiser and validator now handle `ELEMENT`/`CLUSTER.name`, generic `DV_INTERVAL<T>`, and colliding optional content roots, exercised by a vendored real-world OPT corpus (PROBE-027 extended).

## [0.9.0] - 2026-06-18

Ninth `v0.x` minor, the **SMART-on-openEHR auth conformance cycle**: the full client-auth matrix, SMART Backend Services, ID-token algorithm agility, and RFC 7662 token introspection land alongside the public compiled-template bridge (REQ-111) and the SDD tooling alignment. Additive only: no public API breaks this cycle; safe to upgrade from `v0.8.0`.

### Added

- **SMART-on-openEHR auth conformance audit (REQ-061..064, REQ-067, REQ-069..072).** Full client-auth matrix: public PKCE, confidential `client_secret_basic`/`client_secret_post`, asymmetric `private_key_jwt` (`auth/smart`); Backend Services `client_credentials` + `private_key_jwt` (`auth/clientcreds`); JWT Bearer grant RFC 7523 (`auth/jwtbearer`, RS384/ES384 baseline); ID-token alg agility RS256/RS384/ES256/ES384 (`smart/idtoken`); RFC 7662 token introspection (`auth/introspect`); transport 401→reauth safety net with terminal-vs-transient token-error classification (REQ-063) and configurable early-expiry; launch-context scope helpers. Retires the OTel-only dependency rule and adopts `golang.org/x/oauth2` + `github.com/coreos/go-oidc/v3` (+ direct `go-jose/v4`) for JOSE/OIDC crypto, scoped to `auth/`+`smart/` ([ADR 0009](docs/adr/0009-smart-auth-library-scope.md)); SMART discovery `services`-map shape ([ADR 0008](docs/adr/0008-smart-discovery-services-shape.md)). PROBE-001..009; runnable `cmd/examples/smart-launch`. STRAND-05 resolved.
- **Public compiled-template bridge (REQ-111).** New `openehr/templatecompile` re-exports `Compile(opt)`, the `Compiled` handle, and its introspection tree (`CompiledNode`/`CompiledAttribute`) so external modules can build the compiled template the builder (REQ-101), instance synthesiser (REQ-107), validator (REQ-102/110), and AQL lint (REQ-109) accept, and navigate it (form generation, path discovery), without an `internal/` import ([ADR 0010](docs/adr/0010-public-compiled-template-bridge.md)). New examples `cmd/examples/{compile-build-validate,template-explore}`. Additive.
- **SDD tooling alignment (docs).** Added the machine-readable `docs/.sdd.yaml` descriptor and the `docs/development-process.md` constitution; reconciled the `go-jose/v4` dependency framing (direct import; also required by `go-oidc/v3`) across AGENTS.md / ADR 0009 / research-strands. No code or API change.

## [0.8.0] - 2026-06-17

Eighth `v0.x` minor: the **template modelling cycle** (REQ-104 slot assertions, REQ-105 terminology bindings, REQ-110 validation beyond COMPOSITION). Additive only; safe to upgrade from `v0.7.0`.

### Added

- **Slot assertion grammar (REQ-104).** `openehr/template/constraints` gains `SlotAssertion`/`SlotRules`, parsing anchored `archetype_id matches {regex}` from OPT `<includes>`/`<excludes>` (plain-text + Ocean operator-2007 XML); `validation` and `instance` (`ErrSlotFillUnsupported`) enforce parsed slot-fit, RM-type-prefix fallback only when no includes were parsed. PROBE-027.
- **Terminology bindings (REQ-105).** `ArchetypeRoot.Terms()`/`TermBindings()` deep-copy OPT `term_definitions`/`term_bindings`; compiled `Term`/`TermLang`/`TermBindings`/`TermBindingsForNode` surface per-node display text and external code bindings (single document language).
- **Validation beyond COMPOSITION (REQ-110).** Generic `validation.Validate(root, c)` + typed wrappers `ValidateDemographic` (PERSON/ORGANISATION/GROUP/AGENT/ROLE), `ValidateFolder`, `ValidateEHRStatus`; the lockstep walker (and `rmread`) extend to the demographic PARTY hierarchy and FOLDER/EHR_STATUS, plus DataValue leaf readers (DV_DATE/TIME/DATE_TIME/DURATION/BOOLEAN, DV_IDENTIFIER, DV_MULTIMEDIA). `ValidateComposition` now delegates, unchanged. PROBE-074.

## [0.7.0] - 2026-06-16

Seventh `v0.x` minor: the **AQL building-block cycle** (REQ-055 builders, REQ-109 parse + lint). Additive; safe to upgrade from `v0.6.0`. One new runtime dependency: the pure-Go ANTLR runtime (`github.com/antlr4-go/antlr/v4`), confined to `openehr/aql/parse`; the Java generator is containerised and never on the build/test path.

### Added

- **AQL builders (REQ-055).** `openehr/aql` struct-builder (`NewBuilder`) + verb-functions (`Select`/`From`/`FromEHR`/`Where`) emit byte-identical canonical AQL (PROBE-020); typed values/`Param` (injection guard), comparisons, `And`/`Or`; `client/query` maps path-resolution failures to `aql.ErrPathResolution` (PROBE-021).
- **AQL static lint (REQ-109).** New `openehr/aql/parse` (generated-type-free AST against the SDK grammar profile: official openEHR AQL plus documented `SDK-AQL-NNN` deltas, [ADR 0007](docs/adr/0007-aql-antlr-grammar-profile.md)) and `openehr/aql/lint` (three-layer collect-all lint), bridged by `validation.ValidateAQL`; new `aql.ErrSyntax`, `Compiled.AllByArchetypeID`; PROBE-028.

## [0.6.0] - 2026-06-15

Sixth `v0.x` minor: a documentation and developer-tooling cycle. No public API or behaviour change (REQ-073/REQ-108 formalise behaviour already shipped in `v0.4.0`).

### Added

- **Go developer tooling: go-coding adoption.** gofumpt + goimports via `golangci-lint fmt`; a golangci-lint v2 reference set (`modernize`, `errorlint`, `bodyclose`, `noctx`, `contextcheck`, …) through one pinned shim (`make fmt`/`fmt-check`/`lint`; dev image carries v2.11.4). Behaviour-preserving `modernize` sweep (generated `*_gen.go` untouched).
- **Documentation: SDD overhaul.** Restructured README/SECURITY/contributor & agent guides; expanded architecture/roadmap; resolved research strands 01–03; dropped PHP-SDK parity framing for openEHR wire conformance; added REQ-083 and formalised security hardening as REQ-073 + REQ-108 ([ADR 0006](docs/adr/0006-composition-validation-walker-placement.md)). New `make spec-context`/`probe-status`; stricter `spec-check`.

## [0.5.0] - 2026-06-13

Fifth `v0.x` minor, completing REQ-094 `Prefer` write-path negotiation. One behaviour change (stricter empty-`representation`); no signature changes, no in-tree callers affected.

### Added

- **REQ-094 `Prefer` completed.** Versioned writes (`composition`/`directory`/`ehr_status`) honour `Prefer: return=identifier` (the ITS-REST `Identifier` body populates the `VersionMetadata` slot via `ehr.ResolveIdentifierBody`, and the `Location` header stays canonical), and `return=representation` with an empty body now returns `transport.ErrInvalidShape` instead of a silent nil. New surface: `ehr.Identifier`, `(*VersionMetadata).ResolveIdentifierBody`.

## [0.4.0] - 2026-06-12

Fourth `v0.x` minor: security hardening (auth/transport/SMART/OPT+BMM input), SMART launch-state verification (REQ-061), and the contribution write-audit shape correction. **Two breaking changes, both with no in-tree callers** (see the SMART and contribution bullets).

### Added

- **Developer onboarding:** quick-start and runnable examples catalog under `docs/`.
- **Security hardening (auth/transport/SMART/OPT+BMM input).** SMART discovery rejects issuer mismatch + non-https catalog endpoints; `transport.WireError` keeps the openEHR message/raw body out of `Error()` by default (`transport.WithRawErrorBodies`); response bodies capped (`transport.WithMaxResponseBody`, default 64 MiB); OPT/BMM/upload reads size-bounded (`bmm.ErrInputTooLarge`) and tree/path/polymorphic-decode depth-bounded (`typereg.ErrMaxDepthExceeded`); item-tag headers reject control chars; principal/launch claim maps defensively copied; `crypto/rand` JTI; `C_STRING` patterns compile once.
- **SMART launch state verification (REQ-061).** *Breaking:* `smart.Source.ExchangeAuthorizationCode` gains a `callbackState` parameter, verified against the issued state *before* any token-endpoint call (`smart.ErrLaunchInvalidState` on mismatch); `BeginAuthorization("")` self-generates random state. Migrate by passing the redirect's `state` query parameter as `callbackState`.
- **Contribution write-audit shape (SPECITS-95 / [ITS-REST PR 131](https://github.com/openEHR/specifications-ITS-REST/pull/131)).** Write-side commit-audit shape: `time_committed` omitted, `change_type` kept as `DV_CODED_TEXT`, defaulting to `_type:"AUDIT_DETAILS"` with a settable `UPDATE_AUDIT` fallback. *Breaking:* `Submission.Audit` → `contribution.UpdateAudit`; `Submission.Versions` entries → `OriginalVersion[T]`/`ImportedVersion[T]` (`WrapOriginalVersion`/`WrapImportedVersion`); no in-tree callers. PROBE-072; REQ-050/095.
- **Simplification & tooling.** Deduplicated the OAuth2-error parser and audit marshaller (`ehr.MarshalAuditDetails`); cached `rminfo.KnownRMTypes`; release workflow split into verify + publish jobs; `bmmgen` confines output paths; Dockerfile pins the Go patch version.
- **BMM `lang` pin synced upstream.** Canonical modular publisher form (now includes `base`); the BMM loader gains diamond-include support (a definition reached via two include paths merges once when identical). Reference-only: no generated-code change.

## [0.3.0] - 2026-05-28

Third `v0.x` minor: RM polymorphic decode coverage (REQ-052), `Get*` accessors on the narrow `*Like` interfaces, and rounded-out testkit cassettes. One breaking change (field-type lift on substitution slots).

### Added

- **RM polymorphic decode coverage (REQ-052).** `bmmgen` emits narrow `<Parent>Like` interfaces (`DVTextLike`, `DVURILike`, `AuditDetailsLike`, `PartyIdentifiedLike`, `ObjectRefLike`) so concrete-typed RM slots admit substitution (`LOCATABLE.name` carrying `DV_CODED_TEXT` round-trips losslessly); `DV_INTERVAL[T: DV_ORDERED]` decodes via typereg. *Breaking:* those fields are now interfaces; migrate via `rm.DVTextValueOf`/`rm.AsDVText`/`rm.AuditDetailsBase`. PROBE-038.
- **`*Like` interface ergonomics.** Narrow interfaces expose `Get*` accessors (`GetValue`/`GetDefiningCode`, `GetSystemID`/`GetTimeCommitted`/`GetChangeType`/…, `GetName`/`GetIdentifiers`/…). Additive; pre-existing `rm.DVTextValueOf`/`rm.DVURIValueOf` stay as compat shims. See [`openehr/rm/doc.go`](openehr/rm/doc.go).
- **Testkit cassettes:** ehrbase Robot fixtures (minimal-entry, `Test_dv_*`, EHR_STATUS, FOLDER, persistent compositions, CONTRIBUTION) under `testkit/cassettes/` with `fixtures.SubmissionJSON` and `scripts/ingest-robot-cassettes.sh`.

## [0.2.0] - 2026-05-26

Second `v0.x` minor: the Contribution write path, AOM 1.4 primitive wrappers, and tag-driven release tooling. One breaking change (`contribution.Commit` signature, no in-tree callers).

### Added

- **C_PRIMITIVE_OBJECT wire parser + REQ-107 UID emission:** AOM 1.4 primitive short-name wrappers flow through; `Composition.uid` emits `_type:"HIER_OBJECT_ID"`; PROBE-023 widened to full round-trip.
- **Contribution submission shape (REQ-050/095):** `contribution.Commit` now takes `*Submission` (ITS-REST `Contribution_create`: inline `ORIGINAL_VERSION`/`IMPORTED_VERSION` with `data: T`), not `*rm.Contribution`. *Breaking;* no in-tree callers. PROBE-072.
- **Repo hygiene + release workflow:** issue/PR templates, refined `CONTRIBUTING.md`/`SECURITY.md`; tag-driven [`release.yml`](.github/workflows/release.yml) with auto-generated compatibility table.

## [0.1.0] - 2026-05-26

First tagged release, the openEHR-first Go SDK adoption slice: REST 1.1.0-development client family + auth + discovery + canonical codecs + the ADL 1.4 template/validation/instance/composition stack.

### Added

- **Module scaffolding & process:** module layout, Makefile/Docker toolchain, AI workflow docs, CI (REQ-001..005); SDD tree at [`docs/specifications/`](docs/specifications/) (REQ/PROBE/STRAND registry + [`traceability.yaml`](docs/specifications/traceability.yaml) + `make spec-check`); plans; CONTRIBUTING/SECURITY/releases; ADRs [0001–0005](docs/adr/).
- **BMM & codegen:** pinned BMM corpus (`base_1.3.0`, `rm_1.2.0`, `am_1.4.0`, `am_2.4.0`, `lang_1.1.0`, `term_3.1.0`); BMM loader (REQ-045); generated RM + AOM 1.4 types with `typereg` (REQ-040..047); `bmmgen`/`bmmdiff` + weekly drift workflow ([ADR 0001](docs/adr/0001-bmm-version-bump-runbook.md)); BMM-driven RM lookup at `openehr/rm/rminfo/`.
- **Serialization:** canonical JSON (REQ-052) and canonical XML (REQ-056) codecs with `xsi:type` polymorphic dispatch and a cross-format JSON↔XML invariant.
- **Transport, auth, discovery:** `transport/` with openEHR custom headers (REQ-059), retry (REQ-091, `NoRetry`), OTel hooks (REQ-090), error-envelope mapping (REQ-093), `Prefer` (REQ-094), `Idempotency-Key` (REQ-097), request `Observer` (REQ-098); auth providers `auth/{clientcreds,jwtbearer,basic,smart}` (REQ-060..063, REQ-069); SMART-on-openEHR with JWKS-validated ID tokens (REQ-064, REQ-067); service discovery (REQ-070..072).
- **REST clients:** System; EHR read/write (`composition`/`ehrstatus`/`directory`/`contribution`/`itemtags`, REQ-050..057, 059); Definition (ADL 1.4 templates + stored AQL, REQ-057); AQL Query (REQ-055); Admin (REQ-099). `Prefer: return=representation` bodies decode as bare RM types (REQ-094).
- **Clinical modeling:** OPT parser at `openehr/template/` (REQ-100); compiled walker tree at `internal/templatecompile/` ([ADR 0005](docs/adr/0005-compiled-template-foundation.md)); primitive constraints (REQ-103); composition validator at `openehr/validation/` (REQ-102); RM instance generator (REQ-107); generic composition builder at `openehr/composition/` (REQ-101).
- **Cadasto extras:** `cadasto/admin/` Live/Ready health probes (REQ-083).
- **Conformance probes** (`testkit/probes/`) and **worked examples** (`cmd/examples/`: `canonical_json`, `canxml_roundtrip`, `ehr_create`, `opt-parse`, `validate-composition`, `validate-from-json`, `primitive-validate`, `generate-example`).

### Compatibility

| Concept | Value |
|---|---|
| Go toolchain (minimum) | `1.25.0` |
| openEHR REST | `1.1.0-development` |
| BMM corpus | `openehr_base_1.3.0`, `openehr_rm_1.2.0`, `openehr_am_1.4.0`, `openehr_am_2.4.0`, `openehr_lang_1.1.0`, `openehr_term_3.1.0` |

### Known follow-ups (not landed at 0.1.0)

- REQ-094 write-path gaps ([PR 35](https://github.com/Cadasto/openehr-sdk-go/pull/35)) · AQL verb builders ([PR 38](https://github.com/Cadasto/openehr-sdk-go/pull/38)) · Demographic REST client ([PR 40](https://github.com/Cadasto/openehr-sdk-go/pull/40)) · Benchmark harness (still Deferred on the [roadmap](docs/roadmap.md)).
