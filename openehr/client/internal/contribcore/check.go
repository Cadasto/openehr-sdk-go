package contribcore

import (
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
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
		return errors.New("Submission.Versions: empty (a contribution commits at least one version)")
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

// CheckImportedData reports why the payload of the imported item at index,
// data, is not of the class T its wrapper is declared for, or nil. An absent
// payload passes, as does a T or *T, and a JSON object whose `_type` names
// T's class: JSON text, the [jsontext.Value] the submission decoder holds, or
// the map[string]any a generic decode of the item yields. Any other value is
// refused, as its class cannot be read; so the class a leaf admits for the
// wrapper is the class it sends.
func CheckImportedData[T any](index int, data *any) error {
	if data == nil || *data == nil {
		return nil
	}
	want := className[T]()
	switch d := (*data).(type) {
	case T, *T:
		return nil
	case jsontext.Value:
		var head struct {
			Type string `json:"_type"`
		}
		if err := jsonv2.Unmarshal(d, &head); err != nil {
			return fmt.Errorf("Submission.Versions[%d]: item.data is not a JSON object with a `_type`: %w", index, err)
		}
		return checkDataType(index, head.Type, want)
	case map[string]any:
		// What canjson.Unmarshal yields for the item of an
		// rm.ImportedVersion, whose data is an `any`.
		got, _ := d["_type"].(string)
		return checkDataType(index, got, want)
	default:
		return fmt.Errorf("Submission.Versions[%d]: item.data is %T; want %s as *%T or a JSON object", index, d, want, *new(T))
	}
}

// checkDataType reports a JSON payload whose `_type`, got, is not want.
func checkDataType(index int, got, want string) error {
	if got != want {
		return fmt.Errorf("Submission.Versions[%d]: item.data has `_type` %q; want %q", index, got, want)
	}
	return nil
}

// className is the RM class name of T, which every versionable RM type
// reports through BMMName on its pointer, or T's Go type where it does not.
func className[T any]() string {
	if n, ok := any(new(T)).(interface{ BMMName() string }); ok {
		return n.BMMName()
	}
	return fmt.Sprintf("%T", *new(T))
}
