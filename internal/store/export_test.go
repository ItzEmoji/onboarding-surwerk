package store

import (
	"context"
	"testing"
)

// The migration test needs the titles of package process, which imports this
// package. It therefore lives in store_test and gets its tools from here.

// EmptyTestMySQL is emptyTestMySQL for tests outside this package.
func EmptyTestMySQL(t *testing.T) *MySQL { return emptyTestMySQL(t) }

// Exec runs one SQL statement.
func (m *MySQL) Exec(ctx context.Context, statement string, values ...any) error {
	_, err := m.db.ExecContext(ctx, statement, values...)
	return err
}

// Apply runs one migration file.
func (m *MySQL) Apply(ctx context.Context, name string) error { return m.apply(ctx, name) }
