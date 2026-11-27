package main

import (
	"log/slog"
	"math/rand"
	"net/http"
	"os"

	"github.com/openzipkin/zipkin-go"
	zipkinhttp "github.com/openzipkin/zipkin-go/middleware/http"
	httpreporter "github.com/openzipkin/zipkin-go/reporter/http"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var payments = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "payment_mock_requests_total",
	Help: "Payment requests by response status.",
}, []string{"status"})

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	reporter := httpreporter.NewReporter(os.Getenv("ZIPKIN_URL"))
	endpoint, _ := zipkin.NewEndpoint("payment-mock", "")
	tracer, _ := zipkin.NewTracer(reporter, zipkin.WithLocalEndpoint(endpoint))

	pay := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sc := zipkin.SpanFromContext(r.Context()).Context()
		l := logger.With("trace_id", sc.TraceID.String(), "span_id", sc.ID.String())

		l.Info("payment request received", "method", r.Method, "remote", r.RemoteAddr)
		if rand.Intn(2) == 0 {
			payments.WithLabelValues("200").Inc()
			l.Info("payment approved", "status", http.StatusOK)
			w.WriteHeader(http.StatusOK)
			return
		}
		payments.WithLabelValues("403").Inc()
		l.Warn("payment rejected", "status", http.StatusForbidden)
		w.WriteHeader(http.StatusForbidden)
	})
	http.Handle("POST /pay", zipkinhttp.NewServerMiddleware(tracer, zipkinhttp.SpanName("POST /pay"))(pay))
	http.Handle("GET /metrics", promhttp.Handler())

	logger.Info("payment mock listening", "addr", ":80")
	logger.Error("payment mock stopped", "err", http.ListenAndServe(":80", nil))
}
