package main

import (
	"context"
	"log/slog"
	"math/rand"
	"net/http"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func main() {
	ctx := context.Background()

	// The exporters, the service name (OTEL_SERVICE_NAME) and the export interval are configured with OTEL_* environment variables.
	traceExporter, _ := otlptracehttp.New(ctx)
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithBatcher(traceExporter)))
	metricExporter, _ := otlpmetrichttp.New(ctx)
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter))))
	otel.SetTextMapPropagator(propagation.TraceContext{})
	runtime.Start()
	logExporter, _ := otlploghttp.New(ctx)
	otel.SetLoggerProvider(sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewBatchProcessor(logExporter))))
	// Logs are exported through the OTel bridge, with the trace and span ids of the context.
	logger := slog.New(otelslog.NewHandler("payment-mock"))

	mux := http.NewServeMux()
	mux.HandleFunc("POST /pay", func(w http.ResponseWriter, r *http.Request) {

		logger.InfoContext(r.Context(), "payment request received", "method", r.Method, "remote", r.RemoteAddr)
		if rand.Intn(2) == 0 {
			logger.InfoContext(r.Context(), "payment approved", "status", http.StatusOK)
			w.WriteHeader(http.StatusOK)
			return
		}
		logger.WarnContext(r.Context(), "payment rejected", "status", http.StatusForbidden)
		w.WriteHeader(http.StatusForbidden)
	})

	logger.Info("payment mock listening", "addr", ":80")
	logger.Error("payment mock stopped", "err", http.ListenAndServe(":80", otelhttp.NewHandler(mux, "payment-mock")))
}
