// Package demographic is the openEHR REST client for the Demographic API:
// the PARTY hierarchy (PERSON, ORGANISATION, GROUP, AGENT, ROLE) with
// versioned CRUD. Each concrete PARTY type is its own resource
// (`/demographic/{type}`); there is no generic `/demographic/party` endpoint.
// PARTY_IDENTITY and PARTY_RELATIONSHIP have no endpoints of their own; they
// live inside the PARTY body.
//
// The surface mirrors the EHR versioned-resource leaves (e.g. the composition
// client): package-level functions over a [*transport.Client], a
// [Repository] interface for dependency injection, context.Context as the
// first argument, functional options, typed transport errors, and If-Match /
// ETag optimistic concurrency on writes. Reads decode the bare PARTY body
// polymorphically by its `_type` discriminator via the type registry,
// returning the concrete type behind the [rm.Party] interface, and refuse a
// `_type` naming a class other than the one the call names.
//
// The read-only `versioned_party` family ([GetVersionedParty],
// [GetRevisionHistory], and [GetVersion] / [GetVersionAtTime] /
// [GetVersionByID]) exposes the VERSIONED_PARTY container, its revision
// history, and the ORIGINAL_VERSION<PARTY> envelope decoded into a
// [PartyVersion] (envelope fields + the polymorphically-decoded payload).
//
// The ITEM_TAG calls read and write tags through the Demographic API's tags
// routes, without committing a new PARTY version. [GetTags], [SetTags] and
// [DeleteTag] address one PARTY version or its versioned party; [SetTags]
// replaces the whole list, and an empty list clears it. [ListTags] searches
// the tags of every party, narrowed by [WithTagKey], [WithTagValue] and
// [WithTagTargetPath]. A returned tag is an [openehrclient.StoredItemTag], which names
// the tagged object and its class.
//
// Each write here commits one party. To commit versions of several parties
// as one atomic change, use the contribution client,
// [github.com/cadasto/openehr-sdk-go/openehr/client/demographic/contribution].
//
// Every call travels in canonical JSON unless an option names canonical
// XML: [WithFormat] on [Create] and [Update], [WithGetFormat] on [Get] and
// the versioned_party reads. A canonical XML party is decoded as the class
// the call names, and the party inside an ORIGINAL_VERSION by the
// `xsi:type` of its `data` element. [WithRawBody] hands back what a read
// received. The simplified FLAT and STRUCTURED formats are compositions'
// only.
//
// Maturity: draft. The upstream ITS-REST Demographic API is `x-status:
// DEVELOPMENT` (the development/unstable companion to the EHR API), so this
// package's surface may change between SDK minor versions until upstream
// stabilises.
package demographic
