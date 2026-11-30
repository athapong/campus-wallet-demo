package wallet

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"campuswallet/api/migrations"
)

// migrateLockKey serializes Migrate across processes sharing one database.
const migrateLockKey int64 = 0x63616d7075735f77 // "campus_w"

// seedSQL creates the brief's synthetic accounts plus the top-up source. It
// inserts no ledger entries, so every wallet starts at 0 satang.
const seedSQL = `
INSERT INTO accounts (id, kind, display_name) VALUES
  ('stu-001','user','Demo Student A'), ('stu-002','user','Demo Student B'), ('stu-003','user','Demo Student C'),
  ('mer-canteen','merchant','โรงอาหารกลาง (demo)'), ('mer-bookstore','merchant','ร้านหนังสือ (demo)'),
  ('bill-water','biller','ค่าน้ำ (demo)'), ('bill-electric','biller','ค่าไฟ (demo)'),
  ('sys-topup','system','Simulated top-up source')
ON CONFLICT (id) DO NOTHING`

// Migrate applies every embedded migration not yet recorded in
// schema_migrations, in name order, then runs the idempotent seed. It is safe
// to run at every startup and from several processes at once.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrateLockKey); err != nil {
		return fmt.Errorf("migrate lock: %w", err)
	}
	defer func() { _, _ = conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, migrateLockKey) }()

	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    text PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return fmt.Errorf("schema_migrations: %w", err)
	}

	names, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		return err
	}
	slices.Sort(names)
	for _, name := range names {
		version := strings.TrimSuffix(name, ".sql")
		var applied bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, version).Scan(&applied); err != nil {
			return fmt.Errorf("migration %s: %w", version, err)
		}
		if applied {
			continue
		}
		body, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			return err
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			return fmt.Errorf("migration %s: %w", version, err)
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("migration %s: %w", version, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, version); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("migration %s: %w", version, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("migration %s: %w", version, err)
		}
	}

	if _, err := conn.Exec(ctx, seedSQL); err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	return nil
}
