// Package httpapi is the HTTP transport for the wallet API. Handlers only
// parse requests and render responses; business rules live elsewhere.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campuswallet/api/internal/wallet"
)

const pingTimeout = 2 * time.Second

// New returns the API's root handler.
func New(pool *pgxpool.Pool) http.Handler {
	svc := wallet.NewService(pool)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz(pool))
	mux.HandleFunc("GET /accounts", accounts(svc))
	mux.HandleFunc("GET /wallets/me", authed(svc, walletMe(svc)))
	mux.HandleFunc("GET /transactions", authed(svc, transactions(svc)))
	mux.HandleFunc("POST /topups", authed(svc, money[topupBody](svc, wallet.KindTopup)))
	mux.HandleFunc("POST /transfers", authed(svc, money[transferBody](svc, wallet.KindTransfer)))
	mux.HandleFunc("POST /payments", authed(svc, money[paymentBody](svc, wallet.KindPayment)))
	return mux
}

func healthz(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), pingTimeout)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			slog.WarnContext(ctx, "healthz: database ping failed", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("write response", "err", err)
	}
}
