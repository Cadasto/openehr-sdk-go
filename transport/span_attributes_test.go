package transport_test

// span_attributes_test.go — REQ-090 § Spans: the name and attributes of a
// request's span, and what never reaches it. The tracer is the recording one
// span_status_test.go defines; it keeps the name, every attribute, the status
// and every event, which is all an exporter could send on.

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"

	"github.com/cadasto/openehr-sdk-go/auth"
	"github.com/cadasto/openehr-sdk-go/smart/discovery"
	"github.com/cadasto/openehr-sdk-go/transport"
)

// Marker values standing in for what never reaches a span: record and person
// identifiers in the path and the query, AQL text in the query, a query
// parameter name the SDK never sends, the service base URL's userinfo and
// query. Each is distinctive enough that finding it anywhere in a span is a
// leak.
const (
	ehrIDMarker     = "ehr-marker-7d44b88c"
	subjectMarker   = "subject-marker-90210"
	namespaceMarker = "namespace-marker-bsn"
	aqlMarker       = "aql-marker-31337"
	userMarker      = "user-marker-alice"
	passwordMarker  = "password-marker-s3cret"
	baseQueryMarker = "base-query-marker-k3y"
	nameMarker      = "name-marker-bsn"
)

var spanMarkers = []string{ehrIDMarker, subjectMarker, namespaceMarker, aqlMarker, userMarker, passwordMarker, baseQueryMarker, nameMarker}

// forbiddenSpanKeys are the attributes the span never carries: the path and
// the query on their own, and the URL, path and query attributes of the older
// conventions the span used to follow.
var forbiddenSpanKeys = []attribute.Key{
	"url.path", "url.query", "http.url", "http.target", "http.route",
	"http.method", "http.status_code", "http.response_content_length",
}

// markerCatalog returns a catalog whose base URL for the openEHR REST service
// is base plus "/openehr/v1", with the userinfo and query markers.
func markerCatalog(t *testing.T, base string) *discovery.ServiceCatalog {
	t.Helper()
	u := discovery.MustParseURL(base + "/openehr/v1?key=" + baseQueryMarker)
	u.User = url.UserPassword(userMarker, passwordMarker)
	cat, err := discovery.NewStaticCatalog(discovery.StaticConfig{
		Issuer: "https://test.example.com",
		Services: map[string]discovery.ServiceEntry{
			discovery.ServiceIDOpenEHRRest: {BaseURL: u, SpecVersion: discovery.SpecVersionPin},
		},
	})
	if err != nil {
		t.Fatalf("NewStaticCatalog: %v", err)
	}
	return cat
}

// spanTexts returns every piece of text a span carries: its name, each
// attribute's key and value, its status description, and each event's name
// and attributes.
func spanTexts(s *recordingSpan) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []string{s.name, s.statusDesc}
	for k, v := range s.attrs {
		out = append(out, string(k), v.String())
	}
	for _, e := range s.events {
		out = append(out, e.name)
		for _, kv := range e.attrs {
			out = append(out, string(kv.Key), kv.Value.String())
		}
	}
	return out
}

// TestSpanCarriesNoRequestValue pins REQ-090's masked url.full and the
// never-in-telemetry list: no record or person identifier, no AQL text, no
// query parameter name off the SDK's list, no userinfo and no query of the
// base URL reaches a span's name, attributes, status or events. Every request
// carries the markers in its URL, and every server echoes them in its body, as
// an openEHR server's error message often does, and the ehr_id in its error
// code too, which the span shows as REDACTED. Each case also checks the
// span's exact url.template and url.full: a listed parameter's value shows as
// REDACTED, an unlisted name is dropped, a path identifier shows as its
// {placeholder}, and an unrouted request has neither attribute.
func TestSpanCarriesNoRequestValue(t *testing.T) { // REQ-090
	subjectQuery := url.Values{"subject_id": {subjectMarker}, "subject_namespace": {namespaceMarker}}
	aqlQuery := url.Values{
		"q":        {"SELECT c FROM EHR e CONTAINS COMPOSITION c WHERE c/uid/value = '" + aqlMarker + "'"},
		"fetch":    {"10"},
		nameMarker: {"1"},
	}
	cases := []struct {
		name string
		// statuses are the server's answers, one per attempt; none means the
		// server is gone and the request fails on the network.
		statuses []int
		req      transport.Request
		retry    bool
		wantErr  bool
		// wantFull is the span's url.full after "{origin}", the scheme, host
		// and port; empty means the span carries none.
		wantFull string
	}{
		{
			name:     "listed parameter values, 200",
			statuses: []int{http.StatusOK},
			req:      transport.Request{Method: http.MethodGet, Path: "/ehr", Route: "/ehr", Query: subjectQuery},
			wantFull: "/openehr/v1/ehr?subject_id=REDACTED&subject_namespace=REDACTED",
		},
		{
			name:     "path identifier, 404 echoing it",
			statuses: []int{http.StatusNotFound},
			req:      transport.Request{Method: http.MethodGet, Path: "/ehr/" + ehrIDMarker, Route: "/ehr/{ehr_id}"},
			wantErr:  true,
			wantFull: "/openehr/v1/ehr/{ehr_id}",
		},
		{
			name:     "unlisted parameter name beside AQL text, 400 echoing them",
			statuses: []int{http.StatusBadRequest},
			req:      transport.Request{Method: http.MethodGet, Path: "/query/aql", Route: "/query/aql", Query: aqlQuery},
			wantErr:  true,
			wantFull: "/openehr/v1/query/aql?fetch=REDACTED&q=REDACTED",
		},
		{
			name:     "AQL text, 503 then 200",
			statuses: []int{http.StatusServiceUnavailable, http.StatusOK},
			req:      transport.Request{Method: http.MethodGet, Path: "/query/aql", Route: "/query/aql", Query: aqlQuery},
			retry:    true,
			wantFull: "/openehr/v1/query/aql?fetch=REDACTED&q=REDACTED",
		},
		{
			name:     "unrouted path identifier, 200",
			statuses: []int{http.StatusOK},
			req:      transport.Request{Method: http.MethodGet, Path: "/ehr/" + ehrIDMarker, Query: subjectQuery},
		},
		{
			name:     "path identifier and listed values, network failure",
			req:      transport.Request{Method: http.MethodGet, Path: "/ehr/" + ehrIDMarker, Route: "/ehr/{ehr_id}", Query: subjectQuery},
			wantErr:  true,
			wantFull: "/openehr/v1/ehr/{ehr_id}?subject_id=REDACTED&subject_namespace=REDACTED",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				n := int(hits.Add(1))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.statuses[min(n, len(tc.statuses))-1])
				_, _ = w.Write([]byte(`{"code":"` + ehrIDMarker + `","message":"` + strings.Join(spanMarkers, " ") + `"}`))
			}))
			t.Cleanup(srv.Close)
			if len(tc.statuses) == 0 {
				srv.Close()
			}
			tp := newRecordingTracerProvider()
			opts := []transport.Option{transport.WithHTTPClient(srv.Client()), transport.WithTracerProvider(tp)}
			if tc.retry {
				opts = append(opts, transport.WithRetry(transport.RetryPolicy{MaxAttempts: 2}))
			}
			c, err := transport.New(markerCatalog(t, srv.URL), opts...)
			if err != nil {
				t.Fatalf("transport.New: %v", err)
			}

			req := tc.req
			_, err = c.Do(t.Context(), &req)
			if gotErr := err != nil; gotErr != tc.wantErr {
				t.Fatalf("Do(%s %s) error = %v, want an error: %v; the premise of this test is gone", req.Method, req.Path, err, tc.wantErr)
			}
			if want := int32(len(tc.statuses)); hits.Load() != want {
				t.Fatalf("the server saw %d requests, want %d; the premise of this test is gone", hits.Load(), want)
			}

			span := tp.tracer.only(t)
			for _, text := range spanTexts(span) {
				for _, m := range spanMarkers {
					if strings.Contains(text, m) {
						t.Errorf("span %q carries %q in %q, want no request value on a span", span.name, m, text)
					}
				}
			}
			for _, key := range forbiddenSpanKeys {
				if v, ok := span.attr(key); ok {
					t.Errorf("span %q carries %s = %q, want no such attribute", span.name, key, v.String())
				}
			}
			got, ok := span.attr(semconv.URLTemplateKey)
			switch {
			case req.Route == "" && ok:
				t.Errorf("unrouted span %q carries %s = %q, want none", span.name, semconv.URLTemplateKey, got.String())
			case req.Route != "" && (!ok || got.AsString() != req.Route):
				t.Errorf("span %q %s = %q (present %v), want %q", span.name, semconv.URLTemplateKey, got.String(), ok, req.Route)
			}
			full, ok := span.attr(semconv.URLFullKey)
			switch {
			case tc.wantFull == "" && ok:
				t.Errorf("span %q carries %s = %q, want none", span.name, semconv.URLFullKey, full.String())
			case tc.wantFull != "" && (!ok || full.AsString() != srv.URL+tc.wantFull):
				t.Errorf("span %q %s = %q (present %v), want %q", span.name, semconv.URLFullKey, full.String(), ok, srv.URL+tc.wantFull)
			}
		})
	}
}

// TestSpanAttributeSet pins REQ-090's span name and attribute set: the name is
// the method and the route template, or the method alone for an unrouted
// request; the attributes are the OpenTelemetry HTTP client conventions' names
// for the method, the server's address, port and scheme, the route template,
// the masked full URL, the status code and the response size, beside openehr.spec_version and
// retry.attempt. A failed request adds error.type, the status code as text for
// a 4xx or 5xx answer, and has an Error status with no description, since the
// status code says why.
func TestSpanAttributeSet(t *testing.T) { // REQ-090
	cases := []struct {
		name     string
		status   int
		body     string
		req      transport.Request
		wantName string
		// want holds every attribute the span carries, as Emit renders it,
		// with the server port as "{port}".
		want       map[attribute.Key]string
		wantStatus codes.Code
	}{
		{
			name:     "routed GET, 200",
			status:   http.StatusOK,
			body:     `{}`,
			req:      transport.Request{Method: http.MethodGet, Path: "/ehr/abc", Route: "/ehr/{ehr_id}"},
			wantName: "GET /ehr/{ehr_id}",
			want: map[attribute.Key]string{
				semconv.HTTPRequestMethodKey:      "GET",
				semconv.ServerAddressKey:          "127.0.0.1",
				semconv.ServerPortKey:             "{port}",
				semconv.URLSchemeKey:              "http",
				semconv.URLTemplateKey:            "/ehr/{ehr_id}",
				semconv.URLFullKey:                "http://127.0.0.1:{port}/openehr/v1/ehr/{ehr_id}",
				"openehr.spec_version":            discovery.SpecVersionPin,
				"retry.attempt":                   "0",
				semconv.HTTPResponseStatusCodeKey: "200",
				semconv.HTTPResponseBodySizeKey:   "2",
			},
			wantStatus: codes.Unset,
		},
		{
			name:     "routed DELETE, 404",
			status:   http.StatusNotFound,
			body:     `{"code":"NOT_FOUND"}`,
			req:      transport.Request{Method: http.MethodDelete, Path: "/ehr/abc/composition/def", Route: "/ehr/{ehr_id}/composition/{preceding_version_uid}"},
			wantName: "DELETE /ehr/{ehr_id}/composition/{preceding_version_uid}",
			want: map[attribute.Key]string{
				semconv.HTTPRequestMethodKey:      "DELETE",
				semconv.ServerAddressKey:          "127.0.0.1",
				semconv.ServerPortKey:             "{port}",
				semconv.URLSchemeKey:              "http",
				semconv.URLTemplateKey:            "/ehr/{ehr_id}/composition/{preceding_version_uid}",
				semconv.URLFullKey:                "http://127.0.0.1:{port}/openehr/v1/ehr/{ehr_id}/composition/{preceding_version_uid}",
				"openehr.spec_version":            discovery.SpecVersionPin,
				"retry.attempt":                   "0",
				semconv.HTTPResponseStatusCodeKey: "404",
				semconv.HTTPResponseBodySizeKey:   "20",
				semconv.ErrorTypeKey:              "404",
			},
			wantStatus: codes.Error,
		},
		{
			name:     "routed method outside the conventions' set, 200",
			status:   http.StatusOK,
			body:     `{}`,
			req:      transport.Request{Method: "PROPFIND", Path: "/ehr/abc", Route: "/ehr/{ehr_id}"},
			wantName: "HTTP /ehr/{ehr_id}",
			want: map[attribute.Key]string{
				semconv.HTTPRequestMethodKey:         "_OTHER",
				semconv.HTTPRequestMethodOriginalKey: "PROPFIND",
				semconv.ServerAddressKey:             "127.0.0.1",
				semconv.ServerPortKey:                "{port}",
				semconv.URLSchemeKey:                 "http",
				semconv.URLTemplateKey:               "/ehr/{ehr_id}",
				semconv.URLFullKey:                   "http://127.0.0.1:{port}/openehr/v1/ehr/{ehr_id}",
				"openehr.spec_version":               discovery.SpecVersionPin,
				"retry.attempt":                      "0",
				semconv.HTTPResponseStatusCodeKey:    "200",
				semconv.HTTPResponseBodySizeKey:      "2",
			},
			wantStatus: codes.Unset,
		},
		{
			name:     "unrouted GET, 500",
			status:   http.StatusInternalServerError,
			body:     ``,
			req:      transport.Request{Method: http.MethodGet, Path: "/ehr/abc"},
			wantName: "GET",
			want: map[attribute.Key]string{
				semconv.HTTPRequestMethodKey:      "GET",
				semconv.ServerAddressKey:          "127.0.0.1",
				semconv.ServerPortKey:             "{port}",
				semconv.URLSchemeKey:              "http",
				"openehr.spec_version":            discovery.SpecVersionPin,
				"retry.attempt":                   "0",
				semconv.HTTPResponseStatusCodeKey: "500",
				semconv.HTTPResponseBodySizeKey:   "0",
				semconv.ErrorTypeKey:              "500",
			},
			wantStatus: codes.Error,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)
			port := strconv.Itoa(srv.Listener.Addr().(*net.TCPAddr).Port)
			tp := newRecordingTracerProvider()
			c, err := transport.New(newDecodeCatalog(t, srv), transport.WithHTTPClient(srv.Client()), transport.WithTracerProvider(tp))
			if err != nil {
				t.Fatalf("transport.New: %v", err)
			}

			req := tc.req
			_, err = c.Do(t.Context(), &req)
			if gotErr, wantErr := err != nil, tc.wantStatus == codes.Error; gotErr != wantErr {
				t.Fatalf("Do(%s %s) error = %v, want an error: %v; the premise of this test is gone", req.Method, req.Path, err, wantErr)
			}

			span := tp.tracer.only(t)
			if span.name != tc.wantName {
				t.Errorf("span name = %q, want %q", span.name, tc.wantName)
			}
			got := map[attribute.Key]string{}
			span.mu.Lock()
			for k, v := range span.attrs {
				got[k] = v.String()
			}
			statusCode, statusDesc := span.statusCode, span.statusDesc
			span.mu.Unlock()
			for k, w := range tc.want {
				w = strings.ReplaceAll(w, "{port}", port)
				if g, ok := got[k]; !ok || g != w {
					t.Errorf("span %q %s = %q (present %v), want %q", span.name, k, g, ok, w)
				}
			}
			for k, g := range got {
				if _, ok := tc.want[k]; !ok {
					t.Errorf("span %q carries %s = %q, want no such attribute", span.name, k, g)
				}
			}
			if statusCode != tc.wantStatus || statusDesc != "" {
				t.Errorf("span %q status = (%v, %q), want (%v, \"\")", span.name, statusCode, statusDesc, tc.wantStatus)
			}
		})
	}
}

// TestSpanOfANetworkFailure pins that a request that gets no answer has an
// Error status and an error.type naming the error's Go type, and carries no
// status code. The description is the error's text, which names the route
// template, not the URL net/http's error would print.
func TestSpanOfANetworkFailure(t *testing.T) { // REQ-090
	srv := httptest.NewServer(http.NotFoundHandler())
	cat, hc := newDecodeCatalog(t, srv), srv.Client()
	srv.Close()
	tp := newRecordingTracerProvider()
	c, err := transport.New(cat, transport.WithHTTPClient(hc), transport.WithTracerProvider(tp))
	if err != nil {
		t.Fatalf("transport.New: %v", err)
	}
	if _, err := c.Do(t.Context(), &transport.Request{Method: http.MethodGet, Path: "/ehr/abc", Route: "/ehr/{ehr_id}"}); err == nil {
		t.Fatal("Do against a closed server succeeded; the premise of this test is gone")
	}
	span := tp.tracer.only(t)
	if v, ok := span.attr(semconv.HTTPResponseStatusCodeKey); ok {
		t.Errorf("span %q carries %s = %q, want none: no answer arrived", span.name, semconv.HTTPResponseStatusCodeKey, v.String())
	}
	if v, ok := span.attr(semconv.ErrorTypeKey); !ok || v.AsString() == "" || v.AsString() == semconv.ErrorTypeOther.Value.AsString() {
		t.Errorf("span %q %s = %q (present %v), want the error's Go type", span.name, semconv.ErrorTypeKey, v.String(), ok)
	}
	span.mu.Lock()
	statusCode, statusDesc := span.statusCode, span.statusDesc
	span.mu.Unlock()
	if statusCode != codes.Error || !strings.Contains(statusDesc, "/ehr/{ehr_id}") || strings.Contains(statusDesc, "/ehr/abc") {
		t.Errorf("span %q status = (%v, %q), want Error with the route template and not the path", span.name, statusCode, statusDesc)
	}
}

// cancelAfterRoundTrip cancels the request's context once the server's answer
// is in, so the retry wait that follows a retryable answer finds it ended.
type cancelAfterRoundTrip struct {
	base   http.RoundTripper
	cancel context.CancelFunc
}

func (rt cancelAfterRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := rt.base.RoundTrip(r)
	rt.cancel()
	return resp, err
}

// TestSpanOfACallCancelledInTheRetryWait pins that a call whose context ends
// during the retry wait after a 503 failed on the context, not on the status:
// Do returns the context's error, and the span's error.type and status
// description name that error, not the 503 the server sent before.
func TestSpanOfACallCancelledInTheRetryWait(t *testing.T) { // REQ-090
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hc := srv.Client()
	hc.Transport = cancelAfterRoundTrip{base: hc.Transport, cancel: cancel}
	tp := newRecordingTracerProvider()
	c, err := transport.New(newDecodeCatalog(t, srv),
		transport.WithHTTPClient(hc),
		transport.WithTracerProvider(tp),
		transport.WithRetry(transport.RetryPolicy{MaxAttempts: 2}),
	)
	if err != nil {
		t.Fatalf("transport.New: %v", err)
	}
	_, err = c.Do(ctx, &transport.Request{Method: http.MethodGet, Path: "/ehr/abc", Route: "/ehr/{ehr_id}"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Do error = %v, want context.Canceled; the premise of this test is gone", err)
	}
	span := tp.tracer.only(t)
	if v, _ := span.attr(semconv.HTTPResponseStatusCodeKey); v.AsInt64() != http.StatusServiceUnavailable {
		t.Errorf("span %q %s = %q, want 503: the answer arrived", span.name, semconv.HTTPResponseStatusCodeKey, v.String())
	}
	wantType := semconv.ErrorType(context.Canceled).Value.AsString()
	if v, _ := span.attr(semconv.ErrorTypeKey); v.AsString() != wantType {
		t.Errorf("span %q %s = %q, want %q, the context error's type", span.name, semconv.ErrorTypeKey, v.AsString(), wantType)
	}
	span.mu.Lock()
	statusCode, statusDesc := span.statusCode, span.statusDesc
	span.mu.Unlock()
	if statusCode != codes.Error || statusDesc != context.Canceled.Error() {
		t.Errorf("span %q status = (%v, %q), want (Error, %q)", span.name, statusCode, statusDesc, context.Canceled.Error())
	}
}

// TestSpanOfAFailureAfterTheAnswer pins that error.type and the status
// description take the status code form only when the call failed on a 4xx
// or 5xx answer. A context that ends during the retry wait after a 503 whose
// body was cut, and a reauthentication that fails after a 401, both keep the
// answer's error in Do's error, yet the call failed on the later error: the
// span keeps the status code and gives that error's type and text. A status
// of 600 is outside 4xx and 5xx, so it gets the error's type and text too.
func TestSpanOfAFailureAfterTheAnswer(t *testing.T) { // REQ-090
	errReauth := errors.New("reauth refused")
	cases := []struct {
		name    string
		handler http.HandlerFunc
		status  int
		opts    func(cancel context.CancelFunc, tp *recordingTracerProvider) []transport.Option
		wantIs  error
	}{
		{
			name:    "503 cut mid-body, context ended in the retry wait",
			handler: cutBodyHandler(http.StatusServiceUnavailable, nil, cutPartialBody, nil),
			status:  http.StatusServiceUnavailable,
			opts: func(cancel context.CancelFunc, tp *recordingTracerProvider) []transport.Option {
				// retry.backoff_ms is set just before the retry wait.
				tp.tracer.onAttr = func(k attribute.Key) {
					if k == "retry.backoff_ms" {
						cancel()
					}
				}
				return []transport.Option{transport.WithRetry(transport.RetryPolicy{MaxAttempts: 2})}
			},
			wantIs: context.Canceled,
		},
		{
			name: "401, reauthentication failed",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"code":"` + ehrIDMarker + `"}`))
			},
			status: http.StatusUnauthorized,
			opts: func(context.CancelFunc, *recordingTracerProvider) []transport.Option {
				return []transport.Option{
					transport.WithTokenSource(auth.StaticTokenSource(auth.Token{Value: "tok"})),
					transport.WithReauthOn401(auth.ReautherFunc(func(context.Context) error { return errReauth })),
				}
			},
			wantIs: errReauth,
		},
		{
			name:    "600",
			handler: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(600) },
			status:  600,
			opts:    func(context.CancelFunc, *recordingTracerProvider) []transport.Option { return nil },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			tp := newRecordingTracerProvider()
			opts := append([]transport.Option{transport.WithTracerProvider(tp)}, tc.opts(cancel, tp)...)
			c := newBodyReadClient(t, tc.handler, opts...)
			_, err := c.Do(ctx, &transport.Request{Method: http.MethodGet, Path: "/ehr/abc", Route: "/ehr/{ehr_id}"})
			if err == nil || (tc.wantIs != nil && !errors.Is(err, tc.wantIs)) {
				t.Fatalf("Do error = %v, want one matching %v; the premise of this test is gone", err, tc.wantIs)
			}
			span := tp.tracer.only(t)
			if v, _ := span.attr(semconv.HTTPResponseStatusCodeKey); v.AsInt64() != int64(tc.status) {
				t.Errorf("span %q %s = %q, want %d: the answer arrived", span.name, semconv.HTTPResponseStatusCodeKey, v.String(), tc.status)
			}
			wantType := semconv.ErrorType(err).Value.AsString()
			if v, _ := span.attr(semconv.ErrorTypeKey); v.AsString() != wantType {
				t.Errorf("span %q %s = %q, want %q, the error's type", span.name, semconv.ErrorTypeKey, v.AsString(), wantType)
			}
			span.mu.Lock()
			statusCode, statusDesc := span.statusCode, span.statusDesc
			span.mu.Unlock()
			if statusCode != codes.Error || statusDesc == "" || strings.Contains(statusDesc, ehrIDMarker) {
				t.Errorf("span %q status = (%v, %q), want Error with the error's text, its code masked", span.name, statusCode, statusDesc)
			}
			if !strings.Contains(statusDesc, strconv.Itoa(tc.status)) {
				t.Errorf("span %q status description %q, want the error's text naming status %d", span.name, statusDesc, tc.status)
			}
		})
	}
}
