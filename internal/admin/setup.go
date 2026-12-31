package admin

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/config"
	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/password"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// SetupStep is a page of the setup guide.
type SetupStep string

// The steps in their order. The end is not a step, because nobody can go back to it.
const (
	SetupWelcome       SetupStep = "welcome"
	SetupAdministrator SetupStep = "administrator"
	SetupPasswords     SetupStep = "passwords"
	SetupDirectory     SetupStep = "directory"
	SetupDepartments   SetupStep = "departments"
	SetupPeople        SetupStep = "people"
	SetupCheck         SetupStep = "check"
)

// SetupSteps lists the steps.
var SetupSteps = []SetupStep{SetupWelcome, SetupAdministrator, SetupPasswords, SetupDirectory, SetupDepartments, SetupPeople, SetupCheck}

// Setup is what somebody has entered in the guide so far. It waits in the
// database, encrypted, until the last step. Nothing takes effect before that,
// and a restart loses nothing.
type Setup struct {
	Reached     int               // position of the furthest step
	Owner       SetupPerson       // the first administrator
	Rules       map[string]string // for passwords; nil keeps the present ones
	Directory   map[string]string // settings, with an encrypted password; nil keeps the present ones
	Departments []SetupDepartment
	People      []SetupPerson
}

// SetupDepartment is a new department.
type SetupDepartment struct {
	Name        string
	Development bool
}

// SetupPerson is a new account.
type SetupPerson struct {
	Name, Username, Email, Department string
	Type                              model.AccountType
	Roles                             []model.Role
	Hash                              string // of the password, only for the first administrator
}

// Entries in the table of the settings that are not settings.
const (
	setupDraft        = "setup.draft"
	setupCompleted    = "setup.completed"
	setupIntroduction = "setup.introduction" // ID of the administrator who has not closed it yet
)

// maxSetupRows keeps the draft smaller than its column.
const maxSetupRows = 50

func readEntry(tx *store.Tx, key string) (string, error) {
	entry, err := store.One(tx.Settings, store.Eq{"name": key})
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	}
	return entry.Value, err
}

func removeEntry(tx *store.Tx, key string) error {
	entry, err := store.One(tx.Settings, store.Eq{"name": key})
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return tx.Settings.Delete(entry.ID)
}

func anyAdministrator(tx *store.Tx) (bool, error) {
	users, err := tx.Users.Find(store.Eq{"active": true})
	return slices.ContainsFunc(users, func(u model.User) bool { return u.Has(model.RoleAdmin) }), err
}

// setupNeeded is true until the first administrator exists. Once the setup was
// completed, it never returns, whatever happens to the accounts.
func setupNeeded(tx *store.Tx) (bool, error) {
	completed, err := readEntry(tx, setupCompleted)
	if err != nil || completed != "" {
		return false, err
	}
	exists, err := anyAdministrator(tx)
	return !exists && err == nil, err
}

// PrepareSetup reports whether the program has to start with the setup. A system
// that already has an administrator counts as set up from now on.
func (s *Service) PrepareSetup(ctx context.Context) (needed bool, err error) {
	err = s.Store.Update(ctx, func(tx *store.Tx) error {
		var exists bool
		if needed, err = setupNeeded(tx); err != nil {
			return err
		}
		if exists, err = anyAdministrator(tx); err != nil || !exists {
			return err
		}
		return storeSetting(tx, setupCompleted, "true")
	})
	return needed, err
}

// SetupNeeded reports whether the setup is still open.
func (s *Service) SetupNeeded(ctx context.Context) (needed bool, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		needed, err = setupNeeded(tx)
		return err
	})
	return needed, err
}

// maySetUp lets in administrators, and everybody whom the web server has let in
// with the one-time code while there is no administrator.
func maySetUp(tx *store.Tx, actor model.User) error {
	if actor.Has(model.RoleAdmin) {
		return nil
	}
	needed, err := setupNeeded(tx)
	if err == nil && !needed {
		return onlyAdministrators(actor)
	}
	return err
}

func (s *Service) loadSetup(tx *store.Tx) (draft Setup, err error) {
	stored, err := readEntry(tx, setupDraft)
	if err != nil || stored == "" {
		return draft, err
	}
	content, err := s.Secrets.Decrypt(stored)
	if err == nil {
		err = json.Unmarshal([]byte(content), &draft)
	}
	if err != nil { // the key in config.toml was replaced
		slog.Warn("The unfinished setup cannot be read and starts again", "error", err)
		return Setup{}, nil
	}
	return draft, nil
}

// Setup returns what was entered so far.
func (s *Service) Setup(ctx context.Context, actor model.User) (draft Setup, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		if err := maySetUp(tx, actor); err != nil {
			return err
		}
		draft, err = s.loadSetup(tx)
		return err
	})
	return draft, err
}

// SaveSetup changes the draft and marks the step as done.
func (s *Service) SaveSetup(ctx context.Context, actor model.User, step SetupStep, enter func(tx *store.Tx, draft *Setup) error) error {
	return s.Store.Update(ctx, func(tx *store.Tx) error {
		if _, err := tx.Next("lock:admin"); err != nil {
			return err
		}
		if err := maySetUp(tx, actor); err != nil {
			return err
		}
		draft, err := s.loadSetup(tx)
		if err != nil {
			return err
		}
		if enter != nil {
			if err := enter(tx, &draft); err != nil {
				return err
			}
		}
		draft.Reached = max(draft.Reached, slices.Index(SetupSteps, step)+1)
		content, err := json.Marshal(draft)
		if err != nil {
			return err
		}
		return storeSetting(tx, setupDraft, s.Secrets.Encrypt(string(content)))
	})
}

// SetupOwnerForm asks for the first administrator.
func (s *Service) SetupOwnerForm(draft Setup, l texts.Language) []tickets.Field {
	return append(accountFields(draft.Owner, l),
		tickets.Field{Name: "password", Label: texts.Password.In(l), Kind: tickets.NewPasswordField, Required: draft.Owner.Hash == ""})
}

func accountFields(p SetupPerson, l texts.Language) []tickets.Field {
	return []tickets.Field{with(tickets.PersonField("name", texts.Name, l), p.Name),
		{Name: "username", Label: texts.UserName.In(l), Kind: tickets.TextField, Required: true, MaxLength: 64, Value: p.Username,
			Pattern: userNamePattern, Rule: texts.UserNameRule.In(l)},
		{Name: "email", Label: texts.Email.In(l), Kind: tickets.TextField, Value: p.Email, MaxLength: 200, Help: texts.EmailHelp.In(l)}}
}

// SetupOwner checks the first administrator. The password is stored only as a
// hash, and nobody has to change it later.
func (s *Service) SetupOwner(ctx context.Context, actor model.User, input map[string]string) error {
	draft, err := s.Setup(ctx, actor)
	if err != nil {
		return err
	}
	values, err := tickets.Check(s.SetupOwnerForm(draft, texts.Current()), input)
	if err != nil {
		return err
	}
	if err := checkEmail(values["email"]); err != nil {
		return err
	}
	hash := draft.Owner.Hash
	switch secret := input["password"]; {
	case secret != "":
		if hash, err = accounts.HashPassword(values["username"], secret); err != nil {
			return invalid("password", texts.Quote(err))
		}
	case values["username"] != draft.Owner.Username: // the rules compare both
		return invalid("password", texts.PleaseFillIn.With(texts.Password))
	}
	return s.SaveSetup(ctx, actor, SetupAdministrator, func(_ *store.Tx, draft *Setup) error {
		draft.Owner = SetupPerson{Name: values["name"], Username: values["username"], Email: values["email"], Type: model.AccountLocal,
			Roles: []model.Role{model.RoleAdmin}, Hash: hash}
		return nil
	})
}

// SetupRulesForm shows the entered rules, or the present ones.
func (s *Service) SetupRulesForm(draft Setup, l texts.Language) ([]tickets.Field, error) {
	fields, err := s.PasswordForm(l)
	return overlay(fields, draft.Rules), err
}

func overlay(fields []tickets.Field, values map[string]string) []tickets.Field {
	for i, field := range fields {
		if value, entered := values[field.Name]; entered && field.Kind != tickets.PasswordField {
			fields[i].Value = value
		}
	}
	return fields
}

// SetupRules checks the rules for passwords.
func (s *Service) SetupRules(ctx context.Context, actor model.User, input map[string]string) error {
	cfg, err := s.File.Load()
	if err != nil {
		return err
	}
	values, _, err := passwordChanges(cfg, texts.Current(), input)
	if err != nil {
		return err
	}
	return s.SaveSetup(ctx, actor, SetupPasswords, func(_ *store.Tx, draft *Setup) error {
		draft.Rules = values
		return nil
	})
}

// The answers to the question for Active Directory.
const (
	directoryMode = "mode"
	realDirectory = "directory"
	simulation    = "simulation"
)

// SetupDirectoryForm asks for the connection to Active Directory. Known reports
// whether the installer or an administrator has answered already.
func (s *Service) SetupDirectoryForm(ctx context.Context, draft Setup, l texts.Language) (fields []tickets.Field, known bool, err error) {
	var values settings.Values
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		answer, err := readEntry(tx, settings.LDAPSimulation)
		if err != nil {
			return err
		}
		known = answer != ""
		values, err = s.setupSettings(tx, draft)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	mode := tickets.Field{Name: directoryMode, Label: texts.SetupDirectoryQuestion.In(l), Kind: tickets.SelectField, Required: true, Value: simulation,
		Options: []tickets.Option{{Value: realDirectory, Label: texts.SetupDirectoryYes.In(l)}, {Value: simulation, Label: texts.SetupDirectoryNo.In(l)}}}
	if !values.Bool(settings.LDAPSimulation) {
		mode.Value = realDirectory
	} else if draft.Directory == nil {
		values[settings.ADLogin] = "true" // whoever connects AD wants to sign in with it
	}
	fields = []tickets.Field{mode}
	for _, field := range slices.Concat(s.settingFields(settings.LDAP, values, l), s.settingFields(settings.Access, values, l)) {
		if field.Name != settings.LDAPSimulation && (strings.HasPrefix(field.Name, "ldap.") || field.Name == settings.ADLogin) {
			fields = append(fields, field)
		}
	}
	return fields, known, nil
}

// setupSettings returns the settings as they will be after the setup.
func (s *Service) setupSettings(tx *store.Tx, draft Setup) (settings.Values, error) {
	values, err := settings.Load(tx)
	for key, value := range draft.Directory {
		values[key] = value
	}
	return values, err
}

// SetupConnection checks and keeps the connection to Active Directory.
func (s *Service) SetupConnection(ctx context.Context, actor model.User, input map[string]string) error {
	return s.SaveSetup(ctx, actor, SetupDirectory, func(tx *store.Tx, draft *Setup) error {
		values, err := s.setupSettings(tx, *draft)
		if err != nil {
			return err
		}
		if input[directoryMode] != realDirectory {
			draft.Directory = map[string]string{settings.LDAPSimulation: "true"}
			return nil
		}
		entered := map[string]string{settings.LDAPSimulation: "false"}
		for _, field := range slices.Concat(s.settingFields(settings.LDAP, values, texts.Current()), s.settingFields(settings.Access, values, texts.Current())) {
			value, given := input[field.Name]
			switch {
			case field.Name == settings.LDAPSimulation:
			case field.Name == settings.ADLogin:
				entered[field.Name] = strconv.FormatBool(value == "true")
			case !given:
			case field.Kind != tickets.PasswordField:
				entered[field.Name] = strings.TrimSpace(value)
			case value != "":
				entered[field.Name] = s.Secrets.Encrypt(value)
			default:
				entered[field.Name] = values[field.Name]
			}
		}
		for key, value := range entered {
			values[key] = value
		}
		if err := settings.Validate(values); err != nil {
			return invalid("", texts.Quote(err))
		}
		draft.Directory = entered
		return nil
	})
}

// SetupTest tries the entered connection. The text says what was tested.
func (s *Service) SetupTest(ctx context.Context, actor model.User) (texts.Text, error) {
	d, err := s.setupDirectory(ctx, actor)
	if err != nil {
		return "", err
	}
	if d.Simulated() {
		return texts.SimulationActive, nil
	}
	return texts.DirectoryOK, d.Check(ctx)
}

// SetupSearch finds people in the entered directory.
func (s *Service) SetupSearch(ctx context.Context, actor model.User, text string) ([]directory.Entry, error) {
	d, err := s.setupDirectory(ctx, actor)
	if err != nil || strings.TrimSpace(text) == "" {
		return nil, err
	}
	return d.FindUsers(ctx, strings.TrimSpace(text))
}

func (s *Service) setupDirectory(ctx context.Context, actor model.User) (directory.Directory, error) {
	var values settings.Values
	err := s.Store.View(ctx, func(tx *store.Tx) error {
		if err := maySetUp(tx, actor); err != nil {
			return err
		}
		draft, err := s.loadSetup(tx)
		if err != nil {
			return err
		}
		values, err = s.setupSettings(tx, draft)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.Connect(values)
}

// SuggestDepartments names the teams that receive tickets.
func SuggestDepartments(l texts.Language) (list []SetupDepartment) {
	for _, role := range tickets.Teams() {
		if role != model.RoleSupervisor { // a part in the process, not a department
			list = append(list, SetupDepartment{role.Label().In(l), role == model.RoleDevelopment})
		}
	}
	return list
}

// inRow says in which row of a table a problem is.
func inRow(prefix string, row int, err error) error {
	var problem *tickets.Error
	if !errors.As(err, &problem) {
		return err
	}
	return invalid(prefix+strconv.Itoa(row)+"-"+problem.Field, texts.SetupRow.With(row+1, problem.Message))
}

// SetupDepartmentList checks new departments. Rows without a name are left out.
func (s *Service) SetupDepartmentList(ctx context.Context, actor model.User, rows []SetupDepartment) error {
	return s.SaveSetup(ctx, actor, SetupDepartments, func(tx *store.Tx, draft *Setup) error {
		existing, err := tx.Departments.Find(nil)
		if err != nil {
			return err
		}
		draft.Departments = nil
		for i, row := range rows {
			if row.Name = strings.TrimSpace(row.Name); row.Name == "" {
				continue
			}
			if _, err := tickets.Check([]tickets.Field{tickets.ShortField("name", texts.Name, nil, texts.Current())}, map[string]string{"name": row.Name}); err != nil {
				return inRow("d", i, err)
			}
			same := func(name string) bool { return strings.EqualFold(name, row.Name) }
			if slices.ContainsFunc(existing, func(d model.Department) bool { return same(d.Name) }) ||
				slices.ContainsFunc(draft.Departments, func(d SetupDepartment) bool { return same(d.Name) }) {
				return inRow("d", i, invalid("name", texts.SetupTwice.With(row.Name)))
			}
			draft.Departments = append(draft.Departments, row)
		}
		return tooMany(len(draft.Departments))
	})
}

func tooMany(rows int) error {
	if rows > maxSetupRows {
		return invalid("", texts.SetupTooMany.With(maxSetupRows))
	}
	return nil
}

// SetupPeopleList checks new accounts. Empty rows are left out.
func (s *Service) SetupPeopleList(ctx context.Context, actor model.User, rows []SetupPerson) error {
	return s.SaveSetup(ctx, actor, SetupPeople, func(tx *store.Tx, draft *Setup) error {
		users, err := tx.Users.Find(nil)
		if err != nil {
			return err
		}
		draft.People = nil
		for i, row := range rows {
			if row.Name == "" && row.Username == "" {
				continue
			}
			row.Username, row.Hash = accounts.Name(row.Username), ""
			if row.Type != model.AccountDomain {
				row.Type = model.AccountLocal
			}
			values, err := tickets.Check(accountFields(row, texts.Current()), map[string]string{"name": row.Name, "username": row.Username, "email": row.Email})
			if err == nil {
				err = checkEmail(values["email"])
			}
			if err != nil {
				return inRow("p", i, err)
			}
			row.Name, row.Email = values["name"], values["email"]
			row.Roles = slices.DeleteFunc(slices.Clone(row.Roles), func(role model.Role) bool { return !slices.Contains(model.AssignableRoles, role) })
			same := func(other SetupPerson) bool { return other.Type == row.Type && other.Username == row.Username }
			if same(draft.Owner) || slices.ContainsFunc(draft.People, same) ||
				slices.ContainsFunc(users, func(u model.User) bool { return same(SetupPerson{Type: u.Type, Username: u.Username}) }) {
				return inRow("p", i, invalid("username", texts.SetupTwice.With(row.Username)))
			}
			draft.People = append(draft.People, row)
		}
		return tooMany(len(draft.People))
	})
}

// SetupSkip leaves out a step that can be done later in the administration.
func (s *Service) SetupSkip(ctx context.Context, actor model.User, step SetupStep) error {
	return s.SaveSetup(ctx, actor, step, func(_ *store.Tx, draft *Setup) error {
		switch step {
		case SetupDirectory:
			draft.Directory = nil
		case SetupDepartments:
			draft.Departments = nil
		case SetupPeople:
			draft.People = nil
		default:
			return invalid("", texts.SetupNotSkipped)
		}
		return nil
	})
}

// SetupReview shows everything before it takes effect.
type SetupReview struct {
	Details  []tickets.Detail
	Warnings []string
	Plan     config.Plan
}

// ReviewSetup describes what FinishSetup will do.
func (s *Service) ReviewSetup(ctx context.Context, draft Setup, l texts.Language) (review SetupReview, err error) {
	if _, review.Plan, err = s.setupRules(draft); err != nil {
		return review, err
	}
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		values, err := s.setupSettings(tx, draft)
		if err != nil {
			return err
		}
		users, err := tx.Users.Find(store.Eq{"active": true})
		if err != nil {
			return err
		}
		departments, err := tx.Departments.Find(store.Eq{"active": true})
		if err != nil {
			return err
		}
		review.Details = setupDetails(draft, values, review.Plan.Config.Passwords, l)
		for _, warning := range setupWarnings(draft, values, users, len(departments)) {
			review.Warnings = append(review.Warnings, warning.In(l))
		}
		return nil
	})
	return review, err
}

func setupDetails(draft Setup, values settings.Values, rules password.Policy, l texts.Language) (details []tickets.Detail) {
	add := func(label texts.Text, lines ...string) {
		if len(lines) == 0 {
			lines = []string{texts.SetupNothingNew.In(l)}
		}
		details = append(details, tickets.Detail{Label: label.In(l), Value: strings.Join(lines, "\n")})
	}
	if draft.Owner.Hash != "" {
		add(texts.SetupOwnerTitle, draft.Owner.Name+" ("+draft.Owner.Username+")")
	}
	var list []string
	for _, rule := range rules.Rules() {
		list = append(list, rule.Text.In(l))
	}
	add(texts.PasswordRules, list...)
	if values.Bool(settings.LDAPSimulation) {
		add(texts.ActiveDirectory, texts.SetupDirectoryNo.In(l))
	} else {
		add(texts.ActiveDirectory, values[settings.LDAPHost], values[settings.LDAPTargetOU])
	}
	list = nil
	for _, d := range draft.Departments {
		list = append(list, d.Name)
	}
	add(texts.Departments, list...)
	list = nil
	for _, p := range draft.People {
		var roles []string
		for _, role := range p.Roles {
			roles = append(roles, role.Label().In(l))
		}
		if roles == nil {
			roles = []string{texts.SetupNoRole.In(l)}
		}
		list = append(list, p.Name+" ("+p.Username+"): "+strings.Join(roles, ", "))
	}
	add(texts.UsersTitle, list...)
	return details
}

func setupWarnings(draft Setup, values settings.Values, users []model.User, departments int) (list []texts.Phrase) {
	for _, p := range append(slices.Clone(draft.People), draft.Owner) {
		users = append(users, model.User{Roles: p.Roles})
	}
	mapping := values.RolesByGroup()
	for _, role := range tickets.Teams() {
		mapped := false
		for _, given := range mapping {
			mapped = mapped || given == role
		}
		if !mapped && !slices.ContainsFunc(users, func(u model.User) bool { return u.Has(role) }) {
			list = append(list, texts.SetupRoleEmpty.With(role.Label()))
		}
	}
	if departments+len(draft.Departments) == 0 {
		list = append(list, texts.SetupNoDepartments)
	}
	if values.Bool(settings.LDAPSimulation) {
		list = append(list, texts.SetupSimulated)
	}
	if !values.Bool(settings.ADLogin) && slices.ContainsFunc(draft.People, func(p SetupPerson) bool { return p.Type == model.AccountDomain }) {
		list = append(list, texts.SetupDomainLogin)
	}
	return list
}

func (s *Service) setupRules(draft Setup) (log string, plan config.Plan, err error) {
	cfg, err := s.File.Load()
	if err != nil {
		return "", plan, err
	}
	values, entries, err := draft.Rules, []config.Change(nil), error(nil)
	if values != nil {
		if values, entries, err = passwordChanges(cfg, texts.Current(), draft.Rules); err != nil {
			return "", plan, err
		}
		log = changes(texts.PasswordRules.String(), false, passwordFields(cfg.Passwords, texts.Current()), values)
	}
	plan, err = s.File.Plan(entries...)
	return log, plan, err
}

// OneTimePassword is shown once to the administrator, who hands it over.
type OneTimePassword struct{ Name, Username, Password string }

// SetupResult is what the last page shows.
type SetupResult struct {
	First     bool // the setup of a new installation, not a later visit of the guide
	Owner     model.User
	Passwords []OneTimePassword
}

// FinishSetup makes the whole draft take effect. The configuration file comes
// first: if the database fails after that, repeating the step changes nothing twice.
func (s *Service) FinishSetup(ctx context.Context, actor model.User) (result SetupResult, err error) {
	draft, err := s.Setup(ctx, actor)
	if err != nil {
		return result, err
	}
	if draft.Reached < len(SetupSteps)-1 || !actor.Has(model.RoleAdmin) && draft.Owner.Hash == "" {
		return result, invalid("", texts.SetupIncomplete)
	}
	rulesLog, plan, err := s.setupRules(draft)
	if err != nil {
		return result, err
	}
	if _, err := s.File.Apply(plan); err != nil {
		return result, invalid("", texts.SetupFileFailed.With(err))
	}
	password.Use(plan.Config.Passwords)
	hashes := map[string]string{} // calculated before the transaction, because it takes long
	for _, p := range draft.People {
		if p.Type == model.AccountLocal {
			secret := password.Current().Generate()
			if hashes[p.Username], err = accounts.HashPassword(p.Username, secret); err != nil {
				return result, err
			}
			result.Passwords = append(result.Passwords, OneTimePassword{p.Name, p.Username, secret})
		}
	}
	err = s.Store.Update(ctx, func(tx *store.Tx) error {
		if _, err := tx.Next("lock:admin"); err != nil {
			return err
		}
		if err := maySetUp(tx, actor); err != nil {
			return err
		}
		if result.First, err = setupNeeded(tx); err != nil {
			return err
		}
		result.Owner = actor
		if result.First {
			if result.Owner, err = insertPerson(tx, draft.Owner, draft.Owner.Hash, false); err != nil {
				return err
			}
			if err := storeSetting(tx, setupIntroduction, strconv.FormatInt(result.Owner.ID, 10)); err != nil {
				return err
			}
		}
		if err := s.applySetup(tx, draft, hashes); err != nil {
			return err
		}
		if err := errors.Join(removeEntry(tx, setupDraft), storeSetting(tx, setupCompleted, "true")); err != nil {
			return err
		}
		for _, text := range []string{rulesLog, texts.LogSetup.With(len(draft.Departments), len(draft.People)).String()} {
			if text != "" {
				if err := tx.Log.Insert(&model.LogEntry{At: s.Now(), Actor: result.Owner.Name, Text: text}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return result, err
}

func (s *Service) applySetup(tx *store.Tx, draft Setup, hashes map[string]string) error {
	for key, value := range draft.Directory {
		if err := storeSetting(tx, key, value); err != nil {
			return err
		}
	}
	for _, d := range draft.Departments {
		if err := taken(tx.Departments.Insert(&model.Department{Name: d.Name, IsDevelopment: d.Development, Active: true}), d.Name); err != nil {
			return err
		}
	}
	for _, p := range draft.People {
		if _, err := insertPerson(tx, p, hashes[p.Username], true); err != nil {
			return err
		}
	}
	return nil
}

// taken explains that somebody else has used a name since it was entered.
func taken(err error, name string) error {
	if errors.Is(err, store.ErrConflict) {
		return invalid("", texts.SetupTwice.With(name))
	}
	return err
}

func insertPerson(tx *store.Tx, p SetupPerson, hash string, once bool) (model.User, error) {
	user := model.User{Type: p.Type, Username: p.Username, Name: p.Name, Email: p.Email, Department: p.Department, Roles: p.Roles, Active: true}
	if p.Type == model.AccountLocal {
		accounts.SetPassword(&user, hash, once)
	}
	return user, taken(accounts.Insert(tx, &user), p.Username)
}

// Introduction reports whether the short introduction waits for this person.
func (s *Service) Introduction(ctx context.Context, user model.User) (waits bool, err error) {
	if !user.Has(model.RoleAdmin) {
		return false, nil
	}
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		id, err := readEntry(tx, setupIntroduction)
		waits = id == strconv.FormatInt(user.ID, 10)
		return err
	})
	return waits, err
}

// CloseIntroduction hides the introduction for good.
func (s *Service) CloseIntroduction(ctx context.Context, actor model.User) error {
	return s.change(ctx, actor, func(tx *store.Tx) (string, error) { return "", removeEntry(tx, setupIntroduction) })
}

// ImportSettings stores the answers of the installer. It runs on the command
// line of the server, so there is no account to check.
func (s *Service) ImportSettings(ctx context.Context, input map[string]string) error {
	return s.Store.Update(ctx, func(tx *store.Tx) error {
		values, err := settings.Load(tx)
		if err != nil {
			return err
		}
		var names []string
		for key, value := range input {
			definition, known := settings.Find(key)
			if !known {
				return texts.Errorf(texts.FieldUnknown, key)
			}
			if definition.Kind == settings.Secret && value != "" {
				value = s.Secrets.Encrypt(value)
			}
			values[key] = value
			names = append(names, definition.Label.In(texts.Current()))
		}
		if err := settings.Validate(values); err != nil {
			return err
		}
		for key := range input {
			if err := storeSetting(tx, key, values[key]); err != nil {
				return err
			}
		}
		slices.Sort(names)
		return tx.Log.Insert(&model.LogEntry{At: s.Now(), Actor: texts.CommandLine.String(), Text: texts.LogSettingsImported.With(strings.Join(names, ", ")).String()})
	})
}
