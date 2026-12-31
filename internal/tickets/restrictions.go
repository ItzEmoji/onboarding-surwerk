package tickets

import (
	"errors"
	"slices"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// The restrictions of a token apply where cases and tickets are read, so that
// lists, searches, comments and counts cannot go around them. Whatever is outside
// does not exist for the token: the answer is the same as for an unknown number.

// grant joins the token with its owner. Without a token it limits nothing.
func (a Actor) grant() model.Grant {
	var grant model.Grant
	if a.token != nil {
		grant.Token = *a.token
	}
	if a.user != nil {
		grant.Owner = *a.user
	}
	return grant
}

func (a Actor) limits() model.Restrictions { return a.grant().Token.Restrictions }

func (a Actor) seesTicket(tx *store.Tx, ticket model.Ticket) (bool, error) {
	if !a.limits().LimitsContent() {
		return true, nil
	}
	c, err := tx.Cases.Get(ticket.CaseID)
	if err != nil {
		return false, err
	}
	employee, err := tx.Employees.Get(c.EmployeeID)
	return a.grant().SeesCase(c, employee) && a.grant().SeesTicket(ticket), err
}

// seesCase reports whether the actor may see at least a part of the case.
func (a Actor) seesCase(tx *store.Tx, c model.Case) (bool, error) {
	if !a.limits().LimitsContent() {
		return true, nil
	}
	employee, err := tx.Employees.Get(c.EmployeeID)
	if err != nil || !a.grant().SeesCase(c, employee) {
		return false, err
	}
	if !a.limits().LimitsTickets() {
		return true, nil
	}
	tickets, err := tx.Tickets.Find(store.Eq{"case_id": c.ID})
	return slices.ContainsFunc(tickets, a.grant().SeesTicket), err
}

// findCase returns a case that the actor may see.
func findCase(tx *store.Tx, actor Actor, number string) (model.Case, error) {
	c, err := store.One(tx.Cases, store.Eq{"number": number})
	if errors.Is(err, store.ErrNotFound) {
		return c, fail(NotFound, texts.CaseUnknown, number)
	}
	if err != nil {
		return c, err
	}
	if visible, err := actor.seesCase(tx, c); err != nil || visible {
		return c, err
	}
	return model.Case{}, fail(NotFound, texts.CaseUnknown, number)
}

// findWholeCase is for what concerns all teams, such as cancelling. A token for
// some of the tickets cannot do that.
func findWholeCase(tx *store.Tx, actor Actor, number string) (model.Case, error) {
	if actor.limits().LimitsTickets() {
		return model.Case{}, fail(NotFound, texts.CaseUnknown, number)
	}
	return findCase(tx, actor, number)
}

// mayStart refuses a type of case that the token is not made for.
func (a Actor) mayStart(caseType model.CaseType) error {
	if limit := a.limits().CaseType; limit != "" && limit != caseType {
		return fail(NotFound, texts.TokenOtherCases, limit.Label())
	}
	return nil
}

// offer leaves only the departments of the token to choose from. The fields of
// T_Stamm are the only ones with a department.
func (a Actor) offer(tx *store.Tx, fields []Field) error {
	allowed := a.limits().Departments
	for i := range fields {
		if len(allowed) == 0 || fields[i].Name != "department" {
			continue
		}
		departments, err := tx.Departments.Find(nil)
		if err != nil {
			return err
		}
		fields[i].Options = slices.DeleteFunc(slices.Clone(fields[i].Options), func(option Option) bool {
			return !slices.ContainsFunc(departments, func(d model.Department) bool { return d.Name == option.Value && slices.Contains(allowed, d.ID) })
		})
	}
	return nil
}

// caseConflict names the existing case only if the actor may see it.
func caseConflict(tx *store.Tx, actor Actor, c model.Case, text texts.Text, employee model.Employee) error {
	visible, err := actor.seesCase(tx, c)
	if err != nil {
		return err
	}
	if !visible {
		return fail(Conflict, texts.PersonHasCase)
	}
	return &Error{Code: Conflict, CaseNumber: c.Number, Message: text.With(c.Number, employee.Name())}
}

// keepOwnParts removes what belongs to tickets that the token may not see. A step
// can have several tickets; its lines stay only if all of them are visible.
func (v *CaseView) keepOwnParts(tickets []model.Ticket, actor Actor) {
	visible := map[string]bool{}
	for _, ticket := range tickets {
		earlier, known := visible[ticket.Element]
		visible[ticket.Element] = (earlier || !known) && actor.grant().SeesTicket(ticket)
	}
	v.Steps = slices.DeleteFunc(v.Steps, func(step process.Step) bool { return !visible[step.ID] })
	v.History = slices.DeleteFunc(v.History, func(entry model.LogEntry) bool { return !visible[entry.Element] })
	v.Timers, v.Audit, v.Comments, v.Pictures = nil, nil, nil, nil
}

// seesPerson reports whether the person belongs to a department of the token.
func (a Actor) seesPerson(e model.Employee) bool {
	return len(a.limits().Departments) == 0 || slices.Contains(a.limits().Departments, e.DepartmentID)
}

func (a Actor) seesComment(tx *store.Tx, comment model.Comment) (bool, error) {
	if comment.TicketID != 0 {
		ticket, err := tx.Tickets.Get(comment.TicketID)
		if err != nil {
			return false, err
		}
		return a.seesTicket(tx, ticket)
	}
	if a.limits().LimitsTickets() {
		return false, nil
	}
	c, err := tx.Cases.Get(comment.CaseID)
	if err != nil {
		return false, err
	}
	return a.seesCase(tx, c)
}
