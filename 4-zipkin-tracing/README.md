# 4-zipkin-tracing

The shopping service from `3-prometheus-metrics` (logs and metrics are kept) with distributed tracing. The shop and the payment mock are instrumented with [zipkin-go](https://github.com/openzipkin/zipkin-go), Zipkin's own Go library (no OpenTelemetry), and report their spans to Zipkin over HTTP. The trace context is propagated from the shop to the payment mock using Zipkin's B3 headers (`X-B3-TraceId`, `X-B3-SpanId`...).

```mermaid
flowchart LR
    client["client<br/>(curl loop)"] -- "POST /purchase/{id}" --> shop["shop<br/>(Go, net/http)"]
    shop -- "SELECT stock" --> postgres[("postgres")]
    shop -- "POST /pay<br/>(B3 headers)" --> payment["payment-mock<br/>(Go, random 200/403)"]
    prometheus["prometheus"] -. "scrape /metrics" .-> shop
    prometheus -. "scrape /metrics" .-> payment
    shop -. "spans" .-> zipkin["zipkin"]
    payment -. "spans" .-> zipkin
```

## Behaviour

`POST /purchase/{id}`:

| Result | Status |
|---|---|
| Product has no stock (or doesn't exist) | 409 |
| Payment gateway returned 200 | 200 |
| Payment gateway returned 403 | 403 |

Stock is checked but never decremented.

## Traces

A purchase that reaches the payment gateway produces one trace with these spans:

- `POST /purchase/{id}` (shop): inbound request
  - `check stock` (shop): database query, with `product.id` and `product.stock` attributes
  - `http/post` (shop): outbound call to the payment gateway
    - `POST /pay` (payment-mock): handled by the mock

Out-of-stock purchases only have the first two spans.

## Logs and traces

Every log line of the shop and the payment mock inside a request carries `trace_id` and `span_id`, taken from the span of the inbound request:

```
level=WARN msg="payment rejected" trace_id=65d76dea94d2f398 span_id=385ccb0f4ea6d2d0 status=403
```

To go from a trace to its logs, copy the trace id from Zipkin and run:

```bash
docker compose logs shop payment-mock | grep <trace_id>
```

In the other direction, open `http://localhost:9411/zipkin/traces/<trace_id>` with the id found in a log line.

## Metrics

| Service | Metric | Description |
|---|---|---|
| shop | `shop_http_requests_total{code,method}` | Inbound requests |
| shop | `shop_http_request_duration_seconds{code,method}` | Inbound request duration (histogram) |
| shop | `shop_out_of_stock_total` | Purchases rejected for lack of stock |
| shop | `shop_payment_requests_total{status}` | Payment gateway calls by response status (`error` if unreachable) |
| payment-mock | `payment_mock_requests_total{status}` | Payment requests by response status |

## Run

```bash
make up
```

- Zipkin UI: http://localhost:9411
- Prometheus UI: http://localhost:9090
- Shop metrics: http://localhost:8080/metrics
- Logs: `docker compose logs -f client shop payment-mock`

```bash
make down
```

## Layout

- `main.go`: the shop service (logging with trace ids, metrics and tracing)
- `init.sql`: creates and seeds the `products` table
- `payment-mock/`: Go mock of the payment gateway (logging with trace ids, metrics and tracing)
- `prometheus/prometheus.yml`: scrape configuration
- `client/client.sh`: traffic generator
