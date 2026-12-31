package metrics

import (
	"context"
	"database/sql/driver"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

// broken is a database and a directory that do not answer.
type broken struct {
	store.Store
	directory.Directory
}

func (broken) View(context.Context, func(*store.Tx) error) error { return driver.ErrBadConn }

func (broken) Login(context.Context, string, string) (directory.Identity, error) {
	return directory.Identity{}, errors.New("LDAP Result Code 200: Network Error")
}

func (broken) Identity(context.Context, string) (directory.Identity, error) {
	return directory.Identity{}, directory.ErrNotFound
}

func (m *Metrics) text() string {
	recorder := httptest.NewRecorder()
	m.Handler().ServeHTTP(recorder, httptest.NewRequest("GET", "/metrics", nil))
	return recorder.Body.String()
}

func TestErrors_AreCountedAndTheRestStillAnswers(t *testing.T) {
	m := New(broken{}, time.Now)
	open := m.Directory(func(context.Context) (directory.Directory, error) { return broken{}, nil })
	d, err := open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = d.Login(t.Context(), "somebody", "secret")
	_, _ = d.Identity(t.Context(), "guid") // an answer, not an error
	_, _ = m.Directory(func(context.Context) (directory.Directory, error) { return nil, errors.New("no certificate") })(t.Context())
	m.Synced()
	m.text()
	text := m.text()
	for _, want := range []string{`surrwerk_ldap_errors_total{operation="sign_in"} 1`, `surrwerk_ldap_errors_total{operation="connect"} 1`,
		`surrwerk_ldap_errors_total{operation="read_identity"} 0`, "surrwerk_database_up 0", "surrwerk_ad_last_sync_timestamp_seconds "} {
		if !strings.Contains(text, want) {
			t.Errorf("%s is missing", want)
		}
	}
	if strings.Contains(text, "surrwerk_database_errors_total 0") {
		t.Error("the errors of the database are not counted")
	}
}

func TestStore_ErrorsOfTheProgramAreNoFailures(t *testing.T) {
	m := New(store.NewMemory(), time.Now)
	data := m.Store(store.NewMemory())
	_ = data.Update(t.Context(), func(*store.Tx) error { return store.ErrConflict })
	_ = data.View(t.Context(), func(*store.Tx) error { return store.ErrNotFound })
	if !strings.Contains(m.text(), "surrwerk_database_errors_total 0") {
		t.Error("a normal answer was counted as an error")
	}
}
