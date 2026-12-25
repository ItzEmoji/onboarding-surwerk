// Package tickets contains the business logic of the application: cases,
// tickets, permissions and the rules of the process. The web interface and the
// REST API both use it, so every rule applies to both.
package tickets

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

// Service runs the processes.
type Service struct {
	Store   store.Store
	Secrets *secret.Box
	// Directory returns the directory that the current settings select.
	Directory func(ctx context.Context) (directory.Directory, error)
	// Now returns the current time. Tests replace it.
	Now func() time.Time
	// Wake tells the worker that there may be something to do. It may be nil.
	Wake func()
}

// Code classifies an Error for the REST API.
type Code string

// The codes of errors.
const (
	Invalid   Code = "invalid"
	Forbidden Code = "forbidden"
	NotFound  Code = "not_found"
	Conflict  Code = "conflict"
)

// Error is a problem that the user can understand and solve.
type Error struct {
	Code       Code
	Message    string // German, shown to the user
	Field      string // the input field, if there is one
	CaseNumber string // the existing case of a conflict, if there is one
}

func (e *Error) Error() string { return e.Message }

func fail(code Code, format string, args ...any) error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

func invalidField(field, format string, args ...any) error {
	return &Error{Code: Invalid, Field: field, Message: fmt.Sprintf(format, args...)}
}

// errTraining is the rule "no high-voltage access without training". Nobody
// can bypass it, not even an administrator.
var errTraining = &Error{Code: Invalid,
	Message: "Ohne bestätigte Hochvolt-Unterweisung (T_HV) wird kein Werkstatt- oder Hochvoltzutritt vergeben"}

// Actor is whoever causes a change.
type Actor struct {
	user *model.User
	api  bool
	name string
}

// As returns the actor for a logged-in user.
func As(user model.User) Actor { return Actor{user: &user, name: user.Name} }

// ViaAPI returns the actor for a request to the REST API. The API has no
// login, so the name is only what the caller claims.
func ViaAPI(name string) Actor {
	if name == "" {
		name = "Unbekannt"
	}
	return Actor{api: true, name: name + " (über API, nicht geprüft)"}
}

var system = Actor{name: "System"}

func (a Actor) has(role model.Role) bool { return a.api || a.user != nil && a.user.Has(role) }

// seesTicket is the rule that every team sees only its own tickets.
func (a Actor) seesTicket(ticket model.Ticket) bool {
	if a.has(model.RoleAdmin) {
		return true
	}
	if a.user == nil {
		return false
	}
	return ticket.AssigneeID == a.user.ID || !ticket.Personal && a.user.Has(ticket.Role)
}

// seesAllCases reports whether the actor may open cases without an own ticket.
func (a Actor) seesAllCases() bool { return a.has(model.RoleHR) || a.has(model.RoleAdmin) }

// seesIBAN reports whether the actor may know about the bank account at all.
func (a Actor) seesIBAN() bool {
	return a.has(model.RoleHR) || a.has(model.RoleFinance) || a.has(model.RoleAdmin)
}

// work is one change to one case inside a transaction. It implements
// process.Behaviour, so the engine calls back into it.
type work struct {
	process.Run
	service  *Service
	values   settings.Values
	calendar calendar.Calendar
	employee model.Employee
}

func (w *work) engine() *process.Engine { return &process.Engine{Behaviour: w} }

func (s *Service) newWork(tx *store.Tx, c *model.Case, actor Actor) (*work, error) {
	values, err := settings.Load(tx)
	if err != nil {
		return nil, err
	}
	holidays, err := tx.Holidays.Find(nil)
	if err != nil {
		return nil, err
	}
	w := &work{Run: process.Run{Tx: tx, Case: c, Now: s.Now(), Actor: actor.name}, service: s, values: values,
		calendar: calendar.Calendar{Holidays: map[model.Date]bool{}}}
	for _, holiday := range holidays {
		w.calendar.Holidays[holiday.Day] = true
	}
	w.employee, err = tx.Employees.Get(c.EmployeeID)
	return w, err
}

// save writes the case and the employee back at the end of a change.
func (w *work) save() error {
	return errors.Join(w.Tx.Cases.Update(*w.Case), w.Tx.Employees.Update(w.employee))
}

// change runs fn on a running case. The lock on the case makes parallel paths
// wait for each other, so that a join continues exactly once.
func (s *Service) change(ctx context.Context, caseID int64, actor Actor, fn func(*work) error) error {
	err := s.Store.Update(ctx, func(tx *store.Tx) error {
		c, err := tx.Cases.Lock(caseID)
		if err != nil {
			return err
		}
		if c.Status != model.CaseRunning {
			return fail(Conflict, "Der Vorgang %s ist bereits abgeschlossen", c.Number)
		}
		w, err := s.newWork(tx, &c, actor)
		if err != nil {
			return err
		}
		if err := fn(w); err != nil {
			return err
		}
		return w.save()
	})
	if err == nil && s.Wake != nil {
		s.Wake()
	}
	return err
}
