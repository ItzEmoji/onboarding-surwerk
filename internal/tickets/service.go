// Package tickets contains the business logic of the application: cases,
// tickets, permissions and the rules of the process. The web interface and the
// REST API both use it, so every rule applies to both.
package tickets

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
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
	Message    texts.Phrase
	Field      string // the input field, if there is one
	CaseNumber string // the existing case of a conflict, if there is one
}

// Error returns the message in English, for the server log.
func (e *Error) Error() string { return e.Message.In(texts.English) }

// In returns the message for the user.
func (e *Error) In(l texts.Language) string { return e.Message.In(l) }

func fail(code Code, text texts.Text, values ...any) error {
	return &Error{Code: code, Message: text.With(values...)}
}

func invalidField(field string, text texts.Text, values ...any) error {
	return &Error{Code: Invalid, Field: field, Message: text.With(values...)}
}

// errTraining is the rule "no high-voltage access without training". Nobody
// can bypass it, not even an administrator.
func errTraining() error { return fail(Invalid, texts.TrainingMissing) }

// Actor is whoever causes a change.
type Actor struct {
	Language texts.Language // for everything that only the actor reads
	user     *model.User
	token    *model.APIToken // if the request came through the API
	name     string
	mayIBAN  bool // the token and its owner may both see bank account numbers
}

// As returns the actor for a logged-in user.
func As(user model.User) Actor { return Actor{Language: user.Language, user: &user, name: user.Name} }

// ViaToken returns the actor for a request to the REST API. A personal token has
// the rights of its owner. A service token works for all teams, limited by its
// permissions, which the API checks. The history names the token and its owner.
func ViaToken(token model.APIToken, owner model.User) Actor {
	actor := Actor{token: &token, name: texts.ViaToken.With(owner.Name, token.Name).String()}
	if token.Kind != model.ServiceToken {
		actor.user = &owner
	}
	actor.mayIBAN = model.Grant{Token: token, Owner: owner}.Allows(model.ReadIBAN) && owner.MayEnter() && owner.May(model.ReadIBAN)
	return actor
}

// userID is 0 for the system and service tokens.
func (a Actor) userID() int64 {
	if a.user == nil {
		return 0
	}
	return a.user.ID
}

func (a Actor) isService() bool { return a.token != nil && a.user == nil }

// language is the one of the installation if the actor has not chosen one.
func (a Actor) language() texts.Language { return texts.Choose(a.Language, "") }

var system = Actor{name: "System"}

func (a Actor) has(role model.Role) bool { return a.isService() || a.user != nil && a.user.Has(role) }

// may reports whether the actor has a permission: through the roles of the person
// and, for a request to the API, through the token as well.
func (a Actor) may(permission model.Permission) bool {
	if a.token == nil {
		return a.user != nil && a.user.May(permission)
	}
	return a.grant().Allows(permission)
}

// owns is the rule that every team changes only its own tickets. Everyone who
// is logged in may read all of them.
func (a Actor) owns(ticket model.Ticket) bool {
	if a.has(model.RoleAdmin) {
		return true
	}
	if a.user == nil {
		return false
	}
	return ticket.AssigneeID == a.user.ID || a.user.LinkedTo != 0 && ticket.AssigneeID == a.user.LinkedTo || !ticket.Personal && a.user.Has(ticket.Role)
}

// seesIBAN reports whether the actor may know about the bank account at all.
// Of the service tokens, only those that may complete the tickets of Finance do.
func (a Actor) seesIBAN() bool {
	if a.isService() {
		lanes := a.limits().Lanes
		return a.may(model.CompleteTickets) && (len(lanes) == 0 || slices.Contains(lanes, model.RoleFinance)) || a.mayIBAN
	}
	return a.user != nil && a.user.May(model.ReadIBAN)
}

// readsIBAN reports whether the actor may read the whole number. A token needs a
// permission for that, everything else stays masked.
func (a Actor) readsIBAN() bool {
	if a.token != nil {
		return a.mayIBAN
	}
	return a.seesIBAN()
}

// Has reports whether the actor has the rights of a role. The web interface and
// the API use it for pages and endpoints that belong to administrators.
func (a Actor) Has(role model.Role) bool { return a.has(role) }

// Name is how the history and the audit log name the actor.
func (a Actor) Name() string { return a.name }

// work is one change to one case inside a transaction. It implements
// process.Behaviour, so the engine calls back into it.
type work struct {
	process.Run
	service  *Service
	values   settings.Values
	calendar calendar.Calendar
	employee model.Employee
	lang     texts.Language // of the actor. The history always has the language of the installation.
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
	w := &work{Run: process.Run{Tx: tx, Case: c, Now: s.Now(), Actor: actor.name}, service: s, values: values, lang: actor.language(),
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
			return fail(Conflict, texts.CaseClosed, c.Number)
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
