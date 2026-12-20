package definition

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/transport"
)

// TemplateFormat selects between the ADL 1.4 Operational-Template
// shape and the ADL 2 source-form shape on the wire. Only
// [FormatADL14] is supported in v1; ADL 2 is not yet implemented.
//
// The string value is the URL-path segment under
// `/definition/template/...` and the value the deployment expects.
type TemplateFormat string

const (
	// FormatADL14 is the openEHR ADL 1.4 / OPT format. Wire payload
	// is XML, Content-Type `application/xml`.
	FormatADL14 TemplateFormat = "adl1.4"
)

// PathSegment returns the URL-path segment for this format.
func (f TemplateFormat) PathSegment() string { return string(f) }

// ContentType returns the HTTP Content-Type for the upload body of
// this format.
func (f TemplateFormat) ContentType() string {
	switch f {
	case FormatADL14:
		return "application/xml"
	default:
		return "application/octet-stream"
	}
}

// IsValid reports whether f is a supported format.
func (f TemplateFormat) IsValid() bool {
	switch f {
	case FormatADL14:
		return true
	default:
		return false
	}
}

// TemplateMetadata is the typed listing/upload response shape per the
// openEHR REST Definition API. Documented fields are typed and
// deployment-specific fields are preserved verbatim in Extras for
// forward-compatibility, following the same pattern as
// [github.com/cadasto/openehr-sdk-go/openehr/client/system.ServiceCapabilities].
type TemplateMetadata struct {
	// TemplateID is the deployment-assigned template identifier
	// (typically the OPT `template_id` element).
	TemplateID string `json:"template_id,omitempty"`
	// Concept is the human-readable concept name (e.g. "Body Weight").
	Concept string `json:"concept,omitempty"`
	// ArchetypeID is the root ARCHETYPE_ID the template specialises
	// (e.g. "openEHR-EHR-COMPOSITION.encounter.v1").
	ArchetypeID string `json:"archetype_id,omitempty"`
	// Version is the deployment-side version string (typically a
	// timestamp or a semver).
	Version string `json:"version,omitempty"`
	// CreatedOn is when the deployment first received this template. The
	// wire field is `created_timestamp` per the Definition API
	// TemplateMetadata schema.
	CreatedOn time.Time `json:"created_timestamp,omitzero"`
	// Description is an optional free-text description.
	Description string `json:"description,omitempty"`
	// Extras preserves deployment-specific fields not in the standard
	// metadata shape. [TemplateMetadata.MarshalJSON] re-emits them.
	//
	// Extras keys are matched against the documented field names
	// case-sensitively, while encoding/json decodes those field names
	// case-insensitively. A wire key differing from a documented field
	// only by case ("Template_ID") therefore populates the documented
	// field and is also preserved here verbatim, so encode emits both
	// keys when the documented field emits one at all. `template_id` is
	// omitempty, so an empty TemplateID emits only the preserved key.
	Extras map[string]json.RawMessage `json:"-"`
}

var knownTemplateMetadataFields = map[string]struct{}{
	"template_id":       {},
	"concept":           {},
	"archetype_id":      {},
	"version":           {},
	"created_timestamp": {},
	"description":       {},
}

// UnmarshalJSON decodes both the documented fields and Extras.
//
// created_timestamp is shadowed as a json.RawMessage over the alias so the
// strict RFC 3339-only time.Time decoder never sees it; it is parsed
// afterwards across the accepted layout set.
func (m *TemplateMetadata) UnmarshalJSON(data []byte) error {
	type alias TemplateMetadata
	var a alias
	aux := struct {
		*alias
		CreatedOn json.RawMessage `json:"created_timestamp"`
	}{alias: &a}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	createdOn, err := parseDefinitionTimestamp("created_timestamp", aux.CreatedOn)
	if err != nil {
		return err
	}
	*m = TemplateMetadata(a)
	m.CreatedOn = createdOn

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	for k, v := range raw {
		if _, ok := knownTemplateMetadataFields[k]; ok {
			continue
		}
		if m.Extras == nil {
			m.Extras = map[string]json.RawMessage{}
		}
		m.Extras[k] = v
	}
	return nil
}

// MarshalJSON re-emits documented fields plus Extras.
//
// An Extras key that collides with a documented field name is ignored on
// encode; the documented field is authoritative. Unknown keys are
// preserved and re-emitted, and documented fields are emitted per their
// own contract (each is omitted when empty, and `created_timestamp` when
// zero), so the emitted key set is not guaranteed to be identical to the
// wire body a value was decoded from. Neither is its spelling:
// encoding/json compacts insignificant whitespace and escapes `<`, `>`
// and `&` as `\u003c`, `\u003e` and `\u0026` inside a preserved value
// (the escaped spelling decodes to the identical value), and key order is
// not part of the contract.
func (m TemplateMetadata) MarshalJSON() ([]byte, error) {
	type alias TemplateMetadata
	known, err := json.Marshal(alias(m))
	if err != nil {
		return nil, err
	}
	if len(m.Extras) == 0 {
		return known, nil
	}
	// Start from Extras with every documented field name deleted, then
	// overlay the typed emission. Deleting rather than merely letting the
	// overlay win is what makes the rule hold for an omitted field: a zero
	// CreatedOn emits no `created_timestamp` key, so a caller-set
	// Extras["created_timestamp"] would otherwise survive and produce
	// output this package's own UnmarshalJSON rejects.
	merged := maps.Clone(m.Extras)
	for k := range knownTemplateMetadataFields {
		delete(merged, k)
	}
	if err := json.Unmarshal(known, &merged); err != nil {
		return nil, err
	}
	return json.Marshal(merged)
}

// MaxUploadBytes is the largest template body, in bytes, that
// [UploadTemplate] sends: 32 MiB. The limit counts the bytes as read, a
// leading byte-order mark included. A caller can check a body's size against
// it before the call, for example to turn away an oversized file before
// reading it.
const MaxUploadBytes = 32 << 20

// ErrUploadTooLarge is wrapped by the error [UploadTemplate] returns when its
// body is larger than [MaxUploadBytes]; nothing is sent to the server then.
// The same error also wraps [transport.ErrInvalidConfig], so a caller can
// tell an oversized body from the other refused inputs with errors.Is while a
// check for the broader class still holds.
var ErrUploadTooLarge = errors.New("definition: upload body too large")

// maxUploadBytes is the limit UploadTemplate applies: MaxUploadBytes, unless
// a test in package definition lowers it temporarily via t.Cleanup.
var maxUploadBytes int64 = MaxUploadBytes

// uploadConfig is the resolved option set for [UploadTemplate].
type uploadConfig struct {
	versionParam string
}

// UploadOption mutates [UploadTemplate]'s request shape.
type UploadOption func(*uploadConfig)

// WithUploadVersion sets a `version` query parameter on the upload
// request. Some deployments allow client-supplied versioning when the
// OPT itself does not carry one; most use the OPT's embedded version.
func WithUploadVersion(v string) UploadOption {
	return func(c *uploadConfig) { c.versionParam = v }
}

// UploadTemplate uploads the body (a serialised template in the given
// format) to the deployment. For [FormatADL14] the body must be an
// OPT XML document; the Content-Type header is set to
// `application/xml` automatically. ADL 2 source-form upload (Content-
// Type `text/plain`) is not yet implemented. A leading UTF-8 byte-order
// mark is removed before the body is sent. A body larger than
// [MaxUploadBytes] is refused before anything is sent, with an error that
// wraps both [ErrUploadTooLarge] and [transport.ErrInvalidConfig].
//
// The request accepts both `application/json` and `application/xml`. The
// ITS-REST 201 response may carry the created template as a JSON
// TemplateIdentifier, an XML OperationalTemplate, or an empty body, the
// last when the server applies its `return=minimal` default, since this
// call sends no `Prefer` header. A deployment that serves the ADL 1.4
// template surface only as XML (EHRbase among them) answers `406 Not
// Acceptable` to an `application/json`-only Accept, so the call accepts
// both to stay interoperable. A JSON object body is decoded into
// the returned [*TemplateMetadata]; an empty or XML body yields a minimal
// record whose TemplateID is the trailing segment of the Location header.
// A response that carries neither a JSON `template_id` nor a Location
// header is an error ([transport.ErrInvalidShape]), so the caller never
// receives an empty id.
//
// Wire: POST /definition/template/{format}. The decoded
// [*TemplateMetadata] reflects the deployment's view of the freshly
// uploaded template.
func UploadTemplate(ctx context.Context, c *transport.Client, format TemplateFormat, body io.Reader, opts ...UploadOption) (*TemplateMetadata, *transport.Metadata, error) {
	if !format.IsValid() {
		return nil, nil, fmt.Errorf("definition.UploadTemplate: %w: format %q is not supported in v1 (ADL 2 deferred)", transport.ErrInvalidConfig, format)
	}
	if body == nil {
		return nil, nil, fmt.Errorf("definition.UploadTemplate: %w: nil body", transport.ErrInvalidConfig)
	}
	raw, err := io.ReadAll(io.LimitReader(body, maxUploadBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("definition.UploadTemplate: read body: %w", err)
	}
	if int64(len(raw)) > maxUploadBytes {
		return nil, nil, fmt.Errorf("definition.UploadTemplate: %w: %w: body exceeds %d bytes", transport.ErrInvalidConfig, ErrUploadTooLarge, maxUploadBytes)
	}
	// Drop one leading UTF-8 BOM so every caller need not: some deployments
	// refuse a BOM-prefixed OPT (EHRbase before 2.40.0 answers "Content is
	// not allowed in prolog"). A body that held only the BOM is then refused
	// as empty below.
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(raw) == 0 {
		return nil, nil, fmt.Errorf("definition.UploadTemplate: %w: empty body", transport.ErrInvalidConfig)
	}
	cfg := uploadConfig{}
	for _, o := range opts {
		if o != nil {
			o(&cfg)
		}
	}
	req := &transport.Request{
		Method:      http.MethodPost,
		Path:        "/definition/template/" + format.PathSegment(),
		Route:       "/definition/template/{format}",
		Body:        raw,
		ContentType: format.ContentType(),
		Accept:      "application/json, application/xml",
	}
	if cfg.versionParam != "" {
		req.Query = url.Values{"version": []string{cfg.versionParam}}
	}
	resp, err := c.Do(ctx, req)
	if err != nil {
		if resp != nil {
			return nil, resp.Metadata, err
		}
		return nil, nil, err
	}
	// Strip a leading UTF-8 BOM before sniffing or decoding: it survives
	// TrimSpace, so a BOM-prefixed XML body would otherwise miss the '<' arm and
	// be fed to json.Unmarshal — the failure this negotiation exists to avoid —
	// and a BOM-prefixed JSON body would fail decode.
	payload := bytes.TrimPrefix(resp.Body, []byte{0xEF, 0xBB, 0xBF})
	locID := extractLastPathSegment(resp.Metadata.Location)
	// A minimal reply (empty or `null` — the server's return=minimal default,
	// or a 204 header-only reply) and an XML OperationalTemplate body (what an
	// XML-only deployment such as EHRbase returns) both identify the template by
	// its Location header rather than a decodable JSON record; feeding an XML
	// document to json.Unmarshal would otherwise fail an otherwise-successful
	// upload. Anything else is decoded as JSON — a TemplateIdentifier object
	// yields the metadata, and a non-object body is a genuine decode failure
	// surfaced as a typed error below. The id is the trailing Location segment
	// (ITS-REST 201_Template_adl1_4_upload).
	if trimmed := bytes.TrimSpace(payload); transport.IsNoRepresentationBody(payload) || (len(trimmed) > 0 && trimmed[0] == '<') {
		if locID == "" {
			return nil, resp.Metadata, fmt.Errorf("definition.UploadTemplate: %w: upload succeeded but the response carried neither a JSON body nor a Location header to name the template", transport.ErrInvalidShape)
		}
		return &TemplateMetadata{TemplateID: locID}, resp.Metadata, nil
	}
	var out TemplateMetadata
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, resp.Metadata, fmt.Errorf("definition.UploadTemplate: %w", &transport.DecodeError{
			Method: req.Method, Route: req.Route, Body: resp.Body, Inner: err,
		})
	}
	if out.TemplateID == "" {
		// A JSON body that omits template_id still identifies the template by
		// its Location; backfill so the caller never gets an empty id.
		out.TemplateID = locID
	}
	if out.TemplateID == "" {
		return nil, resp.Metadata, fmt.Errorf("definition.UploadTemplate: %w: upload succeeded but the JSON response omitted template_id and no Location header was present", transport.ErrInvalidShape)
	}
	return &out, resp.Metadata, nil
}

// GetOperationalTemplate fetches the operational template (OPT XML) for
// templateID under the given format. It returns the response body exactly
// as the server sent it; consumers read the XML themselves, for example
// with aom14.ReadOperationalTemplate followed by templatecompile.Compile.
//
// A format other than [FormatADL14] and an empty templateID fail with
// [transport.ErrInvalidConfig] before any request is sent. Any other
// failure, a 406 from a server that does not serve the XML included,
// returns the error with the response metadata beside it when a response
// arrived; a non-2xx status is a [*transport.WireError].
//
// Wire: GET /definition/template/{format}/{template_id} with
// Accept: application/xml. [GetWebTemplate] reads the same template as a
// Web Template.
func GetOperationalTemplate(ctx context.Context, c *transport.Client, templateID string, format TemplateFormat) ([]byte, *transport.Metadata, error) {
	return getTemplateRepresentation(ctx, c, "definition.GetOperationalTemplate", templateID, format, "application/xml")
}

// GetWebTemplate fetches the Web Template (JSON) for templateID under the
// given format. It returns the response body exactly as the server sent
// it; consumers decode the JSON themselves.
//
// The refusals and the error return are those of
// [GetOperationalTemplate]. A server that does not serve Web Templates
// answers 406, which surfaces as a [*transport.WireError] with the
// response metadata beside it.
//
// Wire: GET /definition/template/{format}/{template_id} with
// Accept: application/openehr.wt+json.
func GetWebTemplate(ctx context.Context, c *transport.Client, templateID string, format TemplateFormat) ([]byte, *transport.Metadata, error) {
	return getTemplateRepresentation(ctx, c, "definition.GetWebTemplate", templateID, format, "application/openehr.wt+json")
}

// GetTemplate fetches the operational template (OPT XML) for templateID
// under the given format, exactly as [GetOperationalTemplate] does. Use
// [GetWebTemplate] for the Web Template.
//
// Deprecated: Use [GetOperationalTemplate], which sends the same request
// and returns the same result.
func GetTemplate(ctx context.Context, c *transport.Client, templateID string, format TemplateFormat) ([]byte, *transport.Metadata, error) {
	return GetOperationalTemplate(ctx, c, templateID, format)
}

// getTemplateRepresentation reads one template in the representation accept
// names and returns the body undecoded. op prefixes every error, so each
// exported call reports under its own name. The response metadata comes back
// beside a transport error whenever a response arrived (REQ-177).
func getTemplateRepresentation(ctx context.Context, c *transport.Client, op, templateID string, format TemplateFormat, accept string) ([]byte, *transport.Metadata, error) {
	if !format.IsValid() {
		return nil, nil, fmt.Errorf("%s: %w: format %q is not supported in v1", op, transport.ErrInvalidConfig, format)
	}
	if templateID == "" {
		return nil, nil, fmt.Errorf("%s: %w: empty templateID", op, transport.ErrInvalidConfig)
	}
	req := &transport.Request{
		Method: http.MethodGet,
		Path:   "/definition/template/" + format.PathSegment() + "/" + templateID,
		Route:  "/definition/template/{format}/{template_id}",
		Accept: accept,
	}
	resp, err := c.Do(ctx, req)
	if err != nil {
		if resp != nil {
			return nil, resp.Metadata, err
		}
		return nil, nil, err
	}
	return resp.Body, resp.Metadata, nil
}

// ListTemplates returns the deployment's catalog of templates for
// the given format, optionally filtered.
//
// Filters are the ITS-REST list query parameters: see [WithTemplateID],
// [WithConcept], [WithVersion], [WithOffset] and [WithFetch]. An unset
// option contributes no query key, so a call with no options sends no
// query parameters. Filtering is applied by the
// server; the SDK only emits the parameters.
//
// An empty 2xx response body comes back as a non-nil zero-length slice with
// a nil error, so re-serialising the result yields [] rather than JSON null;
// a JSON [] body decodes non-nil through encoding/json by construction.
// [transport.IsNoRepresentationBody] decides what counts as empty, and the
// check runs before decode, so a null body also yields the non-nil empty
// slice rather than the nil one encoding/json would otherwise produce.
//
// Wire: GET /definition/template/{format}.
func ListTemplates(ctx context.Context, c *transport.Client, format TemplateFormat, opts ...ListOption) ([]TemplateMetadata, *transport.Metadata, error) {
	if !format.IsValid() {
		return nil, nil, fmt.Errorf("definition.ListTemplates: %w: format %q is not supported in v1", transport.ErrInvalidConfig, format)
	}
	query, err := resolveListOptions(opts)
	if err != nil {
		return nil, nil, fmt.Errorf("definition.ListTemplates: %w", err)
	}
	req := &transport.Request{
		Method: http.MethodGet,
		Path:   "/definition/template/" + format.PathSegment(),
		Route:  "/definition/template/{format}",
		Accept: "application/json",
		Query:  query,
	}
	resp, err := c.Do(ctx, req)
	if err != nil {
		if resp != nil {
			return nil, resp.Metadata, err
		}
		return nil, nil, err
	}
	if transport.IsNoRepresentationBody(resp.Body) {
		// An empty 2xx body is an empty catalog, not an absent one: return a
		// non-nil zero-length slice so a caller re-serialising the result
		// publishes [] rather than JSON null (REQ-144).
		return []TemplateMetadata{}, resp.Metadata, nil
	}
	var out []TemplateMetadata
	if err := json.Unmarshal(resp.Body, &out); err != nil {
		return nil, resp.Metadata, fmt.Errorf("definition.ListTemplates: %w", &transport.DecodeError{
			Method: req.Method, Route: req.Route, Body: resp.Body, Inner: err,
		})
	}
	return out, resp.Metadata, nil
}

// DeleteTemplate removes a template by id where the deployment
// supports it (many production deployments disable template delete
// to preserve referential integrity for compositions already stored
// against the template). A `405 Method Not Allowed` or `403
// Forbidden` from the wire surfaces as a typed
// [transport.WireError]; consumers should treat delete as a
// best-effort operation guarded by deployment policy.
//
// Wire: DELETE /definition/template/{format}/{template_id}.
func DeleteTemplate(ctx context.Context, c *transport.Client, templateID string, format TemplateFormat) (*transport.Metadata, error) {
	if !format.IsValid() {
		return nil, fmt.Errorf("definition.DeleteTemplate: %w: format %q is not supported in v1", transport.ErrInvalidConfig, format)
	}
	if templateID == "" {
		return nil, fmt.Errorf("definition.DeleteTemplate: %w: empty templateID", transport.ErrInvalidConfig)
	}
	req := &transport.Request{
		Method: http.MethodDelete,
		Path:   "/definition/template/" + format.PathSegment() + "/" + templateID,
		Route:  "/definition/template/{format}/{template_id}",
	}
	resp, err := c.Do(ctx, req)
	if err != nil {
		if resp != nil {
			return resp.Metadata, err
		}
		return nil, err
	}
	return resp.Metadata, nil
}

// ExampleType selects the kind of example the deployment synthesises:
// ExampleTypeInput (ready to submit to the repository) or
// ExampleTypeOutput (as it would appear when retrieved). Maps to the
// `type` query parameter; when unset the ITS-REST default ("input") applies.
type ExampleType string

const (
	// ExampleTypeInput requests an example ready to be submitted.
	ExampleTypeInput ExampleType = "input"
	// ExampleTypeOutput requests an example as it appears on retrieval.
	ExampleTypeOutput ExampleType = "output"
)

// ExampleDetailLevel selects how complete the generated example is. Maps
// to the `detail_level` query parameter; when unset the ITS-REST default
// ("required") applies.
type ExampleDetailLevel string

const (
	// ExampleDetailRequired populates only required data points.
	ExampleDetailRequired ExampleDetailLevel = "required"
	// ExampleDetailMedium populates a medium level of detail.
	ExampleDetailMedium ExampleDetailLevel = "medium"
	// ExampleDetailComplete populates the most complete example.
	ExampleDetailComplete ExampleDetailLevel = "complete"
)

// IsValid reports whether t is one of the ITS-REST `type` enum values.
func (t ExampleType) IsValid() bool {
	switch t {
	case ExampleTypeInput, ExampleTypeOutput:
		return true
	default:
		return false
	}
}

// IsValid reports whether l is one of the ITS-REST `detail_level` enum values.
func (l ExampleDetailLevel) IsValid() bool {
	switch l {
	case ExampleDetailRequired, ExampleDetailMedium, ExampleDetailComplete:
		return true
	default:
		return false
	}
}

// exampleConfig is the resolved option set for [ExampleComposition].
type exampleConfig struct {
	exampleType ExampleType
	detailLevel ExampleDetailLevel
}

// ExampleOption mutates [ExampleComposition]'s request shape.
type ExampleOption func(*exampleConfig)

// WithExampleType sets the `type` query parameter (input or output).
// Omitted by default, in which case the deployment applies the ITS-REST
// default "input".
func WithExampleType(t ExampleType) ExampleOption {
	return func(c *exampleConfig) { c.exampleType = t }
}

// WithExampleDetailLevel sets the `detail_level` query parameter
// (required, medium, or complete). Omitted by default, in which case the
// deployment applies the ITS-REST default "required".
func WithExampleDetailLevel(l ExampleDetailLevel) ExampleOption {
	return func(c *exampleConfig) { c.detailLevel = l }
}

// ExampleComposition asks the deployment to synthesise an example
// COMPOSITION for templateID. The example is typically used by
// validators and UIs to bootstrap a payload against a known template.
//
// Wire: GET /definition/template/{format}/{template_id}/example with the
// optional `type` and `detail_level` query parameters (operationId
// definition_template_adl1.4_example_get). Decodes
// the canonical-JSON response body into a [*rm.Composition]; flat /
// structured / XML negotiation is not reachable through this typed entry
// point (drop to transport.Client.Do for those).
func ExampleComposition(ctx context.Context, c *transport.Client, templateID string, format TemplateFormat, opts ...ExampleOption) (*rm.Composition, *transport.Metadata, error) {
	if !format.IsValid() {
		return nil, nil, fmt.Errorf("definition.ExampleComposition: %w: format %q is not supported in v1", transport.ErrInvalidConfig, format)
	}
	if templateID == "" {
		return nil, nil, fmt.Errorf("definition.ExampleComposition: %w: empty templateID", transport.ErrInvalidConfig)
	}
	cfg := exampleConfig{}
	for _, o := range opts {
		if o != nil {
			o(&cfg)
		}
	}
	if cfg.exampleType != "" && !cfg.exampleType.IsValid() {
		return nil, nil, fmt.Errorf("definition.ExampleComposition: %w: invalid example type %q", transport.ErrInvalidConfig, cfg.exampleType)
	}
	if cfg.detailLevel != "" && !cfg.detailLevel.IsValid() {
		return nil, nil, fmt.Errorf("definition.ExampleComposition: %w: invalid detail_level %q", transport.ErrInvalidConfig, cfg.detailLevel)
	}
	req := &transport.Request{
		Method: http.MethodGet,
		Path:   "/definition/template/" + format.PathSegment() + "/" + templateID + "/example",
		Route:  "/definition/template/{format}/{template_id}/example",
		Accept: "application/json",
	}
	if cfg.exampleType != "" || cfg.detailLevel != "" {
		q := url.Values{}
		if cfg.exampleType != "" {
			q.Set("type", string(cfg.exampleType))
		}
		if cfg.detailLevel != "" {
			q.Set("detail_level", string(cfg.detailLevel))
		}
		req.Query = q
	}
	out, meta, err := transport.Decode[rm.Composition](ctx, c, req)
	return out, meta, err
}

// extractLastPathSegment returns the trailing segment of a URL path.
// UploadTemplate uses it to name the template from the Location header when
// the reply carries no template record, such as a 204 with only a Location
// header, a 201 with an empty body or an XML template body.
func extractLastPathSegment(p string) string {
	if p == "" {
		return ""
	}
	if u, err := url.Parse(p); err == nil && u.Path != "" {
		p = u.Path
	}
	_, after, found := strings.CutLast(p, "/")
	if found {
		return after
	}
	return p
}

// Repository mirrors the package-level Definition functions as a
// dependency-injection seam.
type Repository interface {
	UploadTemplate(ctx context.Context, format TemplateFormat, body io.Reader, opts ...UploadOption) (*TemplateMetadata, *transport.Metadata, error)
	GetOperationalTemplate(ctx context.Context, templateID string, format TemplateFormat) ([]byte, *transport.Metadata, error)
	GetWebTemplate(ctx context.Context, templateID string, format TemplateFormat) ([]byte, *transport.Metadata, error)
	// GetTemplate reads the operational template, as GetOperationalTemplate
	// does.
	//
	// Deprecated: Use GetOperationalTemplate, which sends the same request
	// and returns the same result.
	GetTemplate(ctx context.Context, templateID string, format TemplateFormat) ([]byte, *transport.Metadata, error)
	ListTemplates(ctx context.Context, format TemplateFormat, opts ...ListOption) ([]TemplateMetadata, *transport.Metadata, error)
	DeleteTemplate(ctx context.Context, templateID string, format TemplateFormat) (*transport.Metadata, error)
	ExampleComposition(ctx context.Context, templateID string, format TemplateFormat, opts ...ExampleOption) (*rm.Composition, *transport.Metadata, error)
	PutStoredQuery(ctx context.Context, qualifiedName, aqlText string, opts ...StoreOption) (*StoredQueryMetadata, *transport.Metadata, error)
	PutStoredQueryVersion(ctx context.Context, qualifiedName, version, aqlText string, opts ...StoreOption) (*StoredQueryMetadata, *transport.Metadata, error)
	GetStoredQuery(ctx context.Context, qualifiedName, version string) (*StoredQueryMetadata, *transport.Metadata, error)
	ListStoredQueries(ctx context.Context, namePattern string) ([]StoredQueryMetadata, *transport.Metadata, error)
	DeleteStoredQuery(ctx context.Context, qualifiedName, version string) (*transport.Metadata, error)
}

// NewRepository binds c to a Repository.
func NewRepository(c *transport.Client) Repository { return &repository{c: c} }

type repository struct{ c *transport.Client }

func (r *repository) UploadTemplate(ctx context.Context, format TemplateFormat, body io.Reader, opts ...UploadOption) (*TemplateMetadata, *transport.Metadata, error) {
	return UploadTemplate(ctx, r.c, format, body, opts...)
}

func (r *repository) GetOperationalTemplate(ctx context.Context, templateID string, format TemplateFormat) ([]byte, *transport.Metadata, error) {
	return GetOperationalTemplate(ctx, r.c, templateID, format)
}

func (r *repository) GetWebTemplate(ctx context.Context, templateID string, format TemplateFormat) ([]byte, *transport.Metadata, error) {
	return GetWebTemplate(ctx, r.c, templateID, format)
}

func (r *repository) GetTemplate(ctx context.Context, templateID string, format TemplateFormat) ([]byte, *transport.Metadata, error) {
	return GetOperationalTemplate(ctx, r.c, templateID, format)
}

func (r *repository) ListTemplates(ctx context.Context, format TemplateFormat, opts ...ListOption) ([]TemplateMetadata, *transport.Metadata, error) {
	return ListTemplates(ctx, r.c, format, opts...)
}

func (r *repository) DeleteTemplate(ctx context.Context, templateID string, format TemplateFormat) (*transport.Metadata, error) {
	return DeleteTemplate(ctx, r.c, templateID, format)
}

func (r *repository) ExampleComposition(ctx context.Context, templateID string, format TemplateFormat, opts ...ExampleOption) (*rm.Composition, *transport.Metadata, error) {
	return ExampleComposition(ctx, r.c, templateID, format, opts...)
}

func (r *repository) PutStoredQuery(ctx context.Context, qualifiedName, aqlText string, opts ...StoreOption) (*StoredQueryMetadata, *transport.Metadata, error) {
	return PutStoredQuery(ctx, r.c, qualifiedName, aqlText, opts...)
}

func (r *repository) PutStoredQueryVersion(ctx context.Context, qualifiedName, version, aqlText string, opts ...StoreOption) (*StoredQueryMetadata, *transport.Metadata, error) {
	return PutStoredQueryVersion(ctx, r.c, qualifiedName, version, aqlText, opts...)
}

func (r *repository) GetStoredQuery(ctx context.Context, qualifiedName, version string) (*StoredQueryMetadata, *transport.Metadata, error) {
	return GetStoredQuery(ctx, r.c, qualifiedName, version)
}

func (r *repository) ListStoredQueries(ctx context.Context, namePattern string) ([]StoredQueryMetadata, *transport.Metadata, error) {
	return ListStoredQueries(ctx, r.c, namePattern)
}

func (r *repository) DeleteStoredQuery(ctx context.Context, qualifiedName, version string) (*transport.Metadata, error) {
	return DeleteStoredQuery(ctx, r.c, qualifiedName, version)
}
