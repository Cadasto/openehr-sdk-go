package contribcore

import (
	"fmt"

	openehrclient "github.com/cadasto/openehr-sdk-go/openehr/client"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/terminology"
)

// The two audit change type codes a change's checks depend on. The leaves'
// ChangeType constants name the same codes.
const (
	// codeCreation is a creation (249): the one operation with no preceding
	// version.
	codeCreation = "249"
	// codeDeleted is a deletion (523): the one operation that may carry no
	// payload, and whose lifecycle state defaults to deleted.
	codeDeleted = "523"
)

// VersionConfig is the option state of one change, which a leaf's version
// options set.
type VersionConfig struct {
	// Lifecycle is the version's lifecycle state.
	Lifecycle openehrclient.LifecycleState
	// UID is the version's uid; an empty one is left out of the body.
	UID string
	// Committer replaces the batch committer when HasCommitter is set.
	Committer rm.PartyProxy
	// HasCommitter reports that Committer was set, a nil one included, so
	// that a nil override is refused rather than read as no override.
	HasCommitter bool
	// Description, when not nil, replaces the batch description.
	Description rm.DVTextLike
	// SystemID replaces the batch system id when HasSystemID is set.
	SystemID string
	// HasSystemID reports that SystemID was set, an empty one included.
	HasSystemID bool
}

// AuditFields are the members of a version's commit audit that the version
// inherits from the batch audit and may override.
type AuditFields struct {
	Committer   rm.PartyProxy
	Description rm.DVTextLike
	SystemID    string
}

// Resolve returns batch with this version's own committer, description and
// system id in place of the batch's, where the version sets them.
func (c VersionConfig) Resolve(batch AuditFields) AuditFields {
	if c.HasCommitter {
		batch.Committer = c.Committer
	}
	if c.Description != nil {
		batch.Description = c.Description
	}
	if c.HasSystemID {
		batch.SystemID = c.SystemID
	}
	return batch
}

// Change is one accumulated version-to-commit: a closure that assembles the
// write-side version V once the batch audit A is known, or the error that
// kept the change from being formed. The zero Change holds neither, and
// [Build] reports it.
type Change[A, V any] struct {
	build func(batch A) V
	err   error
}

// NewChange checks one change and captures it for [Build].
//
// ct is the operation's audit change type code, precedingUID the version it
// follows, data its payload, and opts the caller's version options, of which
// a nil one is skipped. wrap turns the assembled ORIGINAL_VERSION into the
// leaf's write-side version, given the resolved options and the batch audit.
//
// A nil payload is refused unless the change is a deletion (523), and an
// empty preceding uid unless it is a creation (249). The lifecycle state
// defaults to complete, or to deleted for a deletion, before the options
// run, and must then be a member of the openEHR version lifecycle state
// group. A committer the options set must be usable, as [CheckCommitter]
// judges it. A refusal is not returned here: the Change carries it to Build,
// because a fluent chain has nowhere to return it.
func NewChange[T any, CT ~string, O ~func(*VersionConfig), A, V any](
	ct CT, precedingUID string, data *T, opts []O,
	wrap func(ov *rm.OriginalVersion[T], cfg VersionConfig, batch A) V,
) Change[A, V] {
	// A nil payload is refused for every change type except a deletion, whose
	// version carries Void data (REQ-130 § Deletion). That exemption sits on
	// the payload guard only: a deletion with no payload still needs its
	// preceding uid and a valid lifecycle state, so the checks below run for
	// it unchanged.
	code := string(ct)
	if data == nil && code != codeDeleted {
		return Change[A, V]{err: fmt.Errorf("contribution: %s change has nil data", label(code))}
	}
	if code != codeCreation && precedingUID == "" {
		return Change[A, V]{err: fmt.Errorf("contribution: %s change needs a preceding version uid", label(code))}
	}
	// The default is `complete` for every operation but a deletion, whose
	// default is `deleted`. It is chosen before the options run so that
	// WithLifecycleState replaces it on every operation (REQ-130 § Lifecycle
	// state). No other lifecycle state is derived from the change type.
	cfg := VersionConfig{Lifecycle: openehrclient.LifecycleStateComplete}
	if code == codeDeleted {
		cfg.Lifecycle = openehrclient.LifecycleStateDeleted
	}
	for _, o := range opts {
		if o != nil {
			o(&cfg)
		}
	}
	if !cfg.Lifecycle.IsValid() {
		return Change[A, V]{err: fmt.Errorf("contribution: %q is not an openEHR version-lifecycle-state code", string(cfg.Lifecycle))}
	}
	// A per-version committer is checked here, with the change's other
	// refusals, so Build joins it with them rather than leaving it to
	// Validate, which runs only once they are fixed; a nil one fails rather
	// than inheriting the batch committer (REQ-130 § Builder contract).
	if cfg.HasCommitter {
		if err := CheckCommitter(cfg.Committer); err != nil {
			return Change[A, V]{err: fmt.Errorf("contribution: WithVersionCommitter: %w", err)}
		}
	}
	// Membership was just checked, so the pin has a rubric for this code;
	// it is read here rather than inside the closure so the discarded
	// second return sits next to the guard that makes it safe (REQ-034).
	lifecycleRubric, _ := cfg.Lifecycle.Rubric()
	return Change[A, V]{build: func(batch A) V {
		ov := &rm.OriginalVersion[T]{
			Data:           data,
			LifecycleState: CodedText(lifecycleRubric, string(cfg.Lifecycle)),
		}
		if cfg.UID != "" {
			ov.UID = rm.ObjectVersionID{Value: cfg.UID}
		}
		if precedingUID != "" {
			ov.PrecedingVersionUID = &rm.ObjectVersionID{Value: precedingUID}
		}
		return wrap(ov, cfg, batch)
	}}
}

// label names an audit change type code in an error message: its pinned
// rubric, or the bare code when it is not a group member. Every operation
// passes a member, so the fallback is unreachable today; it is there so a
// message can never come out blank.
func label(code string) string {
	if rubric, ok := terminology.AuditChangeType.Rubric(code); ok {
		return rubric
	}
	return code
}

// CodedText builds a DV_CODED_TEXT coded in the openEHR terminology.
func CodedText(value, code string) rm.DVCodedText {
	return rm.DVCodedText{
		Value: value,
		DefiningCode: rm.CodePhrase{
			TerminologyID: rm.TerminologyID{Value: terminology.ID},
			CodeString:    code,
		},
	}
}
