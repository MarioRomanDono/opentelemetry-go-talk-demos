# 5-otelc-auto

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

- `Dockerfile` and `payment-mock/Dockerfile` install `otelc` and build with `otelc go build`.
- `docker-compose.yml` adds Zipkin and the standard `OTEL_*` environment variables (service name, OTLP endpoint and protocol). Zipkin only handles traces, so the metrics go to Prometheus through its OTLP receiver (`--web.enable-otlp-receiver`), which means they are pushed by the apps instead of scraped. The metric export interval is set to 5s. The logs exporter is disabled.
- `main.go` passes the request context to the database query and to the payment request (`QueryRowContext`, `NewRequestWithContext`). This is the only code change, and it is required: the instrumentation can only link the spans of a request if the code hands the context down. Without it the inbound request, the `SELECT` and the payment call end up in three unrelated traces.

## Traces

A purchase that reaches the payment gateway produces one trace:

- `POST /purchase/{id}` (shop): inbound request
  - `select` (shop): database query
  - `POST` (shop): outbound call to the payment gateway
    - `POST /pay` (payment-mock)

Out-of-stock purchases only have the first two spans. The trace context travels in the W3C `traceparent` header.

## Metrics

Prometheus receives the Go runtime metrics that `otelc` collects by default (`go_memory_used_bytes`, `go_goroutine_count`...). The HTTP server, HTTP client and database metrics do **not** show up. This is not a misconfiguration: the instrumentation hooks bundled in `otelc` v1.2.2 (the latest release) only produce spans for `net/http` and `database/sql`; I extracted the bundle and its hooks contain no metrics code.

The metrics code exists in [`opentelemetry-go-compile-contrib`](https://github.com/open-telemetry/opentelemetry-go-compile-contrib), whose modules are declared in an `otel.instrumentation.go` file. That repository has no tagged releases yet, so they can only be pulled as pseudo-versions of `main`. At the time of writing:

- Commits older than about a week resolve, but the `go.opentelemetry.io/otelc-contrib/.../otel/init` package they provide makes `otelc v1.2.2` fail with `package ...otelctrace is not part of a module`. Leaving `init` out makes the build work, but then nothing initializes the SDK and the services export no telemetry at all.
- The commit that fixes this (`d495b19`, "add no imports from the SDK init and sdk/trace") is from 2026-11-24, and a Go module proxy that holds back recent versions refused to serve it.

So HTTP metrics should work with `otelc-contrib` once a commit from `d495b19` onwards (or a tagged release) is available.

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
