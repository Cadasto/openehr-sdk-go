package contribution_test

import (
	"encoding/json"
	"maps"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/client/demographic/contribution"
	ehrcontribution "github.com/cadasto/openehr-sdk-go/openehr/client/ehr/contribution"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/canjson"
	"github.com/cadasto/openehr-sdk-go/smart/discovery"
	"github.com/cadasto/openehr-sdk-go/transport"
)

// preceding is the version a non-creation change follows.
const preceding = "8849182c-82ad-4088-a07f-48ead4180515::cdr.example::1"

func newClient(t *testing.T, srv *httptest.Server) *transport.Client {
	t.Helper()
	cat, _ := discovery.NewStaticCatalog(discovery.StaticConfig{
		Issuer: "https://test.example.com",
		Services: map[string]discovery.ServiceEntry{
			discovery.ServiceIDOpenEHRRest: {
				BaseURL:     discovery.MustParseURL(srv.URL + "/openehr/v1"),
				SpecVersion: discovery.SpecVersionPin,
			},
		},
	})
	c, err := transport.New(cat, transport.WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// fixture reads a vendored Demographic fixture by file name.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	_, src, _, _ := runtime.Caller(0)
	path := filepath.Join(filepath.Dir(src), "..", "..", "..", "..", "testkit", "corpus", "its_rest", "demographic", name)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %q: %v", path, err)
	}
	return b
}

// party decodes a vendored PARTY fixture into its concrete class.
func party[T any](t *testing.T, name string) *T {
	t.Helper()
	var v T
	if err := canjson.Unmarshal(fixture(t, name), &v); err != nil {
		t.Fatalf("decode fixture %q: %v", name, err)
	}
	return &v
}

// newBuilder returns a builder with the two audit fields the pin marks
// required already set, so each test states only what it is about.
func newBuilder() *contribution.Builder {
	return contribution.NewBuilder().
		WithCommitterName("alice").
		WithSystemID("cdr.example").
		WithChangeType(ehrcontribution.ChangeTypeCreation)
}

// marshalSubmission renders sub through the canonical-JSON path the wire
// uses and decodes it back into generic maps, so the assertions read the
// bytes a CDR would receive.
func marshalSubmission(t *testing.T, sub *contribution.Submission) (audit map[string]any, versions []map[string]any) {
	t.Helper()
	b, err := canjson.Marshal(sub)
	if err != nil {
		t.Fatalf("canjson.Marshal: %v", err)
	}
	var body struct {
		Audit    map[string]any   `json:"audit"`
		Versions []map[string]any `json:"versions"`
	}
	if err := json.Unmarshal(b, &body); err != nil {
		t.Fatalf("not valid JSON: %v\n%s", err, b)
	}
	return body.Audit, body.Versions
}

// codedField reads one member of a DV_CODED_TEXT held under field: its
// `value`, or its defining_code's `code_string` or terminology id.
func codedField(m map[string]any, field, member string) string {
	ct, ok := m[field].(map[string]any)
	if !ok {
		return ""
	}
	if member == "value" {
		s, _ := ct["value"].(string)
		return s
	}
	dc, ok := ct["defining_code"].(map[string]any)
	if !ok {
		return ""
	}
	if member == "terminology" {
		tid, _ := dc["terminology_id"].(map[string]any)
		s, _ := tid["value"].(string)
		return s
	}
	s, _ := dc["code_string"].(string)
	return s
}

func codeOf(m map[string]any, field string) string  { return codedField(m, field, "code") }
func valueOf(m map[string]any, field string) string { return codedField(m, field, "value") }
func termOf(m map[string]any, field string) string  { return codedField(m, field, "terminology") }

// versionKeys returns the member names of one decoded version, sorted.
func versionKeys(v map[string]any) []string {
	return slices.Sorted(maps.Keys(v))
}

// commitAudit returns a version's decoded commit_audit, failing the test when
// it is absent.
func commitAudit(t *testing.T, v map[string]any) map[string]any {
	t.Helper()
	ca, ok := v["commit_audit"].(map[string]any)
	if !ok {
		t.Fatalf("commit_audit missing: %v", v)
	}
	return ca
}

// personCreation builds a one-version submission creating the vendored
// PERSON.
func personCreation(t *testing.T) *contribution.Submission {
	t.Helper()
	sub, err := newBuilder().Add(contribution.Creation(party[rm.Person](t, "person.json"))).Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return sub
}
