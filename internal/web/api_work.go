package web

import (
	"net/http"
	"strconv"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// Forms for new cases

func (r *apiRequest) fields(fields []tickets.Field, err error) error {
	if err != nil {
		return err
	}
	writeJSON(r.w, http.StatusOK, map[string]any{"fields": listJSON(fields, same)})
	return nil
}

func (r *apiRequest) onboardingFields() error {
	return r.fields(r.server.Tickets.OnboardingFields(r.Context(), texts.Current()))
}

func (r *apiRequest) offboardingFields() error {
	return r.fields(r.server.Tickets.OffboardingFields(r.Context(), texts.Current()))
}

// Cases

type auditTicketJSON struct {
	TicketNumber string     `json:"ticketNumber"`
	Title        string     `json:"title"`
	Lane         string     `json:"lane"`
	CompletedBy  string     `json:"completedBy"`
	CompletedAt  *time.Time `json:"completedAt"`
}

type auditRecordJSON struct {
	auditJSON
	CaseNumber      string            `json:"caseNumber"`
	Employee        string            `json:"employee"`
	PersonnelNumber string            `json:"personnelNumber"`
	ObjectGUID      string            `json:"objectGuid"`
	AppAccounts     []string          `json:"appAccounts"`
	Tickets         []auditTicketJSON `json:"tickets"`
}

func (r *apiRequest) showAudit() error {
	a, err := r.server.Tickets.AuditRecord(r.Context(), r.actor, r.PathValue("caseNumber"))
	if err != nil {
		return err
	}
	writeJSON(r.w, http.StatusOK, auditRecordJSON{newAudit(a), a.CaseNumber, a.EmployeeName, a.PersonnelNo, a.ObjectGUID, listJSON(a.AppAccounts, same),
		listJSON(a.Tickets, func(t model.AuditTicket) auditTicketJSON {
			return auditTicketJSON{t.Number, t.Title, t.Role, t.CompletedBy, moment(t.CompletedAt)}
		})})
	return nil
}

func (r *apiRequest) cancelCase() error {
	text, err := r.onlyText("reason")
	if err != nil {
		return err
	}
	if err := r.server.Tickets.Cancel(r.Context(), r.actor, r.PathValue("caseNumber"), text); err != nil {
		return err
	}
	return r.showChangedCase()
}

// showChangedCase answers with the changed case, but only if the token may read it.
func (r *apiRequest) showChangedCase() error {
	if !r.may(model.ViewCases) {
		return r.nothing()
	}
	return r.showCase()
}

func (r *apiRequest) nothing() error {
	r.w.WriteHeader(http.StatusNoContent)
	return nil
}

func newTimer(t tickets.TimerRow) timerJSON {
	return timerJSON{t.ID, t.CaseNumber, t.Element, t.Name, moment(t.DueAt)}
}

func (r *apiRequest) listTimers() error {
	timers, err := r.server.Tickets.Timers(r.Context(), r.actor)
	if err != nil {
		return err
	}
	return writeList(r, listOf{"timers", []string{"dueAt", "caseNumber", "element"}, []string{"element"}}, listJSON(timers, newTimer))
}

func (r *apiRequest) id() (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, apiProblem(tickets.NotFound, texts.EntryUnknown)
	}
	return id, nil
}

func (r *apiRequest) fireTimer() error {
	id, err := r.id()
	if err != nil {
		return err
	}
	if err := r.server.Tickets.FireTimer(r.Context(), r.actor, r.PathValue("caseNumber"), id); err != nil {
		return err
	}
	return r.showChangedCase()
}

// Tickets

func (r *apiRequest) onTicket(err error) error {
	if err != nil {
		return err
	}
	return r.showChanged()
}

func (r *apiRequest) retryTicket() error {
	return r.onTicket(r.server.Tickets.Retry(r.Context(), r.actor, r.PathValue("ticketNumber")))
}

func (r *apiRequest) takeTicket() error {
	return r.onTicket(r.server.Tickets.Take(r.Context(), r.actor, r.PathValue("ticketNumber")))
}

func (r *apiRequest) releaseTicket() error {
	return r.onTicket(r.server.Tickets.Release(r.Context(), r.actor, r.PathValue("ticketNumber")))
}

func (r *apiRequest) assignTicket() error {
	username, err := r.onlyText("username")
	if err != nil {
		return err
	}
	return r.onTicket(r.server.Tickets.Assign(r.Context(), r.actor, r.PathValue("ticketNumber"), username))
}

// Comments

type commentJSON struct {
	ID        int64      `json:"id"`
	Author    string     `json:"author"`
	Text      string     `json:"text"`
	CreatedAt *time.Time `json:"createdAt"`
	EditedAt  *time.Time `json:"editedAt"`
	Own       bool       `json:"own"`
}

func (r *apiRequest) comment(c model.Comment) commentJSON {
	return commentJSON{c.ID, c.Author, c.Text, moment(c.CreatedAt), moment(c.EditedAt), r.actor.Wrote(c)}
}

// place reads the ticket or the case from the address.
func (r *apiRequest) place() tickets.CommentOn {
	return tickets.CommentOn{Ticket: r.PathValue("ticketNumber"), Case: r.PathValue("caseNumber")}
}

func (r *apiRequest) listComments() error {
	comments, err := r.server.Tickets.Comments(r.Context(), r.actor, r.place())
	if err != nil {
		return err
	}
	return writeList(r, listOf{"comments", []string{"createdAt", "author"}, []string{"own"}}, listJSON(comments, r.comment))
}

// addComment expects {"ticket": "…"} or {"case": "…"} with the text.
func (r *apiRequest) addComment() error {
	values, err := r.values("ticket", "case", "text")
	if err != nil {
		return err
	}
	if values["case"] != "" {
		if err := r.require(model.CreateCaseComments); err != nil {
			return err
		}
	}
	comment, err := r.server.Tickets.AddComment(r.Context(), r.actor, tickets.CommentOn{Ticket: values["ticket"], Case: values["case"]}, values["text"])
	if err != nil {
		return err
	}
	writeJSON(r.w, http.StatusCreated, r.comment(comment))
	return nil
}

func (r *apiRequest) commentCase() error {
	text, err := r.onlyText("text")
	if err != nil {
		return err
	}
	comment, err := r.server.Tickets.AddComment(r.Context(), r.actor, r.place(), text)
	if err != nil {
		return err
	}
	writeJSON(r.w, http.StatusCreated, r.comment(comment))
	return nil
}

// commentTicket is older than addComment and answers with the whole ticket.
func (r *apiRequest) commentTicket() error {
	object, err := r.body()
	if err != nil {
		return err
	}
	text, _ := object["text"].(string)
	_, err = r.server.Tickets.AddComment(r.Context(), r.actor, r.place(), text)
	return r.onTicket(err)
}

func (r *apiRequest) editComment() error {
	id, err := r.id()
	if err != nil {
		return err
	}
	text, err := r.onlyText("text")
	if err != nil {
		return err
	}
	comment, err := r.server.Tickets.EditComment(r.Context(), r.actor, id, text)
	if err != nil {
		return err
	}
	writeJSON(r.w, http.StatusOK, r.comment(comment))
	return nil
}

func (r *apiRequest) deleteComment() error {
	id, err := r.id()
	if err != nil {
		return err
	}
	if err := r.server.Tickets.DeleteComment(r.Context(), r.actor, id); err != nil {
		return err
	}
	return r.nothing()
}
