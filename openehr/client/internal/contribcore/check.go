package contribcore

import (
	"errors"
	"fmt"

	"github.com/cadasto/openehr-sdk-go/openehr/rm"
)

// CheckCommitter reports why c cannot serve as a write-side committer, or
// nil if it can. A nil and a typed-nil pointer count as absent. A concrete
// held by value is refused so the committer carries the shape the decoder
// yields: the type registry always constructs PartyProxy concretes as
// pointers, so a committer built by hand and one read back round-trip
// identically only when both are pointers. The messages name no field path;
// callers prefix their own.
func CheckCommitter(c rm.PartyProxy) error {
	if c == nil || rm.IsTypedNil(c) {
		return errors.New("committer is nil")
	}
	switch c.(type) {
	case *rm.PartyIdentified, *rm.PartyRelated, *rm.PartySelf:
		return nil
	default:
		return fmt.Errorf("committer is a non-pointer %T; PartyProxy concretes must be pointers, matching the shape the decoder yields", c)
	}
}

// ErrNilSubmission is what each leaf's Submission.Validate returns for a nil
// receiver, such as the result of a Build whose error was ignored, rather
// than dereferencing it.
var ErrNilSubmission = errors.New("contribution: nil Submission")

// Validate checks the shape of a submission whose batch audit is committed
// by committer: at least one version, a usable batch committer, and no
// version that is nil or that check refuses. check is the leaf's own: it
// admits the leaf's class set and refuses anything else. Validate reports
// the first failure.
func Validate[V any](committer rm.PartyProxy, versions []V, check func(index int, v V) error) error {
	if len(versions) == 0 {
		return errors.New("Submission.Versions: empty (Contribution_create requires at least one version)")
	}
	if err := CheckCommitter(committer); err != nil {
		return fmt.Errorf("Submission.Audit: %w", err)
	}
	for i, v := range versions {
		if any(v) == nil {
			return fmt.Errorf("Submission.Versions[%d] is nil", i)
		}
		if err := check(i, v); err != nil {
			return err
		}
	}
	return nil
}

// TypedNilVersion reports the version at index, the wrapper v, as a typed
// nil.
func TypedNilVersion(index int, v any) error {
	return fmt.Errorf("Submission.Versions[%d] is a typed-nil %T", index, v)
}

// CheckVersion reports why the write-side version at index cannot be
// committed, or nil: its wrapped version is nil, or the committer of its
// commit audit is unusable.
func CheckVersion(index int, versionIsNil bool, committer rm.PartyProxy) error {
	if versionIsNil {
		return fmt.Errorf("Submission.Versions[%d]: Version is nil", index)
	}
	if err := CheckCommitter(committer); err != nil {
		return fmt.Errorf("Submission.Versions[%d]: commit_audit.%w", index, err)
	}
	return nil
}
