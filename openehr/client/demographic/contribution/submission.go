package contribution

import (
	jsonv2 "encoding/json/v2"
	"fmt"

	ehrcontribution "github.com/cadasto/openehr-sdk-go/openehr/client/ehr/contribution"
	"github.com/cadasto/openehr-sdk-go/openehr/client/internal/contribcore"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/rm/typereg"
)

// Submission is the request body of POST /demographic/contribution, the
// Contribution_create shape: one batch commit audit and the PARTY versions
// to commit, each carrying its payload inline under `data`. It is distinct
// from [rm.Contribution], the persisted shape a response returns, whose
// versions are references to versions the server assigned.
type Submission struct {
	// Audit is the write-side commit audit applied to the whole batch,
	// carried inside the body.
	Audit ehrcontribution.UpdateAudit
	// Versions are the versions to commit. Each element must be an
	// *[ehrcontribution.OriginalVersion][T] for T in {rm.Person,
	// rm.Organisation, rm.Group, rm.Agent, rm.Role}; [Submission.Validate]
	// refuses anything else, an imported version included.
	Versions []ehrcontribution.CommitVersion
}

var (
	_ ehrcontribution.CommitVersion = (*ehrcontribution.OriginalVersion[rm.Person])(nil)
	_ ehrcontribution.CommitVersion = (*ehrcontribution.OriginalVersion[rm.Organisation])(nil)
	_ ehrcontribution.CommitVersion = (*ehrcontribution.OriginalVersion[rm.Group])(nil)
	_ ehrcontribution.CommitVersion = (*ehrcontribution.OriginalVersion[rm.Agent])(nil)
	_ ehrcontribution.CommitVersion = (*ehrcontribution.OriginalVersion[rm.Role])(nil)
)

// Validate enforces the closed class set: each element of Versions must be
// an *[ehrcontribution.OriginalVersion][T] for one of the five PARTY classes,
// so a wrapper of an EHR class is refused. An imported version is refused
// too: the Demographic API describes a committed version as an original one,
// with its payload and lifecycle state on the version itself. Validate also
// refuses an empty Versions, a nil or typed-nil element, a wrapper whose
// Version is nil, and a batch or version audit whose committer is absent or
// held by value, the same refusals as the EHR package's Submission.Validate.
// A nil Submission is an error too, not a panic.
//
// It is an explicit type switch over the wrapper instantiations, with no
// reflection. MarshalJSON calls it; call it earlier to surface the error
// without encoding.
func (s *Submission) Validate() error {
	if s == nil {
		return contribcore.ErrNilSubmission
	}
	return contribcore.Validate(s.Audit.Committer, s.Versions, checkVersion)
}

// checkVersion admits the five original-version wrappers of this leaf's
// class set and refuses anything else: the EHR classes, and an imported
// version, which the pin's UpdateVersion does not describe (REQ-130 § Builder
// contract).
func checkVersion(i int, v ehrcontribution.CommitVersion) error {
	switch w := v.(type) {
	case *ehrcontribution.OriginalVersion[rm.Person]:
		return checkOriginal(i, w)
	case *ehrcontribution.OriginalVersion[rm.Organisation]:
		return checkOriginal(i, w)
	case *ehrcontribution.OriginalVersion[rm.Group]:
		return checkOriginal(i, w)
	case *ehrcontribution.OriginalVersion[rm.Agent]:
		return checkOriginal(i, w)
	case *ehrcontribution.OriginalVersion[rm.Role]:
		return checkOriginal(i, w)
	case *ehrcontribution.ImportedVersion[rm.Person],
		*ehrcontribution.ImportedVersion[rm.Organisation],
		*ehrcontribution.ImportedVersion[rm.Group],
		*ehrcontribution.ImportedVersion[rm.Agent],
		*ehrcontribution.ImportedVersion[rm.Role]:
		return fmt.Errorf("Submission.Versions[%d] is an imported version, %T; a demographic contribution commits original versions only", i, v)
	default:
		// The type alone names the element: calling one of its methods
		// could panic, as on a struct whose embedded CommitVersion is nil
		// (REQ-025).
		return fmt.Errorf("Submission.Versions[%d] is %T; want *OriginalVersion[T] for T in {Person, Organisation, Group, Agent, Role}", i, v)
	}
}

func checkOriginal[T any](i int, v *ehrcontribution.OriginalVersion[T]) error {
	if v == nil {
		return contribcore.TypedNilVersion(i, v)
	}
	return contribcore.CheckVersion(i, v.Version == nil, v.CommitAudit.Committer)
}

// submissionJSON is the wire shape: no `_type` envelope, as the body is a
// request schema and not an RM class, and audit before versions, as the pin
// declares them.
type submissionJSON struct {
	Audit    ehrcontribution.UpdateAudit     `json:"audit"`
	Versions []ehrcontribution.CommitVersion `json:"versions"`
}

// MarshalJSON emits the Contribution_create wire shape after [Submission.Validate]
// passes, encoded as the EHR package's Submission is: with encoding/json/v2
// and the canonical-JSON options the RM types use, whichever package calls
// it.
func (s *Submission) MarshalJSON() ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return jsonv2.Marshal(&submissionJSON{Audit: s.Audit, Versions: s.Versions}, typereg.EncodeOptions())
}
