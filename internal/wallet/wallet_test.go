package wallet

import "testing"

func TestSeedAccountIDsPassTheShapeCheck(t *testing.T) {
	for _, a := range SeedAccounts {
		if !validID(a.ID) {
			t.Errorf("seed account %q fails validID, so it could never sign in or be paid", a.ID)
		}
	}
}
