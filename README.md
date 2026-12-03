# OpenTelemetry for Go: from no observability to a full instrumented application

Seven versions of the same Go application, each one adding observability to the previous step. They serve as reference material for my [*Discover what is happening inside your Go application with OpenTelemetry*](https://docs.google.com/presentation/d/1OM4WRIcVHwy8QPJl75861WOmmAkIwFyoVP609-RFINw/edit?usp=sharing) talk. 

The application is a shopping service: `POST /purchase/{id}` checks the stock in Postgres, then calls a payment gateway mock that answers `200` or `403` at random. Out-of-stock purchases return `409`. A client container sends a request every 100 ms. Everything runs with Docker Compose.

```mermaid
flowchart LR
    client["client"] --> shop["shop"]
    shop --> postgres[("postgres")]
    shop --> payment["payment-mock"]
```

## Versions

| Version | What it adds | Backends |
|---|---|---|
| [1-not-instrumented](1-not-instrumented) | Baseline, no logs, metrics or traces | |
| [2-plain-logging](2-plain-logging) | `slog` logs in the shop and the payment mock, written to stdout | |
| [3-prometheus-metrics](3-prometheus-metrics) | Hand-written metrics with the Prometheus client (pull) | Prometheus |
| [4-zipkin-tracing](4-zipkin-tracing) | Tracing with zipkin-go (B3 propagation), trace ids in the logs | Prometheus, Zipkin |
| [5-otelc-auto](5-otelc-auto) | Automatic instrumentation with `otelc`, no code changes, OTLP export | Prometheus, Zipkin |
| [6-otel-sdk](6-otel-sdk) | OpenTelemetry SDK with semantic conventions, instrumentation libraries, OTLP logs, traces and metrics | Prometheus, Zipkin, VictoriaLogs |
| [7-otel-collector](7-otel-collector) | Same telemetry sent to a collector, with a `postgresql` receiver and tail sampling | Grafana LGTM |

All versions pass the request context to the database query and the payment request, which is what links the spans of a trace.

## Run

Each version is self-contained. They use the same ports, so run one at a time:

```bash
cd 6-otel-sdk
make up
```

```bash
make down
```

Every version's README lists its UIs and what to look at. The shop is always on `localhost:8080`, and `docker compose logs -f client` shows the client results.
