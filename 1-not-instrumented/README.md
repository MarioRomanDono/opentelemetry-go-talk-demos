# 1. Non-instrumented version

A simulated shopping service written in Go with no logging, tracing or metrics. It is the baseline for the rest of the versions.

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

- Client results: `docker compose logs -f client`

To shutdown the service:

```bash
make down
```

## Layout

- `main.go`: the shop service
- `init.sql`: creates and seeds the `products` table
- `payment-mock/`: Go mock of the payment gateway
- `client/client.sh`: traffic generator
