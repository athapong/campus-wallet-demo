package pgtest_test

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/athapong/campus-wallet-demo/internal/wallet/pgstore/pgtest"
)

const unreachable = "postgres://cwtest:cwtest@127.0.0.1:1/cwtest?sslmode=disable&connect_timeout=5"

// TestRequirePG_FailsWhenUnreachable runs itself in a child process with
// CW_PGTEST_CHILD=1, where it asks pgtest for a database.
func TestRequirePG_FailsWhenUnreachable(t *testing.T) {
	if os.Getenv("CW_PGTEST_CHILD") == "1" {
		pgtest.DB(t)
		t.Error("pgtest.DB returned without a reachable database")
		return
	}
	for _, tc := range []struct {
		name     string
		url      string
		require  string
		wantFail bool
	}{
		{"unreachable and required", unreachable, "1", true},
		{"unset and required", "", "1", true},
		{"unreachable and not required", unreachable, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestRequirePG_FailsWhenUnreachable$", "-test.v")
			cmd.Env = append(os.Environ(),
				"CW_PGTEST_CHILD=1",
				"CW_TEST_DATABASE_URL="+tc.url,
				"CW_REQUIRE_PG="+tc.require,
			)
			out, err := cmd.CombinedOutput()
			log := string(out)
			var exit *exec.ExitError
			failed := errors.As(err, &exit)
			if err != nil && !failed {
				t.Fatalf("run child: %v", err)
			}
			skipped := strings.Contains(log, "--- SKIP: TestRequirePG_FailsWhenUnreachable")
			if tc.wantFail && (!failed || skipped || !strings.Contains(log, "--- FAIL: TestRequirePG_FailsWhenUnreachable")) {
				t.Errorf("child exit %v, want a failure and no skip:\n%s", err, log)
			}
			if !tc.wantFail && (failed || !skipped) {
				t.Errorf("child exit %v, want a skip:\n%s", err, log)
			}
		})
	}
}
