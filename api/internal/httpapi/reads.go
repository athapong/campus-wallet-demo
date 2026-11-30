package httpapi

import (
	"net/http"
	"regexp"
	"strconv"
	"time"

	"campuswallet/api/internal/wallet"
)

const defaultHistoryLimit = 20

var limitDigits = regexp.MustCompile(`^[0-9]+$`)

type accountJSON struct {
	ID   wallet.AccountID   `json:"id"`
	Kind wallet.AccountKind `json:"kind"`
	Name string             `json:"name"`
}

type accountsBody struct {
	Items []accountJSON `json:"items"`
}

type walletBody struct {
	UserID   wallet.AccountID   `json:"user_id"`
	Balance  int64              `json:"balance"`
	Currency string             `json:"currency"`
	Name     string             `json:"name"`
	Kind     wallet.AccountKind `json:"kind"`
}

type historyItemJSON struct {
	ID           string             `json:"id"`
	Type         wallet.HistoryType `json:"type"`
	Amount       int64              `json:"amount"`
	Counterparty *accountJSON       `json:"counterparty"`
	CreatedAt    string             `json:"created_at"`
}

type historyBody struct {
	Items []historyItemJSON `json:"items"`
}

func toAccountJSON(a wallet.Account) accountJSON {
	return accountJSON{ID: a.ID, Kind: a.Kind, Name: a.Name}
}

func accounts(svc *wallet.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		list, err := svc.Accounts(r.Context())
		if err != nil {
			writeError(w, r, err)
			return
		}
		out := accountsBody{Items: make([]accountJSON, 0, len(list))}
		for _, a := range list {
			out.Items = append(out.Items, toAccountJSON(a))
		}
		writeJSON(w, http.StatusOK, out)
	}
}

func walletMe(svc *wallet.Service) func(http.ResponseWriter, *http.Request, wallet.AccountID) {
	return func(w http.ResponseWriter, r *http.Request, actor wallet.AccountID) {
		wl, err := svc.Wallet(r.Context(), actor)
		if err != nil {
			writeError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, walletBody{
			UserID:   wl.ID,
			Balance:  wl.Balance,
			Currency: wl.Currency,
			Name:     wl.Name,
			Kind:     wl.Kind,
		})
	}
}

func transactions(svc *wallet.Service) func(http.ResponseWriter, *http.Request, wallet.AccountID) {
	return func(w http.ResponseWriter, r *http.Request, actor wallet.AccountID) {
		limit, err := parseLimit(r)
		if err != nil {
			writeError(w, r, err)
			return
		}
		list, err := svc.History(r.Context(), actor, limit)
		if err != nil {
			writeError(w, r, err)
			return
		}
		out := historyBody{Items: make([]historyItemJSON, 0, len(list))}
		for _, it := range list {
			item := historyItemJSON{
				ID:        it.ID,
				Type:      it.Type,
				Amount:    it.Amount,
				CreatedAt: it.CreatedAt.UTC().Format(time.RFC3339),
			}
			if it.Counterparty != nil {
				cp := toAccountJSON(*it.Counterparty)
				item.Counterparty = &cp
			}
			out.Items = append(out.Items, item)
		}
		writeJSON(w, http.StatusOK, out)
	}
}

func parseLimit(r *http.Request) (int, error) {
	q := r.URL.Query()
	if !q.Has("limit") {
		return defaultHistoryLimit, nil
	}
	s := q.Get("limit")
	if !limitDigits.MatchString(s) {
		return 0, wallet.ErrInvalidRequest
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > wallet.MaxHistoryLimit {
		return 0, wallet.ErrInvalidRequest
	}
	return n, nil
}
