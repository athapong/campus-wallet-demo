package memstore

import (
	"context"
	"testing"

	"github.com/athapong/campus-wallet-demo/internal/wallet"
	"github.com/athapong/campus-wallet-demo/internal/wallet/storetest"
)

func TestRules(t *testing.T) {
	storetest.Run(t, func(*testing.T) storetest.Harness {
		s := New()
		return storetest.Harness{Store: s, Snapshot: s.snapshot}
	})
}

// snapshot reads the committed state directly, not through the port.
func (s *Store) snapshot(ctx context.Context) (storetest.State, error) {
	accounts, err := s.Accounts(ctx)
	if err != nil {
		return storetest.State{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entries := make([]wallet.Entry, 0, len(s.st.entries))
	for _, r := range s.st.entries {
		entries = append(entries, r.Entry)
	}
	return storetest.State{Accounts: accounts, Entries: entries, Records: len(s.st.records)}, nil
}
