package transport

// span.go — the names and attributes of the client span Client.Do opens
// (REQ-090), after the OpenTelemetry HTTP client semantic conventions. The
// span is named and described by the route template only: the expanded
// path, the query and the full URL never reach it, since any of them may
// hold a live identifier (an ehr_id, a subject id) or AQL text.

import (
	"net/http"
	"net/url"
	"strconv"

	"go.opentelemetry.io/otel/attribute"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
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
// when the request has one, and the openEHR spec version of the service.
func clientSpanStartAttributes(method, route string, target *url.URL, specVersion string) []attribute.KeyValue {
	attrs := make([]attribute.KeyValue, 0, 7)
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
		attrs = append(attrs, semconv.URLTemplate(route))
	}
	return append(attrs, specVersionKey.String(specVersion))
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

// clientSpanErrorType returns the error.type attribute of a failed request:
// the status code as text for a 4xx or 5xx answer, otherwise the error's Go
// type, a low-cardinality value that names no request value.
func clientSpanErrorType(resp *Response, err error) attribute.KeyValue {
	if resp != nil && resp.StatusCode >= http.StatusBadRequest {
		return semconv.ErrorTypeKey.String(strconv.Itoa(resp.StatusCode))
	}
	return semconv.ErrorType(err)
}

// clientSpanStatusDescription returns the description of a failed span's
// Error status. A 4xx or 5xx answer leaves it empty, since the status code
// already says why, as the conventions ask; any other failure gives the
// error's text, which names the route template and never a path or a query
// value (REQ-093).
func clientSpanStatusDescription(resp *Response, err error) string {
	if resp != nil && resp.StatusCode >= http.StatusBadRequest {
		return ""
	}
	return err.Error()
}
