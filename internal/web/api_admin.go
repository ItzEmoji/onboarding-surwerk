package web

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
	"github.com/ItzEmoji/onboarding-surwerk/internal/version"
)

// admin is the person behind the token for the services of the administration.
// guardRole has checked the rights. The audit log names the token.
func (r *apiRequest) admin() model.User {
	user := r.owner
	user.Name = r.actor.Name()
	if r.token.Kind == model.ServiceToken {
		user.Roles = []model.Role{model.RoleAdmin}
	}
	return user
}

// Master data

const profilesKey = "role-profiles"

// collection is a section of the administration in the API. The fields are the
// ones of the form, so both have the same names and checks.
type collection struct {
	key, name     string
	deletes       bool
	sort, filters []string
}

var collections = []collection{
	{"departments", "departments", false, []string{"name", "id"}, []string{"active", "development"}},
	{"locations", "locations", false, []string{"name", "id"}, []string{"active"}},
	{"cost-centres", "costCentres", false, []string{"number", "name", "id"}, []string{"active"}},
	{profilesKey, "roleProfiles", false, []string{"name", "id"}, []string{"active", "requiresTraining"}},
	{"devices", "devices", false, []string{"serial", "model", "kind", "status", "id"}, []string{"kind", "status"}},
	{"holidays", "holidays", true, []string{"day", "name", "id"}, nil},
}

func (c collection) section() admin.Section {
	section, _ := admin.FindSection(texts.Current(), c.key)
	return section
}

// fieldValues turns form fields into JSON. Passwords have no value.
func fieldValues(fields []tickets.Field, linesAsList bool) map[string]any {
	object := map[string]any{}
	for _, field := range fields {
		switch field.Kind {
		case tickets.PasswordField, tickets.NewPasswordField:
		case tickets.SwitchField:
			object[field.Name] = field.Value == "true"
		case tickets.NumberField:
			number, _ := strconv.Atoi(field.Value) // stored values are checked
			object[field.Name] = number
		case tickets.LongField:
			object[field.Name] = field.Value
			if linesAsList {
				object[field.Name] = slices.DeleteFunc(strings.Split(field.Value, "\n"), func(line string) bool { return line == "" })
			}
		default:
			object[field.Name] = field.Value
		}
	}
	return object
}

func (c collection) entry(e admin.Entry) map[string]any {
	object := fieldValues(e.Fields, true)
	object["id"] = e.ID
	if c.key == profilesKey {
		object["requiresTraining"] = model.RoleProfile{Workshop: object["workshop"] == true, HighVoltage: object["highVoltage"] == true}.NeedsTraining()
	}
	return object
}

func (c collection) list(r *apiRequest) error {
	entries, err := r.server.Admin.Entries(r.Context(), c.section())
	if err != nil {
		return err
	}
	rows := listJSON(entries, c.entry)
	if c.key == profilesKey && r.URL.Query().Get("active") == "" { // only what can be chosen, as before
		rows = slices.DeleteFunc(rows, func(row map[string]any) bool { return row["active"] != true })
	}
	return writeList(r, listOf{c.name, c.sort, c.filters}, rows)
}

// answer shows an entry with its version.
func (c collection) answer(r *apiRequest, status int, id int64) error {
	fields, err := r.server.Admin.Form(r.Context(), c.section(), id)
	if err != nil {
		return err
	}
	r.setVersion(admin.Version(fields))
	writeJSON(r.w, status, c.entry(admin.Entry{ID: id, Fields: fields}))
	return nil
}

func (c collection) show(r *apiRequest) error {
	id, err := r.id()
	if err != nil {
		return err
	}
	return c.answer(r, http.StatusOK, id)
}

// entryValues reads an object whose values may be lists of texts.
func (r *apiRequest) entryValues() (map[string]string, error) {
	object, err := r.body()
	if err != nil {
		return nil, err
	}
	return joinLists(object)
}

func joinLists(object map[string]any) (map[string]string, error) {
	for name, value := range object {
		list, isList := value.([]any)
		if !isList {
			continue
		}
		var lines []string
		for _, entry := range list {
			text, isText := entry.(string)
			if !isText || strings.ContainsAny(text, "\r\n") {
				return nil, &tickets.Error{Code: tickets.Invalid, Field: name, Message: texts.APIValueKind.With(name)}
			}
			lines = append(lines, text)
		}
		object[name] = strings.Join(lines, "\n")
	}
	return plainValues(object)
}

func (c collection) create(r *apiRequest) error {
	values, err := r.entryValues()
	if err != nil {
		return err
	}
	id, err := r.server.Admin.Create(r.Context(), r.admin(), c.section(), values)
	if err != nil {
		return err
	}
	return c.answer(r, http.StatusCreated, id)
}

func (c collection) change(r *apiRequest) error {
	id, version, err := r.target()
	if err != nil {
		return err
	}
	values, err := r.entryValues()
	if err != nil {
		return err
	}
	if err := r.server.Admin.Change(r.Context(), r.admin(), c.section(), id, values, version); err != nil {
		return err
	}
	return c.answer(r, http.StatusOK, id)
}

// target reads what a change needs: the ID and the version.
func (r *apiRequest) target() (id int64, version string, err error) {
	if id, err = r.id(); err != nil {
		return id, "", err
	}
	version, err = r.version()
	return id, version, err
}

func (c collection) remove(r *apiRequest) error {
	id, version, err := r.target()
	if err != nil {
		return err
	}
	if err := r.server.Admin.Delete(r.Context(), r.admin(), c.section(), id, version); err != nil {
		return err
	}
	return r.nothing()
}

// Users

type userJSON struct {
	ID                 int64             `json:"id"`
	Type               model.AccountType `json:"type"`
	Username           string            `json:"username"`
	Name               string            `json:"name"`
	Email              string            `json:"email"`
	Department         string            `json:"department"`
	Roles              []model.Role      `json:"roles"`
	MappedRoles        []model.Role      `json:"mappedRoles"`
	LinkedTo           int64             `json:"linkedTo"`
	Active             bool              `json:"active"`
	MayEnter           bool              `json:"mayEnter"`
	MustChangePassword bool              `json:"mustChangePassword"`
	LastSignInAt       *time.Time        `json:"lastSignInAt"`
}

func newUser(u model.User) userJSON {
	mapped := []model.Role{}
	for _, role := range model.AssignableRoles {
		if u.Mapped(role) {
			mapped = append(mapped, role)
		}
	}
	return userJSON{u.ID, u.Type, u.Username, u.Name, u.Email, u.Department, listJSON(u.Roles, same), mapped, u.LinkedTo, u.Active, u.MayEnter(),
		u.MustChangePassword, moment(u.LastLoginAt)}
}

func (r *apiRequest) listUsers() error {
	users, err := r.server.Admin.Users(r.Context(), 0)
	if err != nil {
		return err
	}
	return writeList(r, listOf{"users", []string{"name", "username", "type", "lastSignInAt", "id"}, []string{"type", "active", "username", "roles"}},
		listJSON(users, newUser))
}

func userSection() admin.Section {
	section, _ := admin.FindSection(texts.Current(), "users")
	return section
}

func (r *apiRequest) answerUser(status int, id int64) error {
	users, err := r.server.Admin.Users(r.Context(), id)
	if err != nil {
		return err
	}
	fields, err := r.server.Admin.Form(r.Context(), userSection(), id)
	if err != nil {
		return err
	}
	r.setVersion(admin.Version(fields))
	writeJSON(r.w, status, newUser(users[0]))
	return nil
}

func (r *apiRequest) showUser() error {
	id, err := r.id()
	if err != nil {
		return err
	}
	return r.answerUser(http.StatusOK, id)
}

// userValues translates the list of roles into the check boxes of the form.
func (r *apiRequest) userValues() (map[string]string, error) {
	object, err := r.body()
	if err != nil {
		return nil, err
	}
	if given, present := object["roles"]; present {
		list, isList := given.([]any)
		if !isList {
			return nil, &tickets.Error{Code: tickets.Invalid, Field: "roles", Message: texts.APIRoles.With(roleNames())}
		}
		for _, role := range model.AssignableRoles {
			object["role_"+string(role)] = slices.Contains(list, any(string(role)))
		}
		for _, role := range list {
			if name, isText := role.(string); !isText || !slices.Contains(model.AssignableRoles, model.Role(name)) {
				return nil, &tickets.Error{Code: tickets.Invalid, Field: "roles", Message: texts.APIRoles.With(roleNames())}
			}
		}
		delete(object, "roles")
	}
	if linked, present := object["linkedTo"]; present {
		object["linked_to"] = linked
		delete(object, "linkedTo")
	}
	return plainValues(object)
}

// requireForUser checks the sensitive fields, which have permissions of their own.
// The linked account counts as a role, because it opens the tickets of that person.
func (r *apiRequest) requireForUser(values map[string]string) error {
	for name := range values {
		var err error
		switch {
		case name == "password" && values[name] != "":
			err = r.require(model.SetPasswords)
		case name == "active":
			err = r.require(model.DeactivateUsers)
		case name == "linked_to", strings.HasPrefix(name, "role_"):
			err = r.require(model.ChangeRoles)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func roleNames() string {
	var names []string
	for _, role := range model.AssignableRoles {
		names = append(names, string(role))
	}
	return strings.Join(names, ", ")
}

func (r *apiRequest) createUser() error {
	values, err := r.userValues()
	if err != nil {
		return err
	}
	for name, value := range values { // what a new user has anyway needs no permission of its own
		if name == "active" && value == "true" || strings.HasPrefix(name, "role_") && value != "true" {
			delete(values, name)
		}
	}
	if err := r.requireForUser(values); err != nil {
		return err
	}
	id, err := r.server.Admin.Create(r.Context(), r.admin(), userSection(), values)
	if err != nil {
		return err
	}
	return r.answerUser(http.StatusCreated, id)
}

func (r *apiRequest) changeUser() error {
	id, version, err := r.target()
	if err != nil {
		return err
	}
	values, err := r.userValues()
	if err != nil {
		return err
	}
	if err := r.requireForUser(values); err != nil {
		return err
	}
	if err := r.server.Admin.Change(r.Context(), r.admin(), userSection(), id, values, version); err != nil {
		return err
	}
	return r.answerUser(http.StatusOK, id)
}

func (r *apiRequest) endUserSessions() error {
	id, err := r.id()
	if err != nil {
		return err
	}
	if err := r.server.Admin.EndSessions(r.Context(), r.admin(), id); err != nil {
		return err
	}
	return r.nothing()
}

func (r *apiRequest) removeUserPicture() error {
	id, err := r.id()
	if err != nil {
		return err
	}
	if err := r.server.Pictures.RemoveFor(r.Context(), r.admin(), id); err != nil {
		return err
	}
	return r.nothing()
}

type directoryEntryJSON struct {
	Name  string `json:"name"`
	Login string `json:"login"`
}

func (r *apiRequest) searchDirectory() error {
	query := r.URL.Query()
	kind := query.Get("kind")
	if kind != "" && kind != "people" && kind != "groups" {
		return &tickets.Error{Code: tickets.Invalid, Field: "kind", Message: texts.UnknownValue.With("kind", kind)}
	}
	found, simulated, err := r.server.Admin.SearchDirectory(r.Context(), strings.TrimSpace(query.Get("search")), kind == "groups")
	if err != nil {
		return &tickets.Error{Code: codeUnavailable, Message: texts.Quote(err)}
	}
	writeJSON(r.w, http.StatusOK, map[string]any{"simulated": simulated,
		"entries": listJSON(found, func(e directory.Entry) directoryEntryJSON { return directoryEntryJSON{e.Name, e.Login} })})
	return nil
}

// Settings

type settingsJSON struct {
	Group   settings.Group  `json:"group"`
	Values  map[string]any  `json:"values"`
	Secrets map[string]bool `json:"secrets"` // whether they are set; nobody can read them
}

func (r *apiRequest) group() (settings.Group, error) {
	group := settings.Group(r.PathValue("group"))
	if !slices.Contains(admin.Groups(), group) {
		return "", apiProblem(tickets.NotFound, texts.SectionUnknown)
	}
	return group, nil
}

func (r *apiRequest) listSettings() error {
	writeJSON(r.w, http.StatusOK, map[string]any{"groups": admin.Groups()})
	return nil
}

func (r *apiRequest) showSettings() error {
	group, err := r.group()
	if err != nil {
		return err
	}
	fields, err := r.server.Admin.ReadSettings(r.Context(), group, texts.Current())
	if err != nil {
		return err
	}
	secrets, err := r.server.Admin.SecretsSet(r.Context(), group)
	if err != nil {
		return err
	}
	r.setVersion(admin.Version(fields))
	writeJSON(r.w, http.StatusOK, settingsJSON{group, fieldValues(fields, false), secrets})
	return nil
}

// databaseReady refuses the connection settings in demo mode, as the page does.
func (r *apiRequest) databaseReady(group settings.Group) error {
	if group == admin.DatabaseGroup && r.server.Database == nil {
		return apiProblem(tickets.Conflict, texts.DemoNoDatabase)
	}
	return nil
}

func (r *apiRequest) changeSettings() error {
	group, err := r.group()
	if err != nil {
		return err
	}
	version, err := r.version()
	if err != nil {
		return err
	}
	values, err := r.entryValues()
	if err != nil {
		return err
	}
	if err := r.databaseReady(group); err != nil {
		return err
	}
	if err := r.server.Admin.ChangeSettings(r.Context(), r.admin(), group, values, version); err != nil {
		return err
	}
	if !r.may(permissionsOfSettings[group].view) {
		return r.nothing()
	}
	return r.showSettings()
}

func (r *apiRequest) previewSettings() error {
	group, err := r.group()
	if err != nil {
		return err
	}
	values, err := r.entryValues()
	if err != nil {
		return err
	}
	if err := r.databaseReady(group); err != nil {
		return err
	}
	diff, err := r.server.Admin.PreviewSettings(r.Context(), r.admin(), group, values)
	if err != nil {
		return err
	}
	writeJSON(r.w, http.StatusOK, map[string]string{"diff": diff})
	return nil
}

// testSettings tests the stored connection. A failed test is an answer, not an error.
func (r *apiRequest) testSettings() error {
	group, err := r.group()
	if err != nil {
		return err
	}
	values := map[string]string{}
	if group == settings.Mail {
		if values, err = r.values("to"); err != nil {
			return err
		}
	}
	var message texts.Phrase
	switch group {
	case settings.LDAP:
		message, err = r.server.Admin.TestDirectory(r.Context())
	case settings.SSO:
		message, err = texts.SSOReachable, r.server.SSO.Test(r.Context())
	case settings.Mail:
		message, err = texts.TestSentTo.With(values["to"]), r.server.Admin.TestMail(r.Context(), r.admin(), values["to"])
	case admin.DatabaseGroup:
		message, err = texts.DatabaseWorks, r.databaseReady(group)
		if err == nil {
			_, err = r.server.Admin.PreviewSettings(r.Context(), r.admin(), group, nil)
		}
	default:
		return apiProblem(tickets.NotFound, texts.NothingToTest)
	}
	if err != nil {
		message = texts.Quote(err)
	}
	writeJSON(r.w, http.StatusOK, map[string]any{"ok": err == nil, "message": message.In(texts.Current())})
	return nil
}

// Tokens

type tokenJSON struct {
	ID             int64              `json:"id"`
	Kind           model.TokenKind    `json:"kind"`
	Name           string             `json:"name"`
	Owner          string             `json:"owner"`
	Permissions    []model.Permission `json:"permissions"`
	AllowedFrom    []string           `json:"allowedFrom"`
	HRConfirmation bool               `json:"hrConfirmation"`
	CreatedAt      *time.Time         `json:"createdAt"`
	ExpiresAt      *time.Time         `json:"expiresAt"`
	LastUsedAt     *time.Time         `json:"lastUsedAt"`
	Revoked        bool               `json:"revoked"`
}

func newToken(t accounts.OwnedToken) tokenJSON {
	return tokenJSON{t.ID, t.Kind, t.Name, t.Owner, listJSON(t.Permissions, same), listJSON(t.AllowedFrom, same), t.HRConfirmation,
		moment(t.CreatedAt), moment(t.ExpiresAt), moment(t.LastUsedAt), t.Revoked}
}

func (r *apiRequest) tokens(ownerID int64) error {
	tokens, err := r.server.Accounts.Tokens(r.Context(), ownerID)
	if err != nil {
		return err
	}
	return writeList(r, listOf{"tokens", []string{"createdAt", "expiresAt", "lastUsedAt", "name"}, []string{"kind", "revoked"}}, listJSON(tokens, newToken))
}

func (r *apiRequest) listTokens() error { return r.tokens(0) }

// createToken makes a token that can never do more than the present one.
func (r *apiRequest) createToken(kind model.TokenKind) error {
	object, err := r.body()
	if err != nil {
		return err
	}
	token := model.APIToken{Kind: kind}
	list := func(name string) (values []string, err error) {
		given, _ := object[name].([]any)
		if object[name] != nil && given == nil {
			return nil, &tickets.Error{Code: tickets.Invalid, Field: name, Message: texts.APIListOfTexts.With(name)}
		}
		for _, entry := range given {
			text, isText := entry.(string)
			if !isText {
				return nil, &tickets.Error{Code: tickets.Invalid, Field: name, Message: texts.APIListOfTexts.With(name)}
			}
			values = append(values, text)
		}
		delete(object, name)
		return values, nil
	}
	permissions, err := list("permissions")
	if err != nil {
		return err
	}
	for _, permission := range permissions {
		token.Permissions = append(token.Permissions, model.Permission(permission))
	}
	if token.AllowedFrom, err = list("allowedFrom"); err != nil {
		return err
	}
	known := []string{"name", "days"}
	if kind == model.ServiceToken {
		known = append(known, "hrConfirmation")
	}
	for name := range object {
		if !slices.Contains(known, name) {
			return &tickets.Error{Code: tickets.Invalid, Field: name, Message: texts.FieldUnknown.With(name)}
		}
	}
	values, err := plainValues(object)
	if err != nil {
		return err
	}
	token.Name, token.HRConfirmation = values["name"], values["hrConfirmation"] == "true"
	days := accounts.DefaultTokenDays
	if values["days"] != "" {
		days, _ = strconv.Atoi(values["days"]) // 0 is refused
	}
	owner := r.owner
	owner.Name = r.actor.Name()
	secret, created, err := r.server.Accounts.CreateTokenWith(r.Context(), r.token, owner, token, days)
	if err != nil {
		return tokenProblem(err)
	}
	writeJSON(r.w, http.StatusCreated, struct {
		tokenJSON
		Token string `json:"token"`
	}{newToken(accounts.OwnedToken{APIToken: created, Owner: r.owner.Name}), secret})
	return nil
}

func (r *apiRequest) createServiceToken() error { return r.createToken(model.ServiceToken) }

func forbidden(text texts.Text) error { return apiProblem(tickets.Forbidden, text) }

func (r *apiRequest) createSCIMToken() error {
	owner := r.owner
	owner.Name = r.actor.Name()
	secret, err := r.server.Accounts.CreateSCIMToken(r.Context(), owner)
	if err != nil {
		return err
	}
	writeJSON(r.w, http.StatusCreated, map[string]string{"token": secret})
	return nil
}

func (r *apiRequest) revokeToken() error {
	id, err := r.id()
	if err != nil {
		return err
	}
	if err := r.server.Accounts.RevokeToken(r.Context(), r.admin(), id); err != nil {
		return err
	}
	return r.nothing()
}

// Operation

type logJSON struct {
	ID         int64      `json:"id"`
	At         *time.Time `json:"at"`
	Actor      string     `json:"actor"`
	CaseNumber string     `json:"caseNumber"`
	Element    string     `json:"element"`
	Text       string     `json:"text"`
}

func (r *apiRequest) showLog() error {
	entries, err := r.server.Admin.Log(r.Context(), r.URL.Query().Get("search"))
	if err != nil {
		return err
	}
	return writeList(r, listOf{"entries", []string{"at", "actor", "caseNumber", "id"}, []string{"actor", "caseNumber"}},
		listJSON(entries, func(e admin.LogRow) logJSON {
			return logJSON{e.ID, moment(e.At), e.Actor, e.CaseNumber, e.Element, e.Text}
		}))
}

type messageJSON struct {
	ID        int64               `json:"id"`
	To        []string            `json:"to"`
	Cc        []string            `json:"cc"`
	Subject   string              `json:"subject"`
	Body      string              `json:"body"`
	Status    model.MessageStatus `json:"status"`
	Attempts  int                 `json:"attempts"`
	Error     string              `json:"error"`
	CreatedAt *time.Time          `json:"createdAt"`
	SentAt    *time.Time          `json:"sentAt"`
}

func (r *apiRequest) listOutbox() error {
	messages, err := r.server.Admin.Outbox(r.Context())
	if err != nil {
		return err
	}
	return writeList(r, listOf{"messages", []string{"createdAt", "sentAt", "status", "subject", "id"}, []string{"status"}},
		listJSON(messages, func(m model.Message) messageJSON {
			return messageJSON{m.ID, listJSON(m.To, same), listJSON(m.Cc, same), m.Subject, m.Body, m.Status, m.Attempts, m.Error, moment(m.CreatedAt), moment(m.SentAt)}
		}))
}

func (r *apiRequest) resendMessage() error {
	id, err := r.id()
	if err != nil {
		return err
	}
	if err := r.server.Admin.Resend(r.Context(), r.admin(), id); err != nil {
		return err
	}
	return r.nothing()
}

func (r *apiRequest) loadDemo() error {
	if err := r.server.LoadDemo(r.Context()); err != nil {
		return err
	}
	return r.nothing()
}

type statusJSON struct {
	Version       string     `json:"version"`
	Demo          bool       `json:"demo"`
	SchemaVersion string     `json:"schemaVersion"`
	Time          *time.Time `json:"time"`
}

// showStatus answers only if the database does, because the token is in there.
func (r *apiRequest) showStatus() error {
	status := statusJSON{Version: version.Version, Demo: r.server.Demo, Time: moment(r.server.Tickets.Now())}
	if r.server.Database != nil {
		var err error
		if status.SchemaVersion, err = r.server.Database.Version(r.Context()); err != nil {
			return err
		}
	}
	writeJSON(r.w, http.StatusOK, status)
	return nil
}
