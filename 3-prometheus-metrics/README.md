# 3-prometheus-metrics

The shopping service from `2-plain-logging` (logs are kept) with Prometheus metrics exposed in pull mode: the shop and the payment mock serve `/metrics` and Prometheus scrapes them every 5 seconds. There is still no tracing.

```mermaid
flowchart LR
    client["client<br/>(curl loop)"] -- "POST /purchase/{id}" --> shop["shop<br/>(Go, net/http)"]
    shop -- "SELECT stock" --> postgres[("postgres")]
    shop -- "POST /pay" --> payment["payment-mock<br/>(Go, random 200/403)"]
    prometheus["prometheus"] -. "scrape /metrics" .-> shop
    prometheus -. "scrape /metrics" .-> payment
```

## Behaviour

`POST /purchase/{id}`:

| Result | Status |
|---|---|
| Product has no stock (or doesn't exist) | 409 |
| Payment gateway returned 200 | 200 |
| Payment gateway returned 403 | 403 |

Stock is checked but never decremented.

## Metrics

| Service | Metric | Description |
|---|---|---|
| shop | `shop_http_requests_total{code,method}` | Inbound requests |
| shop | `shop_http_request_duration_seconds{code,method}` | Inbound request duration (histogram) |
| shop | `shop_out_of_stock_total` | Purchases rejected for lack of stock |
| shop | `shop_payment_requests_total{status}` | Payment gateway calls by response status (`error` if unreachable) |
| payment-mock | `payment_mock_requests_total{status}` | Payment requests by response status |

The Go runtime and process metrics of the Prometheus client are exposed too.

## Run

```bash
make up
```

- Prometheus UI: http://localhost:9090 (for example `rate(shop_http_requests_total[1m])`)
- Shop metrics: http://localhost:8080/metrics
- Logs: `docker compose logs -f client shop payment-mock`

```bash
make down
```

## Layout

- `main.go`: the shop service (logging and metrics)
- `init.sql`: creates and seeds the `products` table
- `payment-mock/`: Go mock of the payment gateway (logging and metrics)
- `prometheus/prometheus.yml`: scrape configuration
- `client/client.sh`: traffic generator
