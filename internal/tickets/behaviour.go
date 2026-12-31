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
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

func (w *work) today() model.Date { return calendar.Today(w.Now) }

// OpenTicket implements process.Behaviour.
func (w *work) OpenTicket(_ *process.Run, token model.Token, element process.Element) error {
	_, err := w.openTicket(token, element, tasks(w.lang)[element.ID].role, nil)
	return err
}

func (w *work) openTicket(token model.Token, element process.Element, role model.Role, data map[string]string) (model.Ticket, error) {
	w.Case.TicketCount++
	ticket := model.Ticket{Number: fmt.Sprintf("%s-%02d", w.Case.Number, w.Case.TicketCount), CaseID: w.Case.ID,
		TokenID: token.ID, Element: element.ID, Title: element.Title().String(), Role: role, Status: model.TicketOpen,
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
	return ticket, w.Log(element.ID, texts.LogTicketCreated, ticket.Number, role.Label(), element.Title())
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
		return true, w.Log(element.ID, texts.LogNumbers, w.employee.PersonnelNo, w.Case.Number)
	case "T_Dossier":
		supervisor, err := w.Tx.Users.Get(w.employee.SupervisorID)
		if err != nil {
			return false, err
		}
		return true, w.Log(element.ID, texts.LogDossier, supervisor.Name)
	case "T_Mahnen":
		return true, w.remind()
	case "T_Lager":
		return true, w.reserveFromStock()
	case "T_Bestellen":
		missing, err := w.missingDevices()
		if err != nil {
			return false, err
		}
		return true, w.Log(element.ID, texts.LogOrder, w.Case.Number, joinKinds(missing, texts.Current()))
	case "T_IBAN":
		return true, w.Log(element.ID, texts.LogNoMessage)
	case "T_Test":
		return true, w.checkIBAN(element.ID)
	case "T_Status":
		return true, w.sendStatus()
	case "T2_Verteilen":
		return true, w.Log(element.ID, texts.LogTasksAssigned)
	case "T2_Audit":
		return true, w.completeAudit()
	}
	return false, fmt.Errorf("step %s is not implemented", element.ID)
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
		return "", fmt.Errorf("decision %s is not implemented", gateway.ID)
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
	return time.Time{}, fmt.Errorf("timer %s is not implemented", event.ID)
}

// Arrived implements process.Behaviour.
func (w *work) Arrived(_ *process.Run, token model.Token, event process.Element) (bool, error) {
	if event.ID == "I_IBAN" && w.employee.IBAN != "" && !w.employee.IBANInvalid {
		return true, w.Log(event.ID, texts.LogIBANPresent)
	}
	_, err := w.openTicket(token, event, tasks(w.lang)[event.ID].role, nil)
	return false, err
}

// Finish implements process.Behaviour.
func (w *work) Finish(*process.Run) error {
	w.Case.Status, w.Case.ClosedAt = model.CaseDone, w.Now
	w.employee.Active = w.Case.Type == model.Onboarding
	return w.Log("", texts.LogCaseDone)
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
	var copies []model.User
	for _, user := range users {
		if user.Has(model.RoleHR) {
			copies = append(copies, user)
		}
	}
	if err := w.message(settings.ReminderText, texts.ReminderSubject.With(w.employee.Name()), []model.User{supervisor}, copies); err != nil {
		return err
	}
	return w.Log("T_Mahnen", texts.LogReminder, supervisor.Name)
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
	var people []model.User
	var names []string
	for _, user := range users {
		if involved[user.ID] {
			people, names = append(people, user), append(names, user.Name)
		}
	}
	if err := w.message(settings.StatusText, texts.StatusSubject.With(w.employee.Name(), w.employee.EntryDate), people, nil); err != nil {
		return err
	}
	return w.Log("T_Status", texts.LogStatus, orNone(names, texts.Current()))
}

// message puts a notification into the outbox, once per language of the people
// who receive it. The worker sends it later.
func (w *work) message(template string, subject texts.Phrase, to, cc []model.User) error {
	supervisor, err := w.Tx.Users.Get(w.employee.SupervisorID)
	if err != nil {
		return err
	}
	status := model.MessageStored
	if w.values.Bool(settings.SMTPEnabled) {
		status = model.MessageQueued
	}
	sent := false
	for _, l := range texts.Languages() {
		receivers, copies := addresses(to, l), addresses(cc, l)
		if len(receivers) == 0 {
			receivers, copies = copies, nil
		}
		if len(receivers) == 0 {
			continue
		}
		if err := w.queue(template, subject, supervisor.Name, l, receivers, copies, status); err != nil {
			return err
		}
		sent = true
	}
	if sent {
		return nil
	}
	// Nobody has an address: the outbox shows that somebody must be told in person.
	return w.queue(template, subject, supervisor.Name, texts.Current(), nil, nil, status)
}

func (w *work) queue(template string, subject texts.Phrase, supervisor string, l texts.Language, to, cc []string, status model.MessageStatus) error {
	body := strings.NewReplacer("{name}", w.employee.Name(), "{start}", w.employee.EntryDate.In(l),
		"{case}", w.Case.Number, "{supervisor}", supervisor).Replace(w.values.Template(template, l))
	return w.Tx.Messages.Insert(&model.Message{CaseID: w.Case.ID, To: to, Cc: cc, Subject: subject.In(l), Body: body,
		Status: status, CreatedAt: w.Now})
}

// addresses returns the email addresses of the people who read this language.
func addresses(people []model.User, l texts.Language) (list []string) {
	for _, person := range people {
		if texts.Choose(person.Language, "") == l && person.Email != "" && !slices.Contains(list, person.Email) {
			list = append(list, person.Email)
		}
	}
	return list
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
		record.Tickets = append(record.Tickets, model.AuditTicket{Number: ticket.Number, Title: titleOf(*w.Case, ticket).In(texts.Current()),
			Role: ticket.Role.Label().String(), CompletedBy: ticket.CompletedBy, CompletedAt: ticket.CompletedAt})
	}
	record.CompletedAt = w.Now
	if err := w.Tx.Audits.Update(record); err != nil {
		return err
	}
	return w.Log("T2_Audit", texts.LogAudit)
}
