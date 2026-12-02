# 2. Plain logging (stdout) version

The shopping service from `1-not-instrumented` with plain logs in the shop and the payment mock, written with the standard `log/slog` package to stdout. There is still no tracing or metrics.

```mermaid
flowchart LR
    client["client<br/>(curl loop)"] -- "POST /purchase/{id}" --> shop["shop<br/>(Go, net/http)"]
    shop -- "SELECT stock" --> postgres[("postgres")]
    shop -- "POST /pay" --> payment["payment-mock<br/>(Go, random 200/403)"]
```

## Run

```bash
make up
```

- Server logs: `docker compose logs -f shop payment-mock`
- Client logs: `docker compose logs -f client`

To shutdown the service:

```bash
make down
```

## Layout

- `main.go`: the shop service (now logging each step of a purchase)
- `init.sql`: creates and seeds the `products` table
- `payment-mock/`: Go mock of the payment gateway (also logging)
- `client/client.sh`: traffic generator
