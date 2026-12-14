# `resources/its-xml/`: pinned openEHR ITS-XML schemas

Vendored, version-pinned XML Schema (XSD) files from the openEHR ITS-XML specification. They are
the source of each class's `xs:sequence`: the order in which the canonical-XML encoders write a
class's child elements ([ADR 0002 D10](../../docs/adr/0002-bmm-codegen-decisions.md),
[REQ-056](../../docs/specifications/wire.md#req-056)). The BMM schemas under
[`resources/bmm/`](../bmm/README.md) give no such order, so the code generator reads it from here.

The generator reads only the element sequences. These schemas declare
`targetNamespace="http://schemas.openehr.org/v2"`, while canonical XML writes the
`http://schemas.openehr.org/v1` default namespace unless the caller asks for
`http://schemas.openehr.org/v2` (REQ-056).

## Provenance

- **Source:** [`openEHR/specifications-ITS-XML`](https://github.com/openEHR/specifications-ITS-XML).
- **Roots:** `components/RM/Release-1.1.0/*.xsd`, `components/BASE/Release-1.2.0/*.xsd`,
  `components/AM/Release-1.4/Archetype.xsd`, `components/AM/Release-1.4/OpenehrProfile.xsd` and
  `components/AM/Release-1.4/Template.xsd`.
  A `*` matches within its own directory, so the `documents/` subdirectory of the RM release is not
  a root: its files declare top-level elements only (`composition`, `version`, `extract` and the
  like), over types the main files define.
- **Closure:** the sync script follows every `xs:include`, `xs:import` and `xs:redefine` from the
  roots, transitively, and vendors each file it reaches. Every file keeps its upstream path under
  this directory, so each `schemaLocation` still resolves here.
- **Pin + integrity:** the exact upstream commit and a per-file `sha256` are recorded in
  [`MANIFEST.txt`](MANIFEST.txt). The pin is currently the upstream branch
  `integration/am14-opt-validation`, which merges three open pull requests onto `master`:
  [#15](https://github.com/openEHR/specifications-ITS-XML/pull/15) (`units_system` and
  `units_display_name` on `C_QUANTITY_ITEM`, SPECAM-109),
  [#16](https://github.com/openEHR/specifications-ITS-XML/pull/16) (`timezone_validity` accepts the
  Release-1.0.2 integer codes) and [#17](https://github.com/openEHR/specifications-ITS-XML/pull/17)
  (`match_negated`), the last two under SPECPR-516. Re-pin to `master` once they merge. Regenerate with `make its-xml-sync`; verify offline with
  `make its-xml-check`, which `make ci` runs, or with `make its-xml-drift`, which also reports
  upstream drift (see [the sync script](../../scripts/sync-its-xml-schemas.sh)).

## Files

At the pinned commit the closure holds these files.

| File | Classes | Reached as |
|---|---|---|
| `components/RM/Release-1.1.0/DataTypes.xsd` | RM data types (`DV_*`, `CODE_PHRASE`, `TERM_MAPPING`, ...) | root |
| `components/RM/Release-1.1.0/DataStructures.xsd` | RM data structures (`ITEM_TREE`, `HISTORY`, `EVENT`, ...) | root |
| `components/RM/Release-1.1.0/Common.xsd` | RM common (`LOCATABLE`, `PARTY_PROXY`, `FEEDER_AUDIT`, `VERSION`, `FOLDER`, ...) | root |
| `components/RM/Release-1.1.0/Ehr.xsd` | RM EHR and composition (`EHR_STATUS`, `COMPOSITION`, `OBSERVATION`, ...) | root |
| `components/RM/Release-1.1.0/Demographic.xsd` | RM demographic (`PERSON`, `ORGANISATION`, `ROLE`, ...) | root |
| `components/RM/Release-1.1.0/EhrExtract.xsd` | RM EHR extract (`EXTRACT`, `X_VERSIONED_OBJECT`, ...) | root |
| `components/BASE/Release-1.2.0/BaseTypes.xsd` | BASE base types (`UID`, `OBJECT_ID`, `ARCHETYPE_ID`, ...) | root |
| `components/BASE/Release-1.2.0/Resource.xsd` | BASE resource (`AUTHORED_RESOURCE`, `RESOURCE_DESCRIPTION`, ...) | root |
| `components/AM/Release-1.4/Archetype.xsd` | AOM 1.4 (`ARCHETYPE`, `C_OBJECT`, `C_ATTRIBUTE`, ...) | root |
| `components/AM/Release-1.4/OpenehrProfile.xsd` | openEHR Archetype Profile 1.4 (`C_DV_QUANTITY`, `C_DV_ORDINAL`, ...) | root |
| `components/AM/Release-1.4/Template.xsd` | ADL 1.4 operational template (`OPERATIONAL_TEMPLATE`, `C_ARCHETYPE_ROOT`, `T_VIEW`, ...) | root |
| `components/AM/Release-1.4/Resource.xsd` | AOM 1.4 resource (`AUTHORED_RESOURCE`, `RESOURCE_DESCRIPTION`, ...) | included by `Archetype.xsd` |

Two inclusions are worth knowing when reading the files:

- `Template.xsd` includes `OpenehrProfile.xsd`, so it joins the AM Release-1.4 set. The AOM 1.4 BMM
  has none of its classes, so no generated encoder takes its order from this file today.

  OPTs exported by Archetype Designer carry a `match_negated` element, always `false`, on every
  `C_SINGLE_ATTRIBUTE` and `C_MULTIPLE_ATTRIBUTE`. No AOM 1.4 or AOM 2 class has it; at the pinned
  commit `Archetype.xsd` accepts it, fixed to `false`, so such OPTs validate. The element is obsolete:
  openEHR's `adl2-core` ADL 1.5 parser used it for the cADL negated match `~matches` and dropped it
  in 2015, and neither AOM 1.4 nor AOM 2 has such a member. A decoder can ignore it; the SDK's OPT
  reader does, in strict mode too.
- The AM Release-1.4 `Resource.xsd` includes `../../RM/Release-1.1.0/Common.xsd`, so the AOM 1.4
  types resolve against the RM Release-1.1.0 schemas.

## Updating the pin

```bash
make its-xml-sync                              # fetch from master, rewrite MANIFEST.txt
ITS_XML_REF=Release-2.0.0v2 make its-xml-sync  # pin a tag / branch / commit instead
make its-xml-check                             # verify local copies only (offline; in make ci)
make its-xml-drift                             # verify local copies + report if upstream advanced
```

A version bump is an explicit, reviewable commit: diff the schemas and `MANIFEST.txt`. Never edit
a vendored schema by hand; re-sync instead. After a re-pin, re-run `make codegen`, so the generated
XML encoders follow the new sequences, and commit what it changes with the bump: `make codegen-check`
fails until the generated files match the schemas.

## Licence

The upstream repository is licensed under the **Apache License 2.0** (its `LICENSE` file). The
schemas carry no licence header of their own; the four AM Release-1.4 files carry an "Authored by
Ocean Informatics" comment. They are vendored unmodified. Repository-wide
inventory: [`LICENSING.md`](../../LICENSING.md).
