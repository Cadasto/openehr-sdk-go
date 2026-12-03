---
kind: specification
---

# Telemetry

**Status:** Draft

Normative contract for the telemetry the SDK emits: the client span `transport.Client.Do` opens for each request, and the trace context it sends with it.

The SDK is a library, so it emits and never installs.
It opens client spans through the tracer provider the application gives it, or the global one, and injects trace context through the global text-map propagator.
It installs no tracer provider, propagator, exporter, sampler or meter.
Export, sampling, the resource attributes (`service.name`, `service.namespace` and the rest) and which services receive trace context are the application's choice.

The Cadasto platform's telemetry decisions inform this page; it states the part an SDK user can observe, and it alone binds the SDK.

---

## REQ-090 — OpenTelemetry hooks

`transport/` **MUST** open one OpenTelemetry client span for each `Client.Do` call that gets past its checks, and end it when the call returns.
A call refused before any attempt opens none: a nil client or request, a context already ended, a service the catalog lacks, or a path that fails validation or does not match its route template.

### Span name

The span **MUST** be named `{METHOD} {route template}` (`GET /ehr/{ehr_id}`), or the method alone when the request carries no route template.
A method outside the OpenTelemetry HTTP conventions' known set names the span `HTTP`.

### Span attributes

The span **SHOULD** carry these attributes, named as the OpenTelemetry HTTP client semantic conventions name them, so a trace says what the request was without its values:

| Attribute | Value |
|---|---|
| `http.request.method` | The method; `_OTHER` for an unknown one, with `http.request.method_original` beside it |
| `server.address`, `server.port` | The host and port the request goes to; the scheme's default port when the URL names none |
| `url.scheme` | The scheme of the request URL |
| `url.template` | The route template; absent for a request without one |
| `url.full` | The masked URL of a request with a route template ([§ Masked URL](#masked-url)); absent for a request without one |
| `http.response.status_code` | The status the server sent on the last attempt, whenever that attempt got an answer, a failed request's included |
| `http.response.body.size` | The number of body bytes read, when the body was read in full |
| `error.type` | On a failed request only: the status code as text when the call fails on a 4xx or 5xx answer, otherwise the error's Go type |
| `openehr.spec_version` | The openEHR specification version the catalog gives the service |

The span carries no `url.path` or `url.query` attribute of its own.
The retry attributes are [REQ-091](transport.md#req-091--retry-policy)'s, and the `caller.*` attributes [REQ-066](transport.md#req-066--caller-attribution)'s.

### Masked URL

The span's `url.full` **MUST** be masked, as the conventions' scrubbing asks:

- scheme, host, and the port when the request URL names one, with no userinfo;
- then the service base URL's path joined with the route template, each variable segment left as its `{placeholder}` (`/openehr/v1/ehr/{ehr_id}`);
- then, in the order they are sent, only the query parameters whose names are on the list below, each with the value `REDACTED` (`?subject_id=REDACTED&subject_namespace=REDACTED`).

A query parameter whose name is not on the list is dropped whole, since a caller can put data in a name: an AQL parameter sent over `GET` is a query parameter the caller names.
With no listed name left, `url.full` has no query.
No value is kept, not even an enumerated one.

The list holds the query parameter names the SDK's openEHR REST requests send:
`concept`, `detail_level`, `ehr_id`, `fetch`, `format`, `offset`, `path`, `q`, `query_type`, `subject_id`, `subject_namespace`, `tag_key`, `tag_target_path`, `tag_value`, `template_id`, `templateId`, `type`, `version`, `version_at_time`.

### Span status

A failed call **MUST** set the span's status to Error, a 4xx or 5xx answer included.
The call fails on a 4xx or 5xx answer when that answer's error is the one `Do` returns.
A failure after the answer, a reauthentication that fails or a context that ends during the retry wait, is not one, though the span keeps the answer's status.
When the call fails on a 4xx or 5xx answer the status description is empty, since the status code says why; for any other failure it is the error's text.
Every failure also records its error on the span as an exception event carrying the error's Go type and text.
That text is the one [REQ-093](transport.md#req-093--openehr-error-envelope-mapping) keeps free of request values, with the server's openEHR error code shown as `REDACTED`, since a server may echo a request value in it.

### Never in telemetry

The span's name, attributes, status and events **MUST NOT** carry any of these:

- the request's expanded path, a query value, a query parameter name off the list, or the unmasked URL, so no identifier written into a path and no query value reaches a span;
- the userinfo of the service base URL, a token or any other credential;
- a request or response body, and so no composition, FLAT or STRUCTURED payload, AQL text or AQL parameter;
- an identifier of a record or a person (an `ehr_id`, a composition or versioned-object uid, a subject id or namespace, a party id) beyond the placeholder its route template names.

The `caller.*` attributes carry the caller's attribution as given, and [REQ-066](transport.md#req-066--caller-attribution) says what a caller keeps out of it.

### Propagation

`Client.Do` **MUST** inject the active trace context into each request through the global OpenTelemetry text-map propagator, and **MUST NOT** install one.
Which headers go out (W3C `traceparent` and `tracestate`, baggage), and whether any do, is therefore the application's choice.
An application that sends trace context only to its own services gives a client that reaches a third party an `*http.Client` whose transport removes those headers.

### No-op safety

With no tracer provider given to `transport.WithTracerProvider` and none set globally, tracing **MUST** be a silent no-op: the SDK works with no OpenTelemetry setup.

OpenTelemetry metrics and logs are out of scope: the transport emits spans only.

- **Probes:** PROBE-050, PROBE-051
