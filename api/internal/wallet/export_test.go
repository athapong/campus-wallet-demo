package wallet

// SetFaultAfterAppend installs a hook that Execute calls after appending the
// ledger entries and before COMMIT. A non-nil error from the hook aborts the
// transaction. Pass nil to remove it.
func SetFaultAfterAppend(s *Service, hook func() error) { s.faultAfterAppend = hook }
