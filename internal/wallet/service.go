package wallet

import (
	"context"
	"errors"
	"time"
)

var errNotImplemented = errors.New("not implemented")

type Service struct {
	store Store
	now   func() time.Time
	newID func() string
}

func New(store Store, now func() time.Time, newID func() string) *Service {
	return &Service{store: store, now: now, newID: newID}
}

func (s *Service) Authenticate(ctx context.Context, id AccountID) (Account, error) {
	return Account{}, errNotImplemented
}

func (s *Service) TopUp(ctx context.Context, c TopUp) (Receipt, error) {
	return Receipt{}, errNotImplemented
}

func (s *Service) Transfer(ctx context.Context, c Transfer) (Receipt, error) {
	return Receipt{}, errNotImplemented
}

func (s *Service) Pay(ctx context.Context, c Pay) (Receipt, error) {
	return Receipt{}, errNotImplemented
}

func (s *Service) History(ctx context.Context, user AccountID, limit int, before *Cursor) ([]HistoryItem, *Cursor, error) {
	return nil, nil, errNotImplemented
}

func (s *Service) Directory(ctx context.Context, user AccountID) ([]Account, error) {
	return nil, errNotImplemented
}
