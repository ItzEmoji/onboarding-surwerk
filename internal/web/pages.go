package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

func (r *request) actor() tickets.Actor { return tickets.As(r.user) }

// form is a set of input fields with the problem of the last attempt.
type form struct {
	Fields     []tickets.Field
	Error      string
	ErrorField string
}

// fill puts the input of the last attempt back into the fields.
func (r *request) fill(fields []tickets.Field, err *tickets.Error) form {
	for i := range fields {
		fields[i].Value = r.PostFormValue(fields[i].Name)
	}
	return form{fields, err.In(r.lang()), err.Field}
}

// values returns the posted form.
func (r *request) values() (map[string]string, error) {
	if err := r.ParseForm(); err != nil {
		return nil, &tickets.Error{Code: tickets.Invalid, Message: texts.FormUnreadable}
	}
	values := map[string]string{}
	for name := range r.PostForm {
		values[name] = r.PostForm.Get(name)
	}
	return values, nil
}

// correctable returns the error if the user can fix it in the form.
func correctable(err error) (*tickets.Error, bool) {
	var known *tickets.Error
	ok := errors.As(err, &known) && (known.Code == tickets.Invalid || known.Code == tickets.Conflict && known.CaseNumber != "")
	return known, ok
}

type ticketData struct {
	tickets.TicketView
	Form       form
	Password   string
	Due        string
	CanTake    bool
	CanRelease bool
}

func (r *request) ticket() error {
	view, err := r.server.Tickets.Ticket(r.Context(), r.actor(), r.PathValue("number"))
	if err != nil {
		return err
	}
	return r.showTicket(http.StatusOK, view, form{Fields: view.Fields}, "")
}

func (r *request) showTicket(status int, view tickets.TicketView, form form, password string) error {
	r.render(status, "ticket", view.Title, ticketData{TicketView: view, Form: form, Password: password,
		Due:        relativeDay(view.DueAt, r.server.Tickets.Now(), r.lang()),
		CanTake:    view.Own && view.Status == model.TicketOpen && !view.Personal,
		CanRelease: view.Own && view.Status == model.TicketInProgress && view.AssigneeID == r.user.ID && !view.Personal})
	return nil
}

func (r *request) completeTicket() error {
	number := r.PathValue("number")
	values, err := r.values()
	if err != nil {
		return err
	}
	view, err := r.server.Tickets.Ticket(r.Context(), r.actor(), number)
	if err != nil {
		return err
	}
	err = r.server.Tickets.Complete(r.Context(), r.actor(), number, values)
	if known, ok := correctable(err); ok {
		return r.showTicket(http.StatusUnprocessableEntity, view, r.fill(view.Fields, known), "")
	}
	if err != nil {
		return err
	}
	if view.CanRetry {
		return r.redirect("/tickets/"+number, texts.StepRetried.In(r.lang()))
	}
	return r.redirect("/tickets", texts.TicketDoneEnd.With(number).In(r.lang()))
}

func (r *request) takeTicket() error {
	number := r.PathValue("number")
	if err := r.server.Tickets.Take(r.Context(), r.actor(), number); err != nil {
		return err
	}
	return r.redirect("/tickets/"+number, texts.TicketTaken.In(r.lang()))
}

func (r *request) releaseTicket() error {
	number := r.PathValue("number")
	if err := r.server.Tickets.Release(r.Context(), r.actor(), number); err != nil {
		return err
	}
	return r.redirect("/tickets/"+number, texts.TicketReleased.In(r.lang()))
}

func (r *request) commentTicket() error {
	number := r.PathValue("number")
	return r.comment(tickets.CommentOn{Ticket: number}, "/tickets/"+number)
}

func (r *request) commentCase() error {
	number := r.PathValue("number")
	return r.comment(tickets.CommentOn{Case: number}, "/cases/"+number)
}

func (r *request) comment(on tickets.CommentOn, page string) error {
	if _, err := r.server.Tickets.AddComment(r.Context(), r.actor(), on, r.PostFormValue("text")); err != nil {
		return err
	}
	return r.redirect(page+"#comments", texts.CommentSaved.In(r.lang()))
}

func (r *request) revealPassword() error {
	number := r.PathValue("number")
	password, err := r.server.Tickets.RevealPassword(r.Context(), r.user, number)
	if err != nil {
		return err
	}
	view, err := r.server.Tickets.Ticket(r.Context(), r.actor(), number)
	if err != nil {
		return err
	}
	return r.showTicket(http.StatusOK, view, form{Fields: view.Fields}, password)
}

type caseListData struct {
	Rows               []tickets.CaseRow
	Text, Type, Status string
}

func (r *request) caseList() error {
	data := caseListData{Text: r.FormValue("search"), Type: r.FormValue("type"), Status: r.FormValue("status")}
	var err error
	data.Rows, err = r.server.Tickets.Cases(r.Context(), r.actor(), data.Text, data.Type, data.Status)
	if err != nil {
		return err
	}
	r.render(http.StatusOK, "cases", texts.Cases.In(r.lang()), data)
	return nil
}

type caseData struct {
	tickets.CaseView
	Sections []process.Section
	Graph    graph
}

func (r *request) casePage() error {
	view, err := r.server.Tickets.Case(r.Context(), r.actor(), r.PathValue("number"))
	if err != nil {
		return err
	}
	view.Steps = settle(view)
	r.render(http.StatusOK, "case", view.Number+" "+view.Employee, caseData{view, process.Sections(view.Type, view.Steps), newGraph(view, r.lang())})
	return nil
}

func (r *request) auditPage() error {
	view, err := r.server.Tickets.Case(r.Context(), r.actor(), r.PathValue("number"))
	if err != nil {
		return err
	}
	if view.Audit == nil {
		return &tickets.Error{Code: tickets.NotFound, Message: texts.NoAuditYet}
	}
	r.render(http.StatusOK, "audit", texts.AuditRecord.With(view.Number).In(r.lang()), view)
	return nil
}

func (r *request) cancelCase() error {
	number := r.PathValue("number")
	if err := r.server.Tickets.Cancel(r.Context(), r.actor(), number, r.PostFormValue("reason")); err != nil {
		return err
	}
	return r.redirect("/cases/"+number, texts.CaseCancelledNotice.In(r.lang()))
}

func (r *request) fireTimer() error {
	number := r.PathValue("number")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return &tickets.Error{Code: tickets.NotFound, Message: texts.TimerUnknown}
	}
	if err := r.server.Tickets.FireTimer(r.Context(), r.actor(), number, id); err != nil {
		return err
	}
	return r.redirect("/cases/"+number, texts.TimerTriggered.In(r.lang()))
}

type startData struct {
	Form         form
	Intro        string
	Action       string
	Button       string
	ExistingCase string
}

func (r *request) mayStart() error {
	if !startsCases(r.user) {
		return &tickets.Error{Code: tickets.Forbidden, Message: texts.OnlyHRStarts}
	}
	return nil
}

func (r *request) onboardingStart() startData {
	return startData{Action: "/new/onboarding", Button: texts.StartOnboarding.In(r.lang()),
		Intro: texts.OnboardingIntro.In(r.lang())}
}

func (r *request) offboardingStart() startData {
	return startData{Action: "/new/offboarding", Button: texts.StartOffboarding.In(r.lang()),
		Intro: texts.OffboardingIntro.In(r.lang())}
}

func (r *request) newOnboarding() error {
	fields, err := r.server.Tickets.OnboardingFields(r.Context(), r.actor())
	return r.showStart(texts.NewOnboarding.In(r.lang()), r.onboardingStart(), fields, err)
}

func (r *request) newOffboarding() error {
	fields, err := r.server.Tickets.OffboardingFields(r.Context(), r.actor())
	return r.showStart(texts.NewOffboarding.In(r.lang()), r.offboardingStart(), fields, err)
}

func (r *request) showStart(title string, data startData, fields []tickets.Field, err error) error {
	if err == nil {
		err = r.mayStart()
	}
	if err != nil {
		return err
	}
	data.Form.Fields = fields
	r.render(http.StatusOK, "start", title, data)
	return nil
}

func (r *request) startOnboarding() error {
	values, err := r.values()
	if err != nil {
		return err
	}
	started, err := r.server.Tickets.StartOnboarding(r.Context(), r.actor(), values)
	if known, ok := correctable(err); ok {
		fields, err := r.server.Tickets.OnboardingFields(r.Context(), r.actor())
		return r.showStartError(texts.NewOnboarding.In(r.lang()), r.onboardingStart(), fields, known, err)
	}
	return r.started(started, err)
}

func (r *request) startOffboarding() error {
	values, err := r.values()
	if err != nil {
		return err
	}
	started, err := r.server.Tickets.StartOffboarding(r.Context(), r.actor(), values)
	if known, ok := correctable(err); ok {
		fields, err := r.server.Tickets.OffboardingFields(r.Context(), r.actor())
		return r.showStartError(texts.NewOffboarding.In(r.lang()), r.offboardingStart(), fields, known, err)
	}
	return r.started(started, err)
}

func (r *request) showStartError(title string, data startData, fields []tickets.Field, problem *tickets.Error, err error) error {
	if err != nil {
		return err
	}
	data.Form, data.ExistingCase = r.fill(fields, problem), problem.CaseNumber
	r.render(statusOf(problem.Code), "start", title, data)
	return nil
}

func (r *request) started(started tickets.Started, err error) error {
	if err != nil {
		return err
	}
	message := texts.StartedEnd.With(started.CaseNumber).In(r.lang())
	for _, warning := range started.Warnings {
		message += " " + texts.Attention.With(warning).In(r.lang())
	}
	return r.redirect("/cases/"+started.CaseNumber, message)
}
