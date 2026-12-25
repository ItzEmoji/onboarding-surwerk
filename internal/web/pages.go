package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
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
	return form{fields, err.Message, err.Field}
}

// values returns the posted form.
func (r *request) values() (map[string]string, error) {
	if err := r.ParseForm(); err != nil {
		return nil, &tickets.Error{Code: tickets.Invalid, Message: "Das Formular konnte nicht gelesen werden"}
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

type inboxData struct {
	Rows     []tickets.TicketRow
	Filter   tickets.TicketFilter
	Statuses []model.TicketStatus
	Overdue  int
}

func (r *request) inbox() error {
	filter := tickets.TicketFilter{Case: r.FormValue("vorgang"), Status: r.FormValue("status")}
	rows, err := r.server.Tickets.Tickets(r.Context(), r.actor(), filter)
	if err != nil {
		return err
	}
	data := inboxData{Rows: rows, Filter: filter, Statuses: []model.TicketStatus{model.TicketOpen, model.TicketInProgress,
		model.TicketFailed, model.TicketDone, model.TicketCancelled}}
	for _, row := range rows {
		if row.Overdue {
			data.Overdue++
		}
	}
	r.render(http.StatusOK, "tickets", "Meine Tickets", data)
	return nil
}

type ticketData struct {
	tickets.TicketView
	Form       form
	Password   string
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
		CanTake:    view.Status == model.TicketOpen && !view.Personal,
		CanRelease: view.Status == model.TicketInProgress && view.AssigneeID == r.user.ID && !view.Personal})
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
		return r.redirect("/tickets/"+number, "Der Schritt wird erneut ausgeführt. Laden Sie die Seite in einigen Sekunden neu.")
	}
	return r.redirect("/tickets", "Ticket "+number+" ist erledigt.")
}

func (r *request) takeTicket() error {
	number := r.PathValue("number")
	if err := r.server.Tickets.Take(r.Context(), r.user, number); err != nil {
		return err
	}
	return r.redirect("/tickets/"+number, "Sie haben das Ticket übernommen.")
}

func (r *request) releaseTicket() error {
	number := r.PathValue("number")
	if err := r.server.Tickets.Release(r.Context(), r.user, number); err != nil {
		return err
	}
	return r.redirect("/tickets/"+number, "Das Ticket ist wieder für das ganze Team offen.")
}

func (r *request) commentTicket() error {
	number := r.PathValue("number")
	if err := r.server.Tickets.Comment(r.Context(), r.actor(), number, r.PostFormValue("text")); err != nil {
		return err
	}
	return r.redirect("/tickets/"+number+"#kommentare", "Der Kommentar ist gespeichert.")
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
	data := caseListData{Text: r.FormValue("suche"), Type: r.FormValue("typ"), Status: r.FormValue("status")}
	var err error
	data.Rows, err = r.server.Tickets.Cases(r.Context(), r.actor(), data.Text, data.Type, data.Status)
	if err != nil {
		return err
	}
	r.render(http.StatusOK, "vorgaenge", "Vorgänge", data)
	return nil
}

type caseData struct {
	tickets.CaseView
	Sections []process.Section
}

func (r *request) casePage() error {
	view, err := r.server.Tickets.Case(r.Context(), r.actor(), r.PathValue("number"))
	if err != nil {
		return err
	}
	r.render(http.StatusOK, "vorgang", view.Number+" "+view.Employee, caseData{view, process.Sections(view.Type, view.Steps)})
	return nil
}

func (r *request) auditPage() error {
	view, err := r.server.Tickets.Case(r.Context(), r.actor(), r.PathValue("number"))
	if err != nil {
		return err
	}
	if view.Audit == nil {
		return &tickets.Error{Code: tickets.NotFound, Message: "Für diesen Vorgang gibt es noch keinen Audit-Nachweis"}
	}
	r.render(http.StatusOK, "nachweis", "Audit-Nachweis "+view.Number, view)
	return nil
}

func (r *request) cancelCase() error {
	number := r.PathValue("number")
	if err := r.server.Tickets.Cancel(r.Context(), r.user, number, r.PostFormValue("reason")); err != nil {
		return err
	}
	return r.redirect("/vorgaenge/"+number, "Der Vorgang ist abgebrochen. Prüfen Sie im Verlauf, was manuell aufzuräumen ist.")
}

func (r *request) fireTimer() error {
	number := r.PathValue("number")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return &tickets.Error{Code: tickets.NotFound, Message: "Dieses Zeitereignis gibt es nicht"}
	}
	if err := r.server.Tickets.FireTimer(r.Context(), r.user, number, id); err != nil {
		return err
	}
	return r.redirect("/vorgaenge/"+number, "Das Zeitereignis ist ausgelöst.")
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
		return &tickets.Error{Code: tickets.Forbidden, Message: "Nur HR kann Vorgänge starten"}
	}
	return nil
}

var (
	onboardingStart = startData{Action: "/neu/eintritt", Button: "Eintritt starten",
		Intro: "Erfassen Sie die Stammdaten einmal. Alle Teams erhalten danach automatisch ihre Tickets."}
	offboardingStart = startData{Action: "/neu/austritt", Button: "Austritt starten",
		Intro: "Wählen Sie die Person und erfassen Sie beide Daten. Konto und Rechte werden am letzten Arbeitstag automatisch entzogen."}
)

func (r *request) newOnboarding() error {
	fields, err := r.server.Tickets.OnboardingFields(r.Context())
	return r.showStart("Neuer Eintritt", onboardingStart, fields, err)
}

func (r *request) newOffboarding() error {
	fields, err := r.server.Tickets.OffboardingFields(r.Context())
	return r.showStart("Neuer Austritt", offboardingStart, fields, err)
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
		fields, err := r.server.Tickets.OnboardingFields(r.Context())
		return r.showStartError("Neuer Eintritt", onboardingStart, fields, known, err)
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
		fields, err := r.server.Tickets.OffboardingFields(r.Context())
		return r.showStartError("Neuer Austritt", offboardingStart, fields, known, err)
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
	message := "Vorgang " + started.CaseNumber + " ist gestartet."
	for _, warning := range started.Warnings {
		message += " Achtung: " + warning
	}
	return r.redirect("/vorgaenge/"+started.CaseNumber, message)
}
