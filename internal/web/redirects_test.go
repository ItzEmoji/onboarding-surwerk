package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOldAddresses_LeadToTheNewOnes(t *testing.T) {
	for old, want := range map[string]string{
		"/vorgaenge":                            "/cases",
		"/vorgaenge?suche=Yilmaz&typ=EIN":       "/cases?search=Yilmaz&type=EIN",
		"/vorgaenge/AUS-2027-0001/nachweis":     "/cases/AUS-2027-0001/audit",
		"/neu/eintritt":                         "/new/onboarding",
		"/verwaltung/rollenprofile/3":           "/admin/role-profiles/3",
		"/verwaltung/benutzer/neu":              "/admin/users/new",
		"/verwaltung//evil.example":             "/admin/evil.example",
		"/verwaltung/%2F%2Fevil.example?a=%22b": "/admin/evil.example?a=%22b",
	} {
		recorder := httptest.NewRecorder()
		redirectOldAddress(recorder, httptest.NewRequest(http.MethodGet, old, nil))
		if got := recorder.Header().Get("Location"); recorder.Code != http.StatusMovedPermanently || got != want {
			t.Errorf("%s leads to %q (%d), want %q", old, got, recorder.Code, want)
		}
	}
}
