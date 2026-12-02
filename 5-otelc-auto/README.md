# 5. OpenTelemetry zero-code instrumentation with otelc

The shopping service from `1-not-instrumented` instrumented automatically at compile time with [`otelc`](https://github.com/open-telemetry/opentelemetry-go-compile-instrumentation), the OpenTelemetry Go compile-time instrumentation tool. The shop and the payment mock are built with `otelc go build` instead of `go build`, and export their traces over OTLP straight to Zipkin and their metrics straight to Prometheus (using the [`zipkin-otel`](https://github.com/openzipkin-contrib/zipkin-otel) image, which adds OTLP/HTTP endpoints to the Zipkin server), with no collector. There is no manual instrumentation and no logging or metrics in the code.

```mermaid
flowchart LR
    client["client<br/>(curl loop)"] -- "POST /purchase/{id}" --> shop["shop<br/>(Go, net/http)"]
    shop -- "SELECT stock" --> postgres[("postgres")]
    shop -- "POST /pay<br/>(traceparent)" --> payment["payment-mock<br/>(Go, random 200/403)"]
    shop -. "traces (OTLP/HTTP)" .-> zipkin["zipkin"]
    payment -. "traces (OTLP/HTTP)" .-> zipkin
    shop -. "metrics (OTLP/HTTP)" .-> prometheus["prometheus"]
    payment -. "metrics (OTLP/HTTP)" .-> prometheus
```

## What changed from version 1

- `Dockerfile` and `payment-mock/Dockerfile` install `otelc` (pinned to a commit of `main`) and build with `otelc go build`.
- `docker-compose.yml` adds Zipkin and the standard `OTEL_*` environment variables (service name, OTLP endpoint and protocol). Zipkin only handles traces, so the metrics go to Prometheus through its OTLP receiver (`--web.enable-otlp-receiver`), which means they are pushed by the apps instead of scraped. The metric export interval is set to 5s. The logs exporter is disabled.
- `otel.instrumentation.go` declares the contrib instrumentation modules (see Metrics), and `go.mod` and `go.sum` pull them in.

## Traces

A purchase that reaches the payment gateway produces one trace:

- `POST /purchase/{id}` (shop): inbound request
  - `select` (shop): database query
  - `POST` (shop): outbound call to the payment gateway
    - `POST /pay` (payment-mock)

Out-of-stock purchases only have the first two spans. The trace context travels in the W3C `traceparent` header.

## Metrics

Prometheus receives the Go runtime metrics that `otelc` collects by default (`go_memory_used_bytes`, `go_goroutine_count`...) and, thanks to the contrib modules below, the HTTP metrics:

- `http_server_request_duration_seconds`, `http_server_active_requests` and `http_server_response_body_size_bytes` (shop and payment-mock), labeled with `http_route` and `http_response_status_code`.
- `http_client_request_duration_seconds` and `http_client_active_requests` (shop, towards the payment gateway), labeled with `server_address` and `http_response_status_code`.

The instrumentation hooks bundled in `otelc` only produce spans for `net/http` and `database/sql`. The metrics code lives in [`opentelemetry-go-compile-contrib`](https://github.com/open-telemetry/opentelemetry-go-compile-contrib), whose modules are declared in an `otel.instrumentation.go` file (`//go:build tools`, blank imports) next to `main.go`:

- `otel/init`: initializes the SDK and the runtime metrics. It replaces the built-in initialization.
- `net/http/otelchttp/server` and `net/http/otelchttp/client`: HTTP spans and metrics (the payment mock only needs `server`).
- `database/sql/otelcsql`: `select` spans. It produces no metrics, so there are still no database metrics.

## Run

```bash
make up
```

- Zipkin UI: http://localhost:9411
- Prometheus UI: http://localhost:9090
- Logs: `docker compose logs -f client`

```bash
make down
```

## Layout

- `main.go`: the shop service
- `init.sql`: creates and seeds the `products` table
- `payment-mock/`: Go mock of the payment gateway
- `client/client.sh`: traffic generator
