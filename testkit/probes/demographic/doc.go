// Package demographicprobes hosts the openEHR conformance probes for the
// Demographic REST clients (openehr/client/demographic and its contribution
// client, openehr/client/demographic/contribution). Probes are plain
// functions returning (Result, error) so they can run in Sandbox mode (a
// fake server) today and Cassette / Live modes later.
//
// PROBE-073 asserts the PARTY polymorphic round-trip: a create → get →
// get-version cycle for each concrete PARTY type decodes the wire `_type`
// discriminator back into the same concrete Go type, across both the
// typed-resource body and the ORIGINAL_VERSION<PARTY> envelope. Any
// conformant SDK and CDR pair must preserve the concrete type across the
// round-trip.
//
// PROBE-113 asserts the demographic contribution routes: a batch the
// contribution builder assembles over the five PARTY classes is committed in
// one POST /demographic/contribution with each payload inline and each
// version's write-side metadata as its operation requires, and the read
// issues one GET /demographic/contribution/{contribution_uid} and decodes the
// persisted CONTRIBUTION with the version references served.
package demographicprobes

import "github.com/cadasto/openehr-sdk-go/testkit/probe"

// Result is the shared probe outcome, an alias of [probe.Result].
type Result = probe.Result
