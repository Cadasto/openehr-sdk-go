package contribution_test

import (
	"slices"
	"strings"
	"testing"

	openehrclient "github.com/cadasto/openehr-sdk-go/openehr/client"
	"github.com/cadasto/openehr-sdk-go/openehr/client/demographic/contribution"
	ehrcontribution "github.com/cadasto/openehr-sdk-go/openehr/client/ehr/contribution"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/canjson"
	"github.com/cadasto/openehr-sdk-go/openehr/terminology"
)

// TestBuilderCreatesEachPartyClass builds a creation of each vendored PARTY
// fixture and pins the creation contract on the wire: an ORIGINAL_VERSION
// carrying the party inline under `data`, change type `creation` (249) and a
// `complete` lifecycle state coded in the openEHR terminology, no preceding
// version, and none of the server-assigned fields. REQ-130.
func TestBuilderCreatesEachPartyClass(t *testing.T) {
	cases := []struct {
		name     string
		change   func(t *testing.T) contribution.Change
		wantType string
		wantName string
	}{
		{
			name: "person",
			change: func(t *testing.T) contribution.Change {
				return contribution.Creation(party[rm.Person](t, "person.json"))
			},
			wantType: "PERSON", wantName: "Jane Doe",
		},
		{
			name: "organisation",
			change: func(t *testing.T) contribution.Change {
				return contribution.Creation(party[rm.Organisation](t, "organisation.json"))
			},
			wantType: "ORGANISATION", wantName: "Acme Hospital",
		},
		{
			name:     "group",
			change:   func(t *testing.T) contribution.Change { return contribution.Creation(party[rm.Group](t, "group.json")) },
			wantType: "GROUP", wantName: "Cardiology Team",
		},
		{
			name:     "agent",
			change:   func(t *testing.T) contribution.Change { return contribution.Creation(party[rm.Agent](t, "agent.json")) },
			wantType: "AGENT", wantName: "Triage Bot",
		},
		{
			name:     "role",
			change:   func(t *testing.T) contribution.Change { return contribution.Creation(party[rm.Role](t, "role.json")) },
			wantType: "ROLE", wantName: "Attending Physician",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sub, err := newBuilder().Add(tc.change(t)).Build()
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			if err := sub.Validate(); err != nil {
				t.Fatalf("built Submission fails Validate: %v", err)
			}
			audit, versions := marshalSubmission(t, sub)
			if _, has := audit["time_committed"]; has {
				t.Error("batch audit carries server-assigned time_committed")
			}
			if got := codeOf(audit, "change_type"); got != "249" {
				t.Errorf("audit.change_type code = %q, want 249", got)
			}
			if len(versions) != 1 {
				t.Fatalf("len(versions) = %d, want 1", len(versions))
			}
			v := versions[0]
			if v["_type"] != "ORIGINAL_VERSION" {
				t.Errorf("versions[0]._type = %v, want ORIGINAL_VERSION", v["_type"])
			}
			want := []string{"_type", "commit_audit", "data", "lifecycle_state"}
			if got := versionKeys(v); !slices.Equal(got, want) {
				t.Errorf("version members = %v, want exactly %v (no uid, contribution or preceding_version_uid)", got, want)
			}
			ca := commitAudit(t, v)
			if got := codeOf(ca, "change_type"); got != "249" {
				t.Errorf("commit_audit.change_type code = %q, want 249 (creation)", got)
			}
			if got := termOf(ca, "change_type"); got != "openehr" {
				t.Errorf("commit_audit.change_type terminology = %q, want openehr", got)
			}
			if _, has := ca["time_committed"]; has {
				t.Error("commit_audit carries server-assigned time_committed")
			}
			if got := codeOf(v, "lifecycle_state"); got != "532" {
				t.Errorf("lifecycle_state code = %q, want 532 (complete by default)", got)
			}
			if got := valueOf(v, "lifecycle_state"); got != "complete" {
				t.Errorf("lifecycle_state value = %q, want the pinned rubric %q", got, "complete")
			}
			data, ok := v["data"].(map[string]any)
			if !ok {
				t.Fatalf("versions[0].data missing or not an object: %v", v)
			}
			if data["_type"] != tc.wantType {
				t.Errorf("data._type = %v, want %s", data["_type"], tc.wantType)
			}
			if got := valueOf(data, "name"); got != tc.wantName {
				t.Errorf("data.name.value = %q, want %q (the party is not inlined)", got, tc.wantName)
			}
		})
	}
}

// TestBuilderChangeTypePerOperation pins the change-type code table, the
// preceding-version rule and the lifecycle default for the three operations
// that follow an existing version. REQ-130.
func TestBuilderChangeTypePerOperation(t *testing.T) {
	cases := []struct {
		name          string
		change        func(t *testing.T) contribution.Change
		wantCode      string
		wantLifecycle string
	}{
		{
			name: "amendment",
			change: func(t *testing.T) contribution.Change {
				return contribution.Amendment(preceding, party[rm.Person](t, "person.json"))
			},
			wantCode: "250", wantLifecycle: "532",
		},
		{
			name: "modification",
			change: func(t *testing.T) contribution.Change {
				return contribution.Modification(preceding, party[rm.Organisation](t, "organisation.json"))
			},
			wantCode: "251", wantLifecycle: "532",
		},
		{
			name: "deletion",
			change: func(t *testing.T) contribution.Change {
				return contribution.Deletion(preceding, party[rm.Role](t, "role.json"))
			},
			wantCode: "523", wantLifecycle: "523",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sub, err := newBuilder().Add(tc.change(t)).Build()
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			_, versions := marshalSubmission(t, sub)
			v := versions[0]
			ca := commitAudit(t, v)
			if got := codeOf(ca, "change_type"); got != tc.wantCode {
				t.Errorf("change_type code = %q, want %q", got, tc.wantCode)
			}
			wantRubric, ok := terminology.AuditChangeType.Rubric(tc.wantCode)
			if !ok {
				t.Fatalf("code %q is not in the pinned audit-change-type group, so this table row is stale", tc.wantCode)
			}
			if got := valueOf(ca, "change_type"); got != wantRubric {
				t.Errorf("change_type value = %q, want the pinned rubric %q", got, wantRubric)
			}
			uid, ok := v["preceding_version_uid"].(map[string]any)
			if !ok {
				t.Fatalf("preceding_version_uid missing on a %s: %v", tc.name, v)
			}
			if uid["value"] != preceding {
				t.Errorf("preceding_version_uid = %v, want %q", uid["value"], preceding)
			}
			if got := codeOf(v, "lifecycle_state"); got != tc.wantLifecycle {
				t.Errorf("lifecycle_state code = %q, want %q (`complete` unless the operation is a deletion)", got, tc.wantLifecycle)
			}
			if _, has := v["data"]; !has {
				t.Errorf("a %s given a payload must send it under data: %v", tc.name, v)
			}
		})
	}
}

// TestBuilderDeletionWithoutPayload — a deletion given no payload builds for
// each PARTY class, and its version carries no `data` member at all, change
// type and lifecycle state `deleted` (523). REQ-130.
func TestBuilderDeletionWithoutPayload(t *testing.T) {
	cases := []struct {
		name   string
		change contribution.Change
	}{
		{"person", contribution.Deletion[rm.Person](preceding, nil)},
		{"organisation", contribution.Deletion[rm.Organisation](preceding, nil)},
		{"group", contribution.Deletion[rm.Group](preceding, nil)},
		{"agent", contribution.Deletion[rm.Agent](preceding, nil)},
		{"role", contribution.Deletion[rm.Role](preceding, nil)},
	}
	wantKeys := []string{"_type", "commit_audit", "lifecycle_state", "preceding_version_uid"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sub, err := newBuilder().Add(tc.change).Build()
			if err != nil {
				t.Fatalf("Build refused a deletion with no payload: %v", err)
			}
			_, versions := marshalSubmission(t, sub)
			v := versions[0]
			// Presence is judged on the key: a `"data":null` member decodes
			// to a nil value but is still a member.
			if raw, has := v["data"]; has {
				t.Errorf("version carries a `data` member (%v); a deletion without a payload must omit it", raw)
			}
			if got := versionKeys(v); !slices.Equal(got, wantKeys) {
				t.Errorf("version members = %v, want exactly %v", got, wantKeys)
			}
			if got := codeOf(commitAudit(t, v), "change_type"); got != "523" {
				t.Errorf("commit_audit.change_type code = %q, want 523", got)
			}
			if got := codeOf(v, "lifecycle_state"); got != "523" {
				t.Errorf("lifecycle_state code = %q, want 523 (a deletion defaults to deleted)", got)
			}
		})
	}
}

// TestBuilderLifecycleStateOverride — a per-version lifecycle state reaches
// the body, replacing a deletion's `deleted` default too. REQ-130.
func TestBuilderLifecycleStateOverride(t *testing.T) {
	person := party[rm.Person](t, "person.json")
	sub, err := newBuilder().
		Add(contribution.Deletion[rm.Person](preceding, nil, ehrcontribution.WithLifecycleState(openehrclient.LifecycleStateComplete))).
		Add(contribution.Creation(person, ehrcontribution.WithLifecycleState(openehrclient.LifecycleStateIncomplete))).
		Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	_, versions := marshalSubmission(t, sub)
	if got := codeOf(versions[0], "lifecycle_state"); got != "532" {
		t.Errorf("versions[0].lifecycle_state = %q, want 532 (the override of a deletion's default)", got)
	}
	if got := codeOf(versions[1], "lifecycle_state"); got != "553" {
		t.Errorf("versions[1].lifecycle_state = %q, want 553", got)
	}
}

// TestBuilderVersionAuditInheritance — a version inherits the batch
// committer, system id, description and audit `_type`, and the EHR leaf's
// version options override each per version. REQ-130.
func TestBuilderVersionAuditInheritance(t *testing.T) {
	person := party[rm.Person](t, "person.json")
	bob := "bob"
	const uid = "3d1a9c14-8f6e-4a2c-9c1c-2b8f0f4a1e77::cdr.example::2"
	sub, err := contribution.NewBuilder().
		WithCommitterName("alice").
		WithSystemID("cdr.example").
		WithDescription("nightly seed").
		WithAuditType(ehrcontribution.AuditTypeUpdateAudit).
		WithChangeType(ehrcontribution.ChangeTypeCreation).
		Add(contribution.Creation(person)).
		Add(contribution.Creation(person,
			ehrcontribution.WithVersionCommitter(&rm.PartyIdentified{Name: &bob}),
			ehrcontribution.WithVersionSystemID("other.system"),
			ehrcontribution.WithVersionDescription("correction"),
			ehrcontribution.WithVersionUID(uid))).
		Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	audit, versions := marshalSubmission(t, sub)
	if audit["_type"] != "UPDATE_AUDIT" {
		t.Errorf("batch audit _type = %v, want UPDATE_AUDIT", audit["_type"])
	}
	inherited := commitAudit(t, versions[0])
	if inherited["_type"] != "UPDATE_AUDIT" || inherited["system_id"] != "cdr.example" {
		t.Errorf("inherited audit = %v, want _type UPDATE_AUDIT and system_id cdr.example", inherited)
	}
	if committer, _ := inherited["committer"].(map[string]any); committer["name"] != "alice" {
		t.Errorf("inherited committer = %v, want alice", inherited["committer"])
	}
	if got := valueOf(inherited, "description"); got != "nightly seed" {
		t.Errorf("inherited description = %q, want %q", got, "nightly seed")
	}
	overridden := commitAudit(t, versions[1])
	if overridden["system_id"] != "other.system" {
		t.Errorf("overridden system_id = %v, want other.system", overridden["system_id"])
	}
	if committer, _ := overridden["committer"].(map[string]any); committer["name"] != "bob" {
		t.Errorf("overridden committer = %v, want bob", overridden["committer"])
	}
	if got := valueOf(overridden, "description"); got != "correction" {
		t.Errorf("overridden description = %q, want %q", got, "correction")
	}
	if got, _ := versions[1]["uid"].(map[string]any); got["value"] != uid {
		t.Errorf("caller-supplied uid = %v, want %q", versions[1]["uid"], uid)
	}
}

// TestBuilderRefusals covers each accumulation error that surfaces at Build
// with no submission returned. REQ-130.
func TestBuilderRefusals(t *testing.T) {
	person := party[rm.Person](t, "person.json")
	cases := []struct {
		name    string
		builder *contribution.Builder
		want    string
	}{
		{name: "no versions", builder: newBuilder(), want: "no versions added"},
		{
			name:    "missing batch change_type",
			builder: contribution.NewBuilder().WithCommitterName("alice").Add(contribution.Creation(person)),
			want:    "change_type is required",
		},
		{
			name: "missing committer",
			builder: contribution.NewBuilder().
				WithChangeType(ehrcontribution.ChangeTypeCreation).
				Add(contribution.Creation(person)),
			want: "committer",
		},
		{
			name:    "unknown batch change_type code",
			builder: newBuilder().WithChangeType(ehrcontribution.ChangeType("999")).Add(contribution.Creation(person)),
			want:    "audit-change-type code",
		},
		{
			name: "wholesale audit with a hand-typed rubric",
			builder: contribution.NewBuilder().WithAudit(ehrcontribution.UpdateAudit{
				Committer: &rm.PartyIdentified{},
				ChangeType: rm.DVCodedText{
					DVText:       rm.DVText{Value: "made up"},
					DefiningCode: rm.CodePhrase{TerminologyID: rm.TerminologyID{Value: "openehr"}, CodeString: "249"},
				},
			}).Add(contribution.Creation(person)),
			want: "pinned rubric",
		},
		{
			name:    "amendment without a preceding uid",
			builder: newBuilder().Add(contribution.Amendment("", person)),
			want:    "preceding version uid",
		},
		{
			name:    "deletion without a preceding uid",
			builder: newBuilder().Add(contribution.Deletion[rm.Person]("", nil)),
			want:    "preceding version uid",
		},
		{
			name:    "creation with a nil payload",
			builder: newBuilder().Add(contribution.Creation[rm.Group](nil)),
			want:    "nil data",
		},
		{
			name:    "modification with a nil payload",
			builder: newBuilder().Add(contribution.Modification[rm.Agent](preceding, nil)),
			want:    "nil data",
		},
		{
			name: "unknown lifecycle code",
			builder: newBuilder().Add(contribution.Creation(person,
				ehrcontribution.WithLifecycleState(openehrclient.LifecycleState("999")))),
			want: "version-lifecycle-state",
		},
		{
			name:    "zero Change",
			builder: newBuilder().Add(contribution.Change{}),
			want:    "zero Change",
		},
		{
			name:    "nil version committer",
			builder: newBuilder().Add(contribution.Creation(person, ehrcontribution.WithVersionCommitter(nil))),
			want:    "WithVersionCommitter: committer is nil",
		},
		{
			name: "version committer held by value, beside a missing change_type",
			builder: contribution.NewBuilder().WithCommitterName("alice").
				Add(contribution.Creation(person, ehrcontribution.WithVersionCommitter(rm.PartySelf{}))),
			want: "WithVersionCommitter: committer is a non-pointer",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sub, err := tc.builder.Build()
			if err == nil {
				t.Fatalf("Build succeeded, want an error mentioning %q", tc.want)
			}
			if sub != nil {
				t.Error("Build returned a submission alongside an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to mention %q", err, tc.want)
			}
		})
	}
}

// TestBuilderBuildIsIdempotent — a second Build repeats the first, and
// mutating the builder afterwards leaves an earlier submission untouched.
// REQ-130.
func TestBuilderBuildIsIdempotent(t *testing.T) {
	person := party[rm.Person](t, "person.json")
	b := newBuilder().Add(contribution.Creation(person))
	first, err := b.Build()
	if err != nil {
		t.Fatalf("first Build: %v", err)
	}
	firstBytes, err := canjson.Marshal(first)
	if err != nil {
		t.Fatalf("marshal first: %v", err)
	}
	second, err := b.Build()
	if err != nil {
		t.Fatalf("second Build: %v", err)
	}
	secondBytes, err := canjson.Marshal(second)
	if err != nil {
		t.Fatalf("marshal second: %v", err)
	}
	if string(firstBytes) != string(secondBytes) {
		t.Errorf("Build is not idempotent:\n first: %s\nsecond: %s", firstBytes, secondBytes)
	}
	b.WithSystemID("other.system").Add(contribution.Creation(person))
	afterBytes, err := canjson.Marshal(first)
	if err != nil {
		t.Fatalf("re-marshal first: %v", err)
	}
	if string(afterBytes) != string(firstBytes) {
		t.Errorf("mutating the Builder changed an already-built Submission:\nbefore: %s\n after: %s", firstBytes, afterBytes)
	}
}

// TestBuilderMixesPartyClasses — all five classes coexist in one batch, each
// keeping its own `_type`. REQ-130.
func TestBuilderMixesPartyClasses(t *testing.T) {
	sub, err := newBuilder().
		Add(contribution.Creation(party[rm.Person](t, "person.json"))).
		Add(contribution.Creation(party[rm.Organisation](t, "organisation.json"))).
		Add(contribution.Creation(party[rm.Group](t, "group.json"))).
		Add(contribution.Creation(party[rm.Agent](t, "agent.json"))).
		Add(contribution.Creation(party[rm.Role](t, "role.json"))).
		Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	_, versions := marshalSubmission(t, sub)
	want := []string{"PERSON", "ORGANISATION", "GROUP", "AGENT", "ROLE"}
	if len(versions) != len(want) {
		t.Fatalf("len(versions) = %d, want %d", len(versions), len(want))
	}
	for i, w := range want {
		data, _ := versions[i]["data"].(map[string]any)
		if data["_type"] != w {
			t.Errorf("versions[%d].data._type = %v, want %s", i, data["_type"], w)
		}
	}
}

// TestBuilderNilReceiverNeverPanics — no caller input, a nil Builder
// included, panics the library (REQ-130 § Builder contract).
func TestBuilderNilReceiverNeverPanics(t *testing.T) {
	var b *contribution.Builder
	sub, err := b.WithCommitterName("alice").
		WithCommitter(&rm.PartySelf{}).
		WithSystemID("s").
		WithDescription("d").
		WithAuditType(ehrcontribution.AuditTypeUpdateAudit).
		WithAudit(ehrcontribution.UpdateAudit{}).
		WithChangeType(ehrcontribution.ChangeTypeCreation).
		Add(contribution.Creation(party[rm.Person](t, "person.json"))).
		Build()
	if err == nil {
		t.Fatalf("nil Builder built a submission: %+v", sub)
	}
	if sub != nil {
		t.Error("nil Builder returned a submission alongside an error")
	}
}
