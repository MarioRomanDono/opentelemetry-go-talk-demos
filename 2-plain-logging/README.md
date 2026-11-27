# 2-plain-logging

The shopping service from `1-not-instrumented` with plain logs in the shop and the payment mock, written with the standard `log/slog` package to stdout. There is still no tracing or metrics.

```mermaid
flowchart LR
    client["client<br/>(curl loop)"] -- "POST /purchase/{id}" --> shop["shop<br/>(Go, net/http)"]
    shop -- "SELECT stock" --> postgres[("postgres")]
    shop -- "POST /pay" --> payment["payment-mock<br/>(Go, random 200/403)"]
```

## Behaviour

`POST /purchase/{id}`:

| Result | Status |
|---|---|
| Product has no stock (or doesn't exist) | 409 |
| Payment gateway returned 200 | 200 |
| Payment gateway returned 403 | 403 |

Stock is checked but never decremented.

## Run

```bash
docker compose up --build
docker compose logs -f client shop payment-mock
```

The client buys a random product (ids 1 to 6, where 6 doesn't exist) every 100ms and logs the status code and latency. The shop is also exposed on `localhost:8080`.

```bash
curl -X POST localhost:8080/purchase/1
```

## Layout

- `main.go`: the shop service (now logging each step of a purchase)
- `init.sql`: creates and seeds the `products` table
- `payment-mock/`: Go mock of the payment gateway (also logging)
- `client/client.sh`: traffic generator
