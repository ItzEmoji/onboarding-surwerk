package app

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

var adminPages = []string{"benutzer", "zugang", "rollenprofile", "abteilungen", "standorte", "kostenstellen", "geraete",
	"prozess", "feiertage", "ldap", "mail", "postausgang", "api", "datenbank", "demo", "protokoll"}

func TestAdministrationIsForAdministratorsOnly(t *testing.T) {
	server := startDemo(t)
	boss, hr := open(t, server, "admin"), open(t, server, "anna.keller")
	for _, page := range adminPages {
		boss.get("/verwaltung/"+page, http.StatusOK, "</html>")
		hr.get("/verwaltung/"+page, http.StatusForbidden, "nur für Administratoren")
	}
	for _, path := range []string{"prozess", "abteilungen/neu", "feiertage/1/loeschen", "ldap/test", "mail/test",
		"datenbank", "demo/laden", "postausgang/1/senden"} {
		hr.post("/verwaltung/"+path, url.Values{}, http.StatusForbidden, "")
	}
	boss.get("/verwaltung/gibtsnicht", http.StatusNotFound, "")
	boss.get("/verwaltung/benutzer/999", http.StatusNotFound, "")
}

func TestAdministration_ListsAndLog(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	b.post("/verwaltung/abteilungen/neu", url.Values{"name": {"Einkauf"}, "active": {"true"}}, http.StatusOK, "Einkauf")
	b.get("/neu/eintritt", http.StatusOK, "Einkauf")
	b.post("/verwaltung/abteilungen/neu", url.Values{"name": {"Einkauf"}}, http.StatusUnprocessableEntity, "gibt es bereits")
	b.post("/verwaltung/geraete/neu", url.Values{"kind": {"Laptop"}, "model": {"ThinkPad"}, "serial": {"nur Text"}, "status": {"An Lager"}},
		http.StatusUnprocessableEntity, "mindestens einer Ziffer")
	b.post("/verwaltung/feiertage/1/loeschen", nil, http.StatusOK, "gelöscht")
	b.post("/verwaltung/standorte/1/loeschen", nil, http.StatusForbidden, "nur deaktiviert")
	b.get("/verwaltung/protokoll?suche=Einkauf", http.StatusOK, "Abteilung «Einkauf» angelegt")
}

func TestAdministration_SettingsAreCheckedAndSecretsHidden(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	b.get("/verwaltung/mail", http.StatusOK, "Noch nicht gesetzt")
	form := url.Values{settings.SMTPPort: {"25"}, settings.SMTPSender: {"tickets@surrwerk.local"}, settings.SMTPPassword: {"streng-geheim"}}
	if page := b.post("/verwaltung/mail", form, http.StatusOK, "Ein Passwort ist gesetzt"); strings.Contains(page, "streng-geheim") {
		t.Error("the page contains the password")
	}
	if page := b.get("/verwaltung/protokoll", http.StatusOK, "Wert verborgen"); strings.Contains(page, "streng-geheim") {
		t.Error("the audit log contains the password")
	}
	form.Set(settings.SMTPPort, "99999")
	if page := b.post("/verwaltung/mail", form, http.StatusUnprocessableEntity, "zwischen 1 und 65535"); strings.Contains(page, "streng-geheim") {
		t.Error("the rejected form contains the password")
	}
	b.post("/verwaltung/ldap/test", nil, http.StatusOK, "keine Verbindung")
}

func TestAdministration_LastAdministratorStays(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	b.post("/verwaltung/benutzer/1", url.Values{"name": {"Alex Admin"}, "username": {"admin"}, "active": {"true"}},
		http.StatusUnprocessableEntity, "mindestens eine aktive Person")
	b.post("/verwaltung/benutzer/neu", url.Values{"name": {"Mia Neu"}, "username": {"mia.neu"}, "password": {"kurz"}, "active": {"true"}},
		http.StatusUnprocessableEntity, "mindestens 8")
	b.post("/verwaltung/benutzer/neu", url.Values{"name": {"Mia Neu"}, "username": {"mia.neu"}, "password": {"lang-genug-1"},
		"role_HR": {"true"}, "active": {"true"}}, http.StatusOK, "Mia Neu")
}

func TestDemoReset(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	b.post("/verwaltung/standorte/neu", url.Values{"name": {"Werk Süd"}, "active": {"true"}}, http.StatusOK, "Werk Süd")
	b.post("/verwaltung/demo/laden", nil, http.StatusOK, "Beispieldaten sind geladen")
	if strings.Contains(b.get("/verwaltung/standorte", http.StatusOK, "Hauptsitz"), "Werk Süd") {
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
	program, err := New(Options{Store: data, Secrets: box, Now: clock, Directory: FromSettings(data)})
	if err != nil {
		t.Fatal(err)
	}
	service := &admin.Service{Store: data, Secrets: box, Now: clock, Directory: FromSettings(data)}
	password, err := service.EnsureAdmin(ctx, "Chef")
	if err != nil {
		t.Fatal(err)
	}
	if user, err := service.Login(ctx, "chef", password); err != nil || !user.Has(model.RoleAdmin) {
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
	if _, err := FromSettings(data)(ctx); err == nil {
		t.Error("the program fell back to the simulation")
	}
}

func TestWork_StopsWithTheContext(t *testing.T) {
	program, err := NewDemo(context.Background(), func() time.Time { return now })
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
