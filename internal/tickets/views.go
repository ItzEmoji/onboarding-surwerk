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
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// TicketRow is a ticket in a list.
type TicketRow struct {
	model.Ticket
	CaseNumber string
	Employee   string
	Assignee   string
	Picture    string // of the assignee; empty shows the initials
	Overdue    bool
	IBANFlag   bool // only for roles that may know about it
	Own        bool // false: the actor may only read it
}

// TicketView is everything on the page of one ticket.
type TicketView struct {
	TicketRow
	Instruction string
	ModelLabel  string // the original label in the BPMN model
	Employee    model.Employee
	Details     []Detail
	Fields      []Field
	Comments    []model.Comment
	Pictures    map[int64]string // of the authors, by user ID
	CanComplete bool
	CanComment  bool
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

	Comments []model.Comment  // on the case itself
	Pictures map[int64]string // of the authors, by user ID
}

// TimerRow is a waiting timer of a case.
type TimerRow struct {
	model.Timer
	Name       string
	CaseNumber string
}

// TicketFilter limits a list of tickets. Empty fields do not limit.
type TicketFilter struct {
	Case   string
	Lane   string
	Status string // a ticket status, "" for open work, AllStatuses for everything
}

// AllStatuses is the filter value that includes closed tickets.
const AllStatuses = "all"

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

// pictures returns the profile pictures of the authors, by user ID.
func (l *lookup) pictures(comments []model.Comment) map[int64]string {
	pictures := map[int64]string{}
	for _, comment := range comments {
		pictures[comment.AuthorID] = l.users[comment.AuthorID].PictureURL()
	}
	return pictures
}

// sees reports whether a case is within the restrictions of a token.
func (l *lookup) sees(c model.Case) bool {
	return l.actor.grant().SeesCase(c, l.employees[c.EmployeeID])
}

func (l *lookup) flagged(c model.Case) bool {
	return l.actor.seesIBAN() && c.Type == model.Onboarding && c.Status == model.CaseRunning && l.employees[c.EmployeeID].IBANInvalid
}

// titleOf returns the title in every language. The stored one is in the language
// of the installation on the day on which the ticket was created.
func titleOf(c model.Case, ticket model.Ticket) texts.Phrase {
	if element, ok := process.For(c.Type).Element(ticket.Element); ok {
		return element.Title()
	}
	return texts.Text(ticket.Title)
}

func (l *lookup) ticket(ticket model.Ticket) TicketRow {
	c := l.cases[ticket.CaseID]
	ticket.Title = titleOf(c, ticket).In(l.actor.language())
	return TicketRow{Ticket: ticket, CaseNumber: c.Number, Employee: l.employees[c.EmployeeID].Name(),
		Assignee: l.users[ticket.AssigneeID].Name, Picture: l.users[ticket.AssigneeID].PictureURL(), IBANFlag: l.flagged(c), Own: l.actor.owns(ticket),
		Overdue: !ticket.Status.Closed() && !ticket.DueAt.IsZero() && ticket.DueAt.Before(l.now)}
}

// Tickets returns the tickets the actor may work on, the most urgent first.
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
			if l.sees(l.cases[ticket.CaseID]) && actor.grant().SeesTicket(ticket) && row.Own && statusFits && (filter.Lane == "" || strings.EqualFold(string(ticket.Role), filter.Lane)) &&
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

// Ticket returns one ticket with its input fields. Everyone may read it; the
// view tells what the actor may do with it.
func (s *Service) Ticket(ctx context.Context, actor Actor, number string) (view TicketView, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		ticket, err := readableTicket(tx, actor, number)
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
		element, _ := process.For(c.Type).Element(ticket.Element)
		view = TicketView{TicketRow: l.ticket(ticket), ModelLabel: element.Name, Employee: w.employee}
		if view.Details, err = w.masterDetails(); err != nil {
			return err
		}
		if view.Comments, err = tx.Comments.Find(store.Eq{"ticket_id": ticket.ID}); err != nil {
			return err
		}
		view.Pictures = l.pictures(view.Comments)
		view.CanComment = ticket.Element != "I_IBAN" || actor.seesIBAN()
		if err := w.describe(&view, ticket, actor); err != nil {
			return err
		}
		if ticket.Element == "I_IBAN" && !actor.seesIBAN() {
			// The instruction and the comments say what is wrong with the account.
			view.Instruction, view.Comments = texts.FinanceClarifies.In(w.lang), nil
		}
		return nil
	})
	return view, err
}

func (w *work) describe(view *TicketView, ticket model.Ticket, actor Actor) error {
	task, manual := tasks(w.lang)[ticket.Element]
	if !manual {
		view.Instruction = texts.DoRetry.In(w.lang)
		view.CanRetry = view.Own && ticket.Status == model.TicketFailed
		return nil
	}
	view.Instruction = task.instruction
	view.CanComplete = view.Own && !ticket.Status.Closed()
	view.HasPassword = ticket.Element == "T_Personal" && view.CanComplete && w.employee.InitialPassword != ""
	fields, err := task.fields(w)
	if err != nil {
		return err
	}
	if err := actor.offer(w.Tx, fields); err != nil {
		return err
	}
	for i := range fields {
		fields[i].Value = ticket.Data[fields[i].Name]
		if fields[i].Name == "iban" && w.employee.IBAN != "" && actor.readsIBAN() {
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
	details := []Detail{{texts.Name.In(w.lang), e.Name()}}
	add := func(label texts.Text, value string) {
		if value != "" {
			details = append(details, Detail{label.In(w.lang), value})
		}
	}
	add(texts.PersonnelNumber, e.PersonnelNo)
	add(texts.EntryLabel, e.EntryDate.In(w.lang))
	add(texts.ExitLabel, w.Case.ExitDate.In(w.lang))
	add(texts.LastWorkDay, w.Case.LastWorkDay.In(w.lang))
	add(texts.JobFunction, e.Function)
	if e.DepartmentID != 0 {
		department, err := w.Tx.Departments.Get(e.DepartmentID)
		if err != nil {
			return nil, err
		}
		add(texts.Department, department.Name)
	}
	if e.SupervisorID != 0 {
		supervisor, err := w.Tx.Users.Get(e.SupervisorID)
		if err != nil {
			return nil, err
		}
		add(texts.Supervisor, supervisor.Name)
	}
	if e.Workload != 0 {
		add(texts.Workload, fmt.Sprintf("%d %%", e.Workload))
	}
	if e.LocationID != 0 {
		location, err := w.Tx.Locations.Get(e.LocationID)
		if err != nil {
			return nil, err
		}
		add(texts.Location, location.Name)
	}
	return details, nil
}

// Cases returns all cases, newest first. The text is searched
// in number and name.
func (s *Service) Cases(ctx context.Context, actor Actor, text, caseType, status string) (rows []CaseRow, err error) {
	text = strings.ToLower(strings.TrimSpace(text))
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		l, err := s.newLookup(tx, actor)
		if err != nil {
			return err
		}
		hasTicket := map[int64]bool{}
		if actor.limits().LimitsTickets() {
			tickets, err := tx.Tickets.Find(nil)
			if err != nil {
				return err
			}
			for _, ticket := range tickets {
				hasTicket[ticket.CaseID] = hasTicket[ticket.CaseID] || actor.grant().SeesTicket(ticket)
			}
		}
		for _, c := range l.cases {
			if !l.sees(c) || actor.limits().LimitsTickets() && !hasTicket[c.ID] {
				continue
			}
			row := CaseRow{c, l.employees[c.EmployeeID].Name(), l.flagged(c)}
			if (caseType == "" || string(c.Type) == caseType) && (status == "" || string(c.Status) == status) &&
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
		c, err := findCase(tx, actor, number)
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
		for _, ticket := range tickets {
			if actor.grant().SeesTicket(ticket) && (actor.seesIBAN() || !repeated(tickets, ticket)) {
				view.Tickets = append(view.Tickets, l.ticket(ticket))
			}
		}
		if view.Comments, err = tx.Comments.Find(store.Eq{"case_id": c.ID}); err != nil {
			return err
		}
		view.Pictures = l.pictures(view.Comments)
		w, err := s.newWork(tx, &c, actor)
		if err != nil {
			return err
		}
		if err := w.describeCase(&view, actor); err != nil {
			return err
		}
		if actor.limits().LimitsTickets() {
			view.keepOwnParts(tickets, actor)
		}
		return nil
	})
	return view, err
}

func (w *work) describeCase(view *CaseView, actor Actor) (err error) {
	if view.Details, err = w.masterDetails(); err != nil {
		return err
	}
	if !actor.limits().LimitsTickets() {
		if err := w.moreDetails(view, actor); err != nil {
			return err
		}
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
		if actor.seesIBAN() || !strings.Contains(entry.Text, "IBAN") && !slices.Contains(ibanSteps, entry.Element) {
			view.History = append(view.History, entry)
		}
	}
	if !actor.seesIBAN() {
		hideFailedCheck(view.Steps)
	}
	timers, err := w.Tx.Timers.Find(store.Eq{"case_id": w.Case.ID, "status": model.TimerWaiting})
	if err != nil {
		return err
	}
	for _, timer := range timers {
		element, _ := definition.Element(timer.Element)
		view.Timers = append(view.Timers, TimerRow{timer, element.Title().In(w.lang), w.Case.Number})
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

// moreDetails are the data from the tickets of several teams.
func (w *work) moreDetails(view *CaseView, actor Actor) error {
	centers, err := w.costCenterDetail()
	if err != nil {
		return err
	}
	view.Details = append(view.Details, centers...)
	if profile, chosen, err := w.profile(); err != nil {
		return err
	} else if chosen {
		view.Details = append(view.Details, Detail{texts.RoleProfile.In(w.lang), profile.Name})
	}
	if w.employee.Login != "" {
		view.Details = append(view.Details, Detail{texts.LoginName.In(w.lang), w.employee.Login})
	}
	if actor.seesIBAN() && w.employee.IBAN != "" {
		view.Details = append(view.Details, Detail{"IBAN", iban.Mask(w.employee.IBAN)})
	}
	return nil
}

// ibanSteps form the loop that repeats until the bank account is right. Only
// three roles may know that a check has failed, and a repetition would show it.
var ibanSteps = []string{"T_IBAN", "I_IBAN", "T_Test", "G_Test"}

// readableTicket returns a ticket unless it would tell the actor that the check
// of the bank account has failed.
func readableTicket(tx *store.Tx, actor Actor, number string) (model.Ticket, error) {
	ticket, err := findTicket(tx, actor, number)
	if err != nil || actor.seesIBAN() {
		return ticket, err
	}
	requests, err := tx.Tickets.Find(store.Eq{"case_id": ticket.CaseID, "element": "I_IBAN"})
	if err == nil && repeated(requests, ticket) {
		return ticket, fail(NotFound, texts.TicketUnknown, number)
	}
	return ticket, err
}

// repeated reports whether the process has asked for the IBAN again later.
func repeated(tickets []model.Ticket, ticket model.Ticket) bool {
	return ticket.Element == "I_IBAN" && slices.ContainsFunc(tickets, func(other model.Ticket) bool {
		return other.Element == ticket.Element && other.ID > ticket.ID
	})
}

func hideFailedCheck(steps []process.Step) {
	waiting := slices.ContainsFunc(steps, func(s process.Step) bool { return s.ID == "I_IBAN" && s.State == process.StateActive })
	for i := range steps {
		if waiting && steps[i].ID == "T_Test" {
			steps[i].State = process.StatePlanned
		}
	}
}

// OnboardingFields returns the input fields for a new onboarding.
func (s *Service) OnboardingFields(ctx context.Context, actor Actor) (fields []Field, err error) {
	if err := actor.mayStart(model.Onboarding); err != nil {
		return nil, err
	}
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		if fields, err = masterFields(tx, calendar.Today(s.Now()), actor.language()); err != nil {
			return err
		}
		return actor.offer(tx, fields)
	})
	return fields, err
}

// OffboardingFields returns the input fields for a new offboarding. The person
// is chosen from the employees without a running case.
func (s *Service) OffboardingFields(ctx context.Context, actor Actor) (fields []Field, err error) {
	if err := actor.mayStart(model.Offboarding); err != nil {
		return nil, err
	}
	l := actor.language()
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
		person := Field{Name: "personnelNumber", Label: texts.Employee.In(l), Kind: SelectField, Required: true,
			Options: options(employees, func(e model.Employee) (string, string, bool) {
				return e.PersonnelNo, e.Name() + " (" + e.PersonnelNo + ")", !busy[e.ID] && actor.seesPerson(e)
			})}
		fields = append([]Field{person}, dateFields(calendar.Today(s.Now()), l)...)
		return err
	})
	return fields, err
}

// Timers returns all waiting timers, the next one first.
func (s *Service) Timers(ctx context.Context, actor Actor) (rows []TimerRow, err error) {
	if !actor.may(model.ListTimers) {
		return nil, fail(Forbidden, texts.OnlyAdministrators)
	}
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		rows = nil
		timers, err := tx.Timers.Find(store.Eq{"status": model.TimerWaiting})
		for _, timer := range timers {
			c, err := tx.Cases.Get(timer.CaseID)
			if err != nil {
				return err
			}
			if visible, err := actor.seesCase(tx, c); err != nil {
				return err
			} else if !visible || actor.limits().LimitsTickets() { // a timer belongs to the whole case
				continue
			}
			element, _ := process.For(c.Type).Element(timer.Element)
			rows = append(rows, TimerRow{timer, element.Title().In(actor.language()), c.Number})
		}
		return err
	})
	slices.SortStableFunc(rows, func(a, b TimerRow) int { return a.DueAt.Compare(b.DueAt) })
	return rows, err
}

// AuditRecord returns the proof that all access of a person was removed.
func (s *Service) AuditRecord(ctx context.Context, actor Actor, number string) (model.AuditRecord, error) {
	view, err := s.Case(ctx, actor, number)
	if err != nil {
		return model.AuditRecord{}, err
	}
	if view.Audit == nil {
		return model.AuditRecord{}, fail(NotFound, texts.NoAuditYet)
	}
	return *view.Audit, nil
}

// RoleProfiles returns the profiles that can be chosen.
func (s *Service) RoleProfiles(ctx context.Context) (profiles []model.RoleProfile, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		profiles, err = tx.RoleProfiles.Find(store.Eq{"active": true})
		return err
	})
	return profiles, err
}
