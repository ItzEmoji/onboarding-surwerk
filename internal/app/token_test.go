package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/demo"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

// with sends the next requests with another token. An empty one sends none.
func (c *apiClient) with(token string) {
	c.request = func(r *http.Request) {
		r.Header.Del("Authorization")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
	}
}

var secretPattern = regexp.MustCompile(`swt_[A-Za-z0-9_-]{43}`)

// newToken creates a token in the web interface and returns it.
func (b browser) newToken(path string, options url.Values) string {
	b.Helper()
	form := url.Values{"name": {"Test"}, "days": {"90"}}
	for name, values := range options {
		form[name] = values
	}
	token := secretPattern.FindString(b.post(path, form, http.StatusOK, "shown only once"))
	if token == "" {
		b.Fatal("the page does not show the new token")
	}
	if secretPattern.MatchString(b.get(path, http.StatusOK, "Test")) {
		b.Error("the token is shown a second time")
	}
	return token
}

func (c *apiClient) browser(username string) browser {
	c.Helper()
	server := httptest.NewServer(c.program.Handler)
	c.Cleanup(server.Close)
	return open(c.T, server, username)
}

func TestToken_EveryRequestNeedsOne(t *testing.T) {
	c := startAPI(t)
	paths := []string{"/api/v1/unknown", "/api/v1/health"}
	for path := range c.doc.Paths.Map() {
		paths = append(paths, path)
	}
	for _, path := range paths {
		for name, token := range map[string]string{"none": "", "unknown": "swt_" + strings.Repeat("A", 43), "another kind": "Bearer"} {
			c.with(token)
			for _, method := range []string{"GET", "POST", "DELETE"} {
				if status, answer := c.raw(method, path, jsonType, "{}"); status != http.StatusUnauthorized || !strings.Contains(answer, `"unauthorized"`) {
					t.Errorf("%s %s, token %s: got status %d", method, path, name, status)
				}
			}
		}
	}
	c.with("")
	if status, _ := c.raw("GET", "/api/v1/cases?access_token="+c.program.DemoToken+"&token="+c.program.DemoToken, "", ""); status != http.StatusUnauthorized {
		t.Errorf("a token in the address: got status %d", status)
	}
	if status, answer := c.raw("GET", "/healthz", "", ""); status != http.StatusOK || answer != "ok\n" {
		t.Errorf("/healthz answers %d %q", status, answer)
	}
	b := c.browser("admin")
	response, err := b.client.Get(b.base + "/api/v1/cases")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized || response.Header.Get("WWW-Authenticate") != "Bearer" {
		t.Errorf("a browser session: got status %d", response.StatusCode)
	}
}

func TestToken_ServiceToken_HasOnlyItsPermissions(t *testing.T) {
	c := startAPI(t)
	admin := c.browser("admin")
	c.with(admin.newToken("/admin/tokens", url.Values{"permission_role-profiles:read": {"true"}}))
	c.call("GET", "/api/v1/role-profiles", nil, http.StatusOK)
	c.problem("GET", "/api/v1/cases", nil, http.StatusForbidden, "forbidden", "cases:read")
	c.problem("GET", "/api/v1/tickets", nil, http.StatusForbidden, "forbidden", "tickets:read")
	c.problem("POST", "/api/v1/onboardings", newEmployee(nil), http.StatusForbidden, "forbidden", "cases:create")
	c.problem("POST", "/api/v1/tickets/T-0/complete", object{}, http.StatusForbidden, "forbidden", "tickets:complete")

	// A script that only reads does not learn whether an IBAN is wrong.
	c.with("")
	c.request = func(*http.Request) {}
	number := c.call("POST", "/api/v1/onboardings", newEmployee(object{"iban": "CH9300762011623852958"}), http.StatusCreated)["caseNumber"].(string)
	if view := c.call("GET", "/api/v1/cases/"+number, nil, http.StatusOK); view["ibanInvalid"] != true {
		t.Error("the demo token may complete tickets of Finance but does not see the problem")
	}
	c.with(admin.newToken("/admin/tokens", url.Values{"permission_cases:read": {"true"}}))
	view := c.call("GET", "/api/v1/cases/"+number, nil, http.StatusOK)
	if view["ibanInvalid"] != false {
		t.Error("a token that only reads sees the flag for the IBAN")
	}
	for _, entry := range view["history"].([]any) {
		if text := entry.(object)["text"].(string); strings.Contains(text, "IBAN") {
			t.Errorf("a token that only reads sees %q", text)
		}
	}
}

func TestToken_PersonalToken_HasAtMostTheRightsOfItsOwner(t *testing.T) {
	c := startAPI(t)
	number := c.call("POST", "/api/v1/onboardings", newEmployee(nil), http.StatusCreated)["caseNumber"].(string)
	all := url.Values{"permission_cases:create": {"true"}, "permission_tickets:read": {"true"}, "permission_tickets:complete": {"true"}, "hrConfirmation": {"true"}}
	reto := c.browser("reto.frei")
	token := reto.newToken("/profile/tokens", all)
	c.with(token)
	c.problem("POST", "/api/v1/onboardings", newEmployee(object{"firstName": "Tim"}), http.StatusForbidden, "forbidden", "HR")
	for _, entry := range c.call("GET", "/api/v1/tickets?case="+number, nil, http.StatusOK)["tickets"].([]any) {
		ticket := entry.(object)
		path := "/api/v1/tickets/" + ticket["ticketNumber"].(string) + "/complete"
		switch ticket["lane"] {
		case "it":
			c.call("POST", path, object{"fields": c.answers(c.call("GET", strings.TrimSuffix(path, "/complete"), nil, http.StatusOK),
				map[string]string{"laptopModel": "ThinkPad T14", "phoneModel": "Pixel 10", "laptopSerial": "API-1", "phoneSerial": "API-2"})}, http.StatusOK)
		case "finance":
			c.problem("POST", path, object{}, http.StatusForbidden, "forbidden", "")
		}
	}
	reto.get("/admin/tokens", http.StatusForbidden, "")
	reto.post("/admin/tokens", url.Values{"name": {"x"}, "days": {"1"}, "permission_cases:read": {"true"}}, http.StatusForbidden, "")

	// Without tickets:read, the answer to a change shows nothing.
	comment := "/api/v1/tickets/" + number + "-01/comments"
	c.with(c.browser("anna.keller").newToken("/profile/tokens", url.Values{"permission_tickets:complete": {"true"}}))
	if status, answer := c.raw("POST", comment, jsonType, `{"text": "Done"}`); status != http.StatusNoContent || answer != "" {
		t.Errorf("a comment without tickets:read: got %d %q", status, answer)
	}
	c.with(token)

	// Without the account, the token is worth nothing.
	c.browser("admin").post("/admin/users/5", url.Values{"name": {"Reto Frei"}, "username": {"reto.frei"}, "role_it": {"true"}}, http.StatusOK, "User saved")
	c.problem("GET", "/api/v1/tickets", nil, http.StatusUnauthorized, "unauthorized", "")
}

func TestToken_ExpiresAndCanBeRevoked(t *testing.T) {
	c := startAPI(t)
	admin := c.browser("admin")
	read := url.Values{"permission_cases:read": {"true"}, "days": {"1"}, "allowedFrom": {"192.0.2.0/24\r\n127.0.0.1"}}
	short := admin.newToken("/admin/tokens", read)
	c.with(short)
	c.call("GET", "/api/v1/cases", nil, http.StatusOK)
	c.request = func(r *http.Request) {
		r.RemoteAddr = "198.51.100.1:5000"
		r.Header.Set("Authorization", "Bearer "+short)
	}
	c.problem("GET", "/api/v1/cases", nil, http.StatusForbidden, "forbidden", "from this address")
	c.with(short)

	// Somebody else cannot revoke it. The page of the owner names the ID.
	page := admin.get("/admin/tokens", http.StatusOK, "Test")
	path := regexp.MustCompile(`/admin/tokens/\d+/revoke`).FindString(page)
	other := strings.Replace(path, "/admin/", "/profile/", 1)
	c.browser("reto.frei").post(other, nil, http.StatusNotFound, "")
	c.call("GET", "/api/v1/cases", nil, http.StatusOK)
	tomorrow := c.clock.Load().Add(24 * time.Hour)
	c.clock.Store(&tomorrow)
	c.problem("GET", "/api/v1/cases", nil, http.StatusUnauthorized, "unauthorized", "expired")

	admin = c.browser("admin")
	read.Set("days", "365")
	c.with(admin.newToken("/admin/tokens", read))
	c.call("GET", "/api/v1/cases", nil, http.StatusOK)
	path = regexp.MustCompile(`/admin/tokens/\d+/revoke`).FindString(admin.get("/admin/tokens", http.StatusOK, "Test"))
	admin.post(path, nil, http.StatusOK, "The token is revoked")
	c.problem("GET", "/api/v1/cases", nil, http.StatusUnauthorized, "unauthorized", "revoked")
	admin.get("/admin/log?search=token", http.StatusOK, "API token revoked: Test")

	for name, form := range map[string]url.Values{
		"at least one permission": {"name": {"x"}, "days": {"1"}},
		"name of at most 60":      {"days": {"1"}, "permission_cases:read": {"true"}},
		"from 1 to 365":           {"name": {"x"}, "days": {"366"}, "permission_cases:read": {"true"}},
		"confirm its own cases":   {"name": {"x"}, "days": {"1"}, "permission_tickets:complete": {"true"}, "hrConfirmation": {"true"}},
	} {
		admin.post("/admin/tokens", form, http.StatusUnprocessableEntity, name)
	}
	// The database contains only the hash.
	err := c.program.Tickets.Store.View(context.Background(), func(tx *store.Tx) error {
		tokens, err := tx.APITokens.Find(nil)
		for _, token := range tokens {
			if len(token.Hash) != 64 || strings.Contains(token.Hash, "swt_") {
				t.Errorf("stored hash %q", token.Hash)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestToken_WaitsForHR(t *testing.T) {
	c := startAPI(t)
	// Somebody whose onboarding is finished, for the offboarding.
	choices := map[string]string{"roleProfile": demo.OfficeProfile, "workplace": "2nd floor", "laptopModel": "ThinkPad T14", "phoneModel": "Pixel 10",
		"laptopSerial": "API-1", "phoneSerial": "API-2"}
	hired := c.call("POST", "/api/v1/onboardings", newEmployee(object{"firstName": "Tim"}), http.StatusCreated)
	c.finish(hired["caseNumber"].(string), choices)

	admin := c.browser("admin")
	c.with(admin.newToken("/admin/tokens", url.Values{"permission_cases:create": {"true"}, "permission_cases:read": {"true"},
		"permission_tickets:read": {"true"}, "hrConfirmation": {"true"}}))
	today := *c.clock.Load()
	day := func(days int) string { return today.AddDate(0, 0, days).Format(time.DateOnly) }
	for element, start := range map[string]func() object{
		"T_Stamm": func() object {
			return c.call("POST", "/api/v1/onboardings", newEmployee(object{"entryDate": day(40)}), http.StatusCreated)
		},
		"T2_Datum": func() object {
			return c.call("POST", "/api/v1/offboardings", object{"personnelNumber": hired["personnelNumber"], "exitDate": day(1), "lastWorkDay": day(0)}, http.StatusCreated)
		},
	} {
		started := start()
		if warnings := started["warnings"].([]any); len(warnings) != 1 || !strings.Contains(warnings[0].(string), "HR must confirm") {
			t.Errorf("%s: warnings = %v", element, warnings)
		}
		if err := c.program.runDue(context.Background()); err != nil {
			t.Fatal(err)
		}
		open := c.call("GET", "/api/v1/tickets?case="+started["caseNumber"].(string), nil, http.StatusOK)["tickets"].([]any)
		if len(open) != 1 || open[0].(object)["element"] != element {
			t.Fatalf("%s: open tickets are %v", element, open)
		}
		path := "/tickets/" + open[0].(object)["ticketNumber"].(string)
		c.problem("POST", "/api/v1"+path+"/complete", object{}, http.StatusForbidden, "forbidden", "tickets:complete")
		value := map[string]string{"T_Stamm": "Müller", "T2_Datum": day(1)}[element]
		c.browser("anna.keller").get(path, http.StatusOK, `value="`+value+`"`)
	}
}
