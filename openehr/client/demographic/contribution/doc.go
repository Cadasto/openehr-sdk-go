// Package contribution is the openEHR REST client for the Demographic API's
// contributions: multi-version atomic commits of PARTY versions ([Commit],
// on POST /demographic/contribution) and reads of a persisted contribution by
// uid ([Get]), the two operations the Demographic API declares.
//
// It mirrors [github.com/cadasto/openehr-sdk-go/openehr/client/ehr/contribution],
// the EHR API's contribution client, and takes from it everything the two
// write paths share: the commit audit ([ehrcontribution.UpdateAudit] and
// [ehrcontribution.AuditType]), the change types ([ehrcontribution.ChangeType]),
// the version options ([ehrcontribution.VersionOption], such as
// [ehrcontribution.WithLifecycleState]), the version wrapper
// ([ehrcontribution.OriginalVersion]) and its marker
// [ehrcontribution.CommitVersion]. The rules of that package's
// [ehrcontribution.Builder] hold here unchanged.
//
// What is this package's own is its class set and its route. [Builder] and
// [Submission.Validate] admit the five PARTY classes the Demographic API
// versions (PERSON, ORGANISATION, GROUP, AGENT and ROLE), each as an original
// version, and nothing else; an imported version is refused, as the
// Demographic API describes no way to commit one.
// [Creation], [Amendment], [Modification] and [Deletion] take the class as a
// type constraint, so a payload of another class does not compile, and a
// [Change] built for an EHR contribution cannot be added to this builder.
// The body is the same Contribution_create shape the EHR API takes, and the
// response is the persisted [github.com/cadasto/openehr-sdk-go/openehr/rm.Contribution],
// whose versions are references to the versions the server assigned.
//
// The server applies the batch atomically: every version commits or none
// does. HTTP errors map to the standard [transport] sentinels, and an
// optimistic-concurrency failure within the batch returns
// [transport.ErrVersionConflict]. This package does not decode a submission
// authored elsewhere; the EHR package's UnmarshalSubmission reads only EHR
// classes.
//
// Maturity: draft. The upstream ITS-REST Demographic API is `x-status:
// DEVELOPMENT` (the development/unstable companion to the EHR API), so this
// package's surface may change between SDK minor versions until upstream
// stabilises.
package contribution
