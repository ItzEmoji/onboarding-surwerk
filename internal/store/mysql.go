package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"maps"
	"net"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

// Error numbers of the MySQL server that the store handles.
const (
	mysqlDuplicate = 1062
	mysqlDeadlock  = 1213
)

// MySQL stores the data in a MySQL database.
type MySQL struct{ db *sql.DB }

// OpenMySQL connects to the database. It does not run migrations.
func OpenMySQL(ctx context.Context, cfg *mysql.Config) (*MySQL, error) {
	cfg = cfg.Clone()
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	// Without this an UPDATE that changes nothing looks like a missing row.
	cfg.ClientFoundRows = true
	if cfg.Timeout == 0 {
		cfg.Timeout = 5 * time.Second
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	db.SetConnMaxLifetime(3 * time.Minute)
	db.SetMaxOpenConns(10)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("database connection: %w", err)
	}
	return &MySQL{db}, nil
}

// Ping implements Store.
func (m *MySQL) Ping(ctx context.Context) error { return m.db.PingContext(ctx) }

// Close implements Store.
func (m *MySQL) Close() error { return m.db.Close() }

// Update implements Store.
func (m *MySQL) Update(ctx context.Context, fn func(*Tx) error) error {
	const attempts = 3
	for attempt := 1; ; attempt++ {
		err := m.run(ctx, false, fn)
		if !hasNumber(err, mysqlDeadlock) || attempt == attempts {
			return err
		}
	}
}

// View implements Store.
func (m *MySQL) View(ctx context.Context, fn func(*Tx) error) error { return m.run(ctx, true, fn) }

func (m *MySQL) run(ctx context.Context, readOnly bool, fn func(*Tx) error) error {
	// READ COMMITTED: after waiting for a lock, a transaction must see what the
	// previous owner of the lock saved. The MySQL default would show old data.
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: readOnly})
	if err != nil {
		return err
	}
	// After a successful commit the rollback does nothing.
	defer func() { _ = tx.Rollback() }()
	if err := fn(mysqlTx(ctx, tx)); err != nil {
		return err
	}
	return tx.Commit()
}

func hasNumber(err error, number uint16) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == number
}

// IsFailure reports whether the database itself caused an error, not the data
// or the rules of the program.
func IsFailure(err error) bool {
	var mysqlErr *mysql.MySQLError
	var network net.Error
	return errors.As(err, &mysqlErr) || errors.As(err, &network) || errors.Is(err, driver.ErrBadConn) || errors.Is(err, mysql.ErrInvalidConn) || errors.Is(err, sql.ErrConnDone)
}

func mysqlTx(ctx context.Context, tx *sql.Tx) *Tx {
	return &Tx{
		Users:        newMySQLTable[model.User](ctx, tx, "users"),
		Departments:  newMySQLTable[model.Department](ctx, tx, "departments"),
		Locations:    newMySQLTable[model.Location](ctx, tx, "locations"),
		CostCenters:  newMySQLTable[model.CostCenter](ctx, tx, "cost_centers"),
		Holidays:     newMySQLTable[model.Holiday](ctx, tx, "holidays"),
		RoleProfiles: newMySQLTable[model.RoleProfile](ctx, tx, "role_profiles"),
		Employees:    newMySQLTable[model.Employee](ctx, tx, "employees"),
		Cases:        newMySQLTable[model.Case](ctx, tx, "cases"),
		Tokens:       newMySQLTable[model.Token](ctx, tx, "process_tokens"),
		Tickets:      newMySQLTable[model.Ticket](ctx, tx, "tickets"),
		Comments:     newMySQLTable[model.Comment](ctx, tx, "comments"),
		Timers:       newMySQLTable[model.Timer](ctx, tx, "timers"),
		Jobs:         newMySQLTable[model.Job](ctx, tx, "jobs"),
		Devices:      newMySQLTable[model.Device](ctx, tx, "devices"),
		Messages:     newMySQLTable[model.Message](ctx, tx, "outbox_messages"),
		Settings:     newMySQLTable[model.Setting](ctx, tx, "settings"),
		Log:          newMySQLTable[model.LogEntry](ctx, tx, "audit_log"),
		Audits:       newMySQLTable[model.AuditRecord](ctx, tx, "audit_records"),
		SCIMGroups:   newMySQLTable[model.SCIMGroup](ctx, tx, "scim_groups"),
		Answers:      newMySQLTable[model.StoredAnswer](ctx, tx, "idempotency_keys"),
		APITokens:    newMySQLTable[model.APIToken](ctx, tx, "api_tokens"),
		Pictures:     newMySQLTable[model.Picture](ctx, tx, "pictures"),
		Simulated:    newMySQLTable[model.SimulatedAccount](ctx, tx, "simulated_accounts"),
		Next: func(name string) (int64, error) {
			_, err := tx.ExecContext(ctx,
				"INSERT INTO counters (name, value) VALUES (?, 1) ON DUPLICATE KEY UPDATE value = value + 1", name)
			if err != nil {
				return 0, err
			}
			var value int64
			err = tx.QueryRowContext(ctx, "SELECT value FROM counters WHERE name = ?", name).Scan(&value)
			return value, err
		},
	}
}

type mysqlTable[T any] struct {
	schema schema
	ctx    context.Context
	tx     *sql.Tx
}

func newMySQLTable[T any](ctx context.Context, tx *sql.Tx, name string) Table[T] {
	return mysqlTable[T]{schemaOf[T](name), ctx, tx}
}

func (t mysqlTable[T]) Get(id int64) (T, error) { return t.one(id, "") }

func (t mysqlTable[T]) Lock(id int64) (T, error) { return t.one(id, " FOR UPDATE") }

func (t mysqlTable[T]) one(id int64, suffix string) (T, error) {
	rows, err := t.query(Eq{"id": id}, suffix)
	if err != nil || len(rows) == 0 {
		var zero T
		if err == nil {
			err = ErrNotFound
		}
		return zero, err
	}
	return rows[0], nil
}

func (t mysqlTable[T]) Find(where Eq) ([]T, error) { return t.query(where, " ORDER BY id") }

func (t mysqlTable[T]) Latest(where Eq, limit int) ([]T, error) {
	return t.query(where, fmt.Sprintf(" ORDER BY id DESC LIMIT %d", limit))
}

// query builds the statement from column names of the schema. All values are
// passed as parameters.
func (t mysqlTable[T]) query(where Eq, suffix string) (found []T, err error) {
	var names, conditions []string
	var args []any
	for _, col := range t.schema.columns {
		names = append(names, col.name)
	}
	for _, name := range slices.Sorted(maps.Keys(where)) {
		col := t.schema.column(name)
		arg, err := col.encode(reflect.ValueOf(where[name]))
		if err != nil {
			return nil, err
		}
		if arg == nil {
			conditions = append(conditions, name+" IS NULL")
			continue
		}
		conditions = append(conditions, name+" = ?")
		args = append(args, arg)
	}
	statement := "SELECT " + strings.Join(names, ", ") + " FROM " + t.schema.table
	if len(conditions) > 0 {
		statement += " WHERE " + strings.Join(conditions, " AND ")
	}
	rows, err := t.tx.QueryContext(t.ctx, statement+suffix, args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var row T
		value := reflect.ValueOf(&row).Elem()
		var targets []any
		for _, col := range t.schema.columns {
			targets = append(targets, decoder{col, value.Field(col.field)})
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, fmt.Errorf("%s: %w", t.schema.table, err)
		}
		found = append(found, row)
	}
	return found, rows.Err()
}

// values returns the column names and values without the ID.
func (t mysqlTable[T]) values(row T) (names []string, args []any, err error) {
	value := reflect.ValueOf(row)
	for _, col := range t.schema.columns[1:] {
		arg, err := col.encode(value.Field(col.field))
		if err != nil {
			return nil, nil, err
		}
		names = append(names, col.name)
		args = append(args, arg)
	}
	return names, args, nil
}

func (t mysqlTable[T]) Insert(row *T) error {
	names, args, err := t.values(*row)
	if err != nil {
		return err
	}
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(names)), ", ")
	result, err := t.tx.ExecContext(t.ctx,
		"INSERT INTO "+t.schema.table+" ("+strings.Join(names, ", ")+") VALUES ("+marks+")", args...)
	if err != nil {
		return t.translate(err)
	}
	id, err := result.LastInsertId()
	reflect.ValueOf(row).Elem().Field(0).SetInt(id)
	return err
}

func (t mysqlTable[T]) Update(row T) error {
	names, args, err := t.values(row)
	if err != nil {
		return err
	}
	id := reflect.ValueOf(row).Field(0).Int()
	result, err := t.tx.ExecContext(t.ctx,
		"UPDATE "+t.schema.table+" SET "+strings.Join(names, " = ?, ")+" = ? WHERE id = ?", append(args, id)...)
	return t.mustAffect(result, err)
}

func (t mysqlTable[T]) Delete(id int64) error {
	result, err := t.tx.ExecContext(t.ctx, "DELETE FROM "+t.schema.table+" WHERE id = ?", id)
	return t.mustAffect(result, err)
}

func (t mysqlTable[T]) mustAffect(result sql.Result, err error) error {
	if err != nil {
		return t.translate(err)
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrNotFound
	}
	return err
}

func (t mysqlTable[T]) translate(err error) error {
	if hasNumber(err, mysqlDuplicate) {
		return ErrConflict
	}
	return fmt.Errorf("%s: %w", t.schema.table, err)
}
