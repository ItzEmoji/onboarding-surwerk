package tickets

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

func (w *work) today() model.Date { return calendar.Today(w.Now) }

// OpenTicket implements process.Behaviour.
func (w *work) OpenTicket(_ *process.Run, token model.Token, element process.Element) error {
	_, err := w.openTicket(token, element, tasks[element.ID].role, nil)
	return err
}

func (w *work) openTicket(token model.Token, element process.Element, role model.Role, data map[string]string) (model.Ticket, error) {
	w.Case.TicketCount++
	ticket := model.Ticket{Number: fmt.Sprintf("%s-%02d", w.Case.Number, w.Case.TicketCount), CaseID: w.Case.ID,
		TokenID: token.ID, Element: element.ID, Title: element.Title(), Role: role, Status: model.TicketOpen,
		Data: data, DueAt: w.dueAt(element.ID), CreatedAt: w.Now}
	switch role {
	case model.RoleSupervisor:
		ticket.Personal, ticket.AssigneeID = true, w.employee.SupervisorID
	case model.RoleIntroducer:
		ticket.Personal, ticket.AssigneeID = true, w.employee.IntroducerID
	}
	if err := w.Tx.Tickets.Insert(&ticket); err != nil {
		return ticket, err
	}
	return ticket, w.Log(element.ID, "Ticket %s für %s erstellt: %s", ticket.Number, role.Label(), ticket.Title)
}

// dueAt is the end of the working day at which a ticket should be done.
func (w *work) dueAt(element string) time.Time {
	reference := w.employee.EntryDate
	if w.Case.Type == model.Offboarding {
		reference = w.Case.LastWorkDay
	}
	if _, defined := settings.Find(settings.DueKey(element)); !defined || reference == "" {
		return time.Time{}
	}
	day := w.calendar.AddWorkdays(reference, w.values.Int(settings.DueKey(element)))
	return calendar.Clock{Hour: 17}.On(day)
}

// Automatic implements process.Behaviour.
func (w *work) Automatic(_ *process.Run, token model.Token, element process.Element) (bool, error) {
	switch element.ID {
	case "T_AD", "T_Rechte", "T2_Sperren":
		// These steps talk to Active Directory. The worker runs them after this
		// transaction, so that no lock is held during a network call.
		return false, w.Tx.Jobs.Insert(&model.Job{CaseID: w.Case.ID, TokenID: token.ID, Element: element.ID,
			Status: model.JobPending, CreatedAt: w.Now})
	case "T_Nr":
		number, err := w.Tx.Next("personnel")
		if err != nil {
			return false, err
		}
		w.employee.PersonnelNo = fmt.Sprint(10000 + number)
		return true, w.Log(element.ID, "Personalnummer %s und Ablaufnummer %s vergeben", w.employee.PersonnelNo, w.Case.Number)
	case "T_Dossier":
		supervisor, err := w.Tx.Users.Get(w.employee.SupervisorID)
		if err != nil {
			return false, err
		}
		return true, w.Log(element.ID, "Eintrittsdossier angelegt. Zuständig: %s (Vorgesetzte/r), IT, Hausdienst, Finanzen", supervisor.Name)
	case "T_Mahnen":
		return true, w.remind()
	case "T_Lager":
		return true, w.reserveFromStock()
	case "T_Bestellen":
		missing, err := w.missingDevices()
		if err != nil {
			return false, err
		}
		return true, w.Log(element.ID, "Bestellung B-%s an den Lieferanten: %s. Als versendet vermerkt.", w.Case.Number, joinKinds(missing))
	case "T_IBAN":
		return true, w.Log(element.ID, "Schritt erledigt. Es wird keine Nachricht an die neue Person gesendet.")
	case "T_Test":
		return true, w.checkIBAN(element.ID)
	case "T_Status":
		return true, w.sendStatus()
	case "T2_Verteilen":
		return true, w.Log(element.ID, "Austrittsaufgaben zugewiesen an Finanzen, Hausdienst und IT")
	case "T2_Audit":
		return true, w.completeAudit()
	}
	return false, fmt.Errorf("Schritt %s ist nicht umgesetzt", element.ID)
}

// Decide implements process.Behaviour.
func (w *work) Decide(_ *process.Run, gateway process.Element) (string, error) {
	yes := false
	switch gateway.ID {
	case "G_Entw":
		department, err := w.Tx.Departments.Get(w.employee.DepartmentID)
		if err != nil {
			return "", err
		}
		yes = department.IsDevelopment
	case "G_Lager":
		missing, err := w.missingDevices()
		if err != nil {
			return "", err
		}
		yes = len(missing) == 0
	case "G_Test":
		yes = !w.employee.IBANInvalid
	default:
		return "", fmt.Errorf("Entscheidung %s ist nicht umgesetzt", gateway.ID)
	}
	if yes {
		return process.Yes, nil
	}
	return process.No, nil
}

// DueAt implements process.Behaviour.
func (w *work) DueAt(_ *process.Run, event process.Element) (time.Time, error) {
	midnight := calendar.Clock{}
	switch event.ID {
	case "B_Frist":
		return midnight.On(w.calendar.AddWorkdays(w.employee.EntryDate, -w.values.Int(settings.ReminderDays))), nil
	case "I_Fenster":
		return w.calendar.NextWindow(w.Now, w.values.Clock(settings.BadgeFrom), w.values.Clock(settings.BadgeTo)), nil
	case "I_Tag1":
		return midnight.On(w.employee.EntryDate), nil
	case "I2_HD":
		return w.values.Clock(settings.FacilityTime).On(w.Case.LastWorkDay), nil
	case "I2_IT":
		return w.values.Clock(settings.ITTime).On(w.Case.LastWorkDay), nil
	}
	return time.Time{}, fmt.Errorf("Zeitereignis %s ist nicht umgesetzt", event.ID)
}

// Arrived implements process.Behaviour.
func (w *work) Arrived(_ *process.Run, token model.Token, event process.Element) (bool, error) {
	if event.ID == "I_IBAN" && w.employee.IBAN != "" && !w.employee.IBANInvalid {
		return true, w.Log(event.ID, "IBAN ist vorhanden")
	}
	_, err := w.openTicket(token, event, tasks[event.ID].role, nil)
	return false, err
}

// Finish implements process.Behaviour.
func (w *work) Finish(*process.Run) error {
	w.Case.Status, w.Case.ClosedAt = model.CaseDone, w.Now
	w.employee.Active = w.Case.Type == model.Onboarding
	return w.Log("", "Vorgang abgeschlossen")
}

// Notifications

func (w *work) remind() error {
	supervisor, err := w.Tx.Users.Get(w.employee.SupervisorID)
	if err != nil {
		return err
	}
	users, err := w.Tx.Users.Find(store.Eq{"active": true})
	if err != nil {
		return err
	}
	var copies []string
	for _, user := range users {
		if user.Has(model.RoleHR) {
			copies = addAddress(copies, user)
		}
	}
	if err := w.message(settings.ReminderText, "Erinnerung: Rollenprofil für "+w.employee.Name(), addAddress(nil, supervisor), copies); err != nil {
		return err
	}
	return w.Log("T_Mahnen", "Erinnerung an %s, HR in Kopie", supervisor.Name)
}

// sendStatus informs the supervisor, the introduction person and everybody who
// worked on a ticket of the case.
func (w *work) sendStatus() error {
	involved := map[int64]bool{w.employee.SupervisorID: true, w.employee.IntroducerID: true}
	tickets, err := w.Tx.Tickets.Find(store.Eq{"case_id": w.Case.ID})
	if err != nil {
		return err
	}
	for _, ticket := range tickets {
		involved[ticket.AssigneeID] = true
	}
	users, err := w.Tx.Users.Find(store.Eq{"active": true})
	if err != nil {
		return err
	}
	var addresses, names []string
	for _, user := range users {
		if involved[user.ID] {
			addresses, names = addAddress(addresses, user), append(names, user.Name)
		}
	}
	if err := w.message(settings.StatusText, "Status: "+w.employee.Name()+" startet am "+w.employee.EntryDate.Swiss(), addresses, nil); err != nil {
		return err
	}
	return w.Log("T_Status", "Status an die internen Beteiligten: %s", orNone(names))
}

func addAddress(list []string, user model.User) []string {
	if user.Email == "" || slices.Contains(list, user.Email) {
		return list
	}
	return append(list, user.Email)
}

// message puts a notification into the outbox. The worker sends it later.
func (w *work) message(template, subject string, to, cc []string) error {
	supervisor, err := w.Tx.Users.Get(w.employee.SupervisorID)
	if err != nil {
		return err
	}
	body := strings.NewReplacer("{name}", w.employee.Name(), "{eintritt}", w.employee.EntryDate.Swiss(),
		"{vorgang}", w.Case.Number, "{vorgesetzte}", supervisor.Name).Replace(w.values[template])
	status := model.MessageStored
	if w.values.Bool(settings.SMTPEnabled) {
		status = model.MessageQueued
	}
	return w.Tx.Messages.Insert(&model.Message{CaseID: w.Case.ID, To: to, Cc: cc, Subject: subject, Body: body,
		Status: status, CreatedAt: w.Now})
}

// Audit record

func (w *work) audit() (model.AuditRecord, error) {
	return store.One(w.Tx.Audits, store.Eq{"case_id": w.Case.ID})
}

func (w *work) completeAudit() error {
	record, err := w.audit()
	if err != nil {
		return err
	}
	tickets, err := w.Tx.Tickets.Find(store.Eq{"case_id": w.Case.ID})
	if err != nil {
		return err
	}
	for _, ticket := range tickets {
		record.Tickets = append(record.Tickets, model.AuditTicket{Number: ticket.Number, Title: ticket.Title,
			Role: ticket.Role.Label(), CompletedBy: ticket.CompletedBy, CompletedAt: ticket.CompletedAt})
	}
	record.CompletedAt = w.Now
	if err := w.Tx.Audits.Update(record); err != nil {
		return err
	}
	return w.Log("T2_Audit", "Audit-Nachweis erstellt")
}
