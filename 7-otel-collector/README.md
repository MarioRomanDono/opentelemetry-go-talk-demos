# 7-otel-collector

The shopping service from `6-otel-sdk` with the telemetry sent to a collector instead of to each backend. The collector, Loki (logs), Tempo (traces), Prometheus (metrics) and Grafana come in a single container, [grafana/otel-lgtm](https://github.com/grafana/docker-otel-lgtm). The application code does not change, only where the `OTEL_*` variables point: all three signals go to `http://lgtm:4318`.

```mermaid
flowchart LR
    client["client<br/>(curl loop)"] -- "POST /purchase/{id}" --> shop["shop<br/>(Go, net/http)"]
    shop -- "SELECT stock" --> postgres[("postgres")]
    shop -- "POST /pay<br/>(traceparent)" --> payment["payment-mock<br/>(Go, random 200/403)"]
    subgraph lgtm["lgtm (grafana/otel-lgtm)"]
        collector["OpenTelemetry Collector"] --> tempo["Tempo"]
        collector --> prometheus["Prometheus"]
        collector --> loki["Loki"]
        grafana["Grafana"] -.-> tempo
        grafana -.-> prometheus
        grafana -.-> loki
    end
    shop -. "OTLP traces, metrics, logs" .-> collector
    payment -. "OTLP traces, metrics, logs" .-> collector
    collector -. "postgresql receiver" .-> postgres
```

## Behaviour

`POST /purchase/{id}`:

| Result | Status |
|---|---|
| Product has no stock (or doesn't exist) | 409 |
| Payment gateway returned 200 | 200 |
| Payment gateway returned 403 | 403 |

Stock is checked but never decremented.

## The collector

`otelcol/otelcol-config.yaml` replaces the configuration of the collector inside the `lgtm` container. It is the default one plus two additions that the services alone could not provide.

### `postgresql` receiver

The collector pulls metrics from the database itself every 10 seconds, with no instrumentation in the shop and no exporter next to Postgres. It joins the same metrics pipeline as the OTLP metrics pushed by the services:

```yaml
receivers:
  postgresql:
    endpoint: postgres:5432
    username: shop
    password: shop
    databases: [shop]
    collection_interval: 10s
```

Examples (in Prometheus names): `postgresql_commits_total`, `postgresql_backends`, `postgresql_db_size_bytes`, `postgresql_rows`, `postgresql_operations_total`. The shop's own view of the database (`db_client_operation_duration_seconds`) and the database's view of itself can now be compared side by side.

### `tail_sampling` processor

The trace pipeline decides what to keep once all the spans of a trace have arrived (`decision_wait: 5s`), which a sampler inside each service cannot do because it does not know yet how the trace will end:

| Policy | Keeps |
|---|---|
| `errors` | every trace with an error span (a rejected payment, `403`) |
| `client-errors` | every trace with a 4xx or 5xx response, such as `409` out of stock |
| `slow` | every trace slower than 100 ms |
| `sample-the-rest` | 25% of the remaining traces |

With the demo traffic, all the `403` and `409` traces are kept and about a quarter of the `200` ones. Tempo only receives those, so the trace list is much smaller than the request count. The metrics are not sampled: `http_server_request_duration_seconds` still counts every request. The same is not true for the span metrics that Tempo generates from the traces it receives, which only count the kept ones.

## Telemetry

Same as version 6: `otelhttp`, `otelsql`, the runtime instrumentation and the `otelslog` bridge, plus the `shop_out_of_stock_total` business metric. The logs carry `trace_id` and `span_id`, so Grafana links a trace to its logs.

## From a metric to its logs

Grafana's "Related logs" tab in Metrics Drilldown stays empty for these metrics: it only works for metrics created by a Loki recording rule. The link that works goes through the trace. The Go SDK attaches an exemplar (`trace_id`, `span_id`) to a measurement recorded with a request context, such as `shop_out_of_stock_total` or the HTTP histograms. In Explore > Prometheus, enable **Exemplars**, click one on a graph to open its trace in Tempo, and use the trace's logs link to see its Loki logs. This is why the `client-errors` policy keeps every `409` trace: an exemplar of an out-of-stock purchase would otherwise often point to a trace that sampling dropped.

## Run

```bash
make up
```

- Grafana: http://localhost:3000 (user `admin`, password `admin`)
  - Explore > Tempo: `{ resource.service.name = "shop" }`, or add `&& span.http.response.status_code = 403`
  - Explore > Loki: `{service_name="shop"}`, or filter by `trace_id`
  - Explore > Prometheus: `postgresql_commits_total`, `sum by (http_response_status_code) (rate(http_server_request_duration_seconds_count[1m]))`
- Client results: `docker compose logs -f client`

```bash
make down
```

## Layout

- `main.go`: the shop service
- `init.sql`: creates and seeds the `products` table
- `payment-mock/`: Go mock of the payment gateway
- `otelcol/otelcol-config.yaml`: collector configuration
- `client/client.sh`: traffic generator
