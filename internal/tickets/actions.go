package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// shownDetails is the key under which a closed ticket keeps its details.
const shownDetails = "_details"

// onTicket runs fn on a ticket that the actor may change and that is still open.
func (s *Service) onTicket(ctx context.Context, actor Actor, number string, fn func(*work, model.Ticket) error) error {
	var caseID int64
	err := s.Store.View(ctx, func(tx *store.Tx) error {
		ticket, err := ownTicket(tx, actor, number)
		if err == nil && ticket.Status.Closed() {
			return fail(Conflict, texts.TicketClosed, number)
		}
		caseID = ticket.CaseID
		return err
	})
	if err != nil {
		return err
	}
	return s.change(ctx, caseID, actor, func(w *work) error {
		// Read again: somebody else may have been faster before the lock.
		ticket, err := ownTicket(w.Tx, actor, number)
		if err != nil {
			return err
		}
		if ticket.Status.Closed() {
			return fail(Conflict, texts.TicketClosed, number)
		}
		return fn(w, ticket)
	})
}

// findTicket returns a ticket that the actor may see.
func findTicket(tx *store.Tx, actor Actor, number string) (model.Ticket, error) {
	ticket, err := store.One(tx.Tickets, store.Eq{"number": number})
	if errors.Is(err, store.ErrNotFound) {
		return ticket, fail(NotFound, texts.TicketUnknown, number)
	}
	if err != nil {
		return ticket, err
	}
	if visible, err := actor.seesTicket(tx, ticket); err != nil || visible {
		return ticket, err
	}
	return model.Ticket{}, fail(NotFound, texts.TicketUnknown, number)
}

// ownTicket returns a ticket that the actor may change.
func ownTicket(tx *store.Tx, actor Actor, number string) (model.Ticket, error) {
	ticket, err := findTicket(tx, actor, number)
	if err == nil && !actor.owns(ticket) {
		return ticket, fail(Forbidden, texts.TicketOtherTeam, number)
	}
	return ticket, err
}

// Complete finishes a ticket with its input and lets the case continue. For a
// failed automatic step it starts another attempt.
func (s *Service) Complete(ctx context.Context, actor Actor, number string, input map[string]string) error {
	return s.onTicket(ctx, actor, number, func(w *work, ticket model.Ticket) error {
		if ticket.Status == model.TicketFailed {
			if !actor.may(model.RetrySteps) { // a token can complete tickets without this right
				return fail(Forbidden, texts.TokenPermission, model.RetrySteps)
			}
			return w.retry(ticket)
		}
		if _, manual := tasks(w.lang)[ticket.Element]; !manual {
			return fail(Conflict, texts.StepRunning)
		}
		return w.complete(ticket, input, actor)
	})
}

func (w *work) complete(ticket model.Ticket, input map[string]string, actor Actor) error {
	task := tasks(w.lang)[ticket.Element]
	fields, err := task.fields(w)
	if err != nil {
		return err
	}
	if err := actor.offer(w.Tx, fields); err != nil {
		return err
	}
	values, problems := check(fields, input)
	if len(problems) > 0 {
		return problems[0].err()
	}
	// Keep what was shown: devices and profiles can change afterwards.
	shown := ""
	if task.details != nil {
		// What is kept is evidence, so it has the language of the installation.
		own := w.lang
		w.lang = texts.Current()
		details, err := task.details(w)
		w.lang = own
		if err != nil {
			return err
		}
		content, err := json.Marshal(details)
		if err != nil {
			return err
		}
		shown = string(content)
	}
	if task.apply != nil {
		if err := task.apply(w, values); err != nil {
			return err
		}
	}
	ticket.Status, ticket.Data = model.TicketDone, withoutIBAN(values)
	if shown != "" {
		ticket.Data[shownDetails] = shown
	}
	ticket.CompletedAt, ticket.CompletedBy = w.Now, w.Actor
	if actor.user != nil {
		ticket.AssigneeID = actor.user.ID
	}
	if err := w.Tx.Tickets.Update(ticket); err != nil {
		return err
	}
	if err := w.Log(ticket.Element, texts.LogTicketDone, ticket.Number, titleOf(*w.Case, ticket)); err != nil {
		return err
	}
	return w.engine().Continue(&w.Run, ticket.TokenID)
}

// Take assigns a ticket from the team inbox to the actor.
func (s *Service) Take(ctx context.Context, actor Actor, number string) error {
	return s.onTicket(ctx, actor, number, func(w *work, ticket model.Ticket) error {
		if actor.user == nil {
			return errNobody()
		}
		if ticket.Status != model.TicketOpen || ticket.Personal {
			return fail(Conflict, texts.TicketNotTakeable, number)
		}
		ticket.Status, ticket.AssigneeID = model.TicketInProgress, actor.user.ID
		return errors.Join(w.Tx.Tickets.Update(ticket), w.Log(ticket.Element, texts.LogTicketTaken, number))
	})
}

// errNobody is for a service token: it stands for no person.
func errNobody() error { return fail(Forbidden, texts.ServiceTokenNobody) }

// Assign gives a ticket to a member of the team that is responsible for it.
func (s *Service) Assign(ctx context.Context, actor Actor, number, username string) error {
	return s.onTicket(ctx, actor, number, func(w *work, ticket model.Ticket) error {
		if ticket.Personal || ticket.Status != model.TicketOpen && ticket.Status != model.TicketInProgress {
			return fail(Conflict, texts.TicketNotTakeable, number)
		}
		users, err := w.Tx.Users.Find(store.Eq{"username": strings.ToLower(strings.TrimSpace(username))})
		if err != nil {
			return err
		}
		for _, user := range users {
			if user.MayEnter() && user.Has(ticket.Role) {
				ticket.Status, ticket.AssigneeID = model.TicketInProgress, user.ID
				return errors.Join(w.Tx.Tickets.Update(ticket), w.Log(ticket.Element, texts.LogTicketAssigned, number, user.Name))
			}
		}
		return invalidField("username", texts.NotInTeam, username)
	})
}

// Retry starts another attempt of a failed automatic step.
func (s *Service) Retry(ctx context.Context, actor Actor, number string) error {
	return s.onTicket(ctx, actor, number, func(w *work, ticket model.Ticket) error {
		if ticket.Status != model.TicketFailed {
			return fail(Conflict, texts.NothingFailed, number)
		}
		return w.retry(ticket)
	})
}

// Release puts a ticket back into the team inbox.
func (s *Service) Release(ctx context.Context, actor Actor, number string) error {
	return s.onTicket(ctx, actor, number, func(w *work, ticket model.Ticket) error {
		if ticket.Status != model.TicketInProgress || ticket.Personal || ticket.AssigneeID == 0 {
			return fail(Conflict, texts.TicketUnassigned, number)
		}
		if ticket.AssigneeID != actor.userID() && !actor.has(model.RoleAdmin) {
			return fail(Forbidden, texts.OnlyAssignee)
		}
		ticket.Status, ticket.AssigneeID = model.TicketOpen, 0
		return errors.Join(w.Tx.Tickets.Update(ticket), w.Log(ticket.Element, texts.LogTicketReleased, number))
	})
}

// RevealPassword returns the initial password exactly once and deletes it.
func (s *Service) RevealPassword(ctx context.Context, user model.User, number string) (password string, err error) {
	err = s.onTicket(ctx, As(user), number, func(w *work, ticket model.Ticket) error {
		if ticket.Element != "T_Personal" || w.employee.InitialPassword == "" {
			return fail(Conflict, texts.PasswordAlreadyShown)
		}
		var err error
		if password, err = s.Secrets.Decrypt(w.employee.InitialPassword); err != nil {
			return err
		}
		w.employee.InitialPassword = ""
		return w.Log(ticket.Element, texts.LogPasswordShown)
	})
	return password, err
}

// FireTimer lets a waiting timer fire now. It exists for the presentation.
func (s *Service) FireTimer(ctx context.Context, actor Actor, caseNumber string, timerID int64) error {
	return s.onCase(ctx, actor, model.FireTimers, caseNumber, func(w *work) error {
		timer, err := w.Tx.Timers.Get(timerID)
		if err != nil || timer.CaseID != w.Case.ID || timer.Status != model.TimerWaiting {
			return fail(Conflict, texts.TimerNotWaiting)
		}
		element, _ := process.For(w.Case.Type).Element(timer.Element)
		if err := w.Log(timer.Element, texts.LogTimerEarly, element.Title()); err != nil {
			return err
		}
		return w.engine().Fire(&w.Run, timerID)
	})
}

// onCase runs fn on a running case if the actor has the permission for it.
func (s *Service) onCase(ctx context.Context, actor Actor, needs model.Permission, caseNumber string, fn func(*work) error) error {
	if !actor.may(needs) {
		return fail(Forbidden, texts.OnlyAdministrators)
	}
	var caseID int64
	err := s.Store.View(ctx, func(tx *store.Tx) error {
		c, err := findWholeCase(tx, actor, caseNumber)
		caseID = c.ID
		return err
	})
	if err != nil {
		return err
	}
	return s.change(ctx, caseID, actor, fn)
}

// Cancel stops a case that was started by mistake. It changes nothing in
// Active Directory, but writes what has to be cleaned up into the history.
func (s *Service) Cancel(ctx context.Context, actor Actor, caseNumber, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return invalidField("reason", texts.CancelReasonMissing)
	}
	return s.onCase(ctx, actor, model.CancelCases, caseNumber, func(w *work) error {
		jobs, err := w.Tx.Jobs.Find(store.Eq{"case_id": w.Case.ID})
		if err != nil {
			return err
		}
		for _, job := range jobs {
			switch job.Status {
			case model.JobRunning:
				return fail(Conflict, texts.CancelStepRunning)
			case model.JobPending, model.JobFailed:
				job.Status = model.JobCancelled
				if err := w.Tx.Jobs.Update(job); err != nil {
					return err
				}
			}
		}
		cleanup, err := w.cleanup()
		if err != nil {
			return err
		}
		if err := w.closeEverything(); err != nil {
			return err
		}
		w.Case.Status, w.Case.ClosedAt, w.Case.CancelReason = model.CaseCancelled, w.Now, reason
		w.employee.InitialPassword = ""
		if err := w.Log("", texts.LogCaseCancelled, reason); err != nil {
			return err
		}
		for _, item := range cleanup {
			if err := w.Log("", texts.LogCleanUp, item); err != nil {
				return err
			}
		}
		return nil
	})
}

func (w *work) closeEverything() error {
	tickets, err := w.Tx.Tickets.Find(store.Eq{"case_id": w.Case.ID})
	if err != nil {
		return err
	}
	for _, ticket := range tickets {
		if ticket.Status.Closed() {
			continue
		}
		ticket.Status = model.TicketCancelled
		if err := w.Tx.Tickets.Update(ticket); err != nil {
			return err
		}
	}
	timers, err := w.Tx.Timers.Find(store.Eq{"case_id": w.Case.ID, "status": model.TimerWaiting})
	if err != nil {
		return err
	}
	for _, timer := range timers {
		timer.Status = model.TimerCancelled
		if err := w.Tx.Timers.Update(timer); err != nil {
			return err
		}
	}
	tokens, err := w.Tx.Tokens.Find(store.Eq{"case_id": w.Case.ID, "active": true})
	if err != nil {
		return err
	}
	for _, token := range tokens {
		token.Active, token.EndedAt = false, w.Now
		if err := w.Tx.Tokens.Update(token); err != nil {
			return err
		}
	}
	return w.moveDevices(model.DeviceReserved, model.DeviceInStock)
}

// cleanup lists what cancelling does not undo.
func (w *work) cleanup() (items []texts.Phrase, err error) {
	if w.Case.Type == model.Offboarding {
		record, err := w.audit()
		if err == nil && !record.DisabledAt.IsZero() {
			items = append(items, texts.CleanAccountDisabled.With(record.Login, orNone(record.RemovedGroups, texts.Current())))
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		return items, nil
	}
	if w.employee.ObjectGUID != "" {
		items = append(items, texts.CleanAccount.With(w.employee.Login))
	}
	done, err := w.Tx.Tickets.Find(store.Eq{"case_id": w.Case.ID, "status": model.TicketDone})
	if err != nil {
		return nil, err
	}
	for _, ticket := range done {
		switch ticket.Element {
		case "T_Badge":
			items = append(items, texts.CleanBadge)
		case "T_Kaffee":
			items = append(items, texts.CleanWorkplace.With(w.employee.Workplace))
		case "T_Konten":
			items = append(items, texts.CleanERP)
		case "T_Personal":
			items = append(items, texts.CleanDevices)
		}
	}
	return items, nil
}
