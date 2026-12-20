package contribution

import (
	jsonv2 "encoding/json/v2"
	"fmt"

	"github.com/cadasto/openehr-sdk-go/openehr/client/internal/contribcore"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/rm/typereg"
)

// Submission is the request-side payload for POST /ehr/{ehr_id}/contribution,
// the ITS-REST `Contribution_create` schema. It is distinct from
// [rm.Contribution] (the persisted/response shape) because each versions[]
// element carries the resource payload inline under `data`, not a stub
// [rm.ObjectRef]. A version may carry no `data`; the builder produces one
// only for a deletion given no payload (see [Deletion]).
//
// At submission time the OBJECT_REFs in the persisted shape would point
// at versions that do not yet exist, so a conformant CDR rejects
// the persisted shape on the write path. The same request/response split
// applies to `composition.Save / Update`, whose response is a bare
// COMPOSITION.
type Submission struct {
	// Audit is the write-side commit-audit applied to the whole batch
	// (SPECITS-95 / ITS-REST PR 131). It is carried inside the body;
	// there is no separate `openehr-audit-details` header on this
	// endpoint. Uses [UpdateAudit] (not [rm.AuditDetails]) so that
	// server-assigned time_committed is never emitted; _type defaults to
	// "AUDIT_DETAILS" (see [UpdateAudit.Type]). Some servers, EHRbase among
	// them, also need a non-empty system id; see [UpdateAudit.SystemID].
	Audit UpdateAudit
	// Versions is the closed type-set of inline-data versions to commit; a
	// version may carry no data (see [Deletion]).
	// Each element must be an *[OriginalVersion][T] or *[ImportedVersion][T]
	// for T in {rm.Composition, rm.EHRStatus, rm.Folder, rm.EHRAccess}.
	// Construct elements with [WrapOriginalVersion] / [WrapImportedVersion].
	// Validate enforces this via an explicit type-switch over the 8 concrete
	// generic instantiations (no reflection); it also rejects an
	// empty slice, a nil or typed-nil element, a nil wrapped Version, and a
	// commit_audit whose Committer is absent or held by value.
	Versions []CommitVersion
}

// CommitVersion is the marker interface for Submission.Versions[i].
// Closed type-set: *[OriginalVersion][T] and *[ImportedVersion][T] for the
// four versionable T's, or, in a submission of the demographic contribution
// package, for the five PARTY classes. Other types satisfying this method set
// (json.MarshalerTo + BMMName() string) are refused by Submission.Validate,
// which names them by their Go type.
//
// The write-side wrappers marshal through the encoding/json/v2 streaming
// pair, so the constraint is [jsonv2.MarshalerTo], not the v1
// json.Marshaler. All eight instantiations are checked against it at
// compile time.
type CommitVersion interface {
	jsonv2.MarshalerTo
	BMMName() string
}

var (
	_ CommitVersion = (*OriginalVersion[rm.Composition])(nil)
	_ CommitVersion = (*OriginalVersion[rm.EHRStatus])(nil)
	_ CommitVersion = (*OriginalVersion[rm.Folder])(nil)
	_ CommitVersion = (*OriginalVersion[rm.EHRAccess])(nil)
	_ CommitVersion = (*ImportedVersion[rm.Composition])(nil)
	_ CommitVersion = (*ImportedVersion[rm.EHRStatus])(nil)
	_ CommitVersion = (*ImportedVersion[rm.Folder])(nil)
	_ CommitVersion = (*ImportedVersion[rm.EHRAccess])(nil)
)

// Validate enforces the documented closed type-set: each
// Submission.Versions[i] must be an *[OriginalVersion][T] or
// *[ImportedVersion][T] for T ∈ {rm.Composition, rm.EHRStatus,
// rm.Folder, rm.EHRAccess}, the four versionable types in the
// ITS-REST `Contribution_create` schema. A non-empty Versions slice is
// also required (ITS-REST rejects an empty contribution), and a nil or
// typed-nil element is rejected outright. Submission.Audit and each
// version commit_audit must carry a populated Committer: bare-nil and
// typed-nil PartyProxy count as absent, and a concrete held by value is
// rejected because it cannot emit its `_type` discriminator. A wrapped
// version whose Version is nil is likewise rejected: the empty wrapper
// and empty UpdateAudit [WrapOriginalVersion] / [WrapImportedVersion]
// produce for nil caller input surface here as errors rather than as
// panics, and so does a nil Submission. An *[ImportedVersion][T] whose
// item carries a payload must carry one of class T: a T, a *T, or a JSON
// object whose `_type` names T's class, as JSON text or as the map a generic
// decode yields.
//
// Implemented as an explicit type-switch over the 8 concrete generic
// instantiations, with no reflection. Other types satisfying
// the CommitVersion method set are rejected with an error naming their Go
// type, without calling their methods. Called automatically by
// MarshalJSON; callers may invoke it earlier to surface the error
// without paying for marshalling.
func (s *Submission) Validate() error {
	if s == nil {
		return contribcore.ErrNilSubmission
	}
	return contribcore.Validate(s.Audit.Committer, s.Versions, checkVersion)
}

// checkVersion admits the eight wrapper instantiations of this leaf's class
// set and checks each through writeSideVersion; anything else is refused.
func checkVersion(i int, v CommitVersion) error {
	switch v.(type) {
	case *OriginalVersion[rm.Composition],
		*OriginalVersion[rm.EHRStatus],
		*OriginalVersion[rm.Folder],
		*OriginalVersion[rm.EHRAccess],
		*ImportedVersion[rm.Composition],
		*ImportedVersion[rm.EHRStatus],
		*ImportedVersion[rm.Folder],
		*ImportedVersion[rm.EHRAccess]:
		// The assertion cannot fail: every type in this case list is a
		// wrapper, and both wrappers implement writeSideVersion.
		return v.(writeSideVersion).validateWrite(i)
	default:
		// The type alone names the element: calling one of its methods
		// could panic, as on a struct whose embedded CommitVersion is nil
		// (REQ-025).
		return fmt.Errorf("Submission.Versions[%d] is %T; want *OriginalVersion[T] or *ImportedVersion[T] for T in {Composition, EHRStatus, Folder, EHRAccess}", i, v)
	}
}

// writeSideVersion is the unexported inspection seam Validate uses to
// reject a typed-nil wrapper, a nil wrapped Version, or a commit_audit
// without a usable Committer, without duplicating the 8-way type switch
// above.
type writeSideVersion interface {
	validateWrite(index int) error
}

func (v *OriginalVersion[T]) validateWrite(index int) error {
	if v == nil {
		return contribcore.TypedNilVersion(index, v)
	}
	return contribcore.CheckVersion(index, v.Version == nil, v.CommitAudit.Committer)
}

func (v *ImportedVersion[T]) validateWrite(index int) error {
	if v == nil {
		return contribcore.TypedNilVersion(index, v)
	}
	if err := contribcore.CheckVersion(index, v.Version == nil, v.CommitAudit.Committer); err != nil {
		return err
	}
	return contribcore.CheckImportedData[T](index, v.Version.Item.Data)
}

// submissionJSON is the on-the-wire shape — no `_type` envelope because
// `Contribution_create` is a request schema, not an RM class. Field order
// mirrors the OpenAPI definition (audit before versions); per-version
// `_type` discrimination is emitted by each element's own MarshalJSONTo.
type submissionJSON struct {
	Audit    UpdateAudit     `json:"audit"`
	Versions []CommitVersion `json:"versions"`
}

// MarshalJSON emits the canonical `Contribution_create` wire shape. The
// closed type-set is enforced before encoding via Validate.
//
// The body is encoded with encoding/json/v2 and the canonical-JSON
// options the RM types use, whichever package calls MarshalJSON, so a
// polymorphic RM slot in a version's data that holds a typed-nil pointer
// is left out, as canjson.Marshal leaves it out, never written as `null`.
// Called directly or through canjson.Marshal, it writes `<`, `>` and `&`
// literally; encoding/json.Marshal escapes them in what it returns.
func (s *Submission) MarshalJSON() ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return jsonv2.Marshal(&submissionJSON{Audit: s.Audit, Versions: s.Versions}, typereg.EncodeOptions())
}
