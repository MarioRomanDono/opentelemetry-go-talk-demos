package main

import (
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	db, _ := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	paymentURL := os.Getenv("PAYMENT_URL")

	http.HandleFunc("POST /purchase/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		logger.Info("purchase request received", "product", id)

		var stock int
		db.QueryRowContext(r.Context(), "SELECT stock FROM products WHERE id = $1", id).Scan(&stock)
		logger.Info("stock checked", "product", id, "stock", stock)
		if stock == 0 {
			logger.Warn("purchase failed", "product", id, "reason", "out of stock")
			http.Error(w, "out of stock", http.StatusConflict)
			return
		}

		req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, paymentURL, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			logger.Error("purchase failed", "product", id, "reason", "payment gateway unreachable", "err", err)
			http.Error(w, "payment gateway unreachable", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		logger.Info("payment gateway responded", "product", id, "status", resp.StatusCode)
		if resp.StatusCode != http.StatusOK {
			logger.Warn("purchase failed", "product", id, "reason", "payment rejected")
			http.Error(w, "payment rejected", http.StatusForbidden)
			return
		}

		logger.Info("purchase succeeded", "product", id)
		fmt.Fprintf(w, "product %s purchased\n", id)
	})

	logger.Info("shop listening", "addr", ":8080")
	logger.Error("shop stopped", "err", http.ListenAndServe(":8080", nil))
}
