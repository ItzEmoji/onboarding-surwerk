// Package store saves all application data. The same interface has a MySQL
// implementation and an in-memory one for demo mode and tests.
package store

import (
	"context"
	"errors"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

// Errors that both implementations return.
var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("entry already exists")
)

// Store runs functions in transactions.
type Store interface {
	// Update runs fn in one read-write transaction. If fn returns an error,
	// nothing is saved. fn may run again after a deadlock, so it must not have
	// effects outside the transaction.
	Update(ctx context.Context, fn func(*Tx) error) error
	// View runs fn in a transaction that only reads.
	View(ctx context.Context, fn func(*Tx) error) error
	// Ping checks that the storage answers.
	Ping(ctx context.Context) error
	Close() error
}

// Eq lists column values that a row must have.
type Eq map[string]any

// Table gives access to the rows of one type.
type Table[T any] interface {
	Get(id int64) (T, error)
	// Lock is Get, but other transactions must wait for this row until the
	// current transaction ends.
	Lock(id int64) (T, error)
	// Insert saves a new row and sets its ID.
	Insert(row *T) error
	Update(row T) error
	Delete(id int64) error
	// Find returns the matching rows in the order of their creation.
	Find(where Eq) ([]T, error)
	// Latest returns at most limit matching rows, newest first.
	Latest(where Eq, limit int) ([]T, error)
}

// Tx is one open transaction.
type Tx struct {
	Users        Table[model.User]
	Departments  Table[model.Department]
	Locations    Table[model.Location]
	CostCenters  Table[model.CostCenter]
	Holidays     Table[model.Holiday]
	RoleProfiles Table[model.RoleProfile]
	Employees    Table[model.Employee]
	Cases        Table[model.Case]
	Tokens       Table[model.Token]
	Tickets      Table[model.Ticket]
	Comments     Table[model.Comment]
	Timers       Table[model.Timer]
	Jobs         Table[model.Job]
	Devices      Table[model.Device]
	Messages     Table[model.Message]
	Settings     Table[model.Setting]
	Log          Table[model.LogEntry]
	Audits       Table[model.AuditRecord]
	Simulated    Table[model.SimulatedAccount]
	APITokens    Table[model.APIToken]
	Pictures     Table[model.Picture]
	SCIMGroups   Table[model.SCIMGroup]
	Answers      Table[model.StoredAnswer]

	// Next increases the named counter and returns the new value. It locks the
	// counter until the transaction ends, so it also serves as a named lock.
	Next func(name string) (int64, error)
}

// One returns the single row that matches, or ErrNotFound.
func One[T any](table Table[T], where Eq) (T, error) {
	rows, err := table.Find(where)
	if err != nil {
		var zero T
		return zero, err
	}
	if len(rows) == 0 {
		var zero T
		return zero, ErrNotFound
	}
	return rows[0], nil
}
