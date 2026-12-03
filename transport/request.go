package transport

import (
	"cmp"
	"net/http"
	"net/url"
	"strings"
)

// Request describes one outgoing openEHR REST request. Leaf clients
// construct Request values and pass them to Client.Do; the transport
// resolves the service base URL, plumbs the openehr-* and auth
// headers, and applies the retry / OTel envelope.
//
// Request is a value type; do not share one across goroutines while
// mutating it.
type Request struct {
	// Method is the HTTP method (GET / POST / PUT / DELETE / HEAD /
	// OPTIONS / PATCH).
	Method string
	// ServiceID is the catalog identifier this request targets;
	// defaults to "org.openehr.rest" when empty (the most common case
	// for leaf clients in openehr/client/*).
	ServiceID string
	// Path is the path segment appended to the resolved service
	// base URL. It must begin with "/". Path parameters are caller-
	// substituted; the transport does not perform path templating.
	//
	// Path is a decoded path (net/url [url.URL.Path] semantics): the
	// transport is the only path encoder and percent-encodes it exactly
	// once via [url.URL.String]. Callers interpolate raw, decoded path
	// parameters (e.g. a template id `Referral Request.v1`) and must not
	// pre-escape them with [url.PathEscape]; doing so double-encodes
	// (` ` → `%20` → `%2520`) and the request fails with 404.
	//
	// Segment legality is a separate question from encoding: the transport
	// validates every decoded segment before building the URL and refuses
	// a traversal, empty, backslash-bearing, or control-character segment
	// with [ErrInvalidPathSegment]. The SDK does not assume openEHR ids
	// carry no `/`, since a hostile id could exploit that assumption. Use [ValidatePathSegment] to preflight one interpolated
	// parameter.
	Path string
	// Route is the path template the transport names the request by
	// (e.g. "/ehr/{ehr_id}/composition"). When it is empty the two
	// places that need a name behave differently:
	//
	//   - The OTel span is named by the method alone and carries no
	//     url.template or url.full; Observation.Route falls back to
	//     Path, so it may carry the resolved path.
	//   - Diagnostic strings do not. They render the stable placeholder
	//     "(unrouted)" instead, because Path may hold a caller-supplied
	//     identifier and error strings must not carry such values.
	//
	// Route is optional for a raw transport.Do caller, but required for
	// any request that interpolates a parameter into Path: the arity check
	// that catches a separator smuggled inside one parameter runs only
	// when Route is set, so leaving it empty silently disables that
	// check. Every leaf client in openehr/client sets it.
	Route string
	// Query is added to the query of the service base URL. That query is
	// sent as configured, and these pairs follow it, sorted by key; a key
	// already in it is replaced. Keys and values are percent-encoded, so a
	// space is sent as `%20`, never as `+`.
	Query url.Values
	// Headers carries extra caller-supplied headers, merged after
	// the transport's standard plumbing so callers can override it,
	// with one exception: when the token source returns a token that is
	// not the zero Token (see auth.Token.IsZero), the Authorization
	// header made from it replaces one set here. A caller that sends its
	// own Authorization sets NoAuth, or uses a token source that returns
	// the zero Token, such as auth.AnonymousTokenSource, the default.
	Headers http.Header
	// Body is the pre-marshalled request body. The codec choice is the
	// caller's responsibility; the transport sets Content-Type from
	// ContentType (default "application/json").
	Body []byte
	// ContentType, when non-empty, sets the Content-Type header. The
	// default is application/json (canonical JSON).
	ContentType string
	// Accept, when non-empty, sets the Accept header. Default
	// "application/json".
	Accept string
	// IfMatch sets the If-Match header. The value is
	// canonicalised to a quoted strong validator if not already
	// quoted.
	IfMatch string
	// Prefer sets the Prefer header. PreferDefault omits the
	// header.
	Prefer Prefer
	// AuditDetailsHeader sets the openehr-audit-details header. The
	// caller pre-encodes their *rm.AuditDetails to the openEHR
	// dotted-attribute header grammar (via client.MarshalAuditDetails),
	// not JSON; the transport does not allocate codecs. Empty omits the
	// header.
	AuditDetailsHeader string
	// RMVersion sets the openehr-version header. It conveys the
	// committed VERSION's lifecycle_state as the dotted-attribute value
	// `lifecycle_state.code_string="<code>"` (via
	// client.FormatLifecycleStateHeader), not an RM spec version. Empty omits
	// the header.
	RMVersion string
	// TemplateID sets the openehr-template-id header. Empty
	// omits the header.
	TemplateID string
	// URI sets the openehr-uri header. Empty omits.
	URI string
	// ItemTag sets the openehr-item-tag header. Empty omits.
	ItemTag string
	// VersionItemTag sets the openehr-version-item-tag header. Empty
	// omits.
	VersionItemTag string
	// NoAuth suppresses the Authorization header for this request
	// even when a TokenSource is configured. Used for endpoints that
	// reject bearer tokens (typically capabilities probes).
	NoAuth bool
}

// effectiveRoute returns Route, falling back to Path. Used for the REQ-098
// Observation.Route only, which may carry the resolved path. The span never
// falls back to Path (REQ-090), and human-readable error strings use
// routeOrPlaceholder instead (REQ-093): see that doc comment for why the
// two must not share a fallback.
func (r *Request) effectiveRoute() string {
	return cmp.Or(r.Route, r.Path)
}

// unroutedRoute is the stable, value-free placeholder substituted for the
// route template in diagnostic strings when the caller left Request.Route
// unset. Its exact text is normative — transport.md § REQ-093, the
// "Unrouted requests render a placeholder" clause — not an implementation
// detail free to change: a caller may already match against it.
const unroutedRoute = "(unrouted)"

// routeOrPlaceholder returns Route, or unroutedRoute when Route is unset.
// Unlike effectiveRoute, it never falls back to Path: Path may carry a
// caller-supplied identifier (an EHR id, a composition uid, …), and REQ-093
// requires transport error strings — doOnce's "transport: %s %s: …"
// diagnostics, and the Route captured on WireError and DecodeError — stay
// value-free. Every human-readable error surface in this package uses this
// method instead of effectiveRoute.
func (r *Request) routeOrPlaceholder() string {
	return cmp.Or(r.Route, unroutedRoute)
}

func (r *Request) effectiveServiceID() string {
	return cmp.Or(r.ServiceID, "org.openehr.rest")
}

func (r *Request) effectiveContentType() string {
	return cmp.Or(r.ContentType, "application/json")
}

func (r *Request) effectiveAccept() string {
	return cmp.Or(r.Accept, "application/json")
}

func (r *Request) effectiveMethod() string {
	if r.Method == "" {
		return "GET"
	}
	return strings.ToUpper(r.Method)
}
