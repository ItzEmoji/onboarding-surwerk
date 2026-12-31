package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

// docs opens the API page of the program that the client uses.
func (c *apiClient) docs(username string) browser {
	c.Helper()
	server := httptest.NewServer(c.program.Handler)
	c.Cleanup(server.Close)
	return open(c.T, server, username)
}

func (b browser) testToken() (token object) {
	b.Helper()
	if err := json.Unmarshal([]byte(b.post("/api/docs/token", nil, http.StatusCreated, "expiresAt")), &token); err != nil {
		b.Fatal(err)
	}
	return token
}

func TestAPIDocs_TestTokenLivesOneHourWithTheRightsOfItsOwner(t *testing.T) {
	c := startAPI(t)
	token := c.docs("anna.keller").testToken()
	c.with(token["token"].(string))
	c.call("GET", "/api/v1/cases", nil, http.StatusOK)
	c.problem("GET", "/api/v1/users", nil, 403, "forbidden", "")

	stored := c.call("GET", "/api/v1/profile/tokens", nil, http.StatusOK)["tokens"].([]any)[0].(object)
	permissions := stored["permissions"].([]any)
	if slices.Contains(permissions, any(string(model.ReadIBAN))) || slices.Contains(permissions, any(string(model.ListUsers))) {
		t.Errorf("the test token has too many permissions: %v", permissions)
	}

	later := now.Add(59 * time.Minute)
	c.clock.Store(&later)
	c.call("GET", "/api/v1/cases", nil, http.StatusOK)
	later = now.Add(61 * time.Minute)
	c.clock.Store(&later)
	c.problem("GET", "/api/v1/cases", nil, 401, "unauthorized", "")
}

func TestAPIDocs_OnlyTheOwnerRevokesTheTestToken(t *testing.T) {
	c := startAPI(t)
	owner := c.docs("reto.frei")
	token := owner.testToken()
	revoke := "/api/docs/token/" + number64(token["id"]) + "/revoke"
	c.docs("admin").post(revoke, nil, http.StatusNotFound, "")
	c.with(token["token"].(string))
	c.call("GET", "/api/v1/tickets", nil, http.StatusOK)
	owner.post(revoke, nil, http.StatusNoContent, "")
	c.problem("GET", "/api/v1/tickets", nil, 401, "unauthorized", "")
}

func TestAPIDocs_ForeignWebsiteCannotCreateATestToken(t *testing.T) {
	c := startAPI(t)
	b := c.docs("admin")
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, b.base+"/api/docs/token", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	response, err := b.client.Do(request)
	b.check(response, err, http.StatusForbidden, "")
	if page := b.get("/profile/tokens", http.StatusOK, ""); strings.Contains(page, "Test token of the API page") {
		t.Error("another website has created a token")
	}
}

func TestAPIDocs_VisitorsReadButCannotTry(t *testing.T) {
	c := startAPI(t)
	visitor := c.docs("")
	page := visitor.get("/api/docs", http.StatusOK, "Sign in to try it out")
	if strings.Contains(page, "Create test token") || !strings.Contains(page, `data-signed-in="false"`) {
		t.Error("a visitor can create a test token")
	}
	visitor.post("/api/docs/token", nil, http.StatusOK, "Password") // redirected to the login
	c.docs("reto.frei").get("/api/docs", http.StatusOK, "nothing can break")
}

// The page must work without internet access and with the strict policy.
func TestAPIDocs_ComponentIsLocal(t *testing.T) {
	b := open(t, startDemo(t), "")
	for _, file := range []string{"swagger-ui-5.36.0/swagger-ui-bundle.js", "swagger-ui-5.36.0/swagger-ui.css", "apidocs.js", "apidocs.css"} {
		b.get("/api/docs", http.StatusOK, "/static/"+file)
		content := b.get("/static/"+file, http.StatusOK, "")
		if strings.HasSuffix(file, ".css") && (strings.Contains(content, "url(") || strings.Contains(content, "@import")) {
			t.Errorf("%s loads other files", file)
		}
	}
}

func TestAPIDocs_TestTokenHasOnlyTheChosenRights(t *testing.T) {
	c := startAPI(t)
	b := c.docs("anna.keller")
	b.get("/api/docs", http.StatusOK, `value="endpoint" checked`)
	for name, test := range map[string]struct {
		form url.Values
		want string
	}{
		"one endpoint":        {url.Values{"scope": {"endpoint"}, "endpoint": {"GET /api/v1/cases"}}, "[cases:list]"},
		"sensitive endpoint":  {url.Values{"scope": {"endpoint"}, "endpoint": {"POST /api/v1/tickets/{ticketNumber}/complete"}}, "[tickets:complete]"},
		"endpoint for anyone": {url.Values{"scope": {"endpoint"}, "endpoint": {"GET /api/v1/tokens/verify"}}, "[profile:view]"},
	} {
		if got := c.rightsOf(b, test.form); got != test.want {
			t.Errorf("%s: %s, want %s", name, got, test.want)
		}
	}
	reading := c.rightsOf(b, url.Values{"scope": {"read"}, "sensitive": {"iban:view", "users:set-password"}})
	if !strings.Contains(reading, "iban:view") || strings.Contains(reading, "comments:create") || strings.Contains(reading, "users:") || strings.Contains(reading, "tickets:complete") {
		t.Errorf("only reading and one sensitive action: %s", reading)
	}
	if all := c.rightsOf(b, url.Values{"scope": {"all"}}); !strings.Contains(all, "comments:create") || strings.Contains(all, "tickets:complete") {
		t.Errorf("all rights without the sensitive ones: %s", all)
	}
	b.post("/api/docs/token", url.Values{"scope": {"endpoint"}, "endpoint": {"GET /api/v1/users"}}, http.StatusUnprocessableEntity, "")
	b.post("/api/docs/token", url.Values{"scope": {"endpoint"}, "endpoint": {"GET /nothing"}}, http.StatusNotFound, "")
}

func (c *apiClient) rightsOf(b browser, form url.Values) (permissions string) {
	c.Helper()
	var token object
	if err := json.Unmarshal([]byte(b.post("/api/docs/token", form, http.StatusCreated, "expiresAt")), &token); err != nil {
		c.Fatal(err)
	}
	c.as(token["token"].(string), func() {
		permissions = fmt.Sprint(c.call("GET", "/api/v1/tokens/verify", nil, http.StatusOK)["permissions"])
	})
	return permissions
}
