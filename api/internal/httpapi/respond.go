package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"campuswallet/api/internal/wallet"
)

var statusOf = map[wallet.Code]int{
	wallet.CodeInvalidRequest:      http.StatusBadRequest,
	wallet.CodeInvalidAmount:       http.StatusBadRequest,
	wallet.CodeMissingKey:          http.StatusBadRequest,
	wallet.CodeUnauthenticated:     http.StatusUnauthorized,
	wallet.CodeNotFound:            http.StatusNotFound,
	wallet.CodeIdempotencyConflict: http.StatusConflict,
	wallet.CodeInsufficientFunds:   http.StatusUnprocessableEntity,
	wallet.CodeSelfTransfer:        http.StatusUnprocessableEntity,
}

type errorBody struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var we *wallet.Error
	if errors.As(err, &we) {
		if status, ok := statusOf[we.Code]; ok {
			writeJSON(w, status, errorBody{string(we.Code)})
			return
		}
	}
	slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeJSON(w, http.StatusInternalServerError, errorBody{"internal"})
}

// authed resolves X-User-ID before anything else, so a 401 wins over every 400.
func authed(svc *wallet.Service, next func(http.ResponseWriter, *http.Request, wallet.AccountID)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, err := svc.Authenticate(r.Context(), r.Header.Get("X-User-ID"))
		if err != nil {
			writeError(w, r, err)
			return
		}
		next(w, r, actor)
	}
}
