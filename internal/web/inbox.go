package web

import (
	"cmp"
	"net/http"
	"slices"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// stage is the place of a ticket in its process: the path and the step in it.
type stage struct {
	Path             texts.Text
	Position, Length int
}

// Steps returns the state of every step for the small line in the list.
func (s stage) Steps() []string {
	steps := make([]string, s.Length)
	for i := range steps {
		steps[i] = map[int]string{-1: "before", 0: "here", 1: "after"}[cmp.Compare(i+1, s.Position)]
	}
	return steps
}

func stageOf(ticket tickets.TicketRow) stage {
	caseType := model.Onboarding
	if len(ticket.CaseNumber) > 3 {
		caseType = model.CaseType(ticket.CaseNumber[:3])
	}
	for _, section := range process.Sections(caseType, process.Progress(process.For(caseType), nil)) {
		for i, step := range section.Steps {
			if step.ID == ticket.Element {
				return stage{section.Title, i + 1, len(section.Steps)}
			}
		}
	}
	return stage{}
}

// daysUntil counts calendar days, not hours: a ticket due tonight is due today.
func daysUntil(due, now time.Time) int {
	start := func(t time.Time) time.Time {
		t = t.In(calendar.Zone)
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	return int(start(due).Sub(start(now)).Hours() / 24)
}

// relativeDay says in words how far away a due date is.
func relativeDay(due, now time.Time, l texts.Language) string {
	days := daysUntil(due, now)
	switch {
	case due.IsZero():
		return texts.NoDueDate.In(l)
	case days < -1:
		return texts.DaysAgo.With(-days).In(l)
	case days == -1:
		return texts.Yesterday.In(l)
	case days == 0:
		return texts.Today.In(l)
	case days == 1:
		return texts.Tomorrow.In(l)
	default:
		return texts.InDays.With(days).In(l)
	}
}

type inboxRow struct {
	tickets.TicketRow
	Due   string // in words, empty for closed tickets
	Stage stage
}

// Closed tickets are never marked as new.
func (r inboxRow) Closed() bool { return r.Status.Closed() }

// CanTake reports whether the board offers to take the ticket.
func (r inboxRow) CanTake() bool { return r.Status == model.TicketOpen && !r.Personal }

type inboxGroup struct {
	Title string
	Late  bool
	Rows  []inboxRow
}

// groupByUrgency keeps the order of the rows, the most urgent come first.
func groupByUrgency(rows []inboxRow, now time.Time, l texts.Language) []inboxGroup {
	var groups []inboxGroup
	for _, row := range rows {
		title, days := texts.Later.In(l), daysUntil(row.DueAt, now)
		switch {
		case row.Status.Closed():
			title = texts.Closed.In(l)
		case row.Overdue:
			title = texts.Overdue.In(l)
		case row.DueAt.IsZero():
			title = texts.WithoutDueDate.In(l)
		case days <= 7:
			title = texts.NextDays.In(l)
		case days <= 21:
			title = texts.NextWeeks.In(l)
		}
		if len(groups) == 0 || groups[len(groups)-1].Title != title {
			groups = append(groups, inboxGroup{Title: title, Late: row.Overdue})
		}
		last := &groups[len(groups)-1]
		last.Rows = append(last.Rows, row)
	}
	return groups
}

// boardLimit is how many finished tickets the board shows.
const boardLimit = 8

// groupByStatus returns the columns of the board.
func groupByStatus(rows []inboxRow, l texts.Language) []inboxGroup {
	var columns []inboxGroup
	for _, status := range []model.TicketStatus{model.TicketOpen, model.TicketInProgress, model.TicketFailed, model.TicketDone} {
		column := inboxGroup{Title: status.Label().In(l)}
		for _, row := range rows {
			if row.Status == status {
				column.Rows = append(column.Rows, row)
			}
		}
		if status == model.TicketDone {
			slices.SortStableFunc(column.Rows, func(a, b inboxRow) int { return b.CompletedAt.Compare(a.CompletedAt) })
			column.Title = texts.RecentlyDone.In(l)
			column.Rows = column.Rows[:min(len(column.Rows), boardLimit)]
		}
		if status == model.TicketFailed && len(column.Rows) == 0 {
			continue // the usual case, the space is better used by the others
		}
		columns = append(columns, column)
	}
	return columns
}

// Complete reports whether no filter hides tickets.
func (d inboxData) Complete() bool {
	return d.Filter.Case == "" && (d.Board || d.Filter.Status == "")
}

type inboxData struct {
	Introduction bool // short hints after the setup
	Groups       []inboxGroup
	Board        bool
	Filter       tickets.TicketFilter
	Statuses     []model.TicketStatus
	Total        int
	Overdue      int
}

func (r *request) inbox() error {
	data := inboxData{Board: r.FormValue("view") == "board",
		Filter: tickets.TicketFilter{Case: r.FormValue("case"), Status: r.FormValue("status")},
		Statuses: []model.TicketStatus{model.TicketOpen, model.TicketInProgress, model.TicketFailed, model.TicketDone,
			model.TicketCancelled}}
	filter := data.Filter
	if data.Board { // the columns replace the filter
		filter.Status = tickets.AllStatuses
	}
	found, err := r.server.Tickets.Tickets(r.Context(), r.actor(), filter)
	if err != nil {
		return err
	}
	now := r.server.Tickets.Now()
	var rows []inboxRow
	for _, ticket := range found {
		row := inboxRow{TicketRow: ticket, Stage: stageOf(ticket)}
		if !ticket.Status.Closed() {
			row.Due = relativeDay(ticket.DueAt, now, r.lang())
		}
		if ticket.Overdue {
			data.Overdue++
		}
		if !data.Board || !ticket.Status.Closed() {
			data.Total++
		}
		rows = append(rows, row)
	}
	if data.Board {
		data.Groups = groupByStatus(rows, r.lang())
	} else {
		data.Groups = groupByUrgency(rows, now, r.lang())
	}
	if data.Introduction, err = r.server.Admin.Introduction(r.Context(), r.user); err != nil {
		return err
	}
	r.render(http.StatusOK, "tickets", texts.MyTickets.In(r.lang()), data)
	return nil
}
