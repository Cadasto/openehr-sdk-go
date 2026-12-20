package demographicprobes_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/client/demographic"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/sandbox"
	"github.com/cadasto/openehr-sdk-go/testkit/probe"
	demographicprobes "github.com/cadasto/openehr-sdk-go/testkit/probes/demographic"
	"github.com/cadasto/openehr-sdk-go/transport"
)

func newClient(t *testing.T, b *sandbox.Backend) *transport.Client {
	t.Helper()
	c, err := probe.NewClient("https://sandbox.local/openehr/v1", b.HTTPClient(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	_, src, _, _ := runtime.Caller(0)
	path := filepath.Join(filepath.Dir(src), "..", "..", "corpus", "its_rest", "demographic", name)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %q: %v", path, err)
	}
	return b
}

// partyBody is one PARTY in both canonical formats: its canonical JSON, its
// canonical XML, and its class, which the XML version envelope names on
// its `data` element.
type partyBody struct {
	json  []byte
	xml   []byte
	class string
}

// partyFixture reads the corpus PARTY name (e.g. "person") in both formats.
func partyFixture(t *testing.T, name, class string) partyBody {
	t.Helper()
	return partyBody{json: fixture(t, name+".json"), xml: fixture(t, name+".xml"), class: class}
}

// xmlVersionEnvelope wraps partyXML, a canonical XML PARTY as canxml writes
// it, as the `data` of an ORIGINAL_VERSION, with an xsi:type naming class.
func xmlVersionEnvelope(partyXML []byte, class string) []byte {
	s := string(partyXML)
	open := strings.IndexByte(s, '>')
	closeTag := strings.LastIndex(s, "</")
	attrs := s[strings.IndexByte(s, ' '):open]
	attrs = strings.Replace(attrs, ` xmlns="http://schemas.openehr.org/v1"`, "", 1)
	attrs = strings.Replace(attrs, ` xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"`, "", 1)
	return fmt.Appendf(nil,
		`<original_version xmlns="http://schemas.openehr.org/v1" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">`+
			`<uid><value>%s::cdr::1</value></uid><data xsi:type="%s"%s>%s</data></original_version>`,
		demographicprobes073VOID, class, attrs, s[open+1:closeTag])
}

// partyEchoBackend serves the typed PARTY body for typed reads and writes,
// and wraps the version body in an ORIGINAL_VERSION envelope on the version
// sub-path, each in format f, so one fixture drives the whole create → get →
// get-version round-trip the probe asserts. A request that does not ask for
// f, or a write that does not send f, is answered 406, so a probe that
// ignores the format fails.
func partyEchoBackend(f demographic.Format, typed, version partyBody) *sandbox.Backend {
	return sandbox.Scripted(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != f.MediaType() || r.Method == http.MethodPost && r.Header.Get("Content-Type") != f.MediaType() {
			w.WriteHeader(http.StatusNotAcceptable)
			return
		}
		w.Header().Set("ETag", `"`+string(demographicprobes073VOID)+`::cdr::1"`)
		w.Header().Set("Location", r.URL.Path)
		xmlAsked := f == demographic.FormatXML
		if strings.Contains(r.URL.Path, "/version") {
			if xmlAsked {
				_, _ = w.Write(xmlVersionEnvelope(version.xml, version.class))
				return
			}
			env := fmt.Sprintf(
				`{"_type":"ORIGINAL_VERSION","uid":{"_type":"OBJECT_VERSION_ID","value":"%s::cdr::1"},"data":%s}`,
				demographicprobes073VOID, version.json,
			)
			_, _ = w.Write([]byte(env))
			return
		}
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
		}
		if xmlAsked {
			_, _ = w.Write(typed.xml)
			return
		}
		_, _ = w.Write(typed.json)
	})
}

// formats are the two representations PROBE-073 runs in.
var formats = []demographic.Format{demographic.FormatJSON, demographic.FormatXML}

// demographicprobes073VOID mirrors the probe's fixed versioned-object id for
// the version-envelope uid the fake server emits.
const demographicprobes073VOID = "demographic-probe-vo-1"

// REQ-050: PROBE-073 round-trips every PARTY type through the
// 1.1.0 demographic endpoints, in canonical JSON and, under REQ-173, in
// canonical XML.
func TestProbe073DemographicRoundTrip(t *testing.T) {
	cases := []struct {
		party rm.Party
		typ   demographic.Type
		class string
	}{
		{&rm.Person{Name: rm.DVText{Value: "Jane Doe"}}, demographic.Person, "PERSON"},
		{&rm.Organisation{Name: rm.DVText{Value: "Acme Hospital"}}, demographic.Organisation, "ORGANISATION"},
		{&rm.Group{Name: rm.DVText{Value: "Cardiology Team"}}, demographic.Group, "GROUP"},
		{&rm.Agent{Name: rm.DVText{Value: "Triage Bot"}}, demographic.Agent, "AGENT"},
		{&rm.Role{Name: rm.DVText{Value: "Attending Physician"}}, demographic.Role, "ROLE"},
	}
	for _, f := range formats {
		for _, tc := range cases {
			t.Run(f.String()+"/"+string(tc.typ), func(t *testing.T) {
				body := partyFixture(t, string(tc.typ), tc.class)
				b := partyEchoBackend(f, body, body)

				r, err := demographicprobes.Probe073DemographicRoundTrip(
					context.Background(), newClient(t, b), tc.party, tc.typ, f,
				)
				if err != nil {
					t.Fatalf("Probe073: %v", err)
				}
				if r.Status != "pass" {
					t.Fatalf("Probe073 status=%q detail=%q", r.Status, r.Detail)
				}
				if r.Probe != "PROBE-073" {
					t.Errorf("probe id = %q, want PROBE-073", r.Probe)
				}
			})
		}
	}
}

// TestProbe073DetectsTypeDrift confirms the probe fails at the create hop
// when the wire body's discriminator does not round-trip to the input
// party's concrete type: its `_type` in JSON, the root element's `xsi:type`
// in XML.
func TestProbe073DetectsTypeDrift(t *testing.T) {
	for _, f := range formats {
		t.Run(f.String(), func(t *testing.T) {
			// Server returns a PERSON body, but the probe is told to expect an ORGANISATION.
			person := partyFixture(t, "person", "PERSON")
			person.xml = []byte(strings.Replace(string(person.xml), "<person ", `<person xsi:type="PERSON" `, 1))
			b := partyEchoBackend(f, person, person)

			r, err := demographicprobes.Probe073DemographicRoundTrip(
				context.Background(), newClient(t, b),
				&rm.Organisation{Name: rm.DVText{Value: "x"}}, demographic.Organisation, f,
			)
			if err != nil {
				t.Fatalf("Probe073: %v", err)
			}
			if r.Status != "fail" {
				t.Fatalf("expected fail on type drift, got status=%q", r.Status)
			}
			if !strings.Contains(r.Detail, "create") {
				t.Errorf("detail %q should reference the create hop", r.Detail)
			}
		})
	}
}

// TestProbe073DetectsVersionDataDrift drives a server whose typed body matches
// the input (PERSON) but whose ORIGINAL_VERSION envelope `data` drifts to a
// different concrete type, in either format. Create/Get pass; only the
// VERSION-envelope hop, whose `data` is decoded by its discriminator, must
// catch the drift.
func TestProbe073DetectsVersionDataDrift(t *testing.T) {
	for _, f := range formats {
		t.Run(f.String(), func(t *testing.T) {
			b := partyEchoBackend(f, partyFixture(t, "person", "PERSON"), partyFixture(t, "organisation", "ORGANISATION"))

			r, err := demographicprobes.Probe073DemographicRoundTrip(
				context.Background(), newClient(t, b),
				&rm.Person{Name: rm.DVText{Value: "Jane Doe"}}, demographic.Person, f,
			)
			if err != nil {
				t.Fatalf("Probe073: %v", err)
			}
			if r.Status != "fail" {
				t.Fatalf("expected fail on VERSION-data drift, got status=%q", r.Status)
			}
			if !strings.Contains(r.Detail, "VERSION") {
				t.Errorf("detail %q should reference the VERSION hop", r.Detail)
			}
		})
	}
}

// probe113UID is the persisted contribution the PROBE-113 read asks for.
const probe113UID = "0826851c-c4c2-4d61-92b9-410fb8275ff0"

// probe113Contribution is the persisted demographic CONTRIBUTION the PROBE-113
// read is answered with: its versions[] are OBJECT_REFs to the versions the
// server assigned, each with its own id, namespace and type, so a decode that
// mixes them up shows.
const probe113Contribution = `{
  "_type": "CONTRIBUTION",
  "uid": {"_type": "HIER_OBJECT_ID", "value": "0826851c-c4c2-4d61-92b9-410fb8275ff0"},
  "audit": {
    "_type": "AUDIT_DETAILS",
    "system_id": "cdr.example",
    "time_committed": {"_type": "DV_DATE_TIME", "value": "2026-12-19T10:00:00Z"},
    "committer": {"_type": "PARTY_IDENTIFIED", "name": "probe-113"},
    "change_type": {
      "_type": "DV_CODED_TEXT",
      "value": "unknown",
      "defining_code": {"_type": "CODE_PHRASE", "terminology_id": {"_type": "TERMINOLOGY_ID", "value": "openehr"}, "code_string": "253"}
    }
  },
  "versions": [
    {"_type": "OBJECT_REF", "namespace": "local", "type": "PERSON",
     "id": {"_type": "OBJECT_VERSION_ID", "value": "8849182c-82ad-4088-a07f-48ead4180515::cdr.example::2"}},
    {"_type": "OBJECT_REF", "namespace": "demographic", "type": "ORGANISATION",
     "id": {"_type": "OBJECT_VERSION_ID", "value": "3c1f2a7e-5b9d-4e60-8a13-6f4d2c8b9e01::cdr.example::2"}},
    {"_type": "OBJECT_REF", "namespace": "local", "type": "ROLE",
     "id": {"_type": "OBJECT_VERSION_ID", "value": "b7e4d2a0-1c3f-4a5b-9e8d-7f6a5b4c3d2e::cdr.example::1"}}
  ]
}`

// probe113Inputs reads the five vendored PARTY payloads and names the
// contribution the read is answered with.
func probe113Inputs(t *testing.T) demographicprobes.Probe113Inputs {
	t.Helper()
	return demographicprobes.Probe113Inputs{
		Person:          fixture(t, "person.json"),
		Organisation:    fixture(t, "organisation.json"),
		Group:           fixture(t, "group.json"),
		Agent:           fixture(t, "agent.json"),
		Role:            fixture(t, "role.json"),
		ContributionUID: probe113UID,
		Contribution:    []byte(probe113Contribution),
	}
}

// probe113Recording returns a backend that records each request it receives,
// its body read into a fresh reader, and then answers the commit with 201 and
// the read of probe113UID with served; anything else gets 404. rewrite, when
// set, decides what is recorded for a request: a changed copy, nothing, or
// more than one entry. That plants a client that sent something else without
// touching what the backend serves.
func probe113Recording(t *testing.T, served []byte, rewrite func(*http.Request) []*http.Request) (*sandbox.Backend, func() []*http.Request) {
	t.Helper()
	var (
		mu   sync.Mutex
		reqs []*http.Request
	)
	b := sandbox.Scripted(func(w http.ResponseWriter, r *http.Request) {
		var body []byte
		if r.Body != nil {
			var err error
			if body, err = io.ReadAll(r.Body); err != nil {
				t.Errorf("read the request body: %v", err)
			}
		}
		rec := r.Clone(r.Context())
		rec.Body = io.NopCloser(bytes.NewReader(body))
		seen := []*http.Request{rec}
		if rewrite != nil {
			seen = rewrite(rec)
		}
		mu.Lock()
		reqs = append(reqs, seen...)
		mu.Unlock()

		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/demographic/contribution"):
			w.Header().Set("Location", r.URL.Path+"/"+probe113UID)
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/demographic/contribution/"+probe113UID):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(served)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	snap := func() []*http.Request {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(reqs)
	}
	return b, snap
}

// REQ-130, REQ-174: PROBE-113 commits a builder-assembled batch over the five
// PARTY classes on POST /demographic/contribution and reads a contribution
// back on GET /demographic/contribution/{contribution_uid}.
func TestProbe113DemographicContribution(t *testing.T) {
	b, snap := probe113Recording(t, []byte(probe113Contribution), nil)

	r, err := demographicprobes.Probe113DemographicContribution(t.Context(), newClient(t, b), snap, probe113Inputs(t))
	if err != nil {
		t.Fatalf("Probe113: %v", err)
	}
	if r.Status != "pass" {
		t.Fatalf("PROBE-113 = %s: %s", r.Status, r.Detail)
	}
	if r.Probe != "PROBE-113" {
		t.Errorf("probe id = %q, want PROBE-113", r.Probe)
	}
	if n := len(snap()); n != 2 {
		t.Errorf("the backend saw %d requests, want 2 (the commit and the read)", n)
	}
}

// onCommit returns a rewrite that applies change to the decoded body of the
// commit, standing in for a client that put that body on the wire. Other
// requests are recorded as received.
func onCommit(t *testing.T, change func(body map[string]any)) func(*http.Request) []*http.Request {
	t.Helper()
	return func(r *http.Request) []*http.Request {
		if r.Method != http.MethodPost {
			return []*http.Request{r}
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read the recorded commit body: %v", err)
		}
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("the recorded commit body is not JSON: %v", err)
		}
		change(body)
		out, err := json.Marshal(body)
		if err != nil {
			t.Errorf("re-encode the planted commit body: %v", err)
		}
		r.Body = io.NopCloser(bytes.NewReader(out))
		return []*http.Request{r}
	}
}

// onVersion returns a rewrite that applies change to the commit body's
// versions[i].
func onVersion(t *testing.T, i int, change func(v map[string]any)) func(*http.Request) []*http.Request {
	t.Helper()
	return onCommit(t, func(body map[string]any) {
		versions, _ := body["versions"].([]any)
		if i >= len(versions) {
			t.Errorf("the commit body has %d versions; cannot plant on versions[%d]", len(versions), i)
			return
		}
		v, _ := versions[i].(map[string]any)
		change(v)
	})
}

// onMethod returns a rewrite that applies change to every recorded request
// using method.
func onMethod(method string, change func(*http.Request) []*http.Request) func(*http.Request) []*http.Request {
	return func(r *http.Request) []*http.Request {
		if r.Method != method {
			return []*http.Request{r}
		}
		return change(r)
	}
}

// coded returns a DV_CODED_TEXT member in the openEHR terminology.
func coded(value, code string) map[string]any {
	return map[string]any{
		"_type": "DV_CODED_TEXT",
		"value": value,
		"defining_code": map[string]any{
			"_type":          "CODE_PHRASE",
			"terminology_id": map[string]any{"_type": "TERMINOLOGY_ID", "value": "openehr"},
			"code_string":    code,
		},
	}
}

// TestProbe113FlagsBrokenWire pins one can-fail plant per PROBE-113 check
// (REQ-130, REQ-174). A recorder plant changes what the probe sees reach the
// wire, standing in for a client that sent another request; a served plant
// changes what the server answers the read with. Each case names what its
// Detail must say, so a case that starts failing for another reason shows.
func TestProbe113FlagsBrokenWire(t *testing.T) {
	versionUID := func(value string) map[string]any {
		return map[string]any{"_type": "OBJECT_VERSION_ID", "value": value}
	}
	cases := []struct {
		name       string
		rewrite    func(*http.Request) []*http.Request
		served     string
		wantDetail string
	}{
		{
			name:       "a creation's data names another class",
			rewrite:    onVersion(t, 0, func(v map[string]any) { v["data"].(map[string]any)["_type"] = "ORGANISATION" }),
			wantDetail: "data._type = ORGANISATION, want PERSON",
		},
		{
			name:       "a creation's payload is dropped",
			rewrite:    onVersion(t, 2, func(v map[string]any) { delete(v, "data") }),
			wantDetail: "data is missing",
		},
		{
			name: "a creation gains preceding_version_uid",
			rewrite: onVersion(t, 1, func(v map[string]any) {
				v["preceding_version_uid"] = versionUID("3c1f2a7e-5b9d-4e60-8a13-6f4d2c8b9e01::cdr.example::1")
			}),
			wantDetail: "a creation follows no version",
		},
		{
			name:       "the modification loses preceding_version_uid",
			rewrite:    onVersion(t, 5, func(v map[string]any) { delete(v, "preceding_version_uid") }),
			wantDetail: "missing preceding_version_uid",
		},
		{
			name: "the deletion follows another version",
			rewrite: onVersion(t, 6, func(v map[string]any) {
				v["preceding_version_uid"] = versionUID("3c1f2a7e-5b9d-4e60-8a13-6f4d2c8b9e01::cdr.example::9")
			}),
			wantDetail: "preceding_version_uid = ",
		},
		{
			name:       "the modification carries the amendment code",
			rewrite:    onVersion(t, 5, func(v map[string]any) { v["commit_audit"].(map[string]any)["change_type"] = coded("amendment", "250") }),
			wantDetail: `change_type code = "250", want "251"`,
		},
		{
			name:       "a change type with a hand-typed rubric",
			rewrite:    onVersion(t, 3, func(v map[string]any) { v["commit_audit"].(map[string]any)["change_type"] = coded("created", "249") }),
			wantDetail: `want the rubric "creation"`,
		},
		{
			name: "a change type in another terminology",
			rewrite: onVersion(t, 4, func(v map[string]any) {
				ct := coded("creation", "249")
				ct["defining_code"].(map[string]any)["terminology_id"] = map[string]any{"value": "local"}
				v["commit_audit"].(map[string]any)["change_type"] = ct
			}),
			wantDetail: `terminology = "local", want openehr`,
		},
		{
			name:       "lifecycle_state absent",
			rewrite:    onVersion(t, 0, func(v map[string]any) { delete(v, "lifecycle_state") }),
			wantDetail: "lifecycle_state is missing",
		},
		{
			name:       "the deletion carries complete",
			rewrite:    onVersion(t, 6, func(v map[string]any) { v["lifecycle_state"] = coded("complete", "532") }),
			wantDetail: `lifecycle_state code = "532", want "523"`,
		},
		{
			name:       "the payload-less deletion emits null data",
			rewrite:    onVersion(t, 6, func(v map[string]any) { v["data"] = nil }),
			wantDetail: "built without a payload",
		},
		{
			name:       "the server-assigned contribution emitted",
			rewrite:    onVersion(t, 0, func(v map[string]any) { v["contribution"] = nil }),
			wantDetail: "server-assigned `contribution`",
		},
		{
			name:       "a uid the caller never supplied",
			rewrite:    onVersion(t, 3, func(v map[string]any) { v["uid"] = versionUID("invented::cdr.example::1") }),
			wantDetail: "whose caller supplied none",
		},
		{
			name:       "the caller-supplied uid dropped",
			rewrite:    onVersion(t, 5, func(v map[string]any) { delete(v, "uid") }),
			wantDetail: "dropped the caller-supplied `uid`",
		},
		{
			name: "time_committed in a version audit",
			rewrite: onVersion(t, 4, func(v map[string]any) {
				v["commit_audit"].(map[string]any)["time_committed"] = map[string]any{"_type": "DV_DATE_TIME", "value": "2026-12-19T10:00:00Z"}
			}),
			wantDetail: "body.versions[4].commit_audit carries time_committed",
		},
		{
			name: "time_committed in the batch audit",
			rewrite: onCommit(t, func(body map[string]any) {
				body["audit"].(map[string]any)["time_committed"] = map[string]any{"_type": "DV_DATE_TIME", "value": "2026-12-19T10:00:00Z"}
			}),
			wantDetail: "body.audit carries time_committed",
		},
		{
			name:       "the batch change type derived from a version",
			rewrite:    onCommit(t, func(body map[string]any) { body["audit"].(map[string]any)["change_type"] = coded("creation", "249") }),
			wantDetail: "never derived from the versions",
		},
		{
			name:       "a version dropped",
			rewrite:    onCommit(t, func(body map[string]any) { body["versions"] = body["versions"].([]any)[:6] }),
			wantDetail: "versions[] has 6 entries, want 7",
		},
		{
			name: "the commit sent twice",
			rewrite: onMethod(http.MethodPost, func(r *http.Request) []*http.Request {
				return []*http.Request{r, r.Clone(r.Context())}
			}),
			wantDetail: "commit issued 2 request(s)",
		},
		{
			name: "the commit on the EHR route",
			rewrite: onMethod(http.MethodPost, func(r *http.Request) []*http.Request {
				r.URL.Path = "/openehr/v1/ehr/7d44b88c-4199-4bad-97dc-d78268e01398/contribution"
				return []*http.Request{r}
			}),
			wantDetail: "commit path",
		},
		{
			name: "the commit as a PUT",
			rewrite: onMethod(http.MethodPost, func(r *http.Request) []*http.Request {
				r.Method = http.MethodPut
				return []*http.Request{r}
			}),
			wantDetail: "commit used PUT",
		},
		{
			name: "the lifecycle state sent as openehr-version",
			rewrite: onMethod(http.MethodPost, func(r *http.Request) []*http.Request {
				r.Header.Set("openehr-version", `lifecycle_state.code_string="532"`)
				return []*http.Request{r}
			}),
			wantDetail: "openehr-version",
		},
		{
			name: "the read not issued",
			rewrite: onMethod(http.MethodGet, func(*http.Request) []*http.Request {
				return nil
			}),
			wantDetail: "read issued 0 request(s)",
		},
		{
			name: "the read on a wrong path",
			rewrite: onMethod(http.MethodGet, func(r *http.Request) []*http.Request {
				r.URL.Path = "/openehr/v1/demographic/contribution/another-uid"
				return []*http.Request{r}
			}),
			wantDetail: "read path",
		},
		{
			name: "the read as a HEAD",
			rewrite: onMethod(http.MethodGet, func(r *http.Request) []*http.Request {
				r.Method = http.MethodHead
				return []*http.Request{r}
			}),
			wantDetail: "read used HEAD",
		},
		{
			name: "the read asks for XML",
			rewrite: onMethod(http.MethodGet, func(r *http.Request) []*http.Request {
				r.Header.Set("Accept", "application/xml")
				return []*http.Request{r}
			}),
			wantDetail: "read sent Accept",
		},
		{
			name:       "the read decodes another reference",
			served:     strings.Replace(probe113Contribution, `"namespace": "demographic", "type": "ORGANISATION"`, `"namespace": "demographic", "type": "GROUP"`, 1),
			wantDetail: "decoded versions[1]",
		},
		{
			name: "the read decodes fewer references",
			served: strings.Replace(probe113Contribution, `,
    {"_type": "OBJECT_REF", "namespace": "local", "type": "ROLE",
     "id": {"_type": "OBJECT_VERSION_ID", "value": "b7e4d2a0-1c3f-4a5b-9e8d-7f6a5b4c3d2e::cdr.example::1"}}`, "", 1),
			wantDetail: "decoded 2 version references, want the 3 served",
		},
		{
			name:       "the read decodes another uid",
			served:     strings.Replace(probe113Contribution, `"value": "0826851c-c4c2-4d61-92b9-410fb8275ff0"`, `"value": "11111111-2222-4333-8444-555555555555"`, 1),
			wantDetail: "decoded contribution uid",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			served := probe113Contribution
			if tc.served != "" {
				if tc.served == probe113Contribution {
					t.Fatal("the served plant changed nothing")
				}
				served = tc.served
			}
			b, snap := probe113Recording(t, []byte(served), tc.rewrite)

			r, err := demographicprobes.Probe113DemographicContribution(t.Context(), newClient(t, b), snap, probe113Inputs(t))
			if err != nil {
				t.Fatalf("Probe113: %v", err)
			}
			if r.Status != "fail" {
				t.Fatalf("PROBE-113 status = %q, want fail (detail=%q)", r.Status, r.Detail)
			}
			if !strings.Contains(r.Detail, tc.wantDetail) {
				t.Errorf("PROBE-113 failed for another reason:\n got: %s\nwant it to mention: %s", r.Detail, tc.wantDetail)
			}
		})
	}
}

// TestProbe113RejectsMissingInputs: an input the probe cannot run without is
// an error, never a result, and no request reaches the wire.
func TestProbe113RejectsMissingInputs(t *testing.T) {
	b, snap := probe113Recording(t, []byte(probe113Contribution), nil)
	c := newClient(t, b)
	cases := []struct {
		name     string
		c        *transport.Client
		captured func() []*http.Request
		change   func(*demographicprobes.Probe113Inputs)
		wantErr  string
	}{
		{name: "nil client", captured: snap, wantErr: "nil transport.Client"},
		{name: "nil recorder", c: c, wantErr: "nil captured-request recorder"},
		{
			name: "empty PERSON payload", c: c, captured: snap,
			change:  func(in *demographicprobes.Probe113Inputs) { in.Person = nil },
			wantErr: "empty PERSON payload",
		},
		{
			name: "ROLE payload of another class", c: c, captured: snap,
			change:  func(in *demographicprobes.Probe113Inputs) { in.Role = in.Agent },
			wantErr: `the ROLE payload names _type "AGENT"`,
		},
		{
			name: "undecodable GROUP payload", c: c, captured: snap,
			change:  func(in *demographicprobes.Probe113Inputs) { in.Group = []byte(`{"_type":"GROUP","name":7}`) },
			wantErr: "decode the GROUP payload",
		},
		{
			name: "empty contribution uid", c: c, captured: snap,
			change:  func(in *demographicprobes.Probe113Inputs) { in.ContributionUID = "" },
			wantErr: "empty contribution uid",
		},
		{
			name: "empty served contribution", c: c, captured: snap,
			change:  func(in *demographicprobes.Probe113Inputs) { in.Contribution = nil },
			wantErr: "empty served contribution",
		},
		{
			name: "served contribution without versions", c: c, captured: snap,
			change: func(in *demographicprobes.Probe113Inputs) {
				in.Contribution = []byte(`{"_type":"CONTRIBUTION","uid":{"value":"` + probe113UID + `"},"versions":[]}`)
			},
			wantErr: "no uid or no versions[]",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := probe113Inputs(t)
			if tc.change != nil {
				tc.change(&in)
			}
			_, err := demographicprobes.Probe113DemographicContribution(t.Context(), tc.c, tc.captured, in)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Probe113 error = %v, want one mentioning %q", err, tc.wantErr)
			}
		})
	}
	if n := len(snap()); n != 0 {
		t.Errorf("PROBE-113 issued %d request(s) on missing inputs, want 0", n)
	}
}
