package contribution_test

import (
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	openehrclient "github.com/cadasto/openehr-sdk-go/openehr/client"
	"github.com/cadasto/openehr-sdk-go/openehr/client/demographic/contribution"
	ehrcontribution "github.com/cadasto/openehr-sdk-go/openehr/client/ehr/contribution"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/transport"
)

const contributionUID = "0826851c-c4c2-4d61-92b9-410fb8275ff0"

// contributionFixture is a persisted demographic CONTRIBUTION: its
// `versions[]` are OBJECT_REFs, unlike the submission body.
const contributionFixture = `{
  "_type": "CONTRIBUTION",
  "uid": {"_type": "HIER_OBJECT_ID", "value": "0826851c-c4c2-4d61-92b9-410fb8275ff0"},
  "audit": {
    "_type": "AUDIT_DETAILS",
    "system_id": "cdr.example",
    "time_committed": {"_type": "DV_DATE_TIME", "value": "2026-12-19T10:00:00Z"},
    "committer": {"_type": "PARTY_IDENTIFIED", "name": "alice"},
    "change_type": {
      "_type": "DV_CODED_TEXT",
      "value": "creation",
      "defining_code": {"_type": "CODE_PHRASE", "terminology_id": {"_type": "TERMINOLOGY_ID", "value": "openehr"}, "code_string": "249"}
    }
  },
  "versions": [
    {"_type": "OBJECT_REF", "namespace": "local", "type": "PERSON",
     "id": {"_type": "OBJECT_VERSION_ID", "value": "8849182c-82ad-4088-a07f-48ead4180515::cdr.example::1"}}
  ]
}`

// TestCommitRequestShape pins the demographic commit's wire request:
// POST /demographic/contribution, a `Prefer: return=minimal` default, and a
// body carrying the PARTY inline under each version's `data`. A minimal
// write returns no Contribution and the Location as metadata. REQ-130,
// REQ-094.
func TestCommitRequestShape(t *testing.T) {
	var captured *http.Request
	var capturedBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = r.Clone(r.Context())
		capturedBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Location", "/demographic/contribution/"+contributionUID)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	out, meta, err := contribution.Commit(t.Context(), newClient(t, srv), personCreation(t))
	if err != nil {
		t.Fatal(err)
	}
	if out != nil {
		t.Errorf("Commit returned %+v on a minimal write, want nil", out)
	}
	if captured.Method != http.MethodPost {
		t.Errorf("method = %q, want POST", captured.Method)
	}
	if want := "/openehr/v1/demographic/contribution"; captured.URL.Path != want {
		t.Errorf("path = %q, want %q", captured.URL.Path, want)
	}
	if got := captured.Header.Get("Prefer"); got != "return=minimal" {
		t.Errorf("Prefer = %q, want return=minimal by default", got)
	}
	if meta == nil || meta.VersionUID != contributionUID {
		t.Errorf("metadata = %+v, want the Location's uid %q", meta, contributionUID)
	}
	var body struct {
		Type     string           `json:"_type"`
		Audit    map[string]any   `json:"audit"`
		Versions []map[string]any `json:"versions"`
	}
	if err := json.Unmarshal(capturedBody, &body); err != nil {
		t.Fatalf("body is not valid JSON: %v\n%s", err, capturedBody)
	}
	if body.Type != "" {
		t.Errorf("the contribution body has no class envelope, got _type %q", body.Type)
	}
	if body.Audit["_type"] != "AUDIT_DETAILS" || body.Audit["system_id"] != "cdr.example" {
		t.Errorf("audit = %v, want _type AUDIT_DETAILS and system_id cdr.example", body.Audit)
	}
	if len(body.Versions) != 1 || body.Versions[0]["_type"] != "ORIGINAL_VERSION" {
		t.Fatalf("versions = %v, want one ORIGINAL_VERSION", body.Versions)
	}
	data, _ := body.Versions[0]["data"].(map[string]any)
	if data["_type"] != "PERSON" {
		t.Errorf("versions[0].data._type = %v, want PERSON inline", data["_type"])
	}
}

// TestCommitPrefer — a caller's Prefer reaches the request. REQ-094.
func TestCommitPrefer(t *testing.T) {
	var prefer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prefer = r.Header.Get("Prefer")
		w.Header().Set("Location", "/demographic/contribution/"+contributionUID)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"uid":"x"}`))
	}))
	defer srv.Close()
	out, meta, err := contribution.Commit(t.Context(), newClient(t, srv), personCreation(t),
		contribution.WithPrefer(transport.PreferIdentifier), nil)
	if err != nil {
		t.Fatalf("identifier write: %v", err)
	}
	if prefer != "return=identifier" {
		t.Errorf("Prefer = %q, want return=identifier", prefer)
	}
	// The identifier slot is never filled from a body: the metadata comes
	// from the headers.
	if openehrclient.HasResource(out) || meta == nil {
		t.Errorf("identifier write = %+v, %+v; want no Contribution and header metadata", out, meta)
	}
}

// TestCommitRepresentation — under `Prefer: return=representation` the
// persisted CONTRIBUTION in the response is decoded and returned with the
// commit metadata. REQ-094.
func TestCommitRepresentation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/demographic/contribution/"+contributionUID)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(contributionFixture))
	}))
	defer srv.Close()
	out, meta, err := contribution.Commit(t.Context(), newClient(t, srv), personCreation(t),
		contribution.WithPrefer(transport.PreferRepresentation))
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.UID.Value != contributionUID {
		t.Fatalf("Contribution = %+v, want uid %q", out, contributionUID)
	}
	if len(out.Versions) != 1 {
		t.Fatalf("len(versions) = %d, want 1", len(out.Versions))
	}
	if ref, ok := out.Versions[0].(*rm.ObjectRef); !ok || ref.Type != "PERSON" {
		t.Errorf("versions[0] = %#v, want an OBJECT_REF to a PERSON", out.Versions[0])
	}
	if meta == nil || meta.VersionUID != contributionUID {
		t.Errorf("metadata = %+v, want uid %q", meta, contributionUID)
	}
}

// TestCommitNoRepresentation — an empty, null or undecodable 2xx body under
// `Prefer: return=representation` is a NoRepresentationError carrying the
// commit metadata, never a silent success, and never a
// *transport.DecodeError: the server has already committed the batch.
// REQ-094, REQ-151.
func TestCommitNoRepresentation(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		wantShape bool
	}{
		{name: "empty", body: "", wantShape: true},
		{name: "null", body: "null", wantShape: true},
		{name: "undecodable", body: "}{ not json"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", "/demographic/contribution/"+contributionUID)
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			out, meta, err := contribution.Commit(t.Context(), newClient(t, srv), personCreation(t),
				contribution.WithPrefer(transport.PreferRepresentation))
			nre, ok := errors.AsType[*openehrclient.NoRepresentationError](err)
			if !ok {
				t.Fatalf("err = %v, want *NoRepresentationError", err)
			}
			if got := errors.Is(err, transport.ErrInvalidShape); got != tc.wantShape {
				t.Errorf("errors.Is(err, ErrInvalidShape) = %v, want %v", got, tc.wantShape)
			}
			if !tc.wantShape {
				if _, ok := errors.AsType[*jsontext.SyntacticError](err); !ok {
					t.Errorf("decode cause not in the chain: %v", err)
				}
			}
			if de, ok := errors.AsType[*transport.DecodeError](err); ok {
				t.Errorf("Commit's committed-but-unusable body surfaced as *transport.DecodeError (%v)", de)
			}
			if out != nil {
				t.Errorf("Contribution = %+v, want nil", out)
			}
			if meta == nil || nre.Meta == nil || meta.VersionUID != contributionUID {
				t.Errorf("commit metadata lost: meta=%+v nre.Meta=%+v", meta, nre.Meta)
			}
		})
	}
}

// TestCommitMapsVersionConflict — a 409 matches ErrVersionConflict and stays
// a wire error, not a NoRepresentationError. REQ-093.
func TestCommitMapsVersionConflict(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"message":"batch conflict"}`))
	}))
	defer srv.Close()
	_, _, err := contribution.Commit(t.Context(), newClient(t, srv), personCreation(t),
		contribution.WithPrefer(transport.PreferRepresentation))
	if !errors.Is(err, transport.ErrVersionConflict) {
		t.Errorf("err = %v, want ErrVersionConflict", err)
	}
	if _, ok := errors.AsType[*openehrclient.NoRepresentationError](err); ok {
		t.Error("a wire failure must not be a NoRepresentationError")
	}
}

// TestCommitRefusesBadInputsBeforeAnyRequest — a nil batch, and one Validate
// refuses (an EHR-class wrapper among them), fail with ErrInvalidConfig and
// issue no request. REQ-130.
func TestCommitRefusesBadInputsBeforeAnyRequest(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	c := newClient(t, srv)
	cases := []struct {
		name  string
		batch *contribution.Submission
	}{
		{name: "nil batch"},
		{name: "empty batch", batch: &contribution.Submission{Audit: newAudit()}},
		{name: "EHR wrapper", batch: &contribution.Submission{Audit: newAudit(), Versions: []ehrcontribution.CommitVersion{
			original(&rm.Folder{Name: rm.DVText{Value: "Encounters"}}),
		}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := contribution.Commit(t.Context(), c, tc.batch)
			if !errors.Is(err, transport.ErrInvalidConfig) {
				t.Errorf("err = %v, want ErrInvalidConfig", err)
			}
		})
	}
	if requests != 0 {
		t.Errorf("issued %d request(s), want none", requests)
	}
}

// TestGet pins the demographic contribution read: GET
// /demographic/contribution/{contribution_uid} in canonical JSON, decoded as
// the persisted CONTRIBUTION. REQ-174.
func TestGet(t *testing.T) {
	var captured *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = r.Clone(r.Context())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(contributionFixture))
	}))
	defer srv.Close()
	out, _, err := contribution.Get(t.Context(), newClient(t, srv), contributionUID)
	if err != nil {
		t.Fatal(err)
	}
	if captured.Method != http.MethodGet {
		t.Errorf("method = %q, want GET", captured.Method)
	}
	if want := "/openehr/v1/demographic/contribution/" + contributionUID; captured.URL.Path != want {
		t.Errorf("path = %q, want %q", captured.URL.Path, want)
	}
	if got := captured.Header.Get("Accept"); got != "application/json" {
		t.Errorf("Accept = %q, want application/json", got)
	}
	if out == nil || out.UID.Value != contributionUID || len(out.Versions) != 1 || out.Audit == nil {
		t.Fatalf("Contribution = %+v, want the fixture decoded", out)
	}
	if ref, ok := out.Versions[0].(*rm.ObjectRef); !ok || ref.Type != "PERSON" {
		t.Errorf("versions[0] = %#v, want an OBJECT_REF to a PERSON", out.Versions[0])
	}
}

// TestGetRefusesAnEmptyUIDBeforeAnyRequest — an empty contribution uid fails
// with ErrInvalidConfig and issues no request. REQ-174.
func TestGetRefusesAnEmptyUIDBeforeAnyRequest(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
	}))
	defer srv.Close()
	_, _, err := contribution.Get(t.Context(), newClient(t, srv), "")
	if !errors.Is(err, transport.ErrInvalidConfig) {
		t.Errorf("err = %v, want ErrInvalidConfig", err)
	}
	if requests != 0 {
		t.Errorf("issued %d request(s), want none", requests)
	}
}

// TestGetUndecodableIsDecodeError — a 200 whose body is not a CONTRIBUTION
// is a *transport.DecodeError naming the route, with the response metadata
// beside it. REQ-174, REQ-151.
func TestGetUndecodableIsDecodeError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("}{ not json"))
	}))
	defer srv.Close()
	out, meta, err := contribution.Get(t.Context(), newClient(t, srv), contributionUID)
	de, ok := errors.AsType[*transport.DecodeError](err)
	if !ok {
		t.Fatalf("err = %T (%v), want *transport.DecodeError", err, err)
	}
	if de.Route != "/demographic/contribution/{contribution_uid}" {
		t.Errorf("DecodeError.Route = %q, want the contribution read's route template", de.Route)
	}
	if out != nil {
		t.Errorf("Contribution = %+v, want nil", out)
	}
	if meta == nil {
		t.Error("response metadata must arrive beside a decode failure")
	}
}

// TestGetMapsNotFound — a 404 matches ErrNotFound. REQ-174, REQ-093.
func TestGetMapsNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"no such contribution"}`))
	}))
	defer srv.Close()
	_, _, err := contribution.Get(t.Context(), newClient(t, srv), "missing")
	if !errors.Is(err, transport.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

// TestRepositoryRoutes — the Repository reaches the same two routes as the
// package functions. REQ-130, REQ-174.
func TestRepositoryRoutes(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(contributionFixture))
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	repo := contribution.NewRepository(newClient(t, srv))
	if _, _, err := repo.Commit(t.Context(), personCreation(t)); err != nil {
		t.Fatalf("Repository.Commit: %v", err)
	}
	if _, _, err := repo.Get(t.Context(), contributionUID); err != nil {
		t.Fatalf("Repository.Get: %v", err)
	}
	want := []string{
		"POST /openehr/v1/demographic/contribution",
		"GET /openehr/v1/demographic/contribution/" + contributionUID,
	}
	if len(paths) != len(want) || paths[0] != want[0] || paths[1] != want[1] {
		t.Errorf("requests = %v, want %v", paths, want)
	}
}
