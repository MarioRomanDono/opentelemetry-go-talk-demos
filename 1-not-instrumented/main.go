package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	db, _ := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	paymentURL := os.Getenv("PAYMENT_URL")

	http.HandleFunc("POST /purchase/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")

		var stock int
		db.QueryRow("SELECT stock FROM products WHERE id = $1", id).Scan(&stock)
		if stock == 0 {
			http.Error(w, "out of stock", http.StatusConflict)
			return
		}

		resp, err := http.Post(paymentURL, "application/json", nil)
		if err != nil {
			http.Error(w, "payment gateway unreachable", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			http.Error(w, "payment rejected", http.StatusForbidden)
			return
		}

		fmt.Fprintf(w, "product %s purchased\n", id)
	})

	http.ListenAndServe(":8080", nil)
}
