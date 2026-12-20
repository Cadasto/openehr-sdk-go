package contribution

import (
	"errors"
	"fmt"

	openehrclient "github.com/cadasto/openehr-sdk-go/openehr/client"
	"github.com/cadasto/openehr-sdk-go/openehr/client/internal/contribcore"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/terminology"
)

// ChangeType is an openEHR *audit change type* terminology code, carried as
// the `commit_audit.change_type` of a contributed version. The value set is
// the openEHR *audit change type* group of the openEHR terminology bundled
// with the SDK, and the constants below name every member. `523` is the
// deletion code, while `253` is *unknown*, a member in its own right.
// [Creation] carries 249, [Amendment] 250, [Modification] 251 and
// [Deletion] 523.
//
// [Builder.WithChangeType] refuses a code outside the group, and
// [Builder.Build] checks a wholesale [Builder.WithAudit] against the same
// three conditions (group membership, the `openehr` terminology id, and the
// group's own rubric), so no path ships a change type the openEHR
// AUDIT_DETAILS.Change_type_valid invariant would reject.
type ChangeType string

const (
	// ChangeTypeCreation is code 249 ("creation"): a first version.
	ChangeTypeCreation ChangeType = "249"
	// ChangeTypeAmendment is code 250 ("amendment").
	ChangeTypeAmendment ChangeType = "250"
	// ChangeTypeModification is code 251 ("modification").
	ChangeTypeModification ChangeType = "251"
	// ChangeTypeSynthesis is code 252 ("synthesis").
	ChangeTypeSynthesis ChangeType = "252"
	// ChangeTypeDeleted is code 523 ("deleted"). Note 523, not 253.
	ChangeTypeDeleted ChangeType = "523"
	// ChangeTypeAttestation is code 666 ("attestation").
	ChangeTypeAttestation ChangeType = "666"
	// ChangeTypeRestoration is code 816 ("restoration").
	ChangeTypeRestoration ChangeType = "816"
	// ChangeTypeFormatConversion is code 817 ("format conversion").
	ChangeTypeFormatConversion ChangeType = "817"
	// ChangeTypeUnknown is code 253 ("unknown"), a member of the group,
	// recording that the kind of change is not known. It is not a deletion:
	// that is [ChangeTypeDeleted] (523).
	ChangeTypeUnknown ChangeType = "253"
)

// IsValid reports whether c is a member of the openEHR *audit change type*
// group in the bundled terminology.
func (c ChangeType) IsValid() bool {
	return terminology.AuditChangeType.Has(string(c))
}

// Rubric returns the English rubric for c from the bundled terminology
// ("amendment" for 250), and false when c is not a member of the group.
func (c ChangeType) Rubric() (string, bool) {
	return terminology.AuditChangeType.Rubric(string(c))
}

// CodedText renders c as the DV_CODED_TEXT the write-side audit carries
// (nested `defining_code`, terminology `openehr`), the shape ITS-REST
// PR 131 requires in place of the withdrawn flat TERMINOLOGY_CODE. Both
// halves reach the wire: a CDR reads the code, a human reads the rubric. A code outside the group has no rubric and yields the zero value;
// check [ChangeType.IsValid] first when the code came from outside the SDK.
func (c ChangeType) CodedText() rm.DVCodedText {
	term, ok := c.Rubric()
	if !ok {
		return rm.DVCodedText{}
	}
	return contribcore.CodedText(term, string(c))
}

// Versionable is the closed set of RM types a CONTRIBUTION may commit:
// the four the ITS-REST `Contribution_create` schema admits. It constrains
// [Creation], [Amendment], [Modification], and [Deletion] so the type-set
// is enforced by the compiler at the call site, with no reflection.
type Versionable interface {
	rm.Composition | rm.EHRStatus | rm.Folder | rm.EHRAccess
}

// Change is one accumulated version-to-commit, produced by [Creation],
// [Amendment], [Modification], or [Deletion] and handed to
// [Builder.Add]. It is inert: the write-side version is assembled at
// [Builder.Build], once the batch audit it inherits from is known. A
// Change that could not be formed carries its error to Build rather than
// panicking at the call that made it, because a fluent chain has
// nowhere to return one.
type Change struct {
	core contribcore.Change[UpdateAudit, CommitVersion]
}

// VersionOption refines one [Change]. Options that name a field of the
// commit audit override what the version would otherwise inherit from the
// batch audit.
type VersionOption func(*contribcore.VersionConfig)

// WithLifecycleState sets this version's `lifecycle_state`, replacing the
// default: `complete` (532) for a [Creation], [Amendment] or [Modification],
// and `deleted` (523) for a [Deletion]. It is carried in the version body, not
// the `openehr-version` header: the header is per-request and cannot express a
// distinct state for each version of a multi-version contribution.
func WithLifecycleState(s openehrclient.LifecycleState) VersionOption {
	return func(c *contribcore.VersionConfig) { c.Lifecycle = s }
}

// WithVersionUID sets this version's `uid`. The server assigns one at
// commit, so an unset uid is omitted from the body rather than sent empty;
// supply one only when the target deployment expects it.
func WithVersionUID(uid string) VersionOption {
	return func(c *contribcore.VersionConfig) { c.UID = uid }
}

// WithVersionCommitter overrides the batch committer for this version. A nil
// p, or one the batch committer would be refused for, makes Build fail
// rather than fall back to the batch committer.
func WithVersionCommitter(p rm.PartyProxy) VersionOption {
	return func(c *contribcore.VersionConfig) {
		c.Committer = p
		c.HasCommitter = true
	}
}

// WithVersionDescription overrides the batch audit description for this
// version.
func WithVersionDescription(text string) VersionOption {
	return func(c *contribcore.VersionConfig) { c.Description = &rm.DVText{Value: text} }
}

// WithVersionSystemID overrides the batch system id for this version.
func WithVersionSystemID(id string) VersionOption {
	return func(c *contribcore.VersionConfig) {
		c.SystemID = id
		c.HasSystemID = true
	}
}

// Creation accumulates a first version of data, with change type
// `creation` (249). A creation carries no `preceding_version_uid`: the version it
// would follow does not exist yet.
func Creation[T Versionable](data *T, opts ...VersionOption) Change {
	return newChange(ChangeTypeCreation, "", data, opts...)
}

// Amendment accumulates an amendment of the version at precedingUID, with
// change type `amendment` (250).
func Amendment[T Versionable](precedingUID string, data *T, opts ...VersionOption) Change {
	return newChange(ChangeTypeAmendment, precedingUID, data, opts...)
}

// Modification accumulates a modification of the version at precedingUID,
// with change type `modification` (251).
func Modification[T Versionable](precedingUID string, data *T, opts ...VersionOption) Change {
	return newChange(ChangeTypeModification, precedingUID, data, opts...)
}

// Deletion accumulates a logical deletion of the version at precedingUID,
// with change type `deleted` (523) and, by default, lifecycle state `deleted`
// (523); pass [WithLifecycleState] to name another.
//
// data may be nil. The openEHR Reference Model describes a deletion as a new
// version whose data is Void, so a deletion given no payload builds a version
// with no `data` member at all. A deletion given a payload sends it inline
// under `data`, for a server that asks for the content being deleted. A nil
// payload carries no type, so name it: Deletion[rm.Composition](uid, nil).
// Every other operation refuses a nil payload when the batch is built.
//
// The ITS-REST schema this SDK follows lists `data` as required on every
// version, so a server that enforces that schema refuses a deletion without
// a payload; pass the payload to such a server.
func Deletion[T Versionable](precedingUID string, data *T, opts ...VersionOption) Change {
	return newChange(ChangeTypeDeleted, precedingUID, data, opts...)
}

// newChange captures the caller's payload and options in a closure that
// assembles the write-side version once Build resolves the batch audit.
// T is instantiated at the call site, so the type-set is a compile-time
// fact. The public constructors stay package-level functions returning
// an inert [Change] that a non-generic [Builder.Add] accumulates
// (REQ-130; idiom.md § API conventions). Go 1.27 allows generic methods;
// four generic Add* methods would still be a worse fluent surface than four
// constructors plus Add.
//
// The checks and the assembly are the contribution core's, which the
// demographic contribution leaf shares; this leaf supplies its wrapper and
// its commit audit.
func newChange[T Versionable](ct ChangeType, precedingUID string, data *T, opts ...VersionOption) Change {
	return Change{core: contribcore.NewChange(ct, precedingUID, data, opts,
		func(ov *rm.OriginalVersion[T], cfg contribcore.VersionConfig, batch UpdateAudit) CommitVersion {
			return &OriginalVersion[T]{Version: ov, CommitAudit: versionAudit(cfg, batch, ct)}
		})}
}

// versionAudit resolves a version's commit_audit: the operation's change
// type, over the batch audit's committer / system id / description / _type,
// with any per-version override applied.
func versionAudit(cfg contribcore.VersionConfig, batch UpdateAudit, ct ChangeType) UpdateAudit {
	f := cfg.Resolve(contribcore.AuditFields{
		Committer:   batch.Committer,
		Description: batch.Description,
		SystemID:    batch.SystemID,
	})
	return UpdateAudit{
		ChangeType:  ct.CodedText(),
		Committer:   f.Committer,
		Description: f.Description,
		SystemID:    f.SystemID,
		Type:        batch.Type,
	}
}

// Builder assembles a [Submission] (the ITS-REST `Contribution_create`
// body) from caller payloads, without hand-wiring version wrappers,
// change-type codes, or write-side audit fields. Construct with
// [NewBuilder], accumulate with [Builder.Add], finalise with
// [Builder.Build].
//
// Every method returns the same Builder so calls chain; errors are
// accumulated and surfaced from Build, mirroring the composition builder.
// A Builder is not safe for concurrent use; build one per
// goroutine.
type Builder struct {
	audit   UpdateAudit
	changes []contribcore.Change[UpdateAudit, CommitVersion]
	errs    []error
}

// NewBuilder returns an empty Builder. The batch audit's `change_type` and
// `committer` are required by ITS-REST and have no default; set them via
// [Builder.WithChangeType] and [Builder.WithCommitter] (or supply a whole
// audit with [Builder.WithAudit]) before calling Build.
func NewBuilder() *Builder { return &Builder{} }

// WithAudit replaces the batch commit audit wholesale. Later WithCommitter
// / WithSystemID / WithDescription / WithChangeType calls refine it.
//
// It is not a bypass: [Builder.Build] checks the audit's `change_type` for
// membership of the openEHR *audit change type* group and for the group's
// rubric exactly as [Builder.WithChangeType] does, so a code outside the
// group, a foreign terminology id, or a hand-typed rubric supplied here is
// refused at Build. A caller who needs an off-spec audit hand-wires
// a [Submission].
func (b *Builder) WithAudit(a UpdateAudit) *Builder {
	if b == nil {
		return b
	}
	b.audit = a
	return b
}

// WithChangeType sets the batch audit's change type. It describes the
// contribution as a whole and is never derived from the accumulated
// versions, because a batch's audit change type can legitimately match
// none of its versions. Any member of the openEHR
// *audit change type* group is accepted, rendered with the group's rubric;
// a code outside the group is refused, and the refusal surfaces from
// [Builder.Build] like every other accumulated error.
func (b *Builder) WithChangeType(ct ChangeType) *Builder {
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
// only name, the common case. Use [Builder.WithCommitter] when the
// committer needs an external reference or identifiers.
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
// version that does not override it. Some servers, EHRbase among them, refuse
// a commit without one; [UpdateAudit.SystemID] says which value to use.
func (b *Builder) WithSystemID(id string) *Builder {
	if b == nil {
		return b
	}
	b.audit.SystemID = id
	return b
}

// WithAuditType selects the `_type` emitted on the batch audit and on every
// version audit that inherits it; see [AuditType].
func (b *Builder) WithAuditType(t AuditType) *Builder {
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
// allocated, so a second Build, or any later mutation of the Builder,
// leaves an earlier result untouched.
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
