//go:build loadtest

package httpapi_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"sync"
	"testing"
	"time"
)

const (
	loadClients  = 50
	loadDuration = 10 * time.Second
	loadP95Bar   = 100 * time.Millisecond
	loadFunding  = 100_000_000
)

var loadPayers = []string{"stu-001", "stu-002", "stu-003"}

// TestLoadPayments drives POST /payments on a running stack: 50 concurrent
// clients pay mer-canteen 1 satang at a time from three funded students for
// 10 s. It fails on any non-201, on p95 at or above 100 ms, or when the
// balances do not move by exactly the number of payments.
//
//	API_URL=http://localhost:28003 go test -tags loadtest -run Load -v ./internal/httpapi/
//
// API_URL defaults to slot 3, never to the deployed stack on 8080, and must
// point at this machine.
func TestLoadPayments(t *testing.T) {
	base := os.Getenv("API_URL")
	if base == "" {
		base = "http://localhost:28003"
	}
	if u, err := url.Parse(base); err != nil || !slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, u.Hostname()) {
		t.Fatalf("API_URL %q must be a local stack", base)
	}
	client := &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{MaxIdleConnsPerHost: loadClients, MaxConnsPerHost: loadClients},
	}
	run := randomHex(t)

	start := map[string]int64{}
	for _, id := range append(slices.Clone(loadPayers), "mer-canteen") {
		start[id] = loadBalance(t, client, base, id)
	}
	for _, id := range loadPayers {
		status, body := loadPost(t, client, base, "/topups", id, "load-"+run+"-fund-"+id, fmt.Sprintf(`{"amount":%d}`, loadFunding))
		if status != http.StatusCreated {
			t.Fatalf("fund %s: %d %s", id, status, body)
		}
	}

	type sample struct {
		payer   int
		status  int
		latency time.Duration
	}
	var (
		mu      sync.Mutex
		samples []sample
		wg      sync.WaitGroup
	)
	deadline := time.Now().Add(loadDuration)
	for c := range loadClients {
		wg.Go(func() {
			payer := c % len(loadPayers)
			var mine []sample
			for n := 0; time.Now().Before(deadline); n++ {
				key := fmt.Sprintf("load-%s-%d-%d", run, c, n)
				t0 := time.Now()
				status, _ := loadPost(t, client, base, "/payments", loadPayers[payer], key, `{"payee_id":"mer-canteen","amount":1}`)
				mine = append(mine, sample{payer, status, time.Since(t0)})
			}
			mu.Lock()
			samples = append(samples, mine...)
			mu.Unlock()
		})
	}
	wg.Wait()

	var (
		latencies = make([]time.Duration, 0, len(samples))
		statuses  = map[int]int{}
		paid      = make([]int64, len(loadPayers))
		fivexx    int
	)
	for _, s := range samples {
		latencies = append(latencies, s.latency)
		statuses[s.status]++
		if s.status >= 500 {
			fivexx++
		}
		if s.status == http.StatusCreated {
			paid[s.payer]++
		}
	}
	slices.Sort(latencies)
	pct := func(p float64) time.Duration { return latencies[int(p*float64(len(latencies)-1))] }
	p95 := pct(0.95)
	t.Logf("requests %d in %s (%.0f/s) with %d clients", len(samples), loadDuration, float64(len(samples))/loadDuration.Seconds(), loadClients)
	t.Logf("latency p50 %s  p95 %s  p99 %s  max %s", pct(0.50), p95, pct(0.99), latencies[len(latencies)-1])
	t.Logf("statuses %v  5xx %d", statuses, fivexx)

	if fivexx != 0 || statuses[http.StatusCreated] != len(samples) {
		t.Errorf("statuses %v, want only 201", statuses)
	}
	if p95 >= loadP95Bar {
		t.Errorf("p95 %s, want under %s", p95, loadP95Bar)
	}

	var total int64
	for i, id := range loadPayers {
		total += paid[i]
		if got, want := loadBalance(t, client, base, id), start[id]+loadFunding-paid[i]; got != want {
			t.Errorf("%s balance %d, want %d", id, got, want)
		}
	}
	if got, want := loadBalance(t, client, base, "mer-canteen"), start["mer-canteen"]+total; got != want {
		t.Errorf("mer-canteen balance %d, want %d", got, want)
	}
}

func loadPost(tb testing.TB, client *http.Client, base, path, user, key, body string) (int, string) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, base+path, bytes.NewBufferString(body)) //nolint:gosec // G704: base is checked to be loopback
	if err != nil {
		tb.Error(err)
		return 0, ""
	}
	req.Header.Set("X-User-ID", user)
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req) //nolint:gosec // G704: base is checked to be loopback
	if err != nil {
		tb.Errorf("POST %s: %v", path, err)
		return 0, ""
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func loadBalance(tb testing.TB, client *http.Client, base, user string) int64 {
	tb.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, base+"/wallets/me", nil) //nolint:gosec // G704: base is checked to be loopback
	if err != nil {
		tb.Fatal(err)
	}
	req.Header.Set("X-User-ID", user)
	resp, err := client.Do(req) //nolint:gosec // G704: base is checked to be loopback
	if err != nil {
		tb.Fatalf("GET /wallets/me as %s: %v", user, err)
	}
	defer resp.Body.Close()
	var w struct {
		Balance int64 `json:"balance"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&w); err != nil || resp.StatusCode != http.StatusOK {
		tb.Fatalf("GET /wallets/me as %s: %d %v", user, resp.StatusCode, err)
	}
	return w.Balance
}

func randomHex(tb testing.TB) string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		tb.Fatal(err)
	}
	return hex.EncodeToString(b)
}
