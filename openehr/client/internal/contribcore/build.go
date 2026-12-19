package contribcore

import (
	"errors"
	"fmt"
	"slices"

	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/terminology"
)

// Build assembles changes over the batch audit and reports every error in
// one pass, joined, with no versions:
//
//   - errs, the builder's own accumulated errors, which Build copies and
//     never appends to;
//   - an empty batch;
//   - a batch change type outside the openEHR audit change type group, coded
//     in another terminology, or carrying another rubric than the group's;
//   - a missing or unusable batch committer;
//   - each change's own error, and a zero Change, prefixed with its index.
//
// changeType and committer are the batch audit's. The returned versions are
// freshly allocated on every call, so a later Build or a change to the
// builder leaves them untouched.
func Build[A, V any](errs []error, changes []Change[A, V], batch A, changeType rm.DVCodedText, committer rm.PartyProxy) ([]V, error) {
	// Clone rather than append onto errs: appending into its spare capacity
	// would write through the builder's backing array, so a second Build
	// would be scribbling over the first one's working slice.
	all := slices.Clone(errs)
	if len(changes) == 0 {
		all = append(all, errors.New("contribution.Builder: no versions added (Contribution_create requires at least one)"))
	}
	// change_type and committer are both required on the pin's write-side
	// audit DTO, and both are checked here so one Build reports both. The
	// change type is the builder's own gate — an audit that reached
	// Validate with an empty or non-group code would ship a body the pin
	// rejects — and the committer is checked eagerly rather than left to
	// Validate, which runs only after this error set is empty and would
	// therefore defer a missing committer to a second Build.
	if err := validateBatchChangeType(changeType); err != nil {
		all = append(all, fmt.Errorf("contribution.Builder: %w", err))
	}
	if err := CheckCommitter(committer); err != nil {
		all = append(all, fmt.Errorf("contribution.Builder: batch audit %w — set it with WithCommitter or WithCommitterName", err))
	}
	versions := make([]V, 0, len(changes))
	for i, ch := range changes {
		switch {
		case ch.err != nil:
			all = append(all, fmt.Errorf("change %d: %w", i, ch.err))
		case ch.build == nil:
			all = append(all, fmt.Errorf("change %d: zero Change — construct it with Creation/Amendment/Modification/Deletion", i))
		default:
			versions = append(versions, ch.build(batch))
		}
	}
	if len(all) > 0 {
		return nil, errors.Join(all...)
	}
	return versions, nil
}

// validateBatchChangeType gates the batch audit's change_type at Build time,
// so a wholesale WithAudit cannot slip a code past the bar WithChangeType
// enforces. The openEHR AUDIT_DETAILS.Change_type_valid invariant admits
// only members of the *audit change type* group under the `openehr`
// terminology, so a code outside it — by whatever path it arrived — is
// refused here rather than shipped as an RM-invalid audit, and a member must
// carry the group's own rubric (REQ-034; wire.md § REQ-130). A caller who
// genuinely needs an off-spec audit hand-wires a Submission directly.
func validateBatchChangeType(ct rm.DVCodedText) error {
	code := ct.DefiningCode.CodeString
	if code == "" {
		return errors.New("batch audit change_type is required — set it with WithChangeType")
	}
	if id := ct.DefiningCode.TerminologyID.Value; id != terminology.ID {
		return fmt.Errorf("batch audit change_type %q is coded in terminology %q, not %q", code, id, terminology.ID)
	}
	rubric, ok := terminology.AuditChangeType.Rubric(code)
	if !ok {
		return fmt.Errorf("batch audit change_type %q is not a member of the openEHR audit-change-type group", code)
	}
	if ct.Value != rubric {
		return fmt.Errorf("batch audit change_type %q must carry its pinned rubric %q, not %q", code, rubric, ct.Value)
	}
	return nil
}
