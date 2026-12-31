package store

import (
	"context"
	"fmt"
	"io/fs"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/migrations"
)

// Migrate applies all migrations that the database does not have yet.
func (m *MySQL) Migrate(ctx context.Context) error {
	_, err := m.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version VARCHAR(100) PRIMARY KEY,
		applied_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
	) ENGINE=InnoDB`)
	if err != nil {
		return fmt.Errorf("migration: %w", err)
	}
	names, err := fs.Glob(migrations.Files, "*.sql")
	if err != nil {
		return err
	}
	for _, name := range names { // fs.Glob returns sorted names
		var done bool
		err := m.db.QueryRowContext(ctx,
			"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = ?)", name).Scan(&done)
		if err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if done {
			continue
		}
		if err := m.apply(ctx, name); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

// Pending returns how many migrations are still missing, without applying them.
func (m *MySQL) Pending(ctx context.Context) (int, error) {
	names, err := fs.Glob(migrations.Files, "*.sql")
	if err != nil {
		return 0, err
	}
	var exists bool
	if err := m.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.tables
		WHERE table_schema = DATABASE() AND table_name = 'schema_migrations')`).Scan(&exists); err != nil || !exists {
		return len(names), err
	}
	var done int
	err = m.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&done)
	return max(0, len(names)-done), err
}

// apply runs one file. MySQL commits every CREATE TABLE at once, so a failed
// file cannot be rolled back. The files use IF NOT EXISTS to be repeatable.
func (m *MySQL) apply(ctx context.Context, name string) error {
	content, err := fs.ReadFile(migrations.Files, name)
	if err != nil {
		return err
	}
	for statement := range strings.SplitSeq(string(content), ";\n") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		if _, err := m.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	_, err = m.db.ExecContext(ctx, "INSERT INTO schema_migrations (version) VALUES (?)", name)
	return err
}

// SchemaVersion returns the name of the newest applied migration.
func (m *MySQL) SchemaVersion(ctx context.Context) (string, error) {
	var version string
	err := m.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(version), '') FROM schema_migrations").Scan(&version)
	return version, err
}
