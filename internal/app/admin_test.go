package app

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

var adminPages = []string{"users", "access", "role-profiles", "departments", "locations", "cost-centres", "devices",
	"process", "holidays", "ldap", "directory", "mail", "outbox", "api", "passwords", "database", "demo", "log"}

func TestAdministrationIsForAdministratorsOnly(t *testing.T) {
	server := startDemo(t)
	boss, hr := open(t, server, "admin"), open(t, server, "anna.keller")
	for _, page := range adminPages {
		boss.get("/admin/"+page, http.StatusOK, "</html>")
		hr.get("/admin/"+page, http.StatusForbidden, "only open to administrators")
	}
	for _, path := range []string{"process", "departments/new", "holidays/1/delete", "ldap/test", "mail/test",
		"database", "demo/laden", "outbox/1/send"} {
		hr.post("/admin/"+path, url.Values{}, http.StatusForbidden, "")
	}
	boss.get("/admin/missing", http.StatusNotFound, "")
	boss.get("/admin/users/999", http.StatusNotFound, "")
}

func TestAdministration_ListsAndLog(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	b.post("/admin/departments/new", url.Values{"name": {"Purchasing"}, "active": {"true"}}, http.StatusOK, "Purchasing")
	b.get("/new/onboarding", http.StatusOK, "Purchasing")
	b.post("/admin/departments/new", url.Values{"name": {"Purchasing"}}, http.StatusUnprocessableEntity, "already exists")
	b.post("/admin/devices/new", url.Values{"kind": {"laptop"}, "model": {"ThinkPad"}, "serial": {"only text"}, "status": {"in_stock"}},
		http.StatusUnprocessableEntity, "at least one digit")
	b.post("/admin/holidays/1/delete", nil, http.StatusOK, "deleted")
	b.post("/admin/locations/1/delete", nil, http.StatusForbidden, "only be deactivated")
	b.get("/admin/log?search=Purchasing", http.StatusOK, "Department “Purchasing” created")
}

func TestAdministration_EveryListEntryCanBeOpened(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	for _, section := range admin.Sections(texts.English) {
		b.get("/admin/"+section.Key+"/1", http.StatusOK, "</form>")
		b.get("/admin/"+section.Key+"/new", http.StatusOK, "</form>")
	}
}

func TestAdministration_SettingsAreCheckedAndSecretsHidden(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	b.get("/admin/mail", http.StatusOK, "Not set yet")
	form := url.Values{settings.SMTPPort: {"25"}, settings.SMTPSender: {"tickets@surrwerk.local"}, settings.SMTPPassword: {"top-secret-1"}}
	if page := b.post("/admin/mail", form, http.StatusOK, "A password is set"); strings.Contains(page, "top-secret-1") {
		t.Error("the page contains the password")
	}
	if page := b.get("/admin/log", http.StatusOK, "value hidden"); strings.Contains(page, "top-secret-1") {
		t.Error("the audit log contains the password")
	}
	form.Set(settings.SMTPPort, "99999")
	if page := b.post("/admin/mail", form, http.StatusUnprocessableEntity, "between 1 and 65535"); strings.Contains(page, "top-secret-1") {
		t.Error("the rejected form contains the password")
	}
	b.post("/admin/ldap/test", nil, http.StatusOK, "No connection")
}

func TestAdministration_LastAdministratorStays(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	b.post("/admin/users/1", url.Values{"name": {"Alex Admin"}, "username": {"admin"}, "active": {"true"}},
		http.StatusUnprocessableEntity, "At least one active local account")
	b.post("/admin/users/new", url.Values{"type": {"local"}, "name": {"Mia New"}, "username": {"mia.new"}, "password": {"short"}, "active": {"true"}},
		http.StatusUnprocessableEntity, "at least 12 characters")
	b.post("/admin/users/new", url.Values{"type": {"local"}, "name": {"Mia New"}, "username": {"mia.new"}, "password": {"quiet-river-lantern"},
		"role_hr": {"true"}, "active": {"true"}}, http.StatusOK, "Mia New")
}

func TestAdministration_DirectorySearch(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	b.get("/admin/directory?search=meier", http.StatusOK, "username=hans.meier&amp;type=domain")
	b.get("/admin/directory?kind=groups&search=gg_", http.StatusOK, "GG_Office")
	b.get("/admin/directory?search=nobody", http.StatusOK, "No results")
	b.get("/admin/users/new?name=Mia+New&username=mia.new", http.StatusOK, `value="mia.new"`)
}

func TestDemoReset(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	b.post("/admin/locations/new", url.Values{"name": {"South Plant"}, "active": {"true"}}, http.StatusOK, "South Plant")
	b.post("/admin/demo/load", nil, http.StatusOK, "sample data is loaded")
	if strings.Contains(b.get("/admin/locations", http.StatusOK, "Headquarters"), "South Plant") {
		t.Error("the reset kept a change")
	}
}

func TestEmptySystem_FirstAdministratorAndSamples(t *testing.T) {
	ctx := context.Background()
	data := store.NewMemory()
	box, err := secret.NewBox(secret.NewKey())
	if err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return now }
	program, err := New(Options{Store: data, Secrets: box, Now: clock, Directory: FromSettings(data, box)})
	if err != nil {
		t.Fatal(err)
	}
	service := &accounts.Service{Store: data, Now: clock, Directory: FromSettings(data, box)}
	password, err := service.EnsureAdmin(ctx, "Chef")
	if err != nil {
		t.Fatal(err)
	}
	if user, err := service.Login(ctx, model.AccountLocal, "chef", password, "192.0.2.1"); err != nil || !user.Has(model.RoleAdmin) {
		t.Fatalf("the first administrator cannot log in: %v", err)
	}
	if err := program.loadDemo(ctx); err != nil {
		t.Fatal(err)
	}
	if err := program.loadDemo(ctx); err == nil {
		t.Error("the samples were loaded into a system that already has cases")
	}
	// Without the simulation, a missing directory must be an error and never a pretended success.
	err = data.Update(ctx, func(tx *store.Tx) error {
		return tx.Settings.Insert(&model.Setting{Key: settings.LDAPSimulation, Value: "false"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := FromSettings(data, box)(ctx); err == nil {
		t.Error("the program fell back to the simulation")
	}
	err = data.Update(ctx, func(tx *store.Tx) error {
		for key, value := range map[string]string{settings.LDAPHost: "dc01.surrwerk.local", settings.LDAPBaseDN: "DC=surrwerk,DC=local",
			settings.LDAPTargetOU: "OU=Surrwerk,DC=surrwerk,DC=local", settings.LDAPBindUser: "svc", settings.LDAPPassword: box.Encrypt("dienst")} {
			if err := tx.Settings.Insert(&model.Setting{Key: key, Value: value}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if d, err := FromSettings(data, box)(ctx); err != nil || d.Simulated() {
		t.Errorf("complete settings do not lead to the real directory (error %v)", err)
	}
}

func TestWork_StopsWithTheContext(t *testing.T) {
	program, err := NewDemo(context.Background(), func() time.Time { return now }, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	program.Work(ctx, 5*time.Millisecond)
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Error("the worker stopped before the context ended")
	}
}

func TestAdministration_AccountTypes(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	b.post("/admin/users/new", url.Values{"type": {"local"}, "name": {"Mia New"}, "username": {"mia.new"}, "active": {"true"}},
		http.StatusUnprocessableEntity, "needs a password")
	b.post("/admin/users/new", url.Values{"type": {"domain"}, "name": {"Hans Meier"}, "username": {"hans.meier"}, "password": {"quiet-river-lantern"}, "active": {"true"}},
		http.StatusUnprocessableEntity, "has no password here")
	b.post("/admin/users/new", url.Values{"type": {"domain"}, "name": {"Hans Meier"}, "username": {"hans.meier"}, "role_it": {"true"}, "active": {"true"}},
		http.StatusOK, "User saved")
	b.post("/admin/users/new", url.Values{"type": {"local"}, "name": {"Hans Meier"}, "username": {"hans.meier"}, "password": {"quiet-river-lantern"}, "active": {"true"}},
		http.StatusUnprocessableEntity, "already exists")
	if page := b.get("/admin/users?type=domain", http.StatusOK, "hans.meier"); strings.Contains(page, "beat.huber") {
		t.Error("the filter shows a local account")
	}
	// Name and email of a domain account belong to Active Directory.
	if page := b.get("/admin/users/10", http.StatusOK, "Domain account"); strings.Contains(page, `name="email"`) || strings.Contains(page, `name="password"`) {
		t.Error("the form of a domain account offers fields that belong to Active Directory")
	}
	b.post("/admin/users/10", url.Values{"active": {"true"}, "role_hr": {"true"}}, http.StatusOK, "User saved")
	b.get("/admin/log?search=hans.meier", http.StatusOK, "Role: HR: No → Yes")
}

func TestLogin_OffersOnlyWhatIsSwitchedOn(t *testing.T) {
	server := startDemo(t)
	b := open(t, server, "")
	if page := b.get("/login", http.StatusOK, "Password"); strings.Contains(page, `name="method"`) {
		t.Error("the login page offers a choice although only local accounts work")
	}
	open(t, server, "admin").post("/admin/access", url.Values{settings.ADLogin: {"true"},
		settings.LoginAttempts: {"4"}, settings.LoginPause: {"30"}, settings.SessionIdle: {"60"}, settings.SessionHours: {"12"}}, http.StatusOK, "saved")
	b.get("/login", http.StatusOK, `name="method" value="domain" required`)
	b.post("/login", url.Values{"method": {"domain"}, "username": {"admin"}, "password": {"demo"}}, http.StatusUnauthorized, `value="domain" required checked`)
	b.post("/login", url.Values{"method": {"local"}, "username": {"admin"}, "password": {"demo"}}, http.StatusOK, "My tickets")
}
