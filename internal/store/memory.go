package store

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

// Memory keeps all data in memory. One lock around every transaction gives the
// same all-or-nothing guarantee as a database transaction.
type Memory struct {
	mu   sync.RWMutex
	data memoryData
}

type memoryData struct {
	tables   map[string]map[int64]any
	lastID   map[string]int64
	counters map[string]int64
	readOnly bool
}

// errReadOnly matches MySQL, which refuses changes and row locks in a
// read-only transaction. Without it, tests would miss such mistakes.
var errReadOnly = errors.New("change or lock in a transaction that only reads")

// clone copies the maps. The rows need no copy, because they are never changed
// after they were stored.
func (d memoryData) clone() memoryData {
	copied := memoryData{tables: map[string]map[int64]any{}, lastID: maps.Clone(d.lastID), counters: maps.Clone(d.counters)}
	for name, rows := range d.tables {
		copied.tables[name] = maps.Clone(rows)
	}
	return copied
}

// NewMemory returns an empty in-memory store.
func NewMemory() *Memory {
	return &Memory{data: memoryData{tables: map[string]map[int64]any{}, lastID: map[string]int64{}, counters: map[string]int64{}}}
}

// CopyFrom replaces all data with the data of another store in one step.
func (m *Memory) CopyFrom(other *Memory) {
	other.mu.RLock()
	copied := other.data.clone()
	other.mu.RUnlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data = copied
}

// Update implements Store.
func (m *Memory) Update(ctx context.Context, fn func(*Tx) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	working := m.data.clone()
	if err := fn(memoryTx(&working)); err != nil {
		return err
	}
	m.data = working
	return nil
}

// View implements Store.
func (m *Memory) View(ctx context.Context, fn func(*Tx) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	view := m.data
	view.readOnly = true
	return fn(memoryTx(&view))
}

// Ping implements Store.
func (m *Memory) Ping(context.Context) error { return nil }

// Close implements Store.
func (m *Memory) Close() error { return nil }

func memoryTx(data *memoryData) *Tx {
	return &Tx{
		Users:        newMemoryTable[model.User](data, "users"),
		Departments:  newMemoryTable[model.Department](data, "departments"),
		Locations:    newMemoryTable[model.Location](data, "locations"),
		CostCenters:  newMemoryTable[model.CostCenter](data, "cost_centers"),
		Holidays:     newMemoryTable[model.Holiday](data, "holidays"),
		RoleProfiles: newMemoryTable[model.RoleProfile](data, "role_profiles"),
		Employees:    newMemoryTable[model.Employee](data, "employees"),
		Cases:        newMemoryTable[model.Case](data, "cases"),
		Tokens:       newMemoryTable[model.Token](data, "process_tokens"),
		Tickets:      newMemoryTable[model.Ticket](data, "tickets"),
		Comments:     newMemoryTable[model.Comment](data, "comments"),
		Timers:       newMemoryTable[model.Timer](data, "timers"),
		Jobs:         newMemoryTable[model.Job](data, "jobs"),
		Devices:      newMemoryTable[model.Device](data, "devices"),
		Messages:     newMemoryTable[model.Message](data, "outbox_messages"),
		Settings:     newMemoryTable[model.Setting](data, "settings"),
		Log:          newMemoryTable[model.LogEntry](data, "audit_log"),
		Audits:       newMemoryTable[model.AuditRecord](data, "audit_records"),
		SCIMGroups:   newMemoryTable[model.SCIMGroup](data, "scim_groups"),
		Answers:      newMemoryTable[model.StoredAnswer](data, "idempotency_keys"),
		APITokens:    newMemoryTable[model.APIToken](data, "api_tokens"),
		Pictures:     newMemoryTable[model.Picture](data, "pictures"),
		Simulated:    newMemoryTable[model.SimulatedAccount](data, "simulated_accounts"),
		Next: func(name string) (int64, error) {
			if data.readOnly {
				return 0, errReadOnly
			}
			data.counters[name]++
			return data.counters[name], nil
		},
	}
}

type memoryTable[T any] struct {
	schema schema
	data   *memoryData
}

func newMemoryTable[T any](data *memoryData, name string) Table[T] {
	return memoryTable[T]{schemaOf[T](name), data}
}

func (t memoryTable[T]) rows() map[int64]any { return t.data.tables[t.schema.table] }

func (t memoryTable[T]) Get(id int64) (T, error) {
	row, ok := t.rows()[id]
	if !ok {
		var zero T
		return zero, ErrNotFound
	}
	return t.copy(row.(T))
}

func (t memoryTable[T]) Lock(id int64) (T, error) {
	if t.data.readOnly {
		var zero T
		return zero, errReadOnly
	}
	return t.Get(id)
}

func (t memoryTable[T]) Insert(row *T) error {
	if t.data.readOnly {
		return errReadOnly
	}
	t.data.lastID[t.schema.table]++
	id := t.data.lastID[t.schema.table]
	reflect.ValueOf(row).Elem().Field(0).SetInt(id)
	return t.put(id, *row)
}

func (t memoryTable[T]) Update(row T) error {
	if t.data.readOnly {
		return errReadOnly
	}
	id := reflect.ValueOf(row).Field(0).Int()
	if _, ok := t.rows()[id]; !ok {
		return ErrNotFound
	}
	return t.put(id, row)
}

func (t memoryTable[T]) put(id int64, row T) error {
	value := reflect.ValueOf(row)
	for _, col := range t.schema.columns {
		field := value.Field(col.field)
		if !col.unique || (col.null && field.IsZero()) {
			continue
		}
		for otherID, other := range t.rows() {
			if otherID != id && reflect.ValueOf(other).Field(col.field).Equal(field) {
				return ErrConflict
			}
		}
	}
	stored, err := t.copy(row)
	if err != nil {
		return err
	}
	if t.rows() == nil {
		t.data.tables[t.schema.table] = map[int64]any{}
	}
	t.rows()[id] = stored
	return nil
}

func (t memoryTable[T]) Delete(id int64) error {
	if t.data.readOnly {
		return errReadOnly
	}
	if _, ok := t.rows()[id]; !ok {
		return ErrNotFound
	}
	delete(t.rows(), id)
	return nil
}

func (t memoryTable[T]) Find(where Eq) ([]T, error) {
	wanted := map[int]reflect.Value{}
	for name, value := range where {
		wanted[t.schema.column(name).field] = reflect.ValueOf(value)
	}
	var found []T
	for _, id := range slices.Sorted(maps.Keys(t.rows())) {
		row := t.rows()[id].(T)
		if !matches(reflect.ValueOf(row), wanted) {
			continue
		}
		copied, err := t.copy(row)
		if err != nil {
			return nil, err
		}
		found = append(found, copied)
	}
	return found, nil
}

func matches(row reflect.Value, wanted map[int]reflect.Value) bool {
	for field, value := range wanted {
		if !row.Field(field).Equal(value.Convert(row.Field(field).Type())) {
			return false
		}
	}
	return true
}

func (t memoryTable[T]) Latest(where Eq, limit int) ([]T, error) {
	found, err := t.Find(where)
	slices.Reverse(found)
	return found[:min(limit, len(found))], err
}

// copy separates the slices and maps of a row from the caller's and brings the
// times to the form in which MySQL returns them.
func (t memoryTable[T]) copy(row T) (T, error) {
	value := reflect.ValueOf(&row).Elem()
	for _, col := range t.schema.columns {
		field := value.Field(col.field)
		if stamp, ok := field.Interface().(time.Time); ok {
			field.Set(reflect.ValueOf(stamp.UTC().Truncate(time.Microsecond)))
		}
		if !col.json {
			continue
		}
		data, err := json.Marshal(field.Interface())
		if err != nil {
			return row, err
		}
		target := reflect.New(field.Type())
		if err := json.Unmarshal(data, target.Interface()); err != nil {
			return row, err
		}
		field.Set(target.Elem())
	}
	return row, nil
}
