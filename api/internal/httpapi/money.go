package httpapi

import (
	"encoding/json"
	"io"
	"net/http"

	"campuswallet/api/internal/wallet"
)

const maxBody = 4 << 10

type topupBody struct {
	Amount json.RawMessage `json:"amount"`
}

func (b topupBody) value() (wallet.AccountID, json.RawMessage) { return "", b.Amount }

type transferBody struct {
	ToUserID wallet.AccountID `json:"to_user_id"`
	Amount   json.RawMessage  `json:"amount"`
}

func (b transferBody) value() (wallet.AccountID, json.RawMessage) { return b.ToUserID, b.Amount }

type paymentBody struct {
	PayeeID wallet.AccountID `json:"payee_id"`
	Amount  json.RawMessage  `json:"amount"`
}

func (b paymentBody) value() (wallet.AccountID, json.RawMessage) { return b.PayeeID, b.Amount }

type createdBody struct {
	TransactionID string `json:"transaction_id"`
	Balance       int64  `json:"balance"`
}

// money serves one money-moving route. A replay writes the same status and
// struct as the original, so its body is byte-identical.
func money[B interface {
	value() (wallet.AccountID, json.RawMessage)
}](svc *wallet.Service, kind wallet.Kind) func(http.ResponseWriter, *http.Request, wallet.AccountID) {
	return func(w http.ResponseWriter, r *http.Request, actor wallet.AccountID) {
		key := r.Header.Get("Idempotency-Key")
		if err := wallet.ValidateIdempotencyKey(key); err != nil {
			writeError(w, r, err)
			return
		}
		body, err := decodeStrict[B](w, r)
		if err != nil {
			writeError(w, r, err)
			return
		}
		counterparty, raw := body.value()
		amount, err := wallet.ParseAmount(raw)
		if err != nil {
			writeError(w, r, err)
			return
		}
		res, err := svc.Execute(r.Context(), wallet.Command{
			Actor:          actor,
			IdempotencyKey: key,
			Kind:           kind,
			Counterparty:   counterparty,
			Amount:         amount,
		})
		if err != nil {
			writeError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, createdBody{res.TransactionID, res.Balance})
	}
}

// decodeStrict accepts exactly one JSON object with only B's fields.
func decodeStrict[B any](w http.ResponseWriter, r *http.Request) (B, error) {
	var zero B
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	var b *B // a pointer, so a JSON null stays nil
	if err := dec.Decode(&b); err != nil || b == nil {
		return zero, wallet.ErrInvalidRequest
	}
	if _, err := dec.Token(); err != io.EOF {
		return zero, wallet.ErrInvalidRequest
	}
	return *b, nil
}
