package contribution

import (
	"errors"
	"fmt"

	ehrcontribution "github.com/cadasto/openehr-sdk-go/openehr/client/ehr/contribution"
	"github.com/cadasto/openehr-sdk-go/openehr/client/internal/contribcore"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
)

// Versionable is the closed set of PARTY classes a demographic contribution
// may commit: the five the Demographic API's contribution schema admits. It
// constrains [Creation], [Amendment], [Modification] and [Deletion], so the
// compiler enforces the set at the call site, with no reflection.
type Versionable interface {
	rm.Person | rm.Organisation | rm.Group | rm.Agent | rm.Role
}

// Change is one accumulated PARTY version-to-commit, produced by [Creation],
// [Amendment], [Modification] or [Deletion] and handed to [Builder.Add]. It
// is inert: the write-side version is assembled at [Builder.Build], once the
// batch audit it inherits from is known. A Change that could not be formed
// carries its error to Build rather than panicking at the call that made it.
//
// It is distinct from the EHR package's Change, so a change built for an EHR
// contribution cannot be added to this builder.
type Change struct {
	core contribcore.Change[ehrcontribution.UpdateAudit, ehrcontribution.CommitVersion]
}

// Creation accumulates a first version of data, with change type `creation`
// (249). A creation carries no `preceding_version_uid`.
func Creation[T Versionable](data *T, opts ...ehrcontribution.VersionOption) Change {
	return newChange(ehrcontribution.ChangeTypeCreation, "", data, opts)
}

// Amendment accumulates an amendment of the version at precedingUID, with
// change type `amendment` (250).
func Amendment[T Versionable](precedingUID string, data *T, opts ...ehrcontribution.VersionOption) Change {
	return newChange(ehrcontribution.ChangeTypeAmendment, precedingUID, data, opts)
}

// Modification accumulates a modification of the version at precedingUID,
// with change type `modification` (251).
func Modification[T Versionable](precedingUID string, data *T, opts ...ehrcontribution.VersionOption) Change {
	return newChange(ehrcontribution.ChangeTypeModification, precedingUID, data, opts)
}

// Deletion accumulates a logical deletion of the version at precedingUID,
// with change type `deleted` (523) and, by default, lifecycle state `deleted`
// (523); pass [ehrcontribution.WithLifecycleState] to name another.
//
// data may be nil: a deletion given no payload builds a version with no
// `data` member at all, as the openEHR Reference Model describes a deletion,
// and one given a payload sends it inline. A nil payload carries no type, so
// name it: Deletion[rm.Person](uid, nil). The schema the SDK follows lists
// `data` as required on every version, so a server that enforces it refuses
// a deletion without a payload; pass the payload to such a server.
func Deletion[T Versionable](precedingUID string, data *T, opts ...ehrcontribution.VersionOption) Change {
	return newChange(ehrcontribution.ChangeTypeDeleted, precedingUID, data, opts)
}

// newChange hands the change to the contribution core, which the EHR leaf
// shares, with this leaf's wrapper: the core checks the payload, the
// preceding uid and the lifecycle state, and assembles the ORIGINAL_VERSION
// (REQ-130).
func newChange[T Versionable](ct ehrcontribution.ChangeType, precedingUID string, data *T, opts []ehrcontribution.VersionOption) Change {
	return Change{core: contribcore.NewChange(ct, precedingUID, data, opts,
		func(ov *rm.OriginalVersion[T], cfg contribcore.VersionConfig, batch ehrcontribution.UpdateAudit) ehrcontribution.CommitVersion {
			return &ehrcontribution.OriginalVersion[T]{Version: ov, CommitAudit: versionAudit(cfg, batch, ct)}
		})}
}

// versionAudit resolves a version's commit_audit: the operation's change
// type, over the batch audit's committer / system id / description / _type,
// with any per-version override applied.
func versionAudit(cfg contribcore.VersionConfig, batch ehrcontribution.UpdateAudit, ct ehrcontribution.ChangeType) ehrcontribution.UpdateAudit {
	f := cfg.Resolve(contribcore.AuditFields{
		Committer:   batch.Committer,
		Description: batch.Description,
		SystemID:    batch.SystemID,
	})
	return ehrcontribution.UpdateAudit{
		ChangeType:  ct.CodedText(),
		Committer:   f.Committer,
		Description: f.Description,
		SystemID:    f.SystemID,
		Type:        batch.Type,
	}
}

// Builder assembles a [Submission] from PARTY payloads, without hand-wiring
// version wrappers, change-type codes or write-side audit fields. Construct
// with [NewBuilder], accumulate with [Builder.Add], finalise with
// [Builder.Build]. Its contract is the EHR package's Builder's, over the five
// PARTY classes.
//
// Every method returns the same Builder so calls chain; errors are
// accumulated and surfaced from Build. A Builder is not safe for concurrent
// use; build one per goroutine.
type Builder struct {
	audit   ehrcontribution.UpdateAudit
	changes []contribcore.Change[ehrcontribution.UpdateAudit, ehrcontribution.CommitVersion]
	errs    []error
}

// NewBuilder returns an empty Builder. The batch audit's `change_type` and
// `committer` are required and have no default; set them with
// [Builder.WithChangeType] and [Builder.WithCommitter] (or supply a whole
// audit with [Builder.WithAudit]) before calling Build.
func NewBuilder() *Builder { return &Builder{} }

// WithAudit replaces the batch commit audit wholesale. Later WithCommitter /
// WithSystemID / WithDescription / WithChangeType calls refine it. Build
// checks its `change_type` exactly as [Builder.WithChangeType] does, so a
// code outside the openEHR audit change type group, a foreign terminology id
// or a hand-typed rubric supplied here is refused there.
func (b *Builder) WithAudit(a ehrcontribution.UpdateAudit) *Builder {
	if b == nil {
		return b
	}
	b.audit = a
	return b
}

// WithChangeType sets the batch audit's change type. It describes the
// contribution as a whole and is never derived from the accumulated
// versions. Any member of the openEHR audit change type group is accepted,
// rendered with the group's rubric; a code outside the group is refused, and
// the refusal surfaces from [Builder.Build].
func (b *Builder) WithChangeType(ct ehrcontribution.ChangeType) *Builder {
	if b == nil {
		return b
	}
	if !ct.IsValid() {
		b.errs = append(b.errs, fmt.Errorf("contribution.Builder: %q is not an openEHR audit-change-type code", string(ct)))
		return b
	}
	b.audit.ChangeType = ct.CodedText()
	return b
}

// WithCommitter sets the batch committer, inherited by every version that
// does not override it. The concrete PartyProxy must be a pointer so its
// `_type` discriminator is emitted.
func (b *Builder) WithCommitter(p rm.PartyProxy) *Builder {
	if b == nil {
		return b
	}
	b.audit.Committer = p
	return b
}

// WithCommitterName sets the batch committer to a PARTY_IDENTIFIED bearing
// only name. Use [Builder.WithCommitter] when the committer needs an external
// reference or identifiers.
func (b *Builder) WithCommitterName(name string) *Builder {
	if b == nil {
		return b
	}
	return b.WithCommitter(&rm.PartyIdentified{Name: &name})
}

// WithDescription sets the batch audit's reason-for-committal text.
func (b *Builder) WithDescription(text string) *Builder {
	if b == nil {
		return b
	}
	b.audit.Description = &rm.DVText{Value: text}
	return b
}

// WithSystemID sets the batch audit's logical system id, copied into every
// version that does not override it. Some servers refuse a commit without
// one; [ehrcontribution.UpdateAudit] says which value to use.
func (b *Builder) WithSystemID(id string) *Builder {
	if b == nil {
		return b
	}
	b.audit.SystemID = id
	return b
}

// WithAuditType selects the `_type` emitted on the batch audit and on every
// version audit that inherits it; see [ehrcontribution.AuditType].
func (b *Builder) WithAuditType(t ehrcontribution.AuditType) *Builder {
	if b == nil {
		return b
	}
	b.audit.Type = t
	return b
}

// Add accumulates changes in order. A malformed Change, such as a creation
// given no payload or an amendment given no preceding uid, is kept and
// reported by Build, so a chain never loses an error.
func (b *Builder) Add(changes ...Change) *Builder {
	if b == nil {
		return b
	}
	for _, ch := range changes {
		b.changes = append(b.changes, ch.core)
	}
	return b
}

// Build assembles the accumulated changes into a [Submission] that passes
// [Submission.Validate], or returns every accumulated error joined and no
// submission. It is idempotent: the returned submission is freshly
// allocated, so a second Build, or any later mutation of the Builder, leaves
// an earlier result untouched.
func (b *Builder) Build() (*Submission, error) {
	if b == nil {
		return nil, errors.New("contribution: nil Builder")
	}
	versions, err := contribcore.Build(b.errs, b.changes, b.audit, b.audit.ChangeType, b.audit.Committer)
	if err != nil {
		return nil, err
	}
	sub := &Submission{Audit: b.audit, Versions: versions}
	if err := sub.Validate(); err != nil {
		return nil, fmt.Errorf("contribution.Builder: %w", err)
	}
	return sub, nil
}
