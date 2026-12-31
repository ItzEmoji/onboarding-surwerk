package app

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

func TestMetrics_CountWithoutPersonalData(t *testing.T) {
	c := startAPI(t)
	c.call("GET", "/api/v1/cases/EIN-2027-0006", nil, http.StatusOK)
	browser := c.browser("reto.frei")
	browser.post("/logout", nil, http.StatusOK, "Sign in")
	browser.post("/login", url.Values{"type": {"local"}, "username": {"reto.frei"}, "password": {"wrong"}}, http.StatusUnauthorized, "")
	if status, _ := c.raw("PURGE", "/login", "", ""); status == http.StatusOK {
		t.Error("an unknown method was accepted")
	}

	c.with(c.browser("admin").newToken("/admin/tokens", options(model.ReadMetrics)))
	status, text := c.raw("GET", "/metrics", "", "")
	if status != http.StatusOK || !strings.HasPrefix(c.answer.Get("Content-Type"), "text/plain") {
		t.Fatalf("status %d, type %q", status, c.answer.Get("Content-Type"))
	}
	for _, want := range []string{
		`surrwerk_tickets_open{lane="it",status="in_progress"} `, `surrwerk_tickets_overdue{lane="hr"} `, "surrwerk_failed_steps ", "surrwerk_timers_waiting ",
		`surrwerk_cases{status="running",type="onboarding"} `, `surrwerk_cases{status="done",type="offboarding"} 1`,
		`surrwerk_case_duration_seconds_count{type="offboarding"} 1`, `surrwerk_ticket_duration_seconds_bucket{lane="hr",le="86400"} `,
		`surrwerk_http_requests_total{area="api",method="GET",status="200"} `, `surrwerk_http_request_duration_seconds_count{area="page",method="POST"} `,
		`method="other"`, `surrwerk_sign_ins_total{result="failure",type="local"} 1`, `surrwerk_sign_ins_total{result="success",type="local"} 2`,
		`surrwerk_ldap_errors_total{operation="sign_in"} 0`, "surrwerk_database_errors_total 0", "surrwerk_database_up 1", "surrwerk_build_info{", "go_goroutines ",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s is missing", want)
		}
	}
	for _, private := range []string{"EIN-2027", "AUS-2027", "reto", "frei", "PURGE", "@", "Brunner"} {
		if strings.Contains(text, private) {
			t.Errorf("the metrics contain %q", private)
		}
	}
	c.problem("GET", "/api/v1/cases", nil, 403, "forbidden", "cases:read") // this token can do nothing else

	c.with("")
	if status, _ := c.raw("GET", "/metrics", "", ""); status != http.StatusUnauthorized {
		t.Errorf("without a token the status is %d", status)
	}
	c.personal("anna.keller", model.ReadMetrics)
	if status, _ := c.raw("GET", "/metrics", "", ""); status != http.StatusForbidden {
		t.Errorf("for HR the status is %d", status)
	}
}
