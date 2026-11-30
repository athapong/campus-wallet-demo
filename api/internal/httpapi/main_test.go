package httpapi_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"campuswallet/api/internal/httpapi"
	"campuswallet/api/internal/wallet"
)

const templateDB = "httpapi_template"

var (
	adminPool *pgxpool.Pool
	container *postgres.PostgresContainer
	dbCounter atomic.Int64
)

func TestMain(m *testing.M) {
	code, err := run(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "httpapi tests:", err)
		os.Exit(1)
	}
	os.Exit(code)
}

func run(m *testing.M) (int, error) {
	ctx := context.Background()
	var err error
	container, err = postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("wallet"),
		postgres.WithUsername("wallet"),
		postgres.WithPassword("test-only"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		return 0, fmt.Errorf("start postgres: %w", err)
	}
	defer func() {
		if err := container.Terminate(context.Background()); err != nil {
			fmt.Fprintln(os.Stderr, "terminate postgres:", err)
		}
	}()

	adminPool, err = pgxpool.New(ctx, dsn(ctx, "wallet"))
	if err != nil {
		return 0, err
	}
	defer adminPool.Close()

	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+templateDB); err != nil {
		return 0, fmt.Errorf("create template: %w", err)
	}
	tpl, err := pgxpool.New(ctx, dsn(ctx, templateDB))
	if err != nil {
		return 0, err
	}
	err = wallet.Migrate(ctx, tpl)
	tpl.Close()
	if err != nil {
		return 0, fmt.Errorf("migrate template: %w", err)
	}
	return m.Run(), nil
}

func dsn(ctx context.Context, db string) string {
	base, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		panic(err)
	}
	u, err := url.Parse(base)
	if err != nil {
		panic(err)
	}
	u.Path = "/" + db
	return u.String()
}

// newPool clones the migrated and seeded template into a fresh database.
func newPool(tb testing.TB) *pgxpool.Pool {
	tb.Helper()
	ctx := context.Background()
	name := fmt.Sprintf("t_%d", dbCounter.Add(1))
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+templateDB); err != nil {
		tb.Fatalf("create %s: %v", name, err)
	}
	pool, err := pgxpool.New(ctx, dsn(ctx, name))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		pool.Close()
		if _, err := adminPool.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			tb.Errorf("drop %s: %v", name, err)
		}
	})
	return pool
}

// newServer starts the real handler against a fresh database.
func newServer(tb testing.TB) *httptest.Server {
	tb.Helper()
	srv := httptest.NewServer(httpapi.New(newPool(tb)))
	tb.Cleanup(srv.Close)
	return srv
}

type response struct {
	Status int
	Body   string
}

// do sends one request. user and key are sent as X-User-ID and
// Idempotency-Key when not empty. Every response must be JSON.
func do(tb testing.TB, srv *httptest.Server, method, path, user, key, body string) response {
	tb.Helper()
	var rd io.Reader
	if body != "" {
		rd = bytes.NewBufferString(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, srv.URL+path, rd)
	if err != nil {
		tb.Fatal(err)
	}
	if user != "" {
		req.Header.Set("X-User-ID", user)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		tb.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		tb.Fatal(err)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		tb.Errorf("%s %s: Content-Type = %q, want application/json", method, path, ct)
	}
	return response{Status: resp.StatusCode, Body: string(b)}
}

func want(tb testing.TB, got response, status int, body string) {
	tb.Helper()
	if got.Status != status || got.Body != body {
		tb.Errorf("got %d %q, want %d %q", got.Status, got.Body, status, body)
	}
}

func wantError(tb testing.TB, got response, status int, code string) {
	tb.Helper()
	want(tb, got, status, `{"error":"`+code+`"}`+"\n")
}

var keySeq atomic.Int64

func newKey() string { return fmt.Sprintf("key-%d", keySeq.Add(1)) }
