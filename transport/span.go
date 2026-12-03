package transport

// span.go — the names and attributes of the client span Client.Do opens
// (REQ-090), after the OpenTelemetry HTTP client semantic conventions. The
// span is named and described by the route template only, and its url.full
// is masked: the expanded path, a query value and the userinfo never reach
// it, since any of them may hold a live identifier (an ehr_id, a subject
// id), AQL text or a credential.

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"
)

// Span attributes with no semantic-convention key.
const (
	specVersionKey    = attribute.Key("openehr.spec_version")
	retryAttemptKey   = attribute.Key("retry.attempt")
	retryBackoffMsKey = attribute.Key("retry.backoff_ms")
)

// clientSpanName returns "{METHOD} {route template}", or the method alone
// for a request with no route template. A method outside the conventions'
// known set names the span "HTTP", as the conventions say.
func clientSpanName(method, route string) string {
	if _, known := requestMethodAttribute(method); !known {
		method = "HTTP"
	}
	if route == "" {
		return method
	}
	return method + " " + route
}

// clientSpanStartAttributes returns the attributes a client span starts
// with: the method, the server's host, port and scheme, the route template
// and the masked full URL when the request has a route template, and the
// openEHR spec version of the service. basePath is the escaped path of the
// service base URL.
func clientSpanStartAttributes(method, route string, target *url.URL, basePath, specVersion string) []attribute.KeyValue {
	attrs := make([]attribute.KeyValue, 0, 8)
	m, known := requestMethodAttribute(method)
	attrs = append(attrs, m)
	if !known {
		attrs = append(attrs, semconv.HTTPRequestMethodOriginal(method))
	}
	attrs = append(attrs, semconv.ServerAddress(target.Hostname()))
	if port, ok := serverPort(target); ok {
		attrs = append(attrs, semconv.ServerPort(port))
	}
	attrs = append(attrs, semconv.URLScheme(target.Scheme))
	if route != "" {
		attrs = append(attrs,
			semconv.URLTemplate(route),
			semconv.URLFull(maskedURL(target, basePath, route)),
		)
	}
	return append(attrs, specVersionKey.String(specVersion))
}

// spanQueryNames are the query parameter names the SDK's openEHR REST
// requests send. Only these reach a span's url.full, each with its value
// masked; any other name is dropped, since a caller can put data in a name
// (an AQL parameter sent over GET is a top-level query parameter named by
// the caller). The list is printed in REQ-090's spec section; the two
// change together.
var spanQueryNames = map[string]bool{
	"concept":           true,
	"detail_level":      true,
	"ehr_id":            true,
	"fetch":             true,
	"format":            true,
	"offset":            true,
	"path":              true,
	"q":                 true,
	"query_type":        true,
	"subject_id":        true,
	"subject_namespace": true,
	"tag_key":           true,
	"tag_target_path":   true,
	"tag_value":         true,
	"template_id":       true,
	"templateId":        true,
	"type":              true,
	"version":           true,
	"version_at_time":   true,
}

// redacted replaces every query value a span's url.full keeps.
const redacted = "REDACTED"

// maskedURL returns the url.full of a routed request: target's scheme and
// host (with its port when the URL names one), the base path joined with the
// route template, whose variable segments stay {placeholders}, and the
// query pairs whose names are on spanQueryNames, in the order they are
// sent, each with the value "REDACTED". It never carries userinfo, a path
// value or a query value.
func maskedURL(target *url.URL, basePath, route string) string {
	var b strings.Builder
	b.WriteString(target.Scheme)
	b.WriteString("://")
	b.WriteString(target.Host)
	b.WriteString(joinPaths(basePath, route))
	sep := byte('?')
	for pair := range strings.SplitSeq(target.RawQuery, "&") {
		rawName, _, _ := strings.Cut(pair, "=")
		name, err := url.QueryUnescape(rawName)
		if err != nil || !spanQueryNames[name] {
			continue
		}
		b.WriteByte(sep)
		b.WriteString(name)
		b.WriteString("=" + redacted)
		sep = '&'
	}
	return b.String()
}

// requestMethodAttribute returns the http.request.method attribute for
// method, and whether the method is one the conventions know. An unknown
// method is recorded as "_OTHER".
func requestMethodAttribute(method string) (attribute.KeyValue, bool) {
	switch method {
	case http.MethodGet:
		return semconv.HTTPRequestMethodGet, true
	case http.MethodHead:
		return semconv.HTTPRequestMethodHead, true
	case http.MethodPost:
		return semconv.HTTPRequestMethodPost, true
	case http.MethodPut:
		return semconv.HTTPRequestMethodPut, true
	case http.MethodPatch:
		return semconv.HTTPRequestMethodPatch, true
	case http.MethodDelete:
		return semconv.HTTPRequestMethodDelete, true
	case http.MethodOptions:
		return semconv.HTTPRequestMethodOptions, true
	case http.MethodConnect:
		return semconv.HTTPRequestMethodConnect, true
	case http.MethodTrace:
		return semconv.HTTPRequestMethodTrace, true
	case "QUERY":
		return semconv.HTTPRequestMethodQuery, true
	default:
		return semconv.HTTPRequestMethodOther, false
	}
}

// serverPort returns the port the request goes to: the URL's own, or the
// scheme's default. It reports false when the URL names neither.
func serverPort(u *url.URL) (int, bool) {
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		return n, err == nil
	}
	switch u.Scheme {
	case "https":
		return 443, true
	case "http":
		return 80, true
	default:
		return 0, false
	}
}

// failedOnStatus reports whether a call failed on a 4xx or 5xx answer: one
// arrived, and the error Do returns is that answer's own (answerErr). A
// failure after the answer, a reauthentication that failed or a retry wait
// the context ended, keeps the answer's status on the span, but the call
// failed on that later error, not on the status.
func failedOnStatus(resp *Response, answerErr bool) bool {
	return answerErr && resp != nil &&
		resp.StatusCode >= http.StatusBadRequest && resp.StatusCode < 600
}

// clientSpanErrorType returns the error.type attribute of a failed request:
// the status code as text when the call failed on a 4xx or 5xx answer,
// otherwise the error's Go type, a low-cardinality value that names no
// request value.
func clientSpanErrorType(resp *Response, answerErr bool, err error) attribute.KeyValue {
	if failedOnStatus(resp, answerErr) {
		return semconv.ErrorTypeKey.String(strconv.Itoa(resp.StatusCode))
	}
	return semconv.ErrorType(err)
}

// clientSpanStatusDescription returns the description of a failed span's
// Error status. A call that failed on a 4xx or 5xx answer leaves it empty,
// since the status code already says why, as the conventions ask; any other
// failure gives the error's span text.
func clientSpanStatusDescription(resp *Response, answerErr bool, err error) string {
	if failedOnStatus(resp, answerErr) {
		return ""
	}
	return spanErrorText(err)
}

// recordSpanError adds the exception event of a failed call to span: the
// error's Go type and its span text. It is written here rather than by
// span.RecordError, which would put the error's own text on the span.
func recordSpanError(span trace.Span, err error) {
	span.AddEvent(semconv.ExceptionEventName, trace.WithAttributes(
		semconv.ExceptionType(fmt.Sprintf("%T", err)),
		semconv.ExceptionMessage(spanErrorText(err)),
	))
}

// spanErrorText returns err's text with the openEHR error code of the
// *WireError in its chain shown as REDACTED. The rest of the text names the
// route template and never a path or a query value (REQ-093), but the code is
// the server's own text, and a server may echo a request value in it, an
// ehr_id among them. Callers and observers still get the code from err.
func spanErrorText(err error) string {
	text := err.Error()
	if we, ok := errors.AsType[*WireError](err); ok && we != nil && we.OpenEHR != nil && we.OpenEHR.Code != "" {
		text = strings.ReplaceAll(text, fmt.Sprintf(" code=%q", we.OpenEHR.Code), " code="+redacted)
	}
	return text
}
