package contribution_test

import (
	"encoding/json"
	"encoding/json/jsontext"
	"strings"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/client/demographic/contribution"
	ehrcontribution "github.com/cadasto/openehr-sdk-go/openehr/client/ehr/contribution"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/canjson"
)

// newAudit builds the write-side batch audit a hand-wired submission
// carries.
func newAudit() ehrcontribution.UpdateAudit {
	name := "alice"
	return ehrcontribution.UpdateAudit{
		SystemID:   "cdr.example",
		Committer:  &rm.PartyIdentified{Name: &name},
		ChangeType: ehrcontribution.ChangeTypeCreation.CodedText(),
	}
}

// newCommitAudit builds the persisted-shaped audit a wrapped RM version
// carries.
func newCommitAudit() rm.AuditDetails {
	name := "alice"
	return rm.AuditDetails{
		SystemID:      "cdr.example",
		Committer:     &rm.PartyIdentified{Name: &name},
		ChangeType:    ehrcontribution.ChangeTypeCreation.CodedText(),
		TimeCommitted: rm.DVDateTime{Value: "2026-05-17T10:00:00Z"},
	}
}

var complete = rm.DVCodedText{
	Value:        "complete",
	DefiningCode: rm.CodePhrase{TerminologyID: rm.TerminologyID{Value: "openehr"}, CodeString: "532"},
}

// original wraps data as a write-side ORIGINAL_VERSION.
func original[T any](data *T) *ehrcontribution.OriginalVersion[T] {
	return ehrcontribution.WrapOriginalVersion(&rm.OriginalVersion[T]{
		CommitAudit:    newCommitAudit(),
		LifecycleState: complete,
		Data:           data,
	})
}

// imported wraps an IMPORTED_VERSION of class T.
func imported[T any]() *ehrcontribution.ImportedVersion[T] {
	return ehrcontribution.WrapImportedVersion(&rm.ImportedVersion[T]{
		CommitAudit: newCommitAudit(),
		Item: rm.OriginalVersion[any]{
			CommitAudit:    newCommitAudit(),
			UID:            rm.ObjectVersionID{Value: preceding},
			LifecycleState: complete,
		},
	})
}

// fakeNonVersion satisfies the CommitVersion method set but is no wrapper.
type fakeNonVersion struct{}

func (fakeNonVersion) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteValue([]byte(`{"_type":"WRONG"}`))
}
func (fakeNonVersion) BMMName() string { return "WRONG_TYPE" }

// embeddedNilVersion satisfies CommitVersion through an embedded interface
// left nil, so calling any of its methods panics.
type embeddedNilVersion struct{ ehrcontribution.CommitVersion }

// TestSubmissionValidateAdmitsThePartyClasses — both wrappers of each of the
// five PARTY classes pass Validate. REQ-130.
func TestSubmissionValidateAdmitsThePartyClasses(t *testing.T) {
	cases := []struct {
		name string
		v    ehrcontribution.CommitVersion
	}{
		{"original person", original(party[rm.Person](t, "person.json"))},
		{"original organisation", original(party[rm.Organisation](t, "organisation.json"))},
		{"original group", original(party[rm.Group](t, "group.json"))},
		{"original agent", original(party[rm.Agent](t, "agent.json"))},
		{"original role", original(party[rm.Role](t, "role.json"))},
		{"imported person", imported[rm.Person]()},
		{"imported organisation", imported[rm.Organisation]()},
		{"imported group", imported[rm.Group]()},
		{"imported agent", imported[rm.Agent]()},
		{"imported role", imported[rm.Role]()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sub := &contribution.Submission{Audit: newAudit(), Versions: []ehrcontribution.CommitVersion{tc.v}}
			if err := sub.Validate(); err != nil {
				t.Errorf("Validate refused a %s: %v", tc.name, err)
			}
		})
	}
}

// TestSubmissionValidateRefusals — Validate admits only the demographic
// pin's classes, so an EHR-class wrapper is refused, and it refuses the
// same malformed shapes the EHR leaf's Validate refuses. REQ-130.
func TestSubmissionValidateRefusals(t *testing.T) {
	person := party[rm.Person](t, "person.json")
	cases := []struct {
		name    string
		sub     *contribution.Submission
		wantErr string
	}{
		{
			name: "an EHR composition wrapper",
			sub: &contribution.Submission{Audit: newAudit(), Versions: []ehrcontribution.CommitVersion{
				original(&rm.Composition{ArchetypeNodeID: "openEHR-EHR-COMPOSITION.report.v1"}),
			}},
			wantErr: "for T in {Person, Organisation, Group, Agent, Role}",
		},
		{
			name: "an EHR status imported wrapper",
			sub: &contribution.Submission{Audit: newAudit(), Versions: []ehrcontribution.CommitVersion{
				imported[rm.EHRStatus](),
			}},
			wantErr: "ImportedVersion[",
		},
		{
			name: "a non-version",
			sub: &contribution.Submission{Audit: newAudit(), Versions: []ehrcontribution.CommitVersion{
				fakeNonVersion{},
			}},
			wantErr: "is contribution_test.fakeNonVersion;",
		},
		{
			// Named by its type alone: calling its BMMName would panic.
			name: "a wrapper whose embedded CommitVersion is nil",
			sub: &contribution.Submission{Audit: newAudit(), Versions: []ehrcontribution.CommitVersion{
				embeddedNilVersion{},
			}},
			wantErr: "is contribution_test.embeddedNilVersion;",
		},
		{name: "no versions", sub: &contribution.Submission{Audit: newAudit()}, wantErr: "empty"},
		{
			name:    "a nil version",
			sub:     &contribution.Submission{Audit: newAudit(), Versions: []ehrcontribution.CommitVersion{nil}},
			wantErr: "Submission.Versions[0] is nil",
		},
		{
			name: "a typed-nil wrapper",
			sub: &contribution.Submission{Audit: newAudit(), Versions: []ehrcontribution.CommitVersion{
				(*ehrcontribution.OriginalVersion[rm.Person])(nil),
			}},
			wantErr: "typed-nil",
		},
		{
			name: "a wrapper with a nil Version at the second index",
			sub: &contribution.Submission{Audit: newAudit(), Versions: []ehrcontribution.CommitVersion{
				original(person),
				ehrcontribution.WrapImportedVersion[rm.Role](nil),
			}},
			wantErr: "Submission.Versions[1]: Version is nil",
		},
		{
			name: "a version audit without a committer",
			sub: &contribution.Submission{Audit: newAudit(), Versions: []ehrcontribution.CommitVersion{
				ehrcontribution.WrapOriginalVersion(&rm.OriginalVersion[rm.Group]{LifecycleState: complete}),
			}},
			wantErr: "commit_audit.committer is nil",
		},
		{
			name:    "a batch audit without a committer",
			sub:     &contribution.Submission{Versions: []ehrcontribution.CommitVersion{original(person)}},
			wantErr: "Submission.Audit: committer is nil",
		},
		{
			name: "a batch committer held by value",
			sub: &contribution.Submission{
				Audit:    ehrcontribution.UpdateAudit{Committer: rm.PartySelf{}},
				Versions: []ehrcontribution.CommitVersion{original(person)},
			},
			wantErr: "Submission.Audit: committer is a non-pointer",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.sub.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Validate() = %v, want an error mentioning %q", err, tc.wantErr)
			}
			if _, mErr := tc.sub.MarshalJSON(); mErr == nil {
				t.Error("MarshalJSON encoded a submission Validate refuses")
			}
		})
	}
}

// TestSubmissionMarshalJSONShape — a submission encodes as the pin's
// contribution body: `audit` then `versions`, with no class envelope and no
// time_committed, each version as its wrapper encodes it on its own.
// REQ-130.
func TestSubmissionMarshalJSONShape(t *testing.T) {
	sub := personCreation(t)
	b, err := sub.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(b, &body); err != nil {
		t.Fatalf("not valid JSON: %v\n%s", err, b)
	}
	if len(body) != 2 || body["audit"] == nil || body["versions"] == nil {
		t.Fatalf("top-level members = %s, want exactly audit and versions", b)
	}
	if !strings.HasPrefix(string(b), `{"audit":`) {
		t.Errorf("body = %s, want audit before versions", b)
	}
	if strings.Contains(string(b), "time_committed") {
		t.Errorf("body carries server-assigned time_committed: %s", b)
	}
	var versions []json.RawMessage
	if err := json.Unmarshal(body["versions"], &versions); err != nil {
		t.Fatalf("versions: %v", err)
	}
	alone, err := canjson.Marshal(sub.Versions[0])
	if err != nil {
		t.Fatalf("marshal version alone: %v", err)
	}
	if string(versions[0]) != string(alone) {
		t.Errorf("versions[0] = %s\nwant the wrapper's own encoding %s", versions[0], alone)
	}
	via, err := canjson.Marshal(sub)
	if err != nil {
		t.Fatalf("canjson.Marshal: %v", err)
	}
	if string(via) != string(b) {
		t.Errorf("canjson.Marshal = %s\nMarshalJSON     = %s", via, b)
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
// class is its item's payload, so a PERSON wrapper carrying a COMPOSITION,
// a class the demographic endpoint does not admit, is refused, in Go form
// and as JSON text, as is a payload whose class cannot be read. REQ-130.
func TestSubmissionValidateChecksImportedItemClass(t *testing.T) {
	cases := []struct {
		name    string
		data    any
		wantErr string
	}{
		{name: "no payload", data: nil},
		{name: "a person value", data: rm.Person{}},
		{name: "a person pointer", data: &rm.Person{}},
		{name: "person JSON text", data: jsontext.Value(`{"name":{"value":"x"},"_type":"PERSON"}`)},
		{name: "a composition pointer", data: &rm.Composition{}, wantErr: "item.data is *rm.Composition; want PERSON"},
		{name: "composition JSON text", data: jsontext.Value(`{"_type":"COMPOSITION"}`), wantErr: "item.data has `_type` \"COMPOSITION\"; want \"PERSON\""},
		{name: "organisation JSON text", data: jsontext.Value(`{"_type":"ORGANISATION"}`), wantErr: "want \"PERSON\""},
		{name: "a decoded person map", data: map[string]any{"_type": "PERSON"}},
		{name: "a decoded composition map", data: map[string]any{"_type": "COMPOSITION"}, wantErr: "item.data has `_type` \"COMPOSITION\"; want \"PERSON\""},
		{name: "a value of no readable class", data: []any{1}, wantErr: "item.data is []interface {}"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			iv := imported[rm.Person]()
			if tc.data != nil {
				d := tc.data
				iv.Version.Item.Data = &d
			}
			sub := &contribution.Submission{Audit: newAudit(), Versions: []ehrcontribution.CommitVersion{iv}}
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
			if _, mErr := sub.MarshalJSON(); mErr == nil {
				t.Error("MarshalJSON encoded a submission Validate refuses")
			}
		})
	}
}

// TestSubmissionValidateAdmitsADecodedImportedVersion — an imported PERSON
// read with canjson.Unmarshal, whose item payload is the map a decode into
// any yields, passes Validate once wrapped. REQ-130.
func TestSubmissionValidateAdmitsADecodedImportedVersion(t *testing.T) {
	src := imported[rm.Person]().Version
	var payload any = &rm.Person{}
	src.Item.Data = &payload
	raw, err := canjson.Marshal(src)
	if err != nil {
		t.Fatalf("marshal the imported version: %v", err)
	}
	var decoded rm.ImportedVersion[rm.Person]
	if err := canjson.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode the imported version: %v", err)
	}
	if decoded.Item.Data == nil {
		t.Fatal("decoded item has no data")
	}
	if _, ok := (*decoded.Item.Data).(map[string]any); !ok {
		t.Fatalf("decoded item.data is %T, want the map[string]any this test is about", *decoded.Item.Data)
	}
	sub := &contribution.Submission{Audit: newAudit(), Versions: []ehrcontribution.CommitVersion{ehrcontribution.WrapImportedVersion(&decoded)}}
	if err := sub.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}
