package transport_test

// span_propagation_test.go — REQ-090: the span Do opens is ended when the
// call returns, on every path, and the request carries its trace context
// through the global text-map propagator, which Do reads and never installs.

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/cadasto/openehr-sdk-go/transport"
)

// TestSpanEndsOnEveryPath pins "end it when the call returns": the span of a
// request that succeeds, fails on a status, is retried, or gets no answer is
// ended once Do returns.
func TestSpanEndsOnEveryPath(t *testing.T) { // REQ-090
	cases := []struct {
		name    string
		handler func(hits *atomic.Int32) http.HandlerFunc
		closed  bool
		wantErr bool
	}{
		{
			name: "200",
			handler: func(*atomic.Int32) http.HandlerFunc {
				return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) }
			},
		},
		{
			name: "404",
			handler: func(*atomic.Int32) http.HandlerFunc {
				return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }
			},
			wantErr: true,
		},
		{
			name: "503 retried, then 200",
			handler: func(hits *atomic.Int32) http.HandlerFunc {
				return func(w http.ResponseWriter, _ *http.Request) {
					if hits.Add(1) == 1 {
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					}
					_, _ = w.Write([]byte(`{}`))
				}
			},
		},
		{
			name: "no answer",
			handler: func(*atomic.Int32) http.HandlerFunc {
				return func(http.ResponseWriter, *http.Request) {}
			},
			closed:  true,
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(tc.handler(&hits))
			t.Cleanup(srv.Close)
			cat, hc := newDecodeCatalog(t, srv), srv.Client()
			if tc.closed {
				srv.Close()
			}
			tp := newRecordingTracerProvider()
			c, err := transport.New(cat,
				transport.WithHTTPClient(hc),
				transport.WithTracerProvider(tp),
				transport.WithRetry(transport.RetryPolicy{MaxAttempts: 2}),
			)
			if err != nil {
				t.Fatalf("transport.New: %v", err)
			}
			_, err = c.Do(t.Context(), &transport.Request{Method: http.MethodGet, Path: "/ehr/abc", Route: "/ehr/{ehr_id}"})
			if (err != nil) != tc.wantErr {
				t.Fatalf("Do error = %v, want an error: %v; the premise of this test is gone", err, tc.wantErr)
			}
			span := tp.tracer.only(t)
			span.mu.Lock()
			ended := span.ended
			span.mu.Unlock()
			if !ended {
				t.Errorf("span %q was not ended when Do returned", span.name)
			}
		})
	}
}

// testPropagator is a W3C Trace Context propagator the test sets as the
// global one. Each is a pointer of its own, so no propagator Do might install,
// a TraceContext{} among them, compares equal to it.
type testPropagator struct{ propagation.TraceContext }

// TestTraceContextInjectedThroughGlobalPropagator pins that Do injects the
// span's trace context through the global text-map propagator, and installs
// neither a propagator nor a tracer provider: with a W3C Trace Context
// propagator set globally, the request carries the span's traceparent, and
// both globals are the same after Do as before it. It changes a global, so it
// does not run in parallel.
func TestTraceContextInjectedThroughGlobalPropagator(t *testing.T) { // REQ-090
	prevProp := otel.GetTextMapPropagator()
	t.Cleanup(func() { otel.SetTextMapPropagator(prevProp) })
	want := &testPropagator{}
	otel.SetTextMapPropagator(want)
	globalTP := otel.GetTracerProvider()

	var traceparent atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		traceparent.Store(r.Header.Get("traceparent"))
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	tp := newRecordingTracerProvider()
	tp.tracer.spanContext = trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{0x0a, 0xf7, 0x65, 0x19, 0x16, 0xcd, 0x43, 0xdd, 0x84, 0x48, 0xeb, 0x21, 0x1c, 0x80, 0x31, 0x9c},
		SpanID:     trace.SpanID{0xb7, 0xad, 0x6b, 0x71, 0x69, 0x20, 0x33, 0x31},
		TraceFlags: trace.FlagsSampled,
	})
	c, err := transport.New(newDecodeCatalog(t, srv), transport.WithHTTPClient(srv.Client()), transport.WithTracerProvider(tp))
	if err != nil {
		t.Fatalf("transport.New: %v", err)
	}
	if _, err := c.Do(t.Context(), &transport.Request{Method: http.MethodGet, Path: "/ehr/abc", Route: "/ehr/{ehr_id}"}); err != nil {
		t.Fatalf("Do: %v", err)
	}

	const wantHeader = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
	if got, _ := traceparent.Load().(string); got != wantHeader {
		t.Errorf("traceparent = %q, want %q, the span's trace context", got, wantHeader)
	}
	if got := otel.GetTextMapPropagator(); got != propagation.TextMapPropagator(want) {
		t.Errorf("global propagator after Do = %T, want the %T the test set: Do installed one", got, want)
	}
	if got := otel.GetTracerProvider(); got != globalTP {
		t.Errorf("global tracer provider after Do = %T, want the one before it: Do installed one", got)
	}
}
