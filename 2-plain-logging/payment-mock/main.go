package main

import (
	"log/slog"
	"math/rand"
	"net/http"
	"os"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	http.HandleFunc("/pay", func(w http.ResponseWriter, r *http.Request) {
		logger.Info("payment request received", "method", r.Method, "remote", r.RemoteAddr)
		if rand.Intn(2) == 0 {
			logger.Info("payment approved", "status", http.StatusOK)
			w.WriteHeader(http.StatusOK)
			return
		}
		logger.Warn("payment rejected", "status", http.StatusForbidden)
		w.WriteHeader(http.StatusForbidden)
	})

	logger.Info("payment mock listening", "addr", ":80")
	logger.Error("payment mock stopped", "err", http.ListenAndServe(":80", nil))
}
