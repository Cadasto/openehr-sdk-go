package demographicprobes

import (
	"context"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	dcontribution "github.com/cadasto/openehr-sdk-go/openehr/client/demographic/contribution"
	ehrcontribution "github.com/cadasto/openehr-sdk-go/openehr/client/ehr/contribution"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/openehr/serialize/canjson"
	"github.com/cadasto/openehr-sdk-go/transport"
)

// Probe113Inputs names the PARTY payloads [Probe113DemographicContribution]
// commits and the contribution it reads back.
type Probe113Inputs struct {
	// Person, Organisation, Group, Agent and Role are canonical-JSON PARTY
	// bodies, one per class, such as the vendored ITS-REST corpus holds. Each
	// must name its own class in `_type`.
	Person, Organisation, Group, Agent, Role []byte
	// ContributionUID is the uid of the persisted contribution the read asks
	// for.
	ContributionUID string
	// Contribution is the canonical-JSON CONTRIBUTION the server answers that
	// read with. The probe holds the decoded `versions[]` references to the
	// ones this body carries, so it must carry at least one.
	Contribution []byte
}

// probe113Step is one version of the batch PROBE-113 builds: what was asked
// for, and what the wire must therefore carry.
type probe113Step struct {
	// label names the operation in a failure message.
	label string
	// class is the `data._type` the payload keeps on the wire. It is empty for
	// a deletion built without a payload, which carries no `data` member.
	class string
	// precedingUID is the version this one follows; empty for a creation,
	// which carries no `preceding_version_uid` at all.
	precedingUID string
	// code and rubric are the commit audit's change type, from the openEHR
	// audit change type group.
	code, rubric string
	// lifecycle is the lifecycle-state code the version carries: the batch
	// names no override, so `complete` (532), or `deleted` (523) on a deletion.
	lifecycle string
	// uid is the version uid the caller supplied. Empty means none, and the
	// version then carries no `uid` member.
	uid string
}

// The preceding versions the batch's modification and deletion follow, and
// the uid the caller names for the modification.
const (
	probe113PersonV1 = "8849182c-82ad-4088-a07f-48ead4180515::cdr.example::1"
	probe113PersonV2 = "8849182c-82ad-4088-a07f-48ead4180515::cdr.example::2"
	probe113OrgV1    = "3c1f2a7e-5b9d-4e60-8a13-6f4d2c8b9e01::cdr.example::1"
)

// probe113Batch is the batch PROBE-113 builds, in order: one creation of each
// PARTY class, a modification naming its own version uid, and a deletion
// given no payload.
var probe113Batch = []probe113Step{
	{label: "creation of a PERSON", class: "PERSON", code: "249", rubric: "creation", lifecycle: "532"},
	{label: "creation of an ORGANISATION", class: "ORGANISATION", code: "249", rubric: "creation", lifecycle: "532"},
	{label: "creation of a GROUP", class: "GROUP", code: "249", rubric: "creation", lifecycle: "532"},
	{label: "creation of an AGENT", class: "AGENT", code: "249", rubric: "creation", lifecycle: "532"},
	{label: "creation of a ROLE", class: "ROLE", code: "249", rubric: "creation", lifecycle: "532"},
	{label: "modification of a PERSON with a caller-supplied uid", class: "PERSON", precedingUID: probe113PersonV1, code: "251", rubric: "modification", lifecycle: "532", uid: probe113PersonV2},
	{label: "deletion of an ORGANISATION, without a payload", precedingUID: probe113OrgV1, code: "523", rubric: "deleted", lifecycle: "523"},
}

// probe113BatchCode is the batch audit's change type, `unknown`: a member of
// the group that no version of the batch carries, so a builder that derived
// the batch code from its versions could not produce it.
const probe113BatchCode = ehrcontribution.ChangeTypeUnknown

// Probe113DemographicContribution implements PROBE-113: a batch built by the
// demographic contribution builder reaches POST /demographic/contribution
// with its PARTY payloads inline, and the read issues
// GET /demographic/contribution/{contribution_uid} and decodes the persisted
// CONTRIBUTION.
//
// The batch creates one PARTY of each class, modifies a PERSON under a
// caller-supplied version uid, and deletes an ORGANISATION without a payload.
// The commit must issue exactly one POST on the route with no
// openehr-version header. Its body must carry, per version, the change type
// of its operation, a coded lifecycle state (`complete`, or `deleted` on the
// deletion), `preceding_version_uid` exactly where the operation follows a
// version, the payload under `data` with its class's `_type` (no `data`
// member on the deletion), a `uid` only where the caller supplied one and no
// `contribution`. No `time_committed` may appear anywhere in the body.
//
// The read must issue exactly one GET on the route with the uid in place and
// Accept: application/json, and decode to a contribution carrying the served
// uid and `versions[]` references. Version metadata is not asserted, and
// sentinel identity is left to the leaf's unit tests.
//
// Inputs:
//   - c is a client to a server that accepts the commit and answers the read
//     of in.ContributionUID with in.Contribution.
//   - captured returns every request that server received, in order, each
//     with its Body holding the bytes received. The caller wires it up (a
//     `sandbox.Backend` scripted route in Sandbox mode); the probe reads
//     length deltas to count requests, so it must not be reset while the
//     probe runs.
//   - in holds the payloads and the contribution; see [Probe113Inputs].
//
// An error means the probe could not run: a nil client or recorder, a
// missing or undecodable input, a payload naming another class, or a client
// with no openEHR REST service to take the base path from.
func Probe113DemographicContribution(ctx context.Context, c *transport.Client, captured func() []*http.Request, in Probe113Inputs) (Result, error) { // PROBE-113 (REQ-130, REQ-174)
	r := Result{Probe: "PROBE-113"}
	if c == nil {
		return r, errors.New("PROBE-113: nil transport.Client")
	}
	if captured == nil {
		return r, errors.New("PROBE-113: nil captured-request recorder")
	}
	if in.ContributionUID == "" {
		return r, errors.New("PROBE-113: empty contribution uid")
	}
	served, err := probe113Served(in.Contribution)
	if err != nil {
		return r, fmt.Errorf("PROBE-113: %w", err)
	}
	changes, err := probe113Changes(in)
	if err != nil {
		return r, fmt.Errorf("PROBE-113: %w", err)
	}
	svc, ok := c.Catalog().OpenEHRRest()
	if !ok || svc.BaseURL == nil {
		return r, errors.New("PROBE-113: the client has no openEHR REST service to take the base path from")
	}
	route := strings.TrimSuffix(svc.BaseURL.Path, "/") + "/demographic/contribution"

	sub, err := dcontribution.NewBuilder().
		WithCommitterName("probe-113").
		WithSystemID("cdr.example").
		WithChangeType(probe113BatchCode).
		Add(changes...).
		Build()
	if err != nil {
		return fail(r, "the builder refused the batch: %v", err)
	}

	before := len(captured())
	if _, _, err := dcontribution.Commit(ctx, c, sub); err != nil {
		return fail(r, "commit failed: %v", err)
	}
	reqs := captured()
	if n := len(reqs) - before; n != 1 {
		return fail(r, "commit issued %d request(s), want exactly 1", n)
	}
	req := reqs[before]
	if req.Method != http.MethodPost {
		return fail(r, "commit used %s, want POST", req.Method)
	}
	if req.URL.Path != route {
		return fail(r, "commit path %q, want the contribution route %q", req.URL.Path, route)
	}
	if got := req.Header.Values("openehr-version"); len(got) != 0 {
		return fail(r, "commit sent openehr-version %q; a batch carries each version's lifecycle state in its body, never in the header", got)
	}
	if msg := probe113CommitIssue(req); msg != "" {
		return fail(r, "%s", msg)
	}

	before = len(captured())
	out, _, err := dcontribution.Get(ctx, c, in.ContributionUID)
	if err != nil {
		return fail(r, "read failed: %v", err)
	}
	reqs = captured()
	if n := len(reqs) - before; n != 1 {
		return fail(r, "read issued %d request(s), want exactly 1", n)
	}
	req = reqs[before]
	if req.Method != http.MethodGet {
		return fail(r, "read used %s, want GET", req.Method)
	}
	if want := route + "/" + in.ContributionUID; req.URL.Path != want {
		return fail(r, "read path %q, want %q", req.URL.Path, want)
	}
	if got := req.Header.Values("Accept"); !slices.Equal(got, []string{"application/json"}) {
		return fail(r, "read sent Accept %q, want application/json", got)
	}
	if msg := probe113ReadIssue(out, served); msg != "" {
		return fail(r, "%s", msg)
	}

	r.Status = "pass"
	r.Detail = fmt.Sprintf("POST %s: %d versions over the five PARTY classes carry 249/251/523, lifecycle 532/523, preceding uids where due, no server-assigned fields and no time_committed; GET %s/%s as application/json decodes %d version references",
		route, len(probe113Batch), route, in.ContributionUID, len(served.Versions))
	return r, nil
}

// probe113Changes decodes the five payloads and builds the batch's changes,
// in the order of [probe113Batch]. The changes are written out because each
// creation instantiates its own class.
func probe113Changes(in Probe113Inputs) ([]dcontribution.Change, error) {
	person, err := probe113Party[rm.Person](in.Person, "PERSON")
	if err != nil {
		return nil, err
	}
	organisation, err := probe113Party[rm.Organisation](in.Organisation, "ORGANISATION")
	if err != nil {
		return nil, err
	}
	group, err := probe113Party[rm.Group](in.Group, "GROUP")
	if err != nil {
		return nil, err
	}
	agent, err := probe113Party[rm.Agent](in.Agent, "AGENT")
	if err != nil {
		return nil, err
	}
	role, err := probe113Party[rm.Role](in.Role, "ROLE")
	if err != nil {
		return nil, err
	}
	modified, deleted := probe113Batch[5], probe113Batch[6]
	changes := []dcontribution.Change{
		dcontribution.Creation(person),
		dcontribution.Creation(organisation),
		dcontribution.Creation(group),
		dcontribution.Creation(agent),
		dcontribution.Creation(role),
		dcontribution.Modification(modified.precedingUID, person, ehrcontribution.WithVersionUID(modified.uid)),
		dcontribution.Deletion[rm.Organisation](deleted.precedingUID, nil),
	}
	if len(changes) != len(probe113Batch) {
		return nil, fmt.Errorf("built %d changes for %d expected steps", len(changes), len(probe113Batch))
	}
	return changes, nil
}

// probe113Party decodes body, which must name class in `_type`, into T.
func probe113Party[T any](body []byte, class string) (*T, error) {
	if len(body) == 0 {
		return nil, fmt.Errorf("empty %s payload", class)
	}
	var head struct {
		Type string `json:"_type"`
	}
	if err := jsonv2.Unmarshal(body, &head); err != nil {
		return nil, fmt.Errorf("the %s payload is not a JSON object: %w", class, err)
	}
	if head.Type != class {
		return nil, fmt.Errorf("the %s payload names _type %q", class, head.Type)
	}
	var v T
	if err := canjson.Unmarshal(body, &v); err != nil {
		return nil, fmt.Errorf("decode the %s payload: %w", class, err)
	}
	return &v, nil
}

// probe113Contribution is the part of a served CONTRIBUTION the read is held
// to: its uid and its version references.
type probe113Contribution struct {
	UID struct {
		Value string `json:"value"`
	} `json:"uid"`
	Versions []probe113Ref `json:"versions"`
}

// probe113Ref is one OBJECT_REF of a contribution's `versions[]`.
type probe113Ref struct {
	ID struct {
		Value string `json:"value"`
	} `json:"id"`
	Namespace string `json:"namespace"`
	Type      string `json:"type"`
}

// probe113Served parses the contribution the server serves.
func probe113Served(body []byte) (probe113Contribution, error) {
	var served probe113Contribution
	if len(body) == 0 {
		return served, errors.New("empty served contribution")
	}
	if err := jsonv2.Unmarshal(body, &served); err != nil {
		return served, fmt.Errorf("the served contribution is not a CONTRIBUTION object: %w", err)
	}
	if served.UID.Value == "" || len(served.Versions) == 0 {
		return served, errors.New("the served contribution carries no uid or no versions[] to hold the read to")
	}
	return served, nil
}

// probe113CommitIssue reads the commit body and returns a description of the
// first rule it breaks, or "" when it conforms.
func probe113CommitIssue(req *http.Request) string {
	if req.Body == nil {
		return "commit carried no body"
	}
	raw, err := io.ReadAll(req.Body)
	if err != nil {
		return fmt.Sprintf("read the commit body: %v", err)
	}
	var body map[string]any
	if err := jsonv2.Unmarshal(raw, &body); err != nil {
		return fmt.Sprintf("commit body is not a JSON object: %v", err)
	}
	if at := probe113TimeCommitted("body", body); at != "" {
		return at + " carries time_committed, which the server assigns; the write-side audit omits it"
	}
	audit, ok := body["audit"].(map[string]any)
	if !ok {
		return "commit body has no audit object"
	}
	if _, code, _, _ := probe113Coded(audit, "change_type"); code != string(probe113BatchCode) {
		return fmt.Sprintf("audit.change_type code = %q, want the declared %q; the batch code is never derived from the versions", code, probe113BatchCode)
	}
	versions, ok := body["versions"].([]any)
	if !ok {
		return "commit body has no versions[] array"
	}
	if len(versions) != len(probe113Batch) {
		return fmt.Sprintf("versions[] has %d entries, want %d", len(versions), len(probe113Batch))
	}
	for i, want := range probe113Batch {
		v, ok := versions[i].(map[string]any)
		if !ok {
			return fmt.Sprintf("versions[%d] is not an object", i)
		}
		if msg := probe113VersionIssue(fmt.Sprintf("versions[%d] (%s)", i, want.label), want, v); msg != "" {
			return msg
		}
	}
	return ""
}

// probe113VersionIssue holds one version to the operation it was built for.
// Every absence is judged on key presence, since a member sent as null reads
// like a missing one once its value is type-asserted.
func probe113VersionIssue(at string, want probe113Step, v map[string]any) string {
	if v["_type"] != "ORIGINAL_VERSION" {
		return fmt.Sprintf("%s._type = %v, want ORIGINAL_VERSION", at, v["_type"])
	}
	ca, ok := v["commit_audit"].(map[string]any)
	if !ok {
		return at + ".commit_audit is missing"
	}
	value, code, terminology, ok := probe113Coded(ca, "change_type")
	switch {
	case !ok:
		return at + ".commit_audit.change_type is missing or not DV_CODED_TEXT-shaped"
	case code != want.code:
		return fmt.Sprintf("%s.commit_audit.change_type code = %q, want %q", at, code, want.code)
	case value != want.rubric:
		return fmt.Sprintf("%s.commit_audit.change_type value = %q, want the rubric %q", at, value, want.rubric)
	case terminology != "openehr":
		return fmt.Sprintf("%s.commit_audit.change_type terminology = %q, want openehr", at, terminology)
	}
	_, lifecycle, _, ok := probe113Coded(v, "lifecycle_state")
	switch {
	case !ok:
		return at + ".lifecycle_state is missing or not DV_CODED_TEXT-shaped"
	case lifecycle != want.lifecycle:
		return fmt.Sprintf("%s.lifecycle_state code = %q, want %q", at, lifecycle, want.lifecycle)
	}
	raw, has := v["preceding_version_uid"]
	switch {
	case want.precedingUID == "" && has:
		return fmt.Sprintf("%s carries preceding_version_uid %v; a creation follows no version", at, raw)
	case want.precedingUID != "" && !has:
		return at + " is missing preceding_version_uid"
	case want.precedingUID != "" && probe113Value(raw) != want.precedingUID:
		return fmt.Sprintf("%s.preceding_version_uid = %v, want %q", at, raw, want.precedingUID)
	}
	if raw, has := v["contribution"]; has {
		return fmt.Sprintf("%s emits the server-assigned `contribution` %v", at, raw)
	}
	raw, has = v["uid"]
	switch {
	case want.uid == "" && has:
		return fmt.Sprintf("%s emits `uid` %v for a version whose caller supplied none", at, raw)
	case want.uid != "" && !has:
		return fmt.Sprintf("%s dropped the caller-supplied `uid` %q", at, want.uid)
	case want.uid != "" && probe113Value(raw) != want.uid:
		return fmt.Sprintf("%s.uid = %v, want the caller-supplied %q", at, raw, want.uid)
	}
	raw, has = v["data"]
	if want.class == "" {
		if has {
			return fmt.Sprintf("%s emits `data` %v for a deletion built without a payload; the member must be absent, not null", at, raw)
		}
		return ""
	}
	data, ok := raw.(map[string]any)
	if !ok {
		return at + ".data is missing or not an object; the payload travels inline"
	}
	if data["_type"] != want.class {
		return fmt.Sprintf("%s.data._type = %v, want %s", at, data["_type"], want.class)
	}
	return ""
}

// probe113ReadIssue holds the decoded contribution to the one served: the
// same uid, and the same version references in the same order.
func probe113ReadIssue(out *rm.Contribution, served probe113Contribution) string {
	if out == nil {
		return "the read's 200 decoded to no contribution"
	}
	if out.UID.Value != served.UID.Value {
		return fmt.Sprintf("decoded contribution uid %q, want the served %q", out.UID.Value, served.UID.Value)
	}
	if len(out.Versions) != len(served.Versions) {
		return fmt.Sprintf("decoded %d version references, want the %d served", len(out.Versions), len(served.Versions))
	}
	for i, want := range served.Versions {
		ref, ok := rm.ObjectRefBase(out.Versions[i])
		if !ok {
			return fmt.Sprintf("decoded versions[%d] is %T, not an OBJECT_REF", i, out.Versions[i])
		}
		id, _ := rm.ObjectIDValue(ref.ID)
		got := probe113Ref{Namespace: ref.Namespace, Type: ref.Type}
		got.ID.Value = id
		if got != want {
			return fmt.Sprintf("decoded versions[%d] = %+v, want the served %+v", i, got, want)
		}
	}
	return ""
}

// probe113TimeCommitted returns the path of the first `time_committed` member
// anywhere under v, or "" when there is none. Object members are visited in
// sorted order so the path reported is stable.
func probe113TimeCommitted(at string, v any) string {
	switch v := v.(type) {
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(v)) {
			if k == "time_committed" {
				return at
			}
			if found := probe113TimeCommitted(at+"."+k, v[k]); found != "" {
				return found
			}
		}
	case []any:
		for i, e := range v {
			if found := probe113TimeCommitted(fmt.Sprintf("%s[%d]", at, i), e); found != "" {
				return found
			}
		}
	}
	return ""
}

// probe113Coded reads the DV_CODED_TEXT held under field: its value, and its
// defining code's code_string and terminology id. ok is false when the member
// has no defining_code object.
func probe113Coded(m map[string]any, field string) (value, code, terminology string, ok bool) {
	ct, ok := m[field].(map[string]any)
	if !ok {
		return "", "", "", false
	}
	dc, ok := ct["defining_code"].(map[string]any)
	if !ok {
		return "", "", "", false
	}
	value, _ = ct["value"].(string)
	code, _ = dc["code_string"].(string)
	tid, _ := dc["terminology_id"].(map[string]any)
	terminology, _ = tid["value"].(string)
	return value, code, terminology, true
}

// probe113Value reads the `value` of an identifier object, or "" when v is
// not one.
func probe113Value(v any) string {
	m, _ := v.(map[string]any)
	s, _ := m["value"].(string)
	return s
}
