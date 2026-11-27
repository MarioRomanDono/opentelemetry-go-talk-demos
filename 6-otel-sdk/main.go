package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/XSAM/otelsql"
	_ "github.com/jackc/pgx/v5/stdlib"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.37.0"
	"go.opentelemetry.io/otel/trace"
)

func main() {
	ctx := context.Background()

	// The exporters, the service name (OTEL_SERVICE_NAME) and the export interval are configured with OTEL_* environment variables.
	traceExporter, _ := otlptracehttp.New(ctx)
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithBatcher(traceExporter)))
	metricExporter, _ := otlpmetrichttp.New(ctx)
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter))))
	// W3C Trace Context headers (traceparent) carry the trace to the payment gateway.
	otel.SetTextMapPropagator(propagation.TraceContext{})
	runtime.Start()
	logExporter, _ := otlploghttp.New(ctx)
	otel.SetLoggerProvider(sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewBatchProcessor(logExporter))))
	// Logs are exported through the OTel bridge, with the trace and span ids of the context.
	logger := slog.New(otelslog.NewHandler("shop"))

	// Database spans and metrics come from otelsql, which follows the database semantic conventions.
	db, _ := otelsql.Open("pgx", os.Getenv("DATABASE_URL"),
		otelsql.WithAttributes(semconv.DBSystemNamePostgreSQL),
		otelsql.WithSpanOptions(otelsql.SpanOptions{OmitConnResetSession: true, OmitRows: true}),
	)
	paymentURL := os.Getenv("PAYMENT_URL")
	httpClient := &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport)}

	// Business metric: HTTP and database telemetry is already provided by the instrumentation libraries.
	outOfStock, _ := otel.Meter("shop").Int64Counter("shop.out_of_stock",
		metric.WithUnit("{purchase}"),
		metric.WithDescription("Purchases rejected because the product had no stock."))

	mux := http.NewServeMux()
	mux.HandleFunc("POST /purchase/{id}", func(w http.ResponseWriter, r *http.Request) {
		span := trace.SpanFromContext(r.Context())

		id := r.PathValue("id")
		span.SetAttributes(attribute.String("shop.product.id", id))
		logger.InfoContext(r.Context(), "purchase request received", "product", id)

		var stock int
		db.QueryRowContext(r.Context(), "SELECT stock FROM products WHERE id = $1", id).Scan(&stock)
		span.SetAttributes(attribute.Int("shop.product.stock", stock))
		logger.InfoContext(r.Context(), "stock checked", "product", id, "stock", stock)
		if stock == 0 {
			outOfStock.Add(r.Context(), 1)
			logger.WarnContext(r.Context(), "purchase failed", "product", id, "reason", "out of stock")
			http.Error(w, "out of stock", http.StatusConflict)
			return
		}

		req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, paymentURL, nil)
		resp, err := httpClient.Do(req)
		if err != nil {
			logger.ErrorContext(r.Context(), "purchase failed", "product", id, "reason", "payment gateway unreachable", "err", err)
			http.Error(w, "payment gateway unreachable", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		logger.InfoContext(r.Context(), "payment gateway responded", "product", id, "status", resp.StatusCode)
		if resp.StatusCode != http.StatusOK {
			logger.WarnContext(r.Context(), "purchase failed", "product", id, "reason", "payment rejected")
			http.Error(w, "payment rejected", http.StatusForbidden)
			return
		}

		logger.InfoContext(r.Context(), "purchase succeeded", "product", id)
		fmt.Fprintf(w, "product %s purchased\n", id)
	})

	logger.Info("shop listening", "addr", ":8080")
	logger.Error("shop stopped", "err", http.ListenAndServe(":8080", otelhttp.NewHandler(mux, "shop")))
}
