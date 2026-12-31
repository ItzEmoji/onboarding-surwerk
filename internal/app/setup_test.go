package app

import (
	"context"
	"html"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	onboarding "github.com/ItzEmoji/onboarding-surwerk"
	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/config"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/password"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

// installation is a new system whose data survives a restart of the program.
type installation struct {
	*testing.T
	data    store.Store
	box     *secret.Box
	file    *config.File
	program *App
	code    string
	browser browser
}

func install(t *testing.T) *installation {
	t.Helper()
	t.Cleanup(func() { password.Use(password.Default()) })
	key := secret.NewKey()
	box, err := secret.NewBox(key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	content := strings.Replace(string(onboarding.ConfigExample), `secret_key = ""`, `secret_key = "`+key+`"`, 1)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	i := &installation{T: t, data: store.NewMemory(), box: box, file: &config.File{Path: path}}
	i.start()
	return i
}

func (i *installation) start() (needed bool) {
	i.Helper()
	var err error
	i.program, err = New(Options{Store: i.data, Secrets: i.box, Now: func() time.Time { return now }, File: i.file,
		Directory: FromSettings(i.data, i.box), Connect: Connect(i.data, i.box)})
	if err != nil {
		i.Fatal(err)
	}
	needed, err = i.program.OpenSetup(context.Background(), func(code string) error { i.code = code; return nil })
	if err != nil {
		i.Fatal(err)
	}
	server := httptest.NewServer(i.program.Handler)
	i.Cleanup(server.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		i.Fatal(err)
	}
	i.browser = browser{i.T, &http.Client{Jar: jar}, server.URL}
	return needed
}

func (i *installation) enter() {
	i.Helper()
	i.browser.post("/setup", url.Values{"code": {i.code}}, http.StatusOK, "Step ")
}

const ownerPassword = "correct horse battery"

func (i *installation) owner() {
	i.Helper()
	i.browser.post("/setup/welcome", nil, http.StatusOK, "Who is the administrator?")
	i.browser.post("/setup/administrator", url.Values{"name": {"Mia Berger"}, "username": {"mia"}, "email": {"mia@surrwerk.local"},
		"password": {ownerPassword}}, http.StatusOK, "Rules for passwords")
}

func rules(length string) url.Values {
	return url.Values{"min_length": {length}, "require_digit": {"true"}, "block_common": {"true"}, "block_username": {"true"}}
}

func (i *installation) user(name string) (user model.User) {
	i.Helper()
	err := i.data.View(context.Background(), func(tx *store.Tx) (err error) {
		user, err = store.One(tx.Users, store.Eq{"username": name})
		return err
	})
	if err != nil {
		i.Fatal(err)
	}
	return user
}

func TestSetup_CompleteRunWithARestartInTheMiddle(t *testing.T) {
	i := install(t)
	i.browser.get("/tickets", http.StatusOK, "One-time code")
	i.enter()
	i.owner()
	i.browser.post("/setup/passwords", rules("14"), http.StatusOK, "Connect to Active Directory?")

	if !i.start() { // the program restarts
		t.Fatal("the unfinished setup was forgotten")
	}
	i.browser.get("/setup/administrator", http.StatusOK, "One-time code")
	i.enter()
	page := i.browser.get("/setup/administrator", http.StatusOK, "Mia Berger")
	if strings.Contains(page, ownerPassword) || !strings.Contains(i.browser.get("/setup/passwords", http.StatusOK, ""), `value="14"`) {
		t.Error("the restart lost an answer, or the page shows the password")
	}
	i.browser.post("/setup/directory", url.Values{"mode": {"simulation"}}, http.StatusOK, "Facility services")
	i.browser.post("/setup/departments", url.Values{"d0-name": {"Finance"}, "d1-name": {"E-Motors"}, "d1-development": {"true"}, "d2-name": {""}},
		http.StatusOK, "Who works with the tickets?")
	people := url.Values{"p0-name": {"Anna Keller"}, "p0-username": {"anna"}, "p0-type": {"local"}, "p0-department": {"Finance"}, "p0-roles": {"hr", "finance"},
		"p1-name": {"Reto Frei"}, "p1-username": {"RETO"}, "p1-type": {"domain"}, "p1-roles": {"it"}, "p2-name": {""}, "p2-username": {""}}
	review := i.browser.post("/setup/people", people, http.StatusOK, "Is everything right?")
	for _, text := range []string{"Mia Berger (mia)", "E-Motors", "Nobody has the role Facility services", "only simulated", "require_digit = true", "min_length = 14"} {
		if !strings.Contains(html.UnescapeString(review), text) {
			t.Errorf("the check does not show %q", text)
		}
	}
	if strings.Contains(review, "Nobody has the role IT") {
		t.Error("the check does not count the new users")
	}
	if exists, err := i.program.accounts.HasAdministrator(context.Background()); err != nil || exists {
		t.Error("something took effect before the last step")
	}

	done := i.browser.post("/setup/check", nil, http.StatusOK, "The setup is complete")
	once := regexp.MustCompile(`<kbd id="once-0">([^<]+)</kbd>`).FindStringSubmatch(done)
	if once == nil || strings.Contains(done, "once-1") {
		t.Fatal("the page must show exactly the password of the local user")
	}
	if cfg, err := i.file.Load(); err != nil || cfg.Passwords.MinLength != 14 || !cfg.Passwords.RequireDigit {
		t.Errorf("the rules are not in the file: %v", err)
	}
	i.browser.get("/tickets", http.StatusOK, "Five hints") // signed in without typing the password
	i.browser.post("/introduction/close", nil, http.StatusOK, "My tickets")
	if strings.Contains(i.browser.get("/tickets", http.StatusOK, ""), "Five hints") {
		t.Error("the introduction came back")
	}
	if owner, reto := i.user("mia"), i.user("reto"); owner.MustChangePassword || reto.Type != model.AccountDomain || !reto.Has(model.RoleIT) {
		t.Errorf("wrong accounts: %+v %+v", owner, reto)
	}
	anna, err := i.program.accounts.Login(context.Background(), model.AccountLocal, "anna", html.UnescapeString(once[1]), "192.0.2.1")
	if err != nil || !anna.MustChangePassword || anna.Department != "Finance" {
		t.Errorf("the one-time password does not work as it should: %v", err)
	}
	if i.code != "" {
		t.Error("the code was not removed")
	}

	if i.start() {
		t.Error("the setup opened a second time")
	}
	i.browser.get("/setup", http.StatusOK, "Password") // the login
}

func TestSetup_CodeWorksOnce(t *testing.T) {
	i := install(t)
	code := i.code
	i.browser.post("/setup", url.Values{"code": {"AAAA-BBBB-CCCC-DDDD"}}, http.StatusUnauthorized, "not valid")
	i.browser.get("/setup/administrator", http.StatusOK, "One-time code")
	i.browser.post("/setup/welcome", nil, http.StatusOK, "One-time code")
	i.browser.post("/setup", url.Values{"code": {" " + strings.ToLower(code) + "\n"}}, http.StatusOK, "Welcome to Surrwerk Tickets")
	other := i.browser
	other.client = &http.Client{}
	other.post("/setup", url.Values{"code": {code}}, http.StatusUnauthorized, "not valid")
	i.browser.get("/setup/check", http.StatusOK, "Welcome to Surrwerk Tickets") // too early
}

func TestSetup_OnlyOnTheServerItself(t *testing.T) {
	i := install(t)
	ask := func(method, path, address string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader("code="+i.code))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("X-Forwarded-For", "127.0.0.1")
		request.RemoteAddr = address
		answer := httptest.NewRecorder()
		i.program.Handler.ServeHTTP(answer, request)
		return answer
	}
	for _, path := range []string{"/", "/setup", "/login"} {
		if answer := ask("GET", path, "192.0.2.7:5000"); answer.Code != http.StatusForbidden || !strings.Contains(answer.Body.String(), "on the server itself") {
			t.Errorf("%s from another computer: %d", path, answer.Code)
		}
	}
	if answer := ask("POST", "/setup", "192.0.2.7:5000"); answer.Code != http.StatusForbidden || answer.Header().Get("Set-Cookie") != "" {
		t.Errorf("another computer used the code: %d", answer.Code)
	}
	if answer := ask("GET", "/api/v1/cases", "127.0.0.1:5000"); answer.Code != http.StatusServiceUnavailable {
		t.Errorf("the API answers %d during the setup", answer.Code)
	}
	if answer := ask("GET", "/healthz", "192.0.2.7:5000"); answer.Code != http.StatusOK {
		t.Errorf("/healthz answers %d", answer.Code)
	}
}

func TestSetup_StepsCanBeSkipped(t *testing.T) {
	i := install(t)
	i.enter()
	i.owner()
	i.browser.post("/setup/passwords", url.Values{"action": {"skip"}}, http.StatusUnprocessableEntity, "cannot be skipped")
	i.browser.post("/setup/passwords", rules("12"), http.StatusOK, "Active Directory")
	i.browser.post("/setup/directory", url.Values{"action": {"skip"}}, http.StatusOK, "Which departments")
	i.browser.post("/setup/departments", url.Values{"action": {"skip"}}, http.StatusOK, "Who works")
	i.browser.post("/setup/people", url.Values{"action": {"skip"}}, http.StatusOK, "There is no department yet")
	i.browser.post("/setup/check", nil, http.StatusOK, "You are signed in as Mia Berger")
	i.browser.get("/admin/ldap", http.StatusOK, "Simulation")
}

func TestSetup_WrongInputStays(t *testing.T) {
	i := install(t)
	i.enter()
	i.browser.post("/setup/welcome", nil, http.StatusOK, "administrator")
	form := url.Values{"name": {"Mia Berger"}, "username": {"mia"}, "password": {"short"}}
	if page := i.browser.post("/setup/administrator", form, http.StatusUnprocessableEntity, "Mia Berger"); strings.Contains(page, `value="short"`) {
		t.Error("the page repeats the password")
	}
	i.owner()
	i.browser.post("/setup/passwords", rules("7"), http.StatusUnprocessableEntity, "between 8 and 64")
	i.browser.post("/setup/passwords", rules("12"), http.StatusOK, "Active Directory")
	i.browser.post("/setup/directory", url.Values{"mode": {"directory"}, settings.LDAPHost: {"dc01.surrwerk.local"}, settings.LDAPPort: {"636"}},
		http.StatusUnprocessableEntity, "dc01.surrwerk.local")
	i.browser.post("/setup/directory", url.Values{"mode": {"simulation"}, "action": {"test"}}, http.StatusOK, "imulation")
	i.browser.post("/setup/directory", url.Values{"mode": {"simulation"}}, http.StatusOK, "Which departments")
	i.browser.post("/setup/departments", url.Values{"d0-name": {"Finance"}, "d1-name": {"finance"}}, http.StatusUnprocessableEntity, "Row 2")
	if page := i.browser.post("/setup/departments", url.Values{"d0-name": {"Finance"}, "action": {"more"}}, http.StatusOK, `value="Finance"`); strings.Contains(page, "Facility services") {
		t.Error("the suggestions came back")
	}
	i.browser.post("/setup/departments", url.Values{"d0-name": {"Finance"}}, http.StatusOK, "Who works")
	i.browser.post("/setup/people", url.Values{"p0-name": {"Mia"}, "p0-username": {"mia"}, "p0-type": {"local"}}, http.StatusUnprocessableEntity, "Row 1")
	i.browser.post("/setup/people", url.Values{"p0-name": {"Mia"}, "p0-username": {"mia"}, "p0-type": {"local"}, "action": {"add:reto.frei|Reto Frei"}},
		http.StatusOK, `value="reto.frei"`)
}

func TestSetup_TakesOverTheAnswersOfTheInstaller(t *testing.T) {
	i := install(t)
	service := &admin.Service{Store: i.data, Secrets: i.box, Now: func() time.Time { return now }}
	answers := map[string]string{settings.LDAPSimulation: "false", settings.LDAPHost: "dc01.surrwerk.local", settings.LDAPBaseDN: "DC=surrwerk,DC=local",
		settings.LDAPTargetOU: "OU=Surrwerk,DC=surrwerk,DC=local", settings.LDAPBindUser: "svc-tickets"}
	if err := service.ImportSettings(context.Background(), answers); err == nil {
		t.Error("an incomplete connection was accepted")
	}
	answers[settings.LDAPPassword] = "service secret"
	if err := service.ImportSettings(context.Background(), answers); err != nil {
		t.Fatal(err)
	}
	if err := service.ImportSettings(context.Background(), map[string]string{"ldap.unknown": "x"}); err == nil {
		t.Error("an unknown setting was accepted")
	}
	i.enter()
	i.owner()
	page := i.browser.post("/setup/passwords", rules("12"), http.StatusOK, "Already configured by the installer")
	if !strings.Contains(page, "dc01.surrwerk.local") || strings.Contains(page, "service secret") {
		t.Error("the page does not show the connection, or shows its password")
	}
	i.browser.post("/setup/directory", url.Values{"action": {"skip"}}, http.StatusOK, "Which departments")
	i.browser.post("/setup/departments", url.Values{"action": {"skip"}}, http.StatusOK, "Who works")
	i.browser.post("/setup/people", url.Values{"action": {"skip"}}, http.StatusOK, "dc01.surrwerk.local")
	i.browser.post("/setup/check", nil, http.StatusOK, "complete")
	i.browser.get("/admin/ldap", http.StatusOK, "dc01.surrwerk.local")
}

func TestSetup_AdministratorFromTheCommandLineEndsIt(t *testing.T) {
	i := install(t)
	i.enter()
	if _, err := (&accounts.Service{Store: i.data, Now: func() time.Time { return now }}).EnsureAdmin(context.Background(), "chef"); err != nil {
		t.Fatal(err)
	}
	i.browser.get("/setup/welcome", http.StatusOK, "Password")
	if i.code != "" {
		t.Error("the code still exists")
	}
}

// Even if all accounts are lost, nobody can set the system up again without
// access to the server.
func TestSetup_NeverOpensAgain(t *testing.T) {
	i := install(t)
	if _, err := (&accounts.Service{Store: i.data, Now: func() time.Time { return now }}).EnsureAdmin(context.Background(), "chef"); err != nil {
		t.Fatal(err)
	}
	if i.start() {
		t.Fatal("the setup is open although an administrator exists")
	}
	err := i.data.Update(context.Background(), func(tx *store.Tx) error {
		chef, err := store.One(tx.Users, store.Eq{"username": "chef"})
		if err != nil {
			return err
		}
		chef.Active = false
		return tx.Users.Update(chef)
	})
	if err != nil {
		t.Fatal(err)
	}
	if i.start() {
		t.Error("the setup opened again")
	}
}

func TestSetupGuide_LaterChangesOnlyWhatIsEntered(t *testing.T) {
	server := startDemo(t)
	open(t, server, "reto.frei").get("/setup", http.StatusForbidden, "")
	b := open(t, server, "admin")
	b.get("/admin/setup", http.StatusOK, "resets nothing")
	b.post("/setup/welcome", nil, http.StatusOK, "has an administrator already")
	b.post("/setup/administrator", nil, http.StatusOK, "Rules for passwords")
	b.post("/setup/passwords", url.Values{"min_length": {"12"}, "block_common": {"true"}, "block_username": {"true"}}, http.StatusOK, "Active Directory")
	b.post("/setup/directory", url.Values{"action": {"skip"}}, http.StatusOK, "Already there: Administration, Finance, Development")
	b.post("/setup/departments", url.Values{"d0-name": {"Sales"}}, http.StatusOK, "accounts exist already")
	b.post("/setup/people", url.Values{"action": {"skip"}}, http.StatusOK, "config.toml stays as it is")
	if strings.Contains(b.post("/setup/check", nil, http.StatusOK, "The changes are saved"), "One-time") {
		t.Error("the guide has created an account")
	}
	b.get("/admin/departments", http.StatusOK, "Sales")
	b.get("/admin/log", http.StatusOK, "1 new departments")
}

// The names of the setup are the same as in the sample data.
func TestSetup_SampleDataCanBeLoadedAfterwards(t *testing.T) {
	i := install(t)
	i.enter()
	i.owner()
	i.browser.post("/setup/passwords", rules("12"), http.StatusOK, "Active Directory")
	i.browser.post("/setup/directory", url.Values{"action": {"skip"}}, http.StatusOK, "Which departments")
	i.browser.post("/setup/departments", url.Values{"d0-name": {"Finance"}, "d1-name": {"Development"}, "d1-development": {"true"}}, http.StatusOK, "Who works")
	i.browser.post("/setup/people", url.Values{"p0-name": {"Anna Keller"}, "p0-username": {"anna.keller"}, "p0-type": {"local"}, "p0-roles": {"hr"}}, http.StatusOK, "Check")
	i.browser.post("/setup/check", nil, http.StatusOK, "complete")
	i.browser.post("/admin/demo/load", nil, http.StatusOK, "")
	i.browser.get("/admin/role-profiles", http.StatusOK, "Vehicle Engineering")
	var departments []model.Department
	err := i.data.View(context.Background(), func(tx *store.Tx) (err error) {
		departments, err = tx.Departments.Find(store.Eq{"name": "Finance"})
		return err
	})
	if err != nil || len(departments) != 1 {
		t.Errorf("%d departments with the same name, %v", len(departments), err)
	}
}
