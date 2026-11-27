package main

import (
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	httpRequests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "shop_http_requests_total",
		Help: "Inbound HTTP requests by status code.",
	}, []string{"code", "method"})

	httpDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "shop_http_request_duration_seconds",
		Help:    "Inbound HTTP request duration.",
		Buckets: prometheus.DefBuckets,
	}, []string{"code", "method"})

	outOfStock = promauto.NewCounter(prometheus.CounterOpts{
		Name: "shop_out_of_stock_total",
		Help: "Purchases rejected because the product had no stock.",
	})

	paymentRequests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "shop_payment_requests_total",
		Help: "Requests to the payment gateway by response status.",
	}, []string{"status"})
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	db, _ := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	paymentURL := os.Getenv("PAYMENT_URL")

	purchase := func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		logger.Info("purchase request received", "product", id)

		var stock int
		db.QueryRowContext(r.Context(), "SELECT stock FROM products WHERE id = $1", id).Scan(&stock)
		logger.Info("stock checked", "product", id, "stock", stock)
		if stock == 0 {
			outOfStock.Inc()
			logger.Warn("purchase failed", "product", id, "reason", "out of stock")
			http.Error(w, "out of stock", http.StatusConflict)
			return
		}

		req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, paymentURL, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			paymentRequests.WithLabelValues("error").Inc()
			logger.Error("purchase failed", "product", id, "reason", "payment gateway unreachable", "err", err)
			http.Error(w, "payment gateway unreachable", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		paymentRequests.WithLabelValues(fmt.Sprint(resp.StatusCode)).Inc()
		logger.Info("payment gateway responded", "product", id, "status", resp.StatusCode)
		if resp.StatusCode != http.StatusOK {
			logger.Warn("purchase failed", "product", id, "reason", "payment rejected")
			http.Error(w, "payment rejected", http.StatusForbidden)
			return
		}

		logger.Info("purchase succeeded", "product", id)
		fmt.Fprintf(w, "product %s purchased\n", id)
	}

	mux := http.NewServeMux()
	mux.Handle("POST /purchase/{id}", promhttp.InstrumentHandlerCounter(httpRequests,
		promhttp.InstrumentHandlerDuration(httpDuration, http.HandlerFunc(purchase))))
	mux.Handle("GET /metrics", promhttp.Handler())

	logger.Info("shop listening", "addr", ":8080")
	logger.Error("shop stopped", "err", http.ListenAndServe(":8080", mux))
}
