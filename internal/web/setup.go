package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

const (
	setupPath   = "/setup"
	setupCookie = "surrwerk_setup"
)

// setupGate is open while the installation has no administrator. It lets in one
// browser at a time: the one that has entered the latest code.
type setupGate struct {
	mu            sync.Mutex
	open          bool
	code, session string
	keep          func(code string) error
}

// newCode has 80 random bits, in groups that can be typed.
func newCode() string {
	text := rand.Text()[:16]
	return text[:4] + "-" + text[4:8] + "-" + text[8:12] + "-" + text[12:]
}

// OpenSetup starts the setup mode if there is no administrator yet. Every code
// goes to keep; an empty one means that the setup is over.
func (s *Server) OpenSetup(ctx context.Context, keep func(code string) error) (needed bool, err error) {
	if needed, err = s.Admin.PrepareSetup(ctx); err != nil {
		return false, err
	}
	s.setup.mu.Lock()
	defer s.setup.mu.Unlock()
	s.setup.open, s.setup.keep, s.setup.code = needed, keep, ""
	if needed {
		s.setup.code = newCode()
	}
	return needed, keep(s.setup.code)
}

// enter exchanges the code for a session. A code works once; the next one is
// for the case that the browser is closed in the middle.
func (g *setupGate) enter(code string) (session string, ok bool, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	code = strings.ToUpper(strings.TrimSpace(code))
	if !g.open || subtle.ConstantTimeCompare([]byte(code), []byte(g.code)) != 1 {
		return "", false, nil
	}
	next := newCode()
	if err := g.keep(next); err != nil {
		return "", false, err
	}
	g.code, g.session = next, rand.Text()
	return g.session, true, nil
}

func (g *setupGate) knows(session string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.open && session != "" && subtle.ConstantTimeCompare([]byte(session), []byte(g.session)) == 1
}

func (g *setupGate) isOpen() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.open
}

func (g *setupGate) close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.open {
		return
	}
	g.open, g.code, g.session = false, "", ""
	if err := g.keep(""); err != nil {
		slog.Warn("The file with the used setup code could not be removed", "error", err)
	}
}

// setupMode asks the database as long as the gate is open, because somebody can
// also create the administrator on the command line.
func (s *Server) setupMode(ctx context.Context) (bool, error) {
	if !s.setup.isOpen() {
		return false, nil
	}
	needed, err := s.Admin.SetupNeeded(ctx)
	if err == nil && !needed {
		s.setup.close()
	}
	return needed, err
}

// setupFirst shows nothing but the setup until it is completed, and only on the
// server itself.
func (s *Server) setupFirst(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, httpRequest *http.Request) {
		path := httpRequest.URL.Path
		always := strings.HasPrefix(path, "/static/") || path == "/healthz" || path == "/about" || strings.HasPrefix(path, "/about/")
		r := &request{Request: httpRequest, w: w, server: s}
		active, err := s.setupMode(r.Context())
		switch {
		case err != nil && !always:
			r.showError(err)
		case !active || always:
			next.ServeHTTP(w, httpRequest)
		case strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/scim/") || path == "/metrics":
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"title": http.StatusText(http.StatusServiceUnavailable),
				"status": http.StatusServiceUnavailable, "code": codeUnavailable, "detail": texts.SetupFirst.String()})
		case !callerAllowed(remoteAddress(r.RemoteAddr), ownAddresses(), nil):
			r.render(http.StatusForbidden, "error", texts.SetupTitle.In(r.lang()), texts.SetupOnlyHere.In(r.lang()))
		case path == setupPath || strings.HasPrefix(path, setupPath+"/"):
			next.ServeHTTP(w, httpRequest)
		default:
			http.Redirect(w, httpRequest, setupPath, http.StatusSeeOther)
		}
	})
}

func setupRoutes() []pageRoute {
	return []pageRoute{
		{"GET " + setupPath, (*request).setupStart},
		{"GET " + setupPath + "/{step}", (*request).setupPage},
		{"POST " + setupPath + "/{step}", (*request).saveSetup},
	}
}

// setupAccess lets in the browser with the code, or an administrator once the
// installation is complete.
func (s *Server) setupAccess(handler func(*request) error) http.HandlerFunc {
	later := s.page(allowed(model.ChangeSignInSettings, handler))
	return func(w http.ResponseWriter, httpRequest *http.Request) {
		if !s.setup.isOpen() {
			later(w, httpRequest)
			return
		}
		r := &request{Request: httpRequest, w: w, server: s}
		cookie, err := r.Cookie(setupCookie)
		if err != nil || !s.setup.knows(cookie.Value) {
			r.showSetupCode(http.StatusOK, "")
			return
		}
		if err := handler(r); err != nil {
			r.showError(err)
		}
	}
}

type setupCodeData struct{ Error, File string }

func (r *request) showSetupCode(status int, problem string) {
	r.render(status, "setupcode", texts.SetupTitle.In(r.lang()), setupCodeData{problem, SetupCodeFile(r.server.Admin.File.Path)})
}

// SetupCodeFile is where the one-time code waits: next to config.toml, in a
// folder that only administrators and the service account can read.
func SetupCodeFile(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "setup-code.txt")
}

// enterSetup checks the one-time code.
func (s *Server) enterSetup(w http.ResponseWriter, httpRequest *http.Request) {
	r := &request{Request: httpRequest, w: w, server: s}
	session, ok, err := s.setup.enter(r.PostFormValue("code"))
	if err != nil {
		r.showError(err)
		return
	}
	if !ok {
		r.showSetupCode(http.StatusUnauthorized, texts.SetupCodeWrong.In(r.lang()))
		return
	}
	http.SetCookie(w, &http.Cookie{Name: setupCookie, Value: session, Path: setupPath, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
	http.Redirect(w, httpRequest, setupPath, http.StatusSeeOther)
}

type setupLink struct {
	Key   admin.SetupStep
	Title texts.Text
	State string // done, here or todo
	Open  bool   // can be visited
}

type setupPerson struct {
	admin.SetupPerson
	Bad bool
}

// Has is for the check boxes of the template.
func (p setupPerson) Has(role model.Role) bool { return slices.Contains(p.Roles, role) }

type setupDepartment struct {
	admin.SetupDepartment
	Bad bool
}

type setupData struct {
	form
	Step   admin.SetupStep
	Steps  []setupLink
	Number int
	Back   admin.SetupStep
	First  bool // a new installation
	Notice string

	Known       bool // the installer has answered already
	Departments []setupDepartment
	Existing    []string
	People      []setupPerson
	Teams       []string // departments to choose from
	Roles       []model.Role
	Search      string
	Found       []directory.Entry
	Nobody      bool // the search has found nobody
	Address     string
	Database    string
	Encrypted   bool
	Review      admin.SetupReview
	Diff        []diffLine
	Path        string
	Result      admin.SetupResult
}

var setupTitles = map[admin.SetupStep]texts.Text{
	admin.SetupWelcome: texts.SetupWelcomeTitle, admin.SetupAdministrator: texts.SetupOwnerTitle, admin.SetupPasswords: texts.PasswordRules,
	admin.SetupDirectory: texts.ActiveDirectory, admin.SetupDepartments: texts.Departments, admin.SetupPeople: texts.UsersTitle, admin.SetupCheck: texts.SetupCheckTitle,
}

func (r *request) setupStart() error {
	draft, err := r.server.Admin.Setup(r.Context(), r.user)
	if err != nil {
		return err
	}
	return r.redirect(setupPath+"/"+string(admin.SetupSteps[min(draft.Reached, len(admin.SetupSteps)-1)]), "")
}

// setupStep returns the frame of a step that may be opened already.
func (r *request) setupStep() (data setupData, draft admin.Setup, err error) {
	step := admin.SetupStep(r.PathValue("step"))
	at := slices.Index(admin.SetupSteps, step)
	if at < 0 {
		return data, draft, &tickets.Error{Code: tickets.NotFound, Message: texts.PageUnknown}
	}
	if draft, err = r.server.Admin.Setup(r.Context(), r.user); err != nil {
		return data, draft, err
	}
	data = setupData{Step: step, Number: at + 1, First: r.server.setup.isOpen()}
	if at > 0 {
		data.Back = admin.SetupSteps[at-1]
	}
	for i, key := range admin.SetupSteps {
		link := setupLink{key, setupTitles[key], "todo", i <= draft.Reached}
		switch {
		case i == at:
			link.State = "here"
		case i < draft.Reached:
			link.State = "done"
		}
		data.Steps = append(data.Steps, link)
	}
	if at > draft.Reached {
		return data, draft, errTooEarly
	}
	return data, draft, nil
}

var errTooEarly = &tickets.Error{Code: tickets.Conflict, Message: texts.SetupIncomplete}

func (r *request) setupPage() error {
	data, draft, err := r.setupStep()
	if err == errTooEarly {
		return r.redirect(setupPath, "")
	}
	if err != nil {
		return err
	}
	return r.showSetup(http.StatusOK, data, draft)
}

// showSetup adds the content of the step. Whatever the caller has filled in
// already, such as rejected input, stays.
func (r *request) showSetup(status int, data setupData, draft admin.Setup) (err error) {
	service := r.server.Admin
	switch data.Step {
	case admin.SetupWelcome:
		cfg, err := service.File.Load()
		if err != nil {
			return err
		}
		data.Address, data.Encrypted = cfg.Server.Listen, cfg.Server.TLSCert != ""
		if r.server.Database != nil {
			data.Database = cfg.Database.Name + " (" + cfg.Database.Host + ")"
		}
	case admin.SetupAdministrator:
		if data.Fields == nil {
			data.Fields = service.SetupOwnerForm(draft, r.lang())
		}
	case admin.SetupPasswords:
		if data.Fields == nil {
			data.Fields, err = service.SetupRulesForm(draft, r.lang())
		}
	case admin.SetupDirectory:
		fields, known, problem := service.SetupDirectoryForm(r.Context(), draft, r.lang())
		if data.Fields == nil {
			data.Fields = fields
		}
		data.Known, err = known && draft.Directory == nil && data.Error == "", problem
	case admin.SetupDepartments:
		data.Existing, _, err = r.departments(admin.Setup{})
		if data.Departments == nil {
			list := draft.Departments
			if list == nil && len(data.Existing) == 0 {
				list = admin.SuggestDepartments(r.lang())
			}
			for _, d := range list {
				data.Departments = append(data.Departments, setupDepartment{d, false})
			}
		}
		data.Departments = append(data.Departments, make([]setupDepartment, 2)...)
	case admin.SetupPeople:
		var known int
		if data.Teams, known, err = r.departments(draft); err != nil {
			return err
		}
		if known > 0 {
			data.Existing = []string{texts.SetupAccounts.With(known).In(r.lang())}
		}
		data.Roles = model.AssignableRoles
		if data.People == nil {
			for _, p := range draft.People {
				data.People = append(data.People, setupPerson{p, false})
			}
		}
		data.People = append(data.People, make([]setupPerson, max(1, 3-len(data.People)))...)
	case admin.SetupCheck:
		data.Review, err = service.ReviewSetup(r.Context(), draft, r.lang())
		data.Path = service.File.Path
		if data.Review.Plan.Diff != "" {
			data.Diff = diffLines(data.Review.Plan.Diff)
		}
	}
	if err != nil {
		return err
	}
	r.render(status, "setup", setupTitles[data.Step].In(r.lang()), data)
	return nil
}

// departments returns the names of all departments, also of those in the draft,
// and the number of accounts.
func (r *request) departments(draft admin.Setup) (names []string, users int, err error) {
	err = r.server.Tickets.Store.View(r.Context(), func(tx *store.Tx) error {
		names = nil
		stored, err := tx.Departments.Find(store.Eq{"active": true})
		if err != nil {
			return err
		}
		for _, d := range stored {
			names = append(names, d.Name)
		}
		accounts, err := tx.Users.Find(nil)
		users = len(accounts)
		return err
	})
	for _, d := range draft.Departments {
		names = append(names, d.Name)
	}
	return names, users, err
}

// saveSetup handles all buttons of a step. Some only change the form.
func (r *request) saveSetup() error {
	data, draft, err := r.setupStep()
	if err == errTooEarly {
		return r.redirect(setupPath, "")
	}
	if err != nil {
		return err
	}
	values, err := r.values()
	if err != nil {
		return err
	}
	action, argument, _ := strings.Cut(values["action"], ":")
	delete(values, "action")
	service, ctx := r.server.Admin, r.Context()
	if action == "skip" {
		if err := service.SetupSkip(ctx, r.user, data.Step); err != nil {
			return err
		}
		return r.nextSetup(data)
	}
	switch data.Step {
	case admin.SetupWelcome:
		err = service.SaveSetup(ctx, r.user, data.Step, nil)
	case admin.SetupAdministrator:
		if data.First {
			err = service.SetupOwner(ctx, r.user, values)
		} else {
			err = service.SaveSetup(ctx, r.user, data.Step, nil)
		}
	case admin.SetupPasswords:
		err = service.SetupRules(ctx, r.user, values)
	case admin.SetupDirectory:
		if err = service.SetupConnection(ctx, r.user, values); err == nil && action == "test" {
			return r.testSetup(data)
		}
	case admin.SetupDepartments:
		data.Departments = r.postedDepartments()
		if action == "more" {
			return r.showSetup(http.StatusOK, data, draft)
		}
		var rows []admin.SetupDepartment
		for _, row := range data.Departments {
			rows = append(rows, row.SetupDepartment)
		}
		err = service.SetupDepartmentList(ctx, r.user, rows)
	case admin.SetupPeople:
		data.People = r.postedPeople()
		if action != "" {
			return r.editPeople(data, draft, action, argument)
		}
		var rows []admin.SetupPerson
		for _, row := range data.People {
			rows = append(rows, row.SetupPerson)
		}
		err = service.SetupPeopleList(ctx, r.user, rows)
	case admin.SetupCheck:
		return r.finishSetup(data, draft)
	}
	if problem, ok := correctable(err); ok {
		return r.refuseSetup(data, draft, problem)
	}
	if err != nil {
		return err
	}
	return r.nextSetup(data)
}

func (r *request) nextSetup(data setupData) error {
	return r.redirect(setupPath+"/"+string(admin.SetupSteps[data.Number]), "")
}

// refuseSetup shows the same step again with the input and the problem.
func (r *request) refuseSetup(data setupData, draft admin.Setup, problem *tickets.Error) error {
	data.Error, data.ErrorField = problem.In(r.lang()), problem.Field
	row, _, _ := strings.Cut(strings.TrimLeft(problem.Field, "dp"), "-")
	if at, err := strconv.Atoi(row); err == nil {
		if at < len(data.Departments) {
			data.Departments[at].Bad = true
		}
		if at < len(data.People) {
			data.People[at].Bad = true
		}
	}
	var fields []tickets.Field
	var err error
	switch data.Step {
	case admin.SetupAdministrator:
		fields = r.server.Admin.SetupOwnerForm(draft, r.lang())
	case admin.SetupPasswords:
		fields, err = r.server.Admin.SetupRulesForm(draft, r.lang())
	case admin.SetupDirectory:
		fields, _, err = r.server.Admin.SetupDirectoryForm(r.Context(), draft, r.lang())
	}
	if err != nil {
		return err
	}
	if fields != nil {
		data.form = r.refill(fields, problem)
	}
	return r.showSetup(http.StatusUnprocessableEntity, data, draft)
}

// testSetup tries the connection that was just saved, so that nobody has to
// enter the password of the service account again.
func (r *request) testSetup(data setupData) error {
	message, err := r.server.Admin.SetupTest(r.Context(), r.user)
	if err != nil {
		data.Error = texts.ConnectionTestFailed.With(err).In(r.lang())
	} else {
		data.Notice = message.In(r.lang())
	}
	draft, err := r.server.Admin.Setup(r.Context(), r.user)
	if err != nil {
		return err
	}
	return r.showSetup(http.StatusOK, data, draft)
}

// postedRows returns the numbers of the rows in the form.
func (r *request) postedRows(prefix string) (rows []int) {
	for i := range 200 {
		if r.PostForm.Has(prefix + strconv.Itoa(i) + "-name") {
			rows = append(rows, i)
		}
	}
	return rows
}

func (r *request) postedDepartments() []setupDepartment {
	list := []setupDepartment{} // not nil: an empty list replaces the suggestions
	for _, i := range r.postedRows("d") {
		row := "d" + strconv.Itoa(i) + "-"
		list = append(list, setupDepartment{admin.SetupDepartment{Name: r.PostForm.Get(row + "name"), Development: r.PostForm.Get(row+"development") == "true"}, false})
	}
	return slices.DeleteFunc(list, func(d setupDepartment) bool { return strings.TrimSpace(d.Name) == "" })
}

func (r *request) postedPeople() []setupPerson {
	list := []setupPerson{}
	for _, i := range r.postedRows("p") {
		value := func(name string) string { return strings.TrimSpace(r.PostForm.Get("p" + strconv.Itoa(i) + "-" + name)) }
		person := admin.SetupPerson{Name: value("name"), Username: value("username"), Email: value("email"), Department: value("department"),
			Type: model.AccountType(value("type"))}
		for _, role := range r.PostForm["p"+strconv.Itoa(i)+"-roles"] {
			person.Roles = append(person.Roles, model.Role(role))
		}
		list = append(list, setupPerson{person, false})
	}
	return slices.DeleteFunc(list, func(p setupPerson) bool { return p.Name == "" && p.Username == "" })
}

// editPeople changes the table without checking or saving it.
func (r *request) editPeople(data setupData, draft admin.Setup, action, argument string) error {
	data.Search = r.PostFormValue("search")
	if action == "add" {
		login, name, _ := strings.Cut(argument, "|")
		data.People = append(data.People, setupPerson{admin.SetupPerson{Name: name, Username: strings.ToLower(login), Type: model.AccountDomain}, false})
	}
	if action == "more" {
		data.People = append(data.People, make([]setupPerson, 3)...)
	} else {
		var err error
		if data.Found, err = r.server.Admin.SetupSearch(r.Context(), r.user, data.Search); err != nil {
			data.Error = texts.Say(r.lang(), err)
		} else if len(data.Found) == 0 {
			data.Nobody = true
		}
	}
	return r.showSetup(http.StatusOK, data, draft)
}

// finishSetup makes everything take effect and signs the first administrator in.
func (r *request) finishSetup(data setupData, draft admin.Setup) error {
	result, err := r.server.Admin.FinishSetup(r.Context(), r.user)
	if problem, ok := correctable(err); ok {
		return r.refuseSetup(data, draft, problem)
	}
	if err != nil {
		return err
	}
	if result.First {
		r.server.setup.close()
		http.SetCookie(r.w, &http.Cookie{Name: setupCookie, Path: setupPath, MaxAge: -1, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
		r.server.startSession(r.w, r.Request, result.Owner)
		r.user = result.Owner
	}
	r.render(http.StatusOK, "setupdone", texts.SetupDone.In(r.lang()), result)
	return nil
}

func (r *request) closeIntroduction() error {
	if err := r.server.Admin.CloseIntroduction(r.Context(), r.user); err != nil {
		return err
	}
	return r.redirect("/tickets", "")
}

// Unconfigured answers while there is no configuration file, for example after
// an installation with the MSI alone.
func Unconfigured() (http.Handler, error) {
	parsed, err := parsePages(embedded)
	if err != nil {
		return nil, err
	}
	s := &Server{pages: parsed}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServerFS(embedded))
	mux.HandleFunc("/", func(w http.ResponseWriter, httpRequest *http.Request) {
		r := &request{Request: httpRequest, w: w, server: s}
		r.render(http.StatusServiceUnavailable, "unconfigured", texts.SetupTitle.In(r.lang()), nil)
	})
	return secure(mux), nil
}
