package contribution_test

import (
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"strings"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/client/ehr/contribution"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/canjson"
)

// fakeNonVersion satisfies json.MarshalerTo + BMMName() but is not a
// member of the closed CommitVersion set — Validate must reject it.
type fakeNonVersion struct{}

func (fakeNonVersion) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteValue([]byte(`{"_type":"WRONG"}`))
}
func (fakeNonVersion) BMMName() string { return "WRONG_TYPE" }

// embeddedNilVersion satisfies CommitVersion through an embedded interface
// left nil, so calling any of its methods panics.
type embeddedNilVersion struct{ contribution.CommitVersion }

// newImportedVersion builds a minimal IMPORTED_VERSION<COMPOSITION> for
// the closed-set tests. ImportedVersion wraps an OriginalVersion under
// `Item`; both halves carry the spec-mandated discriminators.
func newImportedVersion() *contribution.ImportedVersion[rm.Composition] {
	inner := newOriginalVersion()
	innerAny := rm.OriginalVersion[any]{
		CommitAudit:    inner.Version.CommitAudit,
		UID:            inner.Version.UID,
		LifecycleState: inner.Version.LifecycleState,
	}
	return contribution.WrapImportedVersion(&rm.ImportedVersion[rm.Composition]{
		CommitAudit: inner.Version.CommitAudit,
		Item:        innerAny,
	})
}

// newOriginalVersionFolder / newOriginalVersionEHRAccess cover the two
// remaining versionable T's in the closed set so the type-switch is
// exercised for every documented case.
func newOriginalVersionFolder() *contribution.OriginalVersion[rm.Folder] {
	folder := rm.Folder{Name: rm.DVText{Value: "Encounters"}}
	return contribution.WrapOriginalVersion(&rm.OriginalVersion[rm.Folder]{
		CommitAudit:    newCommitAudit(),
		UID:            rm.ObjectVersionID{Value: "3::cdr.example::1"},
		LifecycleState: rm.DVCodedText{DVText: rm.DVText{Value: "complete"}, DefiningCode: rm.CodePhrase{CodeString: "532"}},
		Data:           &folder,
	})
}

func newOriginalVersionEHRAccess() *contribution.OriginalVersion[rm.EHRAccess] {
	access := rm.EHRAccess{}
	return contribution.WrapOriginalVersion(&rm.OriginalVersion[rm.EHRAccess]{
		CommitAudit:    newCommitAudit(),
		UID:            rm.ObjectVersionID{Value: "4::cdr.example::1"},
		LifecycleState: rm.DVCodedText{DVText: rm.DVText{Value: "complete"}, DefiningCode: rm.CodePhrase{CodeString: "532"}},
		Data:           &access,
	})
}

func TestSubmissionValidate(t *testing.T) {
	tests := []struct {
		name    string
		sub     *contribution.Submission
		wantErr string
	}{
		{
			name: "ORIGINAL_VERSION<Composition> ok",
			sub: &contribution.Submission{
				Audit:    newAudit(),
				Versions: []contribution.CommitVersion{newOriginalVersion()},
			},
		},
		{
			name: "ORIGINAL_VERSION<Folder> ok",
			sub: &contribution.Submission{
				Audit:    newAudit(),
				Versions: []contribution.CommitVersion{newOriginalVersionFolder()},
			},
		},
		{
			name: "ORIGINAL_VERSION<EHRAccess> ok",
			sub: &contribution.Submission{
				Audit:    newAudit(),
				Versions: []contribution.CommitVersion{newOriginalVersionEHRAccess()},
			},
		},
		{
			name: "IMPORTED_VERSION<Composition> ok",
			sub: &contribution.Submission{
				Audit:    newAudit(),
				Versions: []contribution.CommitVersion{newImportedVersion()},
			},
		},
		{
			name:    "rejects empty Versions",
			sub:     &contribution.Submission{},
			wantErr: "empty",
		},
		{
			name: "rejects nil element",
			sub: &contribution.Submission{
				Audit:    newAudit(),
				Versions: []contribution.CommitVersion{nil},
			},
			wantErr: "is nil",
		},
		{
			name: "rejects non-version type (wrong wrapper)",
			sub: &contribution.Submission{
				Audit:    newAudit(),
				Versions: []contribution.CommitVersion{fakeNonVersion{}},
			},
			wantErr: "is contribution_test.fakeNonVersion;",
		},
		{
			// Validate names the element by its type alone: calling its
			// BMMName would panic.
			name: "rejects a wrapper whose embedded CommitVersion is nil",
			sub: &contribution.Submission{
				Audit:    newAudit(),
				Versions: []contribution.CommitVersion{embeddedNilVersion{}},
			},
			wantErr: "is contribution_test.embeddedNilVersion;",
		},
		{
			name: "rejects OriginalVersion[T] with non-versionable T",
			sub: &contribution.Submission{
				Audit: newAudit(),
				// rm.PartyIdentified is NOT in the spec's
				// Contribution_create closed set — the wrapper's
				// BMMName is ORIGINAL_VERSION but the concrete
				// generic instantiation is rejected.
				Versions: []contribution.CommitVersion{
					contribution.WrapOriginalVersion(&rm.OriginalVersion[rm.PartyIdentified]{
						CommitAudit:    newCommitAudit(),
						UID:            rm.ObjectVersionID{Value: "x::cdr.example::1"},
						LifecycleState: rm.DVCodedText{DVText: rm.DVText{Value: "complete"}, DefiningCode: rm.CodePhrase{CodeString: "532"}},
					}),
				},
			},
			wantErr: "OriginalVersion[",
		},
		{
			// Pins the index plumbing: the diagnostic names the failing
			// element, not just element zero.
			name: "reports the failing element's index",
			sub: &contribution.Submission{
				Audit: newAudit(),
				Versions: []contribution.CommitVersion{
					newOriginalVersion(),
					contribution.WrapOriginalVersion[rm.Composition](nil),
				},
			},
			wantErr: "Submission.Versions[1]: Version is nil",
		},
		{
			name: "rejects batch Audit with nil committer",
			sub: &contribution.Submission{
				Versions: []contribution.CommitVersion{newOriginalVersion()},
			},
			wantErr: "Submission.Audit: committer is nil",
		},
		{
			name: "rejects batch Audit with typed-nil committer",
			sub: &contribution.Submission{
				Audit: contribution.UpdateAudit{
					Committer: (*rm.PartyIdentified)(nil),
				},
				Versions: []contribution.CommitVersion{newOriginalVersion()},
			},
			wantErr: "Submission.Audit: committer is nil",
		},
		{
			name: "rejects batch Audit with non-pointer committer",
			sub: &contribution.Submission{
				Audit: contribution.UpdateAudit{
					Committer: rm.PartySelf{},
				},
				Versions: []contribution.CommitVersion{newOriginalVersion()},
			},
			wantErr: "Submission.Audit: committer is a non-pointer",
		},
		{
			name: "rejects version commit_audit with non-pointer committer",
			sub: &contribution.Submission{
				Audit: newAudit(),
				Versions: []contribution.CommitVersion{
					contribution.WrapOriginalVersion(&rm.OriginalVersion[rm.Composition]{
						CommitAudit: rm.AuditDetails{
							Committer:  rm.PartySelf{},
							ChangeType: rm.DVCodedText{DVText: rm.DVText{Value: "creation"}, DefiningCode: rm.CodePhrase{CodeString: "249"}},
							SystemID:   "cdr.example",
						},
						UID:            rm.ObjectVersionID{Value: "1::cdr.example::1"},
						LifecycleState: rm.DVCodedText{DVText: rm.DVText{Value: "complete"}, DefiningCode: rm.CodePhrase{CodeString: "532"}},
						Data:           &rm.Composition{ArchetypeNodeID: "openEHR-EHR-COMPOSITION.report.v1"},
					}),
				},
			},
			wantErr: "commit_audit.committer is a non-pointer",
		},
		{
			name: "rejects version commit_audit with typed-nil committer",
			sub: &contribution.Submission{
				Audit: newAudit(),
				Versions: []contribution.CommitVersion{
					contribution.WrapOriginalVersion(&rm.OriginalVersion[rm.Composition]{
						CommitAudit: rm.AuditDetails{
							Committer:  (*rm.PartyIdentified)(nil),
							ChangeType: rm.DVCodedText{DVText: rm.DVText{Value: "creation"}, DefiningCode: rm.CodePhrase{CodeString: "249"}},
							SystemID:   "cdr.example",
						},
						UID:            rm.ObjectVersionID{Value: "1::cdr.example::1"},
						LifecycleState: rm.DVCodedText{DVText: rm.DVText{Value: "complete"}, DefiningCode: rm.CodePhrase{CodeString: "532"}},
						Data:           &rm.Composition{ArchetypeNodeID: "openEHR-EHR-COMPOSITION.report.v1"},
					}),
				},
			},
			wantErr: "commit_audit.committer is nil",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.sub.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v; want substring %q", err, tc.wantErr)
			}
		})
	}
}

// TestSubmissionValidateRejectsUnpopulatedWrap is the #114 / REQ-025
// follow-through: after Wrap* stop panicking they still MUST fail
// Validate, which is the gate Commit already calls.
func TestSubmissionValidateRejectsUnpopulatedWrap(t *testing.T) {
	cases := []struct {
		name    string
		wrap    func() contribution.CommitVersion
		wantErr string
	}{
		{
			name: "rejects OriginalVersion wrapped from nil",
			wrap: func() contribution.CommitVersion {
				return contribution.WrapOriginalVersion[rm.Composition](nil)
			},
			wantErr: "Version is nil",
		},
		{
			name: "rejects OriginalVersion with nil CommitAudit",
			wrap: func() contribution.CommitVersion {
				return contribution.WrapOriginalVersion(&rm.OriginalVersion[rm.Composition]{})
			},
			wantErr: "commit_audit.committer is nil",
		},
		{
			name: "rejects ImportedVersion wrapped from nil",
			wrap: func() contribution.CommitVersion {
				return contribution.WrapImportedVersion[rm.Composition](nil)
			},
			wantErr: "Version is nil",
		},
		{
			name: "rejects ImportedVersion with nil CommitAudit",
			wrap: func() contribution.CommitVersion {
				return contribution.WrapImportedVersion(&rm.ImportedVersion[rm.Composition]{})
			},
			wantErr: "commit_audit.committer is nil",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("constructing Submission panicked: %v", r)
				}
			}()
			sub := &contribution.Submission{Audit: newAudit(), Versions: []contribution.CommitVersion{tc.wrap()}}
			err := sub.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v; want substring %q", err, tc.wantErr)
			}
		})
	}
}

// TestSubmissionValidateRejectsTypedNilElement pins the v == nil half of
// validateWrite: a typed-nil wrapper in Versions passes the interface-nil
// check and the type switch, and must surface as an error, not a panic.
func TestSubmissionValidateRejectsTypedNilElement(t *testing.T) {
	cases := []struct {
		name     string
		v        contribution.CommitVersion
		wantType string
	}{
		{"typed-nil OriginalVersion", (*contribution.OriginalVersion[rm.Composition])(nil), "OriginalVersion"},
		{"typed-nil ImportedVersion", (*contribution.ImportedVersion[rm.Composition])(nil), "ImportedVersion"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("Validate panicked: %v", r)
				}
			}()
			sub := &contribution.Submission{Audit: newAudit(), Versions: []contribution.CommitVersion{tc.v}}
			err := sub.Validate()
			if err == nil || !strings.Contains(err.Error(), "typed-nil") {
				t.Errorf("error = %v; want substring %q", err, "typed-nil")
			} else if !strings.Contains(err.Error(), tc.wantType) {
				// The %T in the diagnostic must name the actual wrapper type.
				t.Errorf("error = %v; want substring %q", err, tc.wantType)
			}
		})
	}
}

// REQ-130: a submission encodes as the 1.1.0 contribution body,
// top-level audit and versions with no class envelope.
func TestSubmissionMarshalJSONCanonical(t *testing.T) {
	sub := &contribution.Submission{
		Audit:    newAudit(),
		Versions: []contribution.CommitVersion{newOriginalVersion()},
	}
	b, err := canjson.Marshal(sub)
	if err != nil {
		t.Fatalf("canjson.Marshal: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("not valid JSON: %v\n%s", err, b)
	}
	if _, hasType := got["_type"]; hasType {
		t.Errorf("Submission must not emit top-level _type (Contribution_create has no class envelope): %s", b)
	}
	if _, hasAudit := got["audit"]; !hasAudit {
		t.Errorf("missing top-level audit: %s", b)
	}
	if _, hasVersions := got["versions"]; !hasVersions {
		t.Errorf("missing top-level versions: %s", b)
	}
}

// TestSubmissionOmitsTypedNilMandatorySlots pins REQ-052 on the contribution
// write body: a composition whose mandatory polymorphic slots, name and
// composer, hold a typed-nil pointer is written with neither member, never
// with `null`, from every entry point that encodes a Submission. Commit
// encodes through canjson.Marshal; a caller may also call MarshalJSON or
// encoding/json directly.
func TestSubmissionOmitsTypedNilMandatorySlots(t *testing.T) { // REQ-052, REQ-130
	comp := rm.Composition{
		ArchetypeNodeID: "openEHR-EHR-COMPOSITION.report.v1",
		Name:            (*rm.DVText)(nil),
		Composer:        (*rm.PartyIdentified)(nil),
	}
	sub := &contribution.Submission{
		Audit: newAudit(),
		Versions: []contribution.CommitVersion{contribution.WrapOriginalVersion(&rm.OriginalVersion[rm.Composition]{
			CommitAudit:    newCommitAudit(),
			UID:            rm.ObjectVersionID{Value: "1::cdr.example::1"},
			LifecycleState: rm.DVCodedText{DVText: rm.DVText{Value: "complete"}, DefiningCode: rm.CodePhrase{CodeString: "532"}},
			Data:           &comp,
		})},
	}
	encoders := []struct {
		name   string
		encode func() ([]byte, error)
	}{
		{name: "canjson.Marshal", encode: func() ([]byte, error) { return canjson.Marshal(sub) }},
		{name: "Submission.MarshalJSON", encode: sub.MarshalJSON},
		{name: "encoding/json.Marshal", encode: func() ([]byte, error) { return json.Marshal(sub) }},
	}
	for _, enc := range encoders {
		t.Run(enc.name, func(t *testing.T) {
			b, err := enc.encode()
			if err != nil {
				t.Fatalf("%s: %v", enc.name, err)
			}
			var got map[string]any
			if err := json.Unmarshal(b, &got); err != nil {
				t.Fatalf("%s wrote invalid JSON: %v\n%s", enc.name, err, b)
			}
			if nulls := nullMembers(got, ""); len(nulls) > 0 {
				t.Errorf("%s wrote null at %v; a typed-nil slot must be left out\n%s", enc.name, nulls, b)
			}
			versions, _ := got["versions"].([]any)
			if len(versions) != 1 {
				t.Fatalf("%s: versions = %v, want one version\n%s", enc.name, got["versions"], b)
			}
			version, _ := versions[0].(map[string]any)
			data, ok := version["data"].(map[string]any)
			if !ok {
				t.Fatalf("%s: versions[0].data = %v, want an object\n%s", enc.name, version["data"], b)
			}
			for _, member := range []string{"name", "composer"} {
				if v, present := data[member]; present {
					t.Errorf("%s: versions[0].data.%s = %v, want the member left out", enc.name, member, v)
				}
			}
		})
	}
}

// nullMembers returns the JSON pointer of every null value in v, a value
// decoded into map[string]any and []any.
func nullMembers(v any, at string) []string {
	switch x := v.(type) {
	case nil:
		return []string{at}
	case map[string]any:
		var out []string
		for k, e := range x {
			out = append(out, nullMembers(e, at+"/"+k)...)
		}
		return out
	case []any:
		var out []string
		for i, e := range x {
			out = append(out, nullMembers(e, fmt.Sprintf("%s/%d", at, i))...)
		}
		return out
	default:
		return nil
	}
}

func TestSubmissionMarshalJSONRejectsNonVersion(t *testing.T) {
	sub := &contribution.Submission{
		Versions: []contribution.CommitVersion{fakeNonVersion{}},
	}
	if _, err := canjson.Marshal(sub); err == nil {
		t.Error("expected validation error from MarshalJSON, got nil")
	}
}

// TestSubmissionMixesVersionable proves heterogeneous T's coexist —
// ORIGINAL_VERSION<COMPOSITION> + ORIGINAL_VERSION<EHR_STATUS> in the
// same submission round-trip without losing either discriminator.
func TestSubmissionMixesVersionable(t *testing.T) {
	status := rm.EHRStatus{
		ArchetypeNodeID: "openEHR-EHR-EHR_STATUS.generic.v1",
		IsQueryable:     true,
		IsModifiable:    true,
	}
	statusVer := contribution.WrapOriginalVersion(&rm.OriginalVersion[rm.EHRStatus]{
		CommitAudit:    newCommitAudit(),
		UID:            rm.ObjectVersionID{Value: "2::cdr.example::1"},
		LifecycleState: rm.DVCodedText{DVText: rm.DVText{Value: "complete"}, DefiningCode: rm.CodePhrase{CodeString: "532"}},
		Data:           &status,
	})
	sub := &contribution.Submission{
		Audit:    newAudit(),
		Versions: []contribution.CommitVersion{newOriginalVersion(), statusVer},
	}
	b, err := canjson.Marshal(sub)
	if err != nil {
		t.Fatalf("canjson.Marshal: %v", err)
	}
	body := string(b)
	if !strings.Contains(body, `"_type":"COMPOSITION"`) {
		t.Errorf("COMPOSITION payload missing: %s", body)
	}
	if !strings.Contains(body, `"_type":"EHR_STATUS"`) {
		t.Errorf("EHR_STATUS payload missing: %s", body)
	}
}

// bmmOnly carries BMMName but no MarshalJSONTo; marshalOnly carries
// MarshalJSONTo but no BMMName. Neither may satisfy contribution.CommitVersion.
type bmmOnly struct{}

func (bmmOnly) BMMName() string { return "NO_MARSHAL" }

type marshalOnly struct{}

func (marshalOnly) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteValue([]byte(`{"_type":"NO_BMM"}`))
}

// TestCommitVersionMethodSet pins CommitVersion's method set to exactly
// {MarshalJSONTo, BMMName} (R16, ADR 0022 Q7). MarshalJSONTo is the
// encoding/json/v2 MarshalerTo the write-side wrappers marshal through;
// BMMName is what Submission.Validate reads in its default arm. Both are
// load-bearing, so the interface must keep requiring both.
//
// Go cannot express a negative compile check (a _test.go that must fail to
// build is not available), so the refusal is pinned at run time instead. The
// eight compile-time assertions in submission.go prove the real wrappers
// satisfy CommitVersion, but not that the interface still demands both
// methods: the wrappers carry both and so would satisfy any weaker
// constraint. This test is the can-fail control the assertions cannot be.
// Drop jsonv2.MarshalerTo from CommitVersion and bmmOnly satisfies it; drop
// BMMName and marshalOnly does; add a third method and fakeNonVersion stops
// satisfying it. Any of the three turns a check below red.
func TestCommitVersionMethodSet(t *testing.T) {
	if _, ok := any(bmmOnly{}).(contribution.CommitVersion); ok {
		t.Error("bmmOnly (BMMName, no MarshalJSONTo) satisfies CommitVersion; the interface must still require encoding/json/v2 MarshalerTo")
	}
	if _, ok := any(marshalOnly{}).(contribution.CommitVersion); ok {
		t.Error("marshalOnly (MarshalJSONTo, no BMMName) satisfies CommitVersion; the interface must still require BMMName")
	}
	if _, ok := any(fakeNonVersion{}).(contribution.CommitVersion); !ok {
		t.Error("fakeNonVersion (both methods) does not satisfy CommitVersion; the method set is narrower than {MarshalJSONTo, BMMName}")
	}
}

// TestSubmissionValidateRefusesPartyWrappers — the demographic contribution
// package commits the five PARTY classes through this package's wrappers, but
// an EHR submission admits only the four EHR classes, so a PARTY wrapper is
// refused here. REQ-130.
func TestSubmissionValidateRefusesPartyWrappers(t *testing.T) {
	lifecycle := rm.DVCodedText{Value: "complete", DefiningCode: rm.CodePhrase{CodeString: "532"}}
	cases := []struct {
		name string
		v    contribution.CommitVersion
	}{
		{"person", contribution.WrapOriginalVersion(&rm.OriginalVersion[rm.Person]{CommitAudit: newCommitAudit(), LifecycleState: lifecycle, Data: &rm.Person{}})},
		{"organisation", contribution.WrapOriginalVersion(&rm.OriginalVersion[rm.Organisation]{CommitAudit: newCommitAudit(), LifecycleState: lifecycle, Data: &rm.Organisation{}})},
		{"group", contribution.WrapOriginalVersion(&rm.OriginalVersion[rm.Group]{CommitAudit: newCommitAudit(), LifecycleState: lifecycle, Data: &rm.Group{}})},
		{"agent", contribution.WrapOriginalVersion(&rm.OriginalVersion[rm.Agent]{CommitAudit: newCommitAudit(), LifecycleState: lifecycle, Data: &rm.Agent{}})},
		{"role", contribution.WrapOriginalVersion(&rm.OriginalVersion[rm.Role]{CommitAudit: newCommitAudit(), LifecycleState: lifecycle, Data: &rm.Role{}})},
		{"imported person", contribution.WrapImportedVersion(&rm.ImportedVersion[rm.Person]{CommitAudit: newCommitAudit()})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sub := &contribution.Submission{Audit: newAudit(), Versions: []contribution.CommitVersion{tc.v}}
			err := sub.Validate()
			if want := "for T in {Composition, EHRStatus, Folder, EHRAccess}"; err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("Validate() = %v, want a refusal naming %q", err, want)
			}
		})
	}
}

// TestSubmissionNilReceiver — a nil *Submission, such as the result of a
// Build whose error was ignored, is refused with an error by Validate and
// by MarshalJSON, never a panic (idiom.md § No panics, REQ-025; REQ-130
// § Builder contract).
func TestSubmissionNilReceiver(t *testing.T) {
	var sub *contribution.Submission
	calls := []struct {
		name string
		call func() error
	}{
		{"Validate", sub.Validate},
		{"MarshalJSON", func() error { _, err := sub.MarshalJSON(); return err }},
	}
	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("%s panicked on a nil Submission: %v", c.name, r)
				}
			}()
			if err := c.call(); err == nil || !strings.Contains(err.Error(), "nil Submission") {
				t.Errorf("%s() = %v; want an error mentioning %q", c.name, err, "nil Submission")
			}
		})
	}
}

// TestSubmissionValidateChecksImportedItemClass — an IMPORTED_VERSION's
// class is its item's payload, so Validate checks that payload against the
// class the wrapper is declared for: a COMPOSITION wrapper carrying a
// PERSON is refused, in Go form and as the JSON text the decoder holds, and
// a payload whose class cannot be read is refused too. REQ-130.
func TestSubmissionValidateChecksImportedItemClass(t *testing.T) {
	cases := []struct {
		name    string
		data    any
		wantErr string
	}{
		{name: "no payload", data: nil},
		{name: "a composition value", data: rm.Composition{ArchetypeNodeID: "openEHR-EHR-COMPOSITION.report.v1"}},
		{name: "a composition pointer", data: &rm.Composition{ArchetypeNodeID: "openEHR-EHR-COMPOSITION.report.v1"}},
		{name: "composition JSON text", data: jsontext.Value(`{"archetype_node_id":"openEHR-EHR-COMPOSITION.report.v1","_type":"COMPOSITION"}`)},
		{name: "a person pointer", data: &rm.Person{}, wantErr: "item.data is *rm.Person; want COMPOSITION"},
		{name: "person JSON text", data: jsontext.Value(`{"_type":"PERSON"}`), wantErr: "item.data has `_type` \"PERSON\"; want \"COMPOSITION\""},
		{name: "JSON text with no _type", data: jsontext.Value(`{"name":{"value":"x"}}`), wantErr: "item.data has `_type` \"\""},
		{name: "JSON text that is no object", data: jsontext.Value(`[1]`), wantErr: "item.data is not a JSON object"},
		{name: "a decoded composition map", data: map[string]any{"_type": "COMPOSITION"}},
		{name: "a decoded person map", data: map[string]any{"_type": "PERSON"}, wantErr: "item.data has `_type` \"PERSON\"; want \"COMPOSITION\""},
		{name: "a map with no _type", data: map[string]any{"name": "x"}, wantErr: "item.data has `_type` \"\""},
		{name: "a value of no readable class", data: []any{1}, wantErr: "item.data is []interface {}"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			iv := newImportedVersion()
			if tc.data != nil {
				d := tc.data
				iv.Version.Item.Data = &d
			}
			sub := &contribution.Submission{Audit: newAudit(), Versions: []contribution.CommitVersion{iv}}
			err := sub.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Errorf("Validate() = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Validate() = %v, want an error mentioning %q", err, tc.wantErr)
			}
		})
	}
}

// TestSubmissionValidateAdmitsADecodedImportedVersion — an
// rm.ImportedVersion read with canjson.Unmarshal holds its item's payload as
// the map a decode into any yields. Wrapped, it passes Validate when the
// map's `_type` is the wrapper's class, and is refused when it is not.
// REQ-130.
func TestSubmissionValidateAdmitsADecodedImportedVersion(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload any
		wantErr string
	}{
		{name: "a composition", payload: &rm.Composition{ArchetypeNodeID: "openEHR-EHR-COMPOSITION.report.v1"}},
		{name: "a person", payload: &rm.Person{}, wantErr: "want \"COMPOSITION\""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := newImportedVersion().Version
			src.Item.Data = &tc.payload
			raw, err := canjson.Marshal(src)
			if err != nil {
				t.Fatalf("marshal the imported version: %v", err)
			}
			var decoded rm.ImportedVersion[rm.Composition]
			if err := canjson.Unmarshal(raw, &decoded); err != nil {
				t.Fatalf("decode the imported version: %v", err)
			}
			if decoded.Item.Data == nil {
				t.Fatal("decoded item has no data")
			}
			if _, ok := (*decoded.Item.Data).(map[string]any); !ok {
				t.Fatalf("decoded item.data is %T, want the map[string]any this test is about", *decoded.Item.Data)
			}
			sub := &contribution.Submission{Audit: newAudit(), Versions: []contribution.CommitVersion{contribution.WrapImportedVersion(&decoded)}}
			err = sub.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Errorf("Validate() = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Validate() = %v, want an error mentioning %q", err, tc.wantErr)
			}
		})
	}
}
