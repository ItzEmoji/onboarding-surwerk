package tickets

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/iban"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

// TicketRow is a ticket in a list.
type TicketRow struct {
	model.Ticket
	CaseNumber string
	Employee   string
	Assignee   string
	Overdue    bool
	IBANFlag   bool // only for roles that may know about it
	Visible    bool // false: the actor may see that it exists, but not open it
}

// TicketView is everything on the page of one ticket.
type TicketView struct {
	TicketRow
	Instruction string
	Employee    model.Employee
	Details     []Detail
	Fields      []Field
	Comments    []model.Comment
	CanComplete bool
	CanRetry    bool
	HasPassword bool
}

// CaseRow is a case in a list.
type CaseRow struct {
	model.Case
	Employee string
	IBANFlag bool
}

// CaseView is everything on the page of one case.
type CaseView struct {
	CaseRow
	Details []Detail
	Tickets []TicketRow
	Steps   []process.Step
	History []model.LogEntry
	Timers  []TimerRow
	Audit   *model.AuditRecord // only after T2_Audit
}

// TimerRow is a waiting timer of a case.
type TimerRow struct {
	model.Timer
	Name string
}

// TicketFilter limits a list of tickets. Empty fields do not limit.
type TicketFilter struct {
	Case   string
	Lane   string
	Status string // a ticket status, "" for open work, "alle" for everything
}

// AllStatuses is the filter value that includes closed tickets.
const AllStatuses = "alle"

// lookup holds the rows that lists need for display.
type lookup struct {
	cases     map[int64]model.Case
	employees map[int64]model.Employee
	users     map[int64]model.User
	now       time.Time
	actor     Actor
}

func (s *Service) newLookup(tx *store.Tx, actor Actor) (*lookup, error) {
	l := &lookup{map[int64]model.Case{}, map[int64]model.Employee{}, map[int64]model.User{}, s.Now(), actor}
	cases, err := tx.Cases.Find(nil)
	if err != nil {
		return nil, err
	}
	for _, c := range cases {
		l.cases[c.ID] = c
	}
	employees, err := tx.Employees.Find(nil)
	if err != nil {
		return nil, err
	}
	for _, e := range employees {
		l.employees[e.ID] = e
	}
	users, err := tx.Users.Find(nil)
	for _, u := range users {
		l.users[u.ID] = u
	}
	return l, err
}

func (l *lookup) flagged(c model.Case) bool {
	return l.actor.seesIBAN() && c.Type == model.Onboarding && c.Status == model.CaseRunning && l.employees[c.EmployeeID].IBANInvalid
}

func (l *lookup) ticket(ticket model.Ticket) TicketRow {
	c := l.cases[ticket.CaseID]
	return TicketRow{Ticket: ticket, CaseNumber: c.Number, Employee: l.employees[c.EmployeeID].Name(),
		Assignee: l.users[ticket.AssigneeID].Name, IBANFlag: l.flagged(c), Visible: l.actor.seesTicket(ticket),
		Overdue: !ticket.Status.Closed() && !ticket.DueAt.IsZero() && ticket.DueAt.Before(l.now)}
}

// Tickets returns the tickets the actor may see, the most urgent first.
func (s *Service) Tickets(ctx context.Context, actor Actor, filter TicketFilter) (rows []TicketRow, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		l, err := s.newLookup(tx, actor)
		if err != nil {
			return err
		}
		tickets, err := tx.Tickets.Find(nil)
		for _, ticket := range tickets {
			row := l.ticket(ticket)
			statusFits := filter.Status == AllStatuses || string(ticket.Status) == filter.Status ||
				filter.Status == "" && !ticket.Status.Closed()
			if row.Visible && statusFits && (filter.Lane == "" || strings.EqualFold(string(ticket.Role), filter.Lane)) &&
				strings.Contains(strings.ToLower(row.CaseNumber), strings.ToLower(strings.TrimSpace(filter.Case))) {
				rows = append(rows, row)
			}
		}
		return err
	})
	slices.SortStableFunc(rows, func(a, b TicketRow) int {
		if a.Status.Closed() != b.Status.Closed() {
			if a.Status.Closed() {
				return 1
			}
			return -1
		}
		if a.DueAt.IsZero() != b.DueAt.IsZero() { // no due date comes last
			return cmp.Compare(b.DueAt.Unix(), a.DueAt.Unix())
		}
		return a.DueAt.Compare(b.DueAt)
	})
	return rows, err
}

// Ticket returns one ticket with its input fields.
func (s *Service) Ticket(ctx context.Context, actor Actor, number string) (view TicketView, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		ticket, err := visibleTicket(tx, actor, number)
		if err != nil {
			return err
		}
		l, err := s.newLookup(tx, actor)
		if err != nil {
			return err
		}
		c := l.cases[ticket.CaseID]
		w, err := s.newWork(tx, &c, actor)
		if err != nil {
			return err
		}
		view = TicketView{TicketRow: l.ticket(ticket), Employee: w.employee}
		if view.Details, err = w.masterDetails(); err != nil {
			return err
		}
		if view.Comments, err = tx.Comments.Find(store.Eq{"ticket_id": ticket.ID}); err != nil {
			return err
		}
		return w.describe(&view, ticket, actor)
	})
	return view, err
}

func (w *work) describe(view *TicketView, ticket model.Ticket, actor Actor) error {
	task, manual := tasks[ticket.Element]
	if !manual {
		view.Instruction = "Dieser automatische Schritt ist fehlgeschlagen. Beheben Sie die Ursache und starten Sie ihn erneut."
		view.CanRetry = ticket.Status == model.TicketFailed
		return nil
	}
	view.Instruction = task.instruction
	view.CanComplete = !ticket.Status.Closed()
	view.HasPassword = ticket.Element == "T_Personal" && view.CanComplete && w.employee.InitialPassword != ""
	fields, err := task.fields(w)
	if err != nil {
		return err
	}
	for i := range fields {
		fields[i].Value = ticket.Data[fields[i].Name]
		if fields[i].Name == "iban" && w.employee.IBAN != "" && !actor.api && actor.seesIBAN() {
			fields[i].Value = w.employee.IBAN
			if ticket.Status.Closed() {
				fields[i].Value = iban.Mask(w.employee.IBAN)
			}
		}
	}
	view.Fields = fields
	if task.details == nil {
		return nil
	}
	var details []Detail
	if ticket.Status == model.TicketDone {
		err = json.Unmarshal([]byte(ticket.Data[shownDetails]), &details)
	} else {
		details, err = task.details(w)
	}
	view.Details = append(view.Details, details...)
	return err
}

// masterDetails are the data from T_Stamm that every ticket shows read-only.
func (w *work) masterDetails() ([]Detail, error) {
	e := w.employee
	details := []Detail{{"Name", e.Name()}}
	add := func(label, value string) {
		if value != "" {
			details = append(details, Detail{label, value})
		}
	}
	add("Personalnummer", e.PersonnelNo)
	add("Eintritt", e.EntryDate.Swiss())
	add("Austritt", w.Case.ExitDate.Swiss())
	add("Letzter Arbeitstag", w.Case.LastWorkDay.Swiss())
	add("Funktion", e.Function)
	if e.DepartmentID != 0 {
		department, err := w.Tx.Departments.Get(e.DepartmentID)
		if err != nil {
			return nil, err
		}
		add("Abteilung", department.Name)
	}
	if e.SupervisorID != 0 {
		supervisor, err := w.Tx.Users.Get(e.SupervisorID)
		if err != nil {
			return nil, err
		}
		add("Vorgesetzte/r", supervisor.Name)
	}
	if e.Workload != 0 {
		add("Pensum", fmt.Sprintf("%d %%", e.Workload))
	}
	if e.LocationID != 0 {
		location, err := w.Tx.Locations.Get(e.LocationID)
		if err != nil {
			return nil, err
		}
		add("Standort", location.Name)
	}
	return details, nil
}

// Cases returns the cases the actor may see, newest first. The text is searched
// in number and name.
func (s *Service) Cases(ctx context.Context, actor Actor, text, caseType, status string) (rows []CaseRow, err error) {
	text = strings.ToLower(strings.TrimSpace(text))
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		l, err := s.newLookup(tx, actor)
		if err != nil {
			return err
		}
		tickets, err := tx.Tickets.Find(nil)
		if err != nil {
			return err
		}
		involved := map[int64]bool{}
		for _, ticket := range tickets {
			if actor.seesTicket(ticket) {
				involved[ticket.CaseID] = true
			}
		}
		for _, c := range l.cases {
			row := CaseRow{c, l.employees[c.EmployeeID].Name(), l.flagged(c)}
			if (actor.seesAllCases() || involved[c.ID]) &&
				(caseType == "" || string(c.Type) == caseType) && (status == "" || string(c.Status) == status) &&
				strings.Contains(strings.ToLower(row.Number+" "+row.Employee), text) {
				rows = append(rows, row)
			}
		}
		return nil
	})
	slices.SortFunc(rows, func(a, b CaseRow) int { return cmp.Compare(b.ID, a.ID) })
	return rows, err
}

// Case returns one case with its tickets, steps and history.
func (s *Service) Case(ctx context.Context, actor Actor, number string) (view CaseView, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		c, err := store.One(tx.Cases, store.Eq{"number": number})
		if errors.Is(err, store.ErrNotFound) {
			return fail(NotFound, "Den Vorgang %s gibt es nicht", number)
		}
		if err != nil {
			return err
		}
		l, err := s.newLookup(tx, actor)
		if err != nil {
			return err
		}
		view = CaseView{CaseRow: CaseRow{c, l.employees[c.EmployeeID].Name(), l.flagged(c)}}
		tickets, err := tx.Tickets.Find(store.Eq{"case_id": c.ID})
		if err != nil {
			return err
		}
		involved := false
		for _, ticket := range tickets {
			row := l.ticket(ticket)
			involved = involved || row.Visible
			view.Tickets = append(view.Tickets, row)
		}
		if !actor.seesAllCases() && !involved {
			return fail(Forbidden, "Ihr Team hat in diesem Vorgang kein Ticket")
		}
		w, err := s.newWork(tx, &c, actor)
		if err != nil {
			return err
		}
		return w.describeCase(&view, actor)
	})
	return view, err
}

func (w *work) describeCase(view *CaseView, actor Actor) (err error) {
	if view.Details, err = w.masterDetails(); err != nil {
		return err
	}
	centers, err := w.costCenterDetail()
	if err != nil {
		return err
	}
	view.Details = append(view.Details, centers...)
	if profile, chosen, err := w.profile(); err != nil {
		return err
	} else if chosen {
		view.Details = append(view.Details, Detail{"Rollenprofil", profile.Name})
	}
	if w.employee.Login != "" {
		view.Details = append(view.Details, Detail{"Anmeldename", w.employee.Login})
	}
	if actor.seesIBAN() && w.employee.IBAN != "" {
		view.Details = append(view.Details, Detail{"IBAN", iban.Mask(w.employee.IBAN)})
	}
	definition := process.For(w.Case.Type)
	tokens, err := w.Tx.Tokens.Find(store.Eq{"case_id": w.Case.ID})
	if err != nil {
		return err
	}
	view.Steps = process.Progress(definition, tokens)
	history, err := w.Tx.Log.Find(store.Eq{"case_id": w.Case.ID})
	if err != nil {
		return err
	}
	for _, entry := range history {
		// The marker for an invalid IBAN is meant for three roles only.
		if actor.seesIBAN() || !strings.Contains(entry.Text, "IBAN") {
			view.History = append(view.History, entry)
		}
	}
	timers, err := w.Tx.Timers.Find(store.Eq{"case_id": w.Case.ID, "status": model.TimerWaiting})
	if err != nil {
		return err
	}
	for _, timer := range timers {
		element, _ := definition.Element(timer.Element)
		view.Timers = append(view.Timers, TimerRow{timer, element.Name})
	}
	record, err := w.audit()
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err == nil && !record.CompletedAt.IsZero() {
		view.Audit = &record
	}
	return err
}

// OnboardingFields returns the input fields for a new onboarding.
func (s *Service) OnboardingFields(ctx context.Context) (fields []Field, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		fields, err = masterFields(tx, calendar.Today(s.Now()))
		return err
	})
	return fields, err
}

// OffboardingFields returns the input fields for a new offboarding. The person
// is chosen from the employees without a running case.
func (s *Service) OffboardingFields(ctx context.Context) (fields []Field, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		employees, err := tx.Employees.Find(store.Eq{"active": true})
		if err != nil {
			return err
		}
		running, err := tx.Cases.Find(store.Eq{"status": model.CaseRunning})
		busy := map[int64]bool{}
		for _, c := range running {
			busy[c.EmployeeID] = true
		}
		person := Field{Name: "personnelNumber", Label: "Mitarbeitende/r", Kind: SelectField, Required: true,
			Options: options(employees, func(e model.Employee) (string, string, bool) {
				return e.PersonnelNo, e.Name() + " (" + e.PersonnelNo + ")", !busy[e.ID]
			})}
		fields = append([]Field{person}, dateFields(calendar.Today(s.Now()))...)
		return err
	})
	return fields, err
}

// RoleProfiles returns the profiles that can be chosen.
func (s *Service) RoleProfiles(ctx context.Context) (profiles []model.RoleProfile, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		profiles, err = tx.RoleProfiles.Find(store.Eq{"active": true})
		return err
	})
	return profiles, err
}
