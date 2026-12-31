package web

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/scim"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

type adminLink struct {
	Key   string
	Title texts.Text
}

type adminGroup struct {
	Title texts.Text
	Links []adminLink
}

// adminLinks is the navigation of the administration.
func adminLinks() []adminGroup {
	return []adminGroup{
		{texts.People, []adminLink{{"users", texts.UsersTitle}, {"role-profiles", texts.RoleProfiles}, {"access", texts.ADLogin}, {"passwords", texts.PasswordRules}, {"sso", texts.SSOTitle}, {"scim", texts.SCIM}, {"pictures", texts.ProfilePictures}}},
		{texts.MasterData, []adminLink{{"departments", texts.Departments}, {"locations", texts.Locations}, {"cost-centres", texts.CostCentres},
			{"devices", texts.Devices}, {"holidays", texts.Holidays}}},
		{texts.Workflow, []adminLink{{"process", texts.Process}, {"mail", texts.Notifications}, {"outbox", texts.Outbox}}},
		{texts.System, []adminLink{{"setup", texts.SetupTitle}, {"language", texts.LanguageTitle}, {"ldap", texts.ActiveDirectory}, {"directory", texts.DirectorySearch}, {"api", texts.API}, {"tokens", texts.APITokens},
			{"database", texts.Database}, {"demo", texts.Demo}, {"log", texts.AuditLog}}},
	}
}

// adminData is the frame of every page in the administration and the profile.
type adminData struct {
	Base    string     // start of the addresses
	Area    texts.Text // name of the whole area
	Groups  []adminGroup
	Current string
	Title   string
	Help    string
	Content any
}

// allowed lets only people open a page whose roles include the permission. It is
// the same table as for the API, so both always agree.
func allowed(permission model.Permission, handler func(*request) error) func(*request) error {
	return allowedFor(func(*request) model.Permission { return permission }, handler)
}

func allowedFor(needs func(*request) model.Permission, handler func(*request) error) func(*request) error {
	return func(r *request) error {
		if permission := needs(r); !r.user.May(permission) && (permission.Known() || !isAdmin(r.user)) {
			return &tickets.Error{Code: tickets.Forbidden, Message: texts.AdminOnly}
		}
		return handler(r) // which answers 404 to an unknown section
	}
}

// inSection returns the permission for an action in the section of the address.
// The page of a section needs "view": everybody may list the role profiles, but
// not in the administration.
func inSection(action string) func(*request) model.Permission {
	return func(r *request) model.Permission {
		key := r.PathValue("section")
		permissions, isSettings := permissionsOfSettings[settings.Group(key)]
		switch {
		case !isSettings && r.PathValue("id") == "new" && action == "update":
			return model.On(key, "create")
		case !isSettings:
			return model.On(key, action)
		case action == "view":
			return permissions.view
		}
		return permissions.change
	}
}

func adminRoutes() []pageRoute {
	return []pageRoute{
		{"GET /admin", allowed(model.ListUsers, func(r *request) error { return r.redirect("/admin/users", "") })},
		{"GET /admin/setup", allowed(model.ListSettings, func(r *request) error { return r.redirect(setupPath, "") })},
		{"GET /admin/{section}", allowedFor(inSection("view"), (*request).adminSection)},
		{"POST /admin/{section}", allowedFor(inSection("update"), (*request).saveSettings)},
		{"GET /admin/{section}/{id}", allowedFor(inSection("view"), (*request).adminEntry)},
		{"POST /admin/{section}/{id}", allowedFor(inSection("update"), (*request).saveEntry)},
		{"POST /admin/{section}/{id}/delete", allowedFor(inSection("delete"), (*request).deleteEntry)},
		{"POST /admin/users/{id}/sessions", allowed(model.EndSessions, (*request).endSessions)},
		{"POST /admin/users/{id}/picture", allowed(model.RemovePictures, (*request).removePicture)},
		{"POST /admin/ldap/test", allowed(model.TestSignInSettings, (*request).testDirectory)},
		{"POST /admin/sso/test", allowed(model.TestSignInSettings, (*request).testSSO)},
		{"POST /admin/scim/token", allowed(model.CreateSCIMTokens, (*request).createSCIMToken)},
		{"GET " + serviceTokensPath, allowed(model.ListAllTokens, forTokens((*request).tokenPage, true))},
		{"POST " + serviceTokensPath, allowed(model.ManageOtherTokens, forTokens((*request).createToken, true))},
		{"POST " + serviceTokensPath + "/{id}/revoke", allowed(model.ManageOtherTokens, forTokens((*request).revokeToken, true))},
		{"GET /admin/directory", allowed(model.SearchDirectory, (*request).searchDirectory)},
		{"POST /admin/mail/test", allowed(model.TestNotifications, (*request).testMail)},
		{"GET /admin/outbox", allowed(model.ListOutbox, (*request).outbox)},
		{"POST /admin/outbox/{id}/send", allowed(model.SendMessages, (*request).resend)},
		{"GET /admin/passwords", allowed(model.ViewSignInSettings, (*request).passwordRules)},
		{"POST /admin/passwords", allowed(model.ChangeSignInSettings, (*request).planPasswordRules)},
		{"POST /admin/config/apply", allowed(model.ChangeDatabase, (*request).applyConfig)},
		{"GET /admin/database", allowed(model.ViewSettings, (*request).database)},
		{"POST /admin/database", allowed(model.ChangeDatabase, (*request).saveDatabase)},
		{"GET /admin/demo", allowed(model.LoadSamples, (*request).demoPage)},
		{"POST /admin/demo/load", allowed(model.LoadSamples, (*request).loadDemo)},
		{"GET /admin/log", allowed(model.ListLog, (*request).auditLog)},
	}
}

func (r *request) renderAdmin(status int, page, key string, help texts.Text, content any) error {
	title := texts.Text(key)
	for _, group := range adminLinks() {
		for _, link := range group.Links {
			if link.Key == key {
				title = link.Title
			}
		}
	}
	described := ""
	if help != "" {
		described = help.In(r.lang())
	}
	r.render(status, page, title.In(r.lang()), adminData{"/admin/", texts.Administration, adminLinks(), key, title.In(r.lang()), described, content})
	return nil
}

func errNoSection() error {
	return &tickets.Error{Code: tickets.NotFound, Message: texts.SectionUnknown}
}

func (r *request) section() (admin.Section, error) {
	section, ok := admin.FindSection(r.lang(), r.PathValue("section"))
	if !ok {
		return section, errNoSection()
	}
	return section, nil
}

// settingsGroup returns the group if the section consists of settings.
func settingsGroup(key string) (settings.Group, texts.Text, bool) {
	help, ok := map[settings.Group]texts.Text{
		settings.LDAP:      texts.SimulationHelp,
		settings.Rules:     texts.ProcessHelp,
		settings.Mail:      texts.MailHelp,
		settings.API:       texts.APIHelp,
		settings.Access:    texts.AccessHelp,
		settings.Pictures:  texts.PicturesHelp,
		settings.SSO:       texts.SSOHelp,
		settings.Interface: texts.LanguagePageHelp,
		settings.SCIM:      texts.SCIMHelp,
	}[settings.Group(key)]
	return settings.Group(key), help, ok
}

type settingsData struct {
	form
	Redirect string // for the registration at the SSO provider
	SCIM     string // the address for the identity system
	Secret   string // only right after a SCIM token was created
}

func (r *request) settingsData(content form) settingsData {
	return settingsData{form: content, Redirect: r.ssoRedirect(), SCIM: baseAddress(r.Request) + scim.Path}
}

// createSCIMToken shows the token in the answer itself, as for the API.
func (r *request) createSCIMToken() error {
	secret, err := r.server.Accounts.CreateSCIMToken(r.Context(), r.user, nil)
	if err != nil {
		return err
	}
	fields, err := r.server.Admin.SettingsForm(r.Context(), settings.SCIM, r.lang())
	if err != nil {
		return err
	}
	data := r.settingsData(form{Fields: fields})
	data.Secret = secret
	return r.renderAdmin(http.StatusOK, "settings", string(settings.SCIM), texts.SCIMHelp, data)
}

type listData struct {
	admin.Section
	Rows   []admin.Row
	Filter string
}

func (r *request) adminSection() error {
	if group, help, ok := settingsGroup(r.PathValue("section")); ok {
		fields, err := r.server.Admin.SettingsForm(r.Context(), group, r.lang())
		if err != nil {
			return err
		}
		return r.renderAdmin(http.StatusOK, "settings", string(group), help, r.settingsData(form{Fields: fields}))
	}
	section, err := r.section()
	if err != nil {
		return err
	}
	rows, err := r.server.Admin.Rows(r.Context(), section)
	if err != nil {
		return err
	}
	filter := r.FormValue("type")
	if filter != "" {
		rows = slices.DeleteFunc(rows, func(row admin.Row) bool { return row.Filter != filter })
	}
	return r.renderAdmin(http.StatusOK, "list", section.Key, "", listData{section, rows, filter})
}

// refill keeps the input after an error, except for passwords.
func (r *request) refill(fields []tickets.Field, problem *tickets.Error) form {
	filled := r.fill(fields, problem)
	for i := range filled.Fields {
		if kind := filled.Fields[i].Kind; kind == tickets.PasswordField || kind == tickets.NewPasswordField {
			filled.Fields[i].Value = ""
		}
	}
	return filled
}

func (r *request) saveSettings() error {
	group, help, ok := settingsGroup(r.PathValue("section"))
	if !ok {
		return errNoSection()
	}
	values, err := r.values()
	if err != nil {
		return err
	}
	err = r.server.Admin.SaveSettings(r.Context(), r.user, group, values)
	if problem, ok := correctable(err); ok {
		fields, err := r.server.Admin.SettingsForm(r.Context(), group, r.lang())
		if err != nil {
			return err
		}
		return r.renderAdmin(http.StatusUnprocessableEntity, "settings", string(group), help, r.settingsData(r.refill(fields, problem)))
	}
	if err != nil {
		return err
	}
	r.user.Language = r.chosen // the language of the installation may have changed
	return r.redirect("/admin/"+string(group), texts.SettingsSaved.In(r.lang()))
}

type entryData struct {
	admin.Section
	ID      int64
	Form    form
	Details []tickets.Detail
	Picture string
}

// entry reads the section and the ID. The ID "new" stands for a new entry.
func (r *request) entry() (data entryData, err error) {
	if data.Section, err = r.section(); err != nil {
		return data, err
	}
	if r.PathValue("id") != "new" {
		if data.ID, err = strconv.ParseInt(r.PathValue("id"), 10, 64); err != nil || data.ID < 1 {
			return data, &tickets.Error{Code: tickets.NotFound, Message: texts.EntryUnknown}
		}
	}
	if data.Form.Fields, err = r.server.Admin.Form(r.Context(), data.Section, data.ID); err != nil {
		return data, err
	}
	data.Details, err = r.server.Admin.Details(r.Context(), data.Section, data.ID)
	if err == nil && data.Key == "users" && data.ID != 0 {
		err = r.server.Tickets.Store.View(r.Context(), func(tx *store.Tx) error {
			user, err := tx.Users.Get(data.ID)
			data.Picture = user.PictureURL()
			return err
		})
	}
	return data, err
}

func (r *request) adminEntry() error {
	data, err := r.entry()
	if err != nil {
		return err
	}
	if data.ID == 0 { // the directory search hands over the names of a person
		for i, field := range data.Form.Fields {
			if (field.Kind == tickets.TextField || field.Kind == tickets.SelectField) && r.FormValue(field.Name) != "" {
				data.Form.Fields[i].Value = r.FormValue(field.Name)
			}
		}
	}
	return r.renderAdmin(http.StatusOK, "entry", data.Key, "", data)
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
		return r.renderAdmin(http.StatusUnprocessableEntity, "entry", data.Key, "", data)
	}
	if err != nil {
		return err
	}
	return r.redirect("/admin/"+data.Key, texts.SavedEnd.With(data.Singular).In(r.lang()))
}

func (r *request) deleteEntry() error {
	data, err := r.entry()
	if err != nil {
		return err
	}
	if err := r.server.Admin.Delete(r.Context(), r.user, data.Section, data.ID, admin.AnyVersion); err != nil {
		return err
	}
	return r.redirect("/admin/"+data.Key, texts.DeletedEnd.With(data.Singular).In(r.lang()))
}

func (r *request) testDirectory() error {
	message, err := r.server.Admin.TestDirectory(r.Context())
	if err != nil {
		return r.redirect("/admin/ldap", texts.ConnectionTestFailed.With(err).In(r.lang()))
	}
	return r.redirect("/admin/ldap", message.In(r.lang()))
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
	data := directoryData{Text: strings.TrimSpace(r.FormValue("search")), Groups: r.FormValue("kind") == "groups"}
	var err error
	data.Entries, data.Simulated, err = r.server.Admin.SearchDirectory(r.Context(), data.Text, data.Groups)
	if err != nil {
		data.Problem = texts.Say(r.lang(), err)
	}
	return r.renderAdmin(http.StatusOK, "directory", "directory",
		texts.DirectorySearchHelp, data)
}

func (r *request) testMail() error {
	to := r.PostFormValue("to")
	message := texts.TestSentTo.With(to).In(r.lang())
	err := r.server.Admin.TestMail(r.Context(), r.user, to)
	if problem, ok := correctable(err); ok {
		message = problem.In(r.lang())
	} else if err != nil {
		return err
	}
	return r.redirect("/admin/mail", message)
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
	return r.renderAdmin(http.StatusOK, "outbox", "outbox",
		texts.OutboxHelp, rows)
}

func (r *request) resend() error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return &tickets.Error{Code: tickets.NotFound, Message: texts.MessageUnknown}
	}
	if err := r.server.Admin.Resend(r.Context(), r.user, id); err != nil {
		return err
	}
	return r.redirect("/admin/outbox", texts.MessageSoon.In(r.lang()))
}

type databaseData struct {
	Form    form
	Path    string
	Version string
}

func (r *request) databaseData() (data databaseData, err error) {
	db := r.server.Database
	if db == nil {
		return data, nil
	}
	data.Path = r.server.Admin.File.Path
	if data.Version, err = db.Version(r.Context()); err != nil {
		return data, err
	}
	data.Form.Fields, err = r.server.Admin.DatabaseForm(r.lang())
	return data, err
}

func (r *request) database() error {
	data, err := r.databaseData()
	if err != nil {
		return err
	}
	return r.renderAdmin(http.StatusOK, "database", "database", texts.DatabaseHelp, data)
}

func (r *request) saveDatabase() error {
	if r.server.Database == nil {
		return &tickets.Error{Code: tickets.Conflict, Message: texts.DemoNoDatabase}
	}
	values, err := r.values()
	if err != nil {
		return err
	}
	save := values["action"] == "save"
	delete(values, "action")
	change, err := r.server.Admin.PlanDatabase(r.Context(), r.user, values)
	if problem, ok := correctable(err); ok {
		data, err := r.databaseData()
		if err != nil {
			return err
		}
		data.Form = r.refill(data.Form.Fields, problem)
		return r.renderAdmin(http.StatusUnprocessableEntity, "database", "database", texts.DatabaseHelp, data)
	}
	if err != nil {
		return err
	}
	if save {
		return r.reviewConfig("database", change)
	}
	return r.redirect("/admin/database", texts.DatabaseWorks.In(r.lang()))
}

func (r *request) demoPage() error {
	return r.renderAdmin(http.StatusOK, "demo", "demo", texts.DemoHelp, r.server.Demo)
}

func (r *request) loadDemo() error {
	if err := r.server.LoadDemo(r.Context()); err != nil {
		return err
	}
	return r.redirect("/admin/demo", texts.SampleLoaded.In(r.lang()))
}

type logData struct {
	Text string
	Rows []admin.LogRow
}

func (r *request) auditLog() error {
	text := r.FormValue("search")
	rows, err := r.server.Admin.Log(r.Context(), text)
	if err != nil {
		return err
	}
	return r.renderAdmin(http.StatusOK, "log", "log", texts.LogHelp, logData{text, rows})
}

func (r *request) endSessions() error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return &tickets.Error{Code: tickets.NotFound, Message: texts.EntryUnknown}
	}
	if err := r.server.Admin.EndSessions(r.Context(), r.user, id); err != nil {
		return err
	}
	return r.redirect("/admin/users", texts.SessionsEnded.In(r.lang()))
}
