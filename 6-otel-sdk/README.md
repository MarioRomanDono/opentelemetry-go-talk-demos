# 6-otel-sdk

The shopping service from `4-zipkin-tracing` (logs, metrics and traces) instrumented with the OpenTelemetry Go SDK. There is no collector yet: both services export straight to the backends over OTLP/HTTP.

- **Traces** go to [Zipkin](https://github.com/openzipkin-contrib/zipkin-otel), which accepts OTLP (`zipkin-otel` image).
- **Logs** go to [VictoriaLogs](https://docs.victoriametrics.com/victorialogs/), which accepts OTLP logs.
- **Metrics** are pushed to Prometheus, which has its OTLP receiver enabled (`--web.enable-otlp-receiver`). Prometheus no longer scrapes the services.
- **Context propagation** uses the W3C `traceparent` header instead of Zipkin's B3 headers.

```mermaid
flowchart LR
    client["client<br/>(curl loop)"] -- "POST /purchase/{id}" --> shop["shop<br/>(Go, net/http)"]
    shop -- "SELECT stock" --> postgres[("postgres")]
    shop -- "POST /pay<br/>(traceparent)" --> payment["payment-mock<br/>(Go, random 200/403)"]
    shop -. "OTLP traces" .-> zipkin["zipkin"]
    payment -. "OTLP traces" .-> zipkin
    shop -. "OTLP metrics" .-> prometheus["prometheus"]
    payment -. "OTLP metrics" .-> prometheus
    shop -. "OTLP logs" .-> victorialogs["victorialogs"]
    payment -. "OTLP logs" .-> victorialogs
```

## Behaviour

`POST /purchase/{id}`:

| Result | Status |
|---|---|
| Product has no stock (or doesn't exist) | 409 |
| Payment gateway returned 200 | 200 |
| Payment gateway returned 403 | 403 |

Stock is checked but never decremented.

## Instrumentation

The SDK is set up once in `main` of each service (tracer, meter and logger providers, propagator and Go runtime metrics). The exporters, the service name and the export interval come from the standard `OTEL_*` environment variables in `docker-compose.yml`. The telemetry itself comes from instrumentation libraries that follow the [semantic conventions](https://opentelemetry.io/docs/specs/semconv/):

| Library | Used for | Provides |
|---|---|---|
| `otelhttp` handler | shop and payment-mock servers | server spans, `http.server.*` metrics |
| `otelhttp` transport | shop call to the payment gateway | client spans, `http.client.*` metrics |
| `otelsql` | shop database queries | client spans, `db.client.*` metrics |
| `contrib/instrumentation/runtime` | both services | Go runtime metrics |
| `otelslog` bridge | both services | `slog` records exported as OTLP logs, with the trace and span ids of the context |

### What was removed from version 4

Everything the libraries already provide was dropped, along with the Prometheus client and zipkin-go:

| Version 4 | Replaced by |
|---|---|
| `shop_http_requests_total`, `shop_http_request_duration_seconds` | `http_server_request_duration_seconds` (the histogram's `_count` is the request count) |
| `shop_payment_requests_total` | `http_client_request_duration_seconds` with `http_response_status_code` (`error_type` when unreachable) |
| `payment_mock_requests_total` | `http_server_request_duration_seconds` of the `payment-mock` job |
| `check stock` span with `product.id` and `product.stock` | `sql.conn.query` span from `otelsql`, plus `shop.product.id` and `shop.product.stock` attributes on the request span |
| `http/post` and `POST /pay` spans | `http post` client span and `post /pay` server span from `otelhttp` |
| Default Go collector metrics (`go_*`, `process_*`) | Go runtime metrics from the runtime instrumentation |

The manual `trace_id` and `span_id` fields are gone too: the `otelslog` bridge adds them from the context, so the code logs with `InfoContext(r.Context(), ...)`.

What is kept is the only thing no library knows about: the business metric `shop_out_of_stock_total`, and the log messages.

## Traces

A purchase that reaches the payment gateway produces one trace:

- `post /purchase/{id}` (shop, server): inbound request, with `http.*`, `url.*` and `shop.product.*` attributes
  - `sql.conn.query` (shop, client): database query, with `db.system.name` and `db.query.text`
  - `http post` (shop, client): outbound call to the payment gateway
    - `post /pay` (payment-mock, server)

Out-of-stock purchases only have the first two spans. (Zipkin shows span names in lowercase.)

## Logs and traces

Logs are only exported to VictoriaLogs: the services print nothing to stdout, so `docker compose logs` shows nothing from them. The records carry `trace_id` and `span_id`, taken from the context passed to `InfoContext`, plus `service.name` and the fields of the log call.

To go from a trace to its logs, copy the trace id from Zipkin, open the VictoriaLogs UI at http://localhost:9428/select/vmui and run:

```
trace_id:<trace_id> | sort by (_time)
```

This returns the log lines of the shop and the payment mock for that request, in order. In the other direction, open `http://localhost:9411/zipkin/traces/<trace_id>` with the id found in a log record.

## Metrics

Metrics reach Prometheus every 5 seconds (`OTEL_METRIC_EXPORT_INTERVAL`). Dots in OTel names become underscores and units become suffixes in Prometheus. Pushed series have a `job` label equal to the service name and a random `instance`.

| Service | Metric | Description |
|---|---|---|
| shop, payment-mock | `http_server_request_duration_seconds` | Inbound requests (histogram), by `http_request_method`, `http_route` and `http_response_status_code` |
| shop | `http_client_request_duration_seconds` | Payment gateway calls (histogram) |
| shop | `db_client_operation_duration_seconds` | Database operations (histogram) |
| shop | `shop_out_of_stock_total` | Purchases rejected for lack of stock |
| shop, payment-mock | `go_*` | Go runtime metrics |

Example: purchase rate by status in the last minute.

```
sum by (http_response_status_code) (rate(http_server_request_duration_seconds_count{job="shop"}[1m]))
```

## Run

```bash
make up
```

- Zipkin UI: http://localhost:9411
- Prometheus UI: http://localhost:9090
- VictoriaLogs UI: http://localhost:9428/select/vmui
- Client results: `docker compose logs -f client`

```bash
make down
```

## Layout

- `main.go`: the shop service (OpenTelemetry SDK setup, logging, business metric)
- `init.sql`: creates and seeds the `products` table
- `payment-mock/`: Go mock of the payment gateway
- `client/client.sh`: traffic generator
