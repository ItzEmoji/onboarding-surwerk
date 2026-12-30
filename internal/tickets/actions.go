package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

// shownDetails is the key under which a closed ticket keeps its details.
const shownDetails = "_details"

// onTicket runs fn on a ticket that the actor may change and that is still open.
func (s *Service) onTicket(ctx context.Context, actor Actor, number string, fn func(*work, model.Ticket) error) error {
	var caseID int64
	err := s.Store.View(ctx, func(tx *store.Tx) error {
		ticket, err := ownTicket(tx, actor, number)
		if err == nil && ticket.Status.Closed() {
			return fail(Conflict, "Das Ticket %s ist bereits abgeschlossen", number)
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
			return fail(Conflict, "Das Ticket %s ist bereits abgeschlossen", number)
		}
		return fn(w, ticket)
	})
}

func findTicket(tx *store.Tx, number string) (model.Ticket, error) {
	ticket, err := store.One(tx.Tickets, store.Eq{"number": number})
	if errors.Is(err, store.ErrNotFound) {
		return ticket, fail(NotFound, "Das Ticket %s gibt es nicht", number)
	}
	return ticket, err
}

// ownTicket returns a ticket that the actor may change.
func ownTicket(tx *store.Tx, actor Actor, number string) (model.Ticket, error) {
	ticket, err := findTicket(tx, number)
	if err == nil && !actor.owns(ticket) {
		return ticket, fail(Forbidden, "Das Ticket %s gehört zu einem anderen Team", number)
	}
	return ticket, err
}

// Complete finishes a ticket with its input and lets the case continue. For a
// failed automatic step it starts another attempt.
func (s *Service) Complete(ctx context.Context, actor Actor, number string, input map[string]string) error {
	return s.onTicket(ctx, actor, number, func(w *work, ticket model.Ticket) error {
		if ticket.Status == model.TicketFailed {
			return w.retry(ticket)
		}
		if _, manual := tasks[ticket.Element]; !manual {
			return fail(Conflict, "Der Schritt wird gerade automatisch ausgeführt")
		}
		return w.complete(ticket, input, actor)
	})
}

func (w *work) complete(ticket model.Ticket, input map[string]string, actor Actor) error {
	task := tasks[ticket.Element]
	fields, err := task.fields(w)
	if err != nil {
		return err
	}
	values, problems := check(fields, input)
	if len(problems) > 0 {
		return problems[0].err()
	}
	// Keep what was shown: devices and profiles can change afterwards.
	shown := ""
	if task.details != nil {
		details, err := task.details(w)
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
	if err := w.Log(ticket.Element, "Ticket %s erledigt: %s", ticket.Number, ticket.Title); err != nil {
		return err
	}
	return w.engine().Continue(&w.Run, ticket.TokenID)
}

// Take assigns a ticket from the team inbox to the user.
func (s *Service) Take(ctx context.Context, user model.User, number string) error {
	return s.onTicket(ctx, As(user), number, func(w *work, ticket model.Ticket) error {
		if ticket.Status != model.TicketOpen || ticket.Personal {
			return fail(Conflict, "Das Ticket %s kann nicht übernommen werden", number)
		}
		ticket.Status, ticket.AssigneeID = model.TicketInProgress, user.ID
		return errors.Join(w.Tx.Tickets.Update(ticket), w.Log(ticket.Element, "Ticket %s übernommen", number))
	})
}

// Release puts a ticket back into the team inbox.
func (s *Service) Release(ctx context.Context, user model.User, number string) error {
	return s.onTicket(ctx, As(user), number, func(w *work, ticket model.Ticket) error {
		if ticket.Status != model.TicketInProgress || ticket.Personal || ticket.AssigneeID == 0 {
			return fail(Conflict, "Das Ticket %s ist niemandem zugeteilt", number)
		}
		if ticket.AssigneeID != user.ID && !user.Has(model.RoleAdmin) {
			return fail(Forbidden, "Nur die zugeteilte Person kann das Ticket freigeben")
		}
		ticket.Status, ticket.AssigneeID = model.TicketOpen, 0
		return errors.Join(w.Tx.Tickets.Update(ticket), w.Log(ticket.Element, "Ticket %s wieder freigegeben", number))
	})
}

// Comment adds a remark. It is also possible on a closed ticket.
func (s *Service) Comment(ctx context.Context, actor Actor, number, text string) error {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > 2000 {
		return invalidField("text", "Bitte einen Kommentar mit höchstens 2000 Zeichen eingeben")
	}
	return s.Store.Update(ctx, func(tx *store.Tx) error {
		ticket, err := ownTicket(tx, actor, number)
		if err != nil {
			return err
		}
		return tx.Comments.Insert(&model.Comment{TicketID: ticket.ID, Author: actor.name, Text: text, CreatedAt: s.Now()})
	})
}

// RevealPassword returns the initial password exactly once and deletes it.
func (s *Service) RevealPassword(ctx context.Context, user model.User, number string) (password string, err error) {
	err = s.onTicket(ctx, As(user), number, func(w *work, ticket model.Ticket) error {
		if ticket.Element != "T_Personal" || w.employee.InitialPassword == "" {
			return fail(Conflict, "Das Initialpasswort wurde bereits angezeigt. Setzen Sie bei Bedarf im Active Directory ein neues.")
		}
		var err error
		if password, err = s.Secrets.Decrypt(w.employee.InitialPassword); err != nil {
			return err
		}
		w.employee.InitialPassword = ""
		return w.Log(ticket.Element, "Initialpasswort einmalig angezeigt")
	})
	return password, err
}

// FireTimer lets a waiting timer fire now. It exists for the presentation.
func (s *Service) FireTimer(ctx context.Context, user model.User, caseNumber string, timerID int64) error {
	return s.asAdmin(ctx, user, caseNumber, func(w *work) error {
		timer, err := w.Tx.Timers.Get(timerID)
		if err != nil || timer.CaseID != w.Case.ID || timer.Status != model.TimerWaiting {
			return fail(Conflict, "Dieses Zeitereignis wartet nicht mehr")
		}
		element, _ := process.For(w.Case.Type).Element(timer.Element)
		if err := w.Log(timer.Element, "Zeitereignis «%s» vorzeitig ausgelöst (Demo-Funktion)", element.Title()); err != nil {
			return err
		}
		return w.engine().Fire(&w.Run, timerID)
	})
}

func (s *Service) asAdmin(ctx context.Context, user model.User, caseNumber string, fn func(*work) error) error {
	if !user.Has(model.RoleAdmin) {
		return fail(Forbidden, "Diese Funktion ist Administratoren vorbehalten")
	}
	var caseID int64
	err := s.Store.View(ctx, func(tx *store.Tx) error {
		c, err := store.One(tx.Cases, store.Eq{"number": caseNumber})
		if errors.Is(err, store.ErrNotFound) {
			return fail(NotFound, "Den Vorgang %s gibt es nicht", caseNumber)
		}
		caseID = c.ID
		return err
	})
	if err != nil {
		return err
	}
	return s.change(ctx, caseID, As(user), fn)
}

// Cancel stops a case that was started by mistake. It changes nothing in
// Active Directory, but writes what has to be cleaned up into the history.
func (s *Service) Cancel(ctx context.Context, user model.User, caseNumber, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return invalidField("reason", "Bitte einen Grund für den Abbruch angeben")
	}
	return s.asAdmin(ctx, user, caseNumber, func(w *work) error {
		jobs, err := w.Tx.Jobs.Find(store.Eq{"case_id": w.Case.ID})
		if err != nil {
			return err
		}
		for _, job := range jobs {
			switch job.Status {
			case model.JobRunning:
				return fail(Conflict, "Ein automatischer Schritt läuft gerade. Bitte in einigen Sekunden erneut versuchen.")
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
		if err := w.Log("", "Vorgang abgebrochen. Grund: %s", reason); err != nil {
			return err
		}
		for _, item := range cleanup {
			if err := w.Log("", "Manuell aufräumen: %s", item); err != nil {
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
func (w *work) cleanup() (items []string, err error) {
	if w.Case.Type == model.Offboarding {
		record, err := w.audit()
		if err == nil && !record.DisabledAt.IsZero() {
			items = append(items, "Das AD-Konto "+record.Login+" ist deaktiviert. Frühere Gruppen: "+orNone(record.RemovedGroups))
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		return items, nil
	}
	if w.employee.ObjectGUID != "" {
		items = append(items, "AD-Konto "+w.employee.Login+" mit allen Gruppen deaktivieren")
	}
	done, err := w.Tx.Tickets.Find(store.Eq{"case_id": w.Case.ID, "status": model.TicketDone})
	if err != nil {
		return nil, err
	}
	for _, ticket := range done {
		switch ticket.Element {
		case "T_Badge":
			items = append(items, "Badge löschen und einziehen")
		case "T_Kaffee":
			items = append(items, "Kaffeeguthaben und Arbeitsplatz "+w.employee.Workplace+" freigeben")
		case "T_Konten":
			items = append(items, "Lohn- und Spesenkonto im ERP schliessen")
		case "T_Personal":
			items = append(items, "Ausgegebene Geräte zurücknehmen und im Inventar anpassen")
		}
	}
	return items, nil
}
