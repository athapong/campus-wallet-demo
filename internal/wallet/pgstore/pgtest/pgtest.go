// Package pgtest hands each test a fresh PostgreSQL database on the server
// named by CW_TEST_DATABASE_URL. Without a reachable server the test skips,
// unless CW_REQUIRE_PG=1, which turns the skip into a failure.
package pgtest

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/athapong/campus-wallet-demo/internal/wallet/pgstore"
)

const (
	URLEnv     = "CW_TEST_DATABASE_URL"
	RequireEnv = "CW_REQUIRE_PG"
)

// maxConns lets the concurrency tests open dozens of transactions at once.
const maxConns = 64

var (
	adminOnce sync.Once
	admin     *pgxpool.Pool
	adminErr  error

	templateOnce sync.Once
	templateName string
	templateErr  error

	seq atomic.Int64
)

// DB returns a pool on a new database cloned from a migrated template. The
// database is dropped when the test ends.
func DB(t testing.TB) *pgxpool.Pool {
	t.Helper()
	return create(t, migratedTemplate(t))
}

// EmptyDB returns a pool on a new database with no schema.
func EmptyDB(t testing.TB) *pgxpool.Pool {
	t.Helper()
	return create(t, "template0")
}

// Main runs the tests, then drops the template this process created.
func Main(m *testing.M) {
	code := m.Run()
	if admin != nil {
		if templateName != "" {
			_, _ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+templateName+" WITH (FORCE)")
		}
		admin.Close()
	}
	os.Exit(code)
}

func unavailable(t testing.TB, format string, args ...any) {
	t.Helper()
	msg := fmt.Sprintf(format, args...)
	if os.Getenv(RequireEnv) == "1" {
		t.Fatalf("pgtest: %s, and %s=1 forbids skipping", msg, RequireEnv)
	}
	t.Skipf("pgtest: %s; run scripts/test-pg.sh to test against PostgreSQL", msg)
}

func adminPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv(URLEnv)
	if url == "" {
		unavailable(t, "%s is not set", URLEnv)
	}
	adminOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		admin, adminErr = pgxpool.New(ctx, url)
		if adminErr == nil {
			adminErr = admin.Ping(ctx)
		}
	})
	if adminErr != nil {
		unavailable(t, "cannot reach PostgreSQL: %v", adminErr)
	}
	return admin
}

func connect(ctx context.Context, database string) (*pgxpool.Pool, error) {
	cfg := admin.Config()
	cfg.ConnConfig.Database = database
	cfg.MaxConns = maxConns
	return pgxpool.NewWithConfig(ctx, cfg)
}

func migratedTemplate(t testing.TB) string {
	t.Helper()
	a := adminPool(t)
	templateOnce.Do(func() {
		ctx := context.Background()
		name := fmt.Sprintf("cw_template_%d_%d", os.Getpid(), time.Now().UnixNano())
		if _, templateErr = a.Exec(ctx, "CREATE DATABASE "+name); templateErr != nil {
			return
		}
		templateName = name
		pool, err := connect(ctx, name)
		if err != nil {
			templateErr = err
			return
		}
		defer pool.Close()
		templateErr = pgstore.Migrate(ctx, pool)
	})
	if templateErr != nil {
		t.Fatalf("pgtest: build the migrated template: %v", templateErr)
	}
	return templateName
}

func create(t testing.TB, template string) *pgxpool.Pool {
	t.Helper()
	a := adminPool(t)
	ctx := context.Background()
	name := fmt.Sprintf("cw_test_%d_%d", os.Getpid(), seq.Add(1))
	if _, err := a.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+template); err != nil {
		t.Fatalf("pgtest: create database %s: %v", name, err)
	}
	pool, err := connect(ctx, name)
	if err != nil {
		t.Fatalf("pgtest: connect to %s: %v", name, err)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, err := a.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("pgtest: drop database %s: %v", name, err)
		}
	})
	return pool
}
