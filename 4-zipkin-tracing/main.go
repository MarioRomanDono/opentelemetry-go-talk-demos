package main

import (
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/openzipkin/zipkin-go"
	zipkinhttp "github.com/openzipkin/zipkin-go/middleware/http"
	httpreporter "github.com/openzipkin/zipkin-go/reporter/http"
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

	reporter := httpreporter.NewReporter(os.Getenv("ZIPKIN_URL"))
	endpoint, _ := zipkin.NewEndpoint("shop", "")
	tracer, _ := zipkin.NewTracer(reporter, zipkin.WithLocalEndpoint(endpoint))

	// Outbound requests propagate the trace context (B3 headers) to the payment gateway.
	httpClient, _ := zipkinhttp.NewClient(tracer)

	purchase := func(w http.ResponseWriter, r *http.Request) {
		sc := zipkin.SpanFromContext(r.Context()).Context()
		l := logger.With("trace_id", sc.TraceID.String(), "span_id", sc.ID.String())

		id := r.PathValue("id")
		l.Info("purchase request received", "product", id)

		var stock int
		span, ctx := tracer.StartSpanFromContext(r.Context(), "check stock")
		span.Tag("product.id", id)
		db.QueryRowContext(ctx, "SELECT stock FROM products WHERE id = $1", id).Scan(&stock)
		span.Tag("product.stock", fmt.Sprint(stock))
		span.Finish()
		l.Info("stock checked", "product", id, "stock", stock)
		if stock == 0 {
			outOfStock.Inc()
			l.Warn("purchase failed", "product", id, "reason", "out of stock")
			http.Error(w, "out of stock", http.StatusConflict)
			return
		}

		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, paymentURL, nil)
		resp, err := httpClient.Do(req)
		if err != nil {
			paymentRequests.WithLabelValues("error").Inc()
			l.Error("purchase failed", "product", id, "reason", "payment gateway unreachable", "err", err)
			http.Error(w, "payment gateway unreachable", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		paymentRequests.WithLabelValues(fmt.Sprint(resp.StatusCode)).Inc()
		l.Info("payment gateway responded", "product", id, "status", resp.StatusCode)
		if resp.StatusCode != http.StatusOK {
			l.Warn("purchase failed", "product", id, "reason", "payment rejected")
			http.Error(w, "payment rejected", http.StatusForbidden)
			return
		}

		l.Info("purchase succeeded", "product", id)
		fmt.Fprintf(w, "product %s purchased\n", id)
	}

	mux := http.NewServeMux()
	mux.Handle("POST /purchase/{id}", zipkinhttp.NewServerMiddleware(tracer, zipkinhttp.SpanName("POST /purchase/{id}"))(
		promhttp.InstrumentHandlerCounter(httpRequests,
			promhttp.InstrumentHandlerDuration(httpDuration, http.HandlerFunc(purchase)))))
	mux.Handle("GET /metrics", promhttp.Handler())

	logger.Info("shop listening", "addr", ":8080")
	logger.Error("shop stopped", "err", http.ListenAndServe(":8080", mux))
}
