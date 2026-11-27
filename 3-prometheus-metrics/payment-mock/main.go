package main

import (
	"log/slog"
	"math/rand"
	"net/http"
	"os"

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

	http.HandleFunc("POST /pay", func(w http.ResponseWriter, r *http.Request) {
		logger.Info("payment request received", "method", r.Method, "remote", r.RemoteAddr)
		if rand.Intn(2) == 0 {
			payments.WithLabelValues("200").Inc()
			logger.Info("payment approved", "status", http.StatusOK)
			w.WriteHeader(http.StatusOK)
			return
		}
		payments.WithLabelValues("403").Inc()
		logger.Warn("payment rejected", "status", http.StatusForbidden)
		w.WriteHeader(http.StatusForbidden)
	})
	http.Handle("GET /metrics", promhttp.Handler())

	logger.Info("payment mock listening", "addr", ":80")
	logger.Error("payment mock stopped", "err", http.ListenAndServe(":80", nil))
}
