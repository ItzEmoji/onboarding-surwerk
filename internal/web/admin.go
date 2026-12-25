package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

type adminLink struct{ Key, Title string }

type adminGroup struct {
	Title string
	Links []adminLink
}

// adminLinks is the navigation of the administration.
var adminLinks = []adminGroup{
	{"Personen", []adminLink{{"benutzer", "Benutzer und Rollen"}, {"rollenprofile", "Rollenprofile"}, {"zugang", "Anmeldung über AD"}}},
	{"Stammdaten", []adminLink{{"abteilungen", "Abteilungen"}, {"standorte", "Standorte"}, {"kostenstellen", "Kostenstellen"},
		{"geraete", "Geräte"}, {"feiertage", "Feiertage"}}},
	{"Ablauf", []adminLink{{"prozess", "Prozess"}, {"mail", "Benachrichtigungen"}, {"postausgang", "Postausgang"}}},
	{"System", []adminLink{{"ldap", "Active Directory"}, {"verzeichnis", "Suche im AD"}, {"api", "API"},
		{"datenbank", "Datenbank"}, {"demo", "Demo"}, {"protokoll", "Protokoll"}}},
}

// adminData is the frame of every page in the administration.
type adminData struct {
	Groups  []adminGroup
	Current string
	Title   string
	Help    string
	Content any
}

func adminOnly(handler func(*request) error) func(*request) error {
	return func(r *request) error {
		if !isAdmin(r.user) {
			return &tickets.Error{Code: tickets.Forbidden, Message: "Die Administration ist nur für Administratoren zugänglich"}
		}
		return handler(r)
	}
}

func adminRoutes() []pageRoute {
	return []pageRoute{
		{"GET /verwaltung", func(r *request) error { return r.redirect("/verwaltung/benutzer", "") }},
		{"GET /verwaltung/{section}", (*request).adminSection},
		{"POST /verwaltung/{section}", (*request).saveSettings},
		{"GET /verwaltung/{section}/{id}", (*request).adminEntry},
		{"POST /verwaltung/{section}/{id}", (*request).saveEntry},
		{"POST /verwaltung/{section}/{id}/loeschen", (*request).deleteEntry},
		{"POST /verwaltung/ldap/test", (*request).testDirectory},
		{"GET /verwaltung/verzeichnis", (*request).searchDirectory},
		{"POST /verwaltung/mail/test", (*request).testMail},
		{"GET /verwaltung/postausgang", (*request).outbox},
		{"POST /verwaltung/postausgang/{id}/senden", (*request).resend},
		{"GET /verwaltung/datenbank", (*request).database},
		{"POST /verwaltung/datenbank", (*request).saveDatabase},
		{"GET /verwaltung/demo", (*request).demoPage},
		{"POST /verwaltung/demo/laden", (*request).loadDemo},
		{"GET /verwaltung/protokoll", (*request).auditLog},
	}
}

func (r *request) renderAdmin(status int, page, key, help string, content any) error {
	title := key
	for _, group := range adminLinks {
		for _, link := range group.Links {
			if link.Key == key {
				title = link.Title
			}
		}
	}
	r.render(status, page, title, adminData{adminLinks, key, title, help, content})
	return nil
}

var errNoSection = &tickets.Error{Code: tickets.NotFound, Message: "Diesen Bereich gibt es nicht"}

func (r *request) section() (admin.Section, error) {
	section, ok := admin.FindSection(r.PathValue("section"))
	if !ok {
		return section, errNoSection
	}
	return section, nil
}

// settingsGroup returns the group if the section consists of settings.
func settingsGroup(key string) (settings.Group, string, bool) {
	help, ok := map[settings.Group]string{
		settings.LDAP:   "Im Simulationsmodus bleibt das Active Directory unverändert.",
		settings.Rules:  "Änderungen gelten für neue Tickets und Zeitereignisse. Ein Fälligkeitsdatum beeinflusst nur Anzeige und Reihenfolge.",
		settings.Mail:   "Benachrichtigungen gehen nur an interne Benutzer.",
		settings.API:    "Die API kennt keine Anmeldung. Wer von einer erlaubten Adresse zugreift, kann alle Tickets bearbeiten.",
		settings.Access: "Lokale Passwörter funktionieren immer, auch wenn das Active Directory nicht erreichbar ist.",
	}[settings.Group(key)]
	return settings.Group(key), help, ok
}

type listData struct {
	admin.Section
	Rows []admin.Row
}

func (r *request) adminSection() error {
	if group, help, ok := settingsGroup(r.PathValue("section")); ok {
		fields, err := r.server.Admin.SettingsForm(r.Context(), group)
		if err != nil {
			return err
		}
		return r.renderAdmin(http.StatusOK, "einstellungen", string(group), help, form{Fields: fields})
	}
	section, err := r.section()
	if err != nil {
		return err
	}
	rows, err := r.server.Admin.Rows(r.Context(), section)
	if err != nil {
		return err
	}
	return r.renderAdmin(http.StatusOK, "liste", section.Key, section.Help, listData{section, rows})
}

// refill keeps the input after an error, except for passwords.
func (r *request) refill(fields []tickets.Field, problem *tickets.Error) form {
	filled := r.fill(fields, problem)
	for i := range filled.Fields {
		if filled.Fields[i].Kind == tickets.PasswordField {
			filled.Fields[i].Value = ""
		}
	}
	return filled
}

func (r *request) saveSettings() error {
	group, help, ok := settingsGroup(r.PathValue("section"))
	if !ok {
		return errNoSection
	}
	values, err := r.values()
	if err != nil {
		return err
	}
	err = r.server.Admin.SaveSettings(r.Context(), r.user, group, values)
	if problem, ok := correctable(err); ok {
		fields, err := r.server.Admin.SettingsForm(r.Context(), group)
		if err != nil {
			return err
		}
		return r.renderAdmin(http.StatusUnprocessableEntity, "einstellungen", string(group), help, r.refill(fields, problem))
	}
	if err != nil {
		return err
	}
	return r.redirect("/verwaltung/"+string(group), "Die Einstellungen sind gespeichert.")
}

type entryData struct {
	admin.Section
	ID   int64
	Form form
}

// entry reads the section and the ID. The ID "neu" stands for a new entry.
func (r *request) entry() (data entryData, err error) {
	if data.Section, err = r.section(); err != nil {
		return data, err
	}
	if r.PathValue("id") != "neu" {
		if data.ID, err = strconv.ParseInt(r.PathValue("id"), 10, 64); err != nil || data.ID < 1 {
			return data, &tickets.Error{Code: tickets.NotFound, Message: "Diesen Eintrag gibt es nicht"}
		}
	}
	data.Form.Fields, err = r.server.Admin.Form(r.Context(), data.Section, data.ID)
	return data, err
}

func (r *request) adminEntry() error {
	data, err := r.entry()
	if err != nil {
		return err
	}
	if data.ID == 0 { // the directory search hands over the names of a person
		for i, field := range data.Form.Fields {
			if field.Kind == tickets.TextField && r.FormValue(field.Name) != "" {
				data.Form.Fields[i].Value = r.FormValue(field.Name)
			}
		}
	}
	return r.renderAdmin(http.StatusOK, "eintrag", data.Key, "", data)
}

func (r *request) saveEntry() error {
	values, err := r.values()
	if err != nil {
		return err
	}
	data, err := r.entry()
	if err != nil {
		return err
	}
	err = r.server.Admin.Save(r.Context(), r.user, data.Section, data.ID, values)
	if problem, ok := correctable(err); ok {
		data.Form = r.refill(data.Form.Fields, problem)
		return r.renderAdmin(http.StatusUnprocessableEntity, "eintrag", data.Key, "", data)
	}
	if err != nil {
		return err
	}
	return r.redirect("/verwaltung/"+data.Key, data.Singular+" gespeichert.")
}

func (r *request) deleteEntry() error {
	data, err := r.entry()
	if err != nil {
		return err
	}
	if err := r.server.Admin.Delete(r.Context(), r.user, data.Section, data.ID); err != nil {
		return err
	}
	return r.redirect("/verwaltung/"+data.Key, data.Singular+" gelöscht.")
}

func (r *request) testDirectory() error {
	message, err := r.server.Admin.TestDirectory(r.Context())
	if err != nil {
		message = "Der Verbindungstest ist fehlgeschlagen: " + err.Error()
	}
	return r.redirect("/verwaltung/ldap", message)
}

type directoryData struct {
	Text      string
	Groups    bool // search for groups instead of people
	Simulated bool
	Entries   []directory.Entry
	Problem   string
}

// searchDirectory looks up supervisors and groups. It only reads.
func (r *request) searchDirectory() error {
	data := directoryData{Text: strings.TrimSpace(r.FormValue("suche")), Groups: r.FormValue("art") == "gruppen"}
	var err error
	data.Entries, data.Simulated, err = r.server.Admin.SearchDirectory(r.Context(), data.Text, data.Groups)
	if err != nil {
		data.Problem = err.Error()
	}
	return r.renderAdmin(http.StatusOK, "verzeichnis", "verzeichnis",
		"Vorgesetzte und Gruppen nachschlagen. Die Suche liest nur und zeigt höchstens 50 Treffer.", data)
}

func (r *request) testMail() error {
	to := r.PostFormValue("to")
	message := "Die Testnachricht ist an " + to + " gesendet."
	err := r.server.Admin.TestMail(r.Context(), r.user, to)
	if problem, ok := correctable(err); ok {
		message = problem.Message
	} else if err != nil {
		return err
	}
	return r.redirect("/verwaltung/mail", message)
}

type outboxRow struct {
	model.Message
	CanSend bool
}

func (r *request) outbox() error {
	messages, err := r.server.Admin.Outbox(r.Context())
	if err != nil {
		return err
	}
	var rows []outboxRow
	for _, message := range messages {
		rows = append(rows, outboxRow{message, message.Status == model.MessageStored || message.Status == model.MessageFailed})
	}
	return r.renderAdmin(http.StatusOK, "postausgang", "postausgang",
		"Alle internen Nachrichten. Ist der Versand ausgeschaltet, bleiben sie hier gespeichert.", rows)
}

func (r *request) resend() error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return &tickets.Error{Code: tickets.NotFound, Message: "Diese Nachricht gibt es nicht"}
	}
	if err := r.server.Admin.Resend(r.Context(), r.user, id); err != nil {
		return err
	}
	return r.redirect("/verwaltung/postausgang", "Die Nachricht wird in Kürze gesendet.")
}

type databaseData struct {
	Form    form
	Path    string
	Version string
}

const databaseHelp = "Die Verbindung steht in der Konfigurationsdatei, nicht in der Datenbank. Nach dem Speichern muss der Dienst neu gestartet werden."

func (r *request) databaseData() (data databaseData, err error) {
	db := r.server.Database
	if db == nil {
		return data, nil
	}
	data.Path = db.Path
	if data.Version, err = db.Version(r.Context()); err != nil {
		return data, err
	}
	data.Form.Fields, err = db.Form()
	return data, err
}

func (r *request) database() error {
	data, err := r.databaseData()
	if err != nil {
		return err
	}
	return r.renderAdmin(http.StatusOK, "datenbank", "datenbank", databaseHelp, data)
}

func (r *request) saveDatabase() error {
	if r.server.Database == nil {
		return &tickets.Error{Code: tickets.Conflict, Message: "Im Demo-Modus gibt es keine Datenbank"}
	}
	values, err := r.values()
	if err != nil {
		return err
	}
	save := values["action"] == "save"
	delete(values, "action")
	err = r.server.Admin.TestDatabase(r.Context(), r.user, r.server.Database, values, save)
	if problem, ok := correctable(err); ok {
		data, err := r.databaseData()
		if err != nil {
			return err
		}
		data.Form = r.refill(data.Form.Fields, problem)
		return r.renderAdmin(http.StatusUnprocessableEntity, "datenbank", "datenbank", databaseHelp, data)
	}
	if err != nil {
		return err
	}
	if save {
		return r.redirect("/verwaltung/datenbank", "Verbindung geprüft und gespeichert. Bitte den Dienst neu starten.")
	}
	return r.redirect("/verwaltung/datenbank", "Die Verbindung funktioniert. Es wurde nichts gespeichert.")
}

func (r *request) demoPage() error {
	return r.renderAdmin(http.StatusOK, "demo", "demo", "Hilfen für die Vorführung.", r.server.Demo)
}

func (r *request) loadDemo() error {
	if err := r.server.LoadDemo(r.Context()); err != nil {
		return err
	}
	return r.redirect("/verwaltung/demo", "Die Beispieldaten sind geladen.")
}

type logData struct {
	Text string
	Rows []admin.LogRow
}

func (r *request) auditLog() error {
	text := r.FormValue("suche")
	rows, err := r.server.Admin.Log(r.Context(), text)
	if err != nil {
		return err
	}
	return r.renderAdmin(http.StatusOK, "protokoll", "protokoll", "Die neuesten 300 Treffer.", logData{text, rows})
}
