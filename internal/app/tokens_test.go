package app

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

// wait moves the clock on.
func (c *apiClient) wait(d time.Duration) {
	later := c.clock.Load().Add(d)
	c.clock.Store(&later)
}

// create makes a token through the API and returns its address and its value.
func (c *apiClient) create(path string, body object) (address, secret string) {
	c.Helper()
	created := c.call("POST", path, body, http.StatusCreated)
	return "/api/v1/tokens/" + number64(created["id"]), created["token"].(string)
}

// as sends requests with another token and returns to the present one.
func (c *apiClient) as(secret string, use func()) {
	c.Helper()
	before := c.request
	defer func() { c.request = before }()
	c.with(secret)
	use()
}

// owned uses a personal token of somebody from now on.
func (c *apiClient) owned(login string, permissions ...model.Permission) {
	c.Helper()
	c.with(c.browser(login).newToken("/profile/tokens", exactly(permissions...)))
}

// patch sends a PATCH that accepts every state.
func (c *apiClient) patch(address string, body object, status int) object {
	c.Helper()
	before := c.request
	defer func() { c.request = before }()
	c.request = func(r *http.Request) { before(r); r.Header.Set("If-Match", "*") }
	return c.call("PATCH", address, body, status)
}

func (c *apiClient) history(address string) (lines []string) {
	c.Helper()
	for _, entry := range c.call("GET", address, nil, http.StatusOK)["history"].([]any) {
		lines = append(lines, entry.(object)["text"].(string))
	}
	return lines
}

func TestToken_ChangesWithoutANewValue(t *testing.T) {
	c := startAPI(t)
	address, secret := c.create("/api/v1/tokens", object{"name": "Finance integration", "description": "ERP", "permissions": object{
		"tickets": "read", "comments": []string{"list", "create"}, "actions": []string{"tickets:complete"}},
		"restrictions": object{"lanes": []string{"finance"}, "addresses": object{"allow": []string{"127.0.0.0/8"}}}})
	c.as(secret, func() {
		view := c.call("GET", "/api/v1/tokens/verify", nil, http.StatusOK)
		want := []any{"tickets:list", "tickets:view", "tickets:complete", "comments:list", "comments:create"}
		if !slices.Equal(view["permissions"].([]any), want) || view["status"] != "active" || view["levels"].(object)["tickets"] != "read" {
			t.Errorf("the token knows about itself: %v", view)
		}
		c.problem("GET", "/api/v1/cases", nil, http.StatusForbidden, "forbidden", "cases:list")
	})

	c.call("GET", address, nil, http.StatusOK)
	version := c.answer.Get("ETag")
	before := c.request
	c.request = func(r *http.Request) { before(r); r.Header.Set("If-Match", version) }
	changed := c.call("PATCH", address, object{"permissions": object{"cases": "read"}, "restrictions": object{"lanes": nil}}, http.StatusOK)
	if c.answer.Get("ETag") == version || len(changed["restrictions"].(object)["lanes"].([]any)) != 0 || changed["description"] != "ERP" ||
		len(changed["restrictions"].(object)["addresses"].(object)["allow"].([]any)) != 1 {
		t.Errorf("changed: %v", changed)
	}
	c.problem("PATCH", address, object{"name": "Late"}, http.StatusPreconditionFailed, "precondition_failed", "")
	c.request = before
	c.as(secret, func() {
		c.call("GET", "/api/v1/cases", nil, http.StatusOK)
		c.problem("GET", "/api/v1/tickets", nil, http.StatusForbidden, "forbidden", "tickets:list")
	})

	lines := c.history(address)
	for _, part := range []string{"cases:list", "tickets:complete", "lanes: finance", "Before:", "Now:"} {
		if !slices.ContainsFunc(lines, func(line string) bool { return strings.Contains(line, "changed") && strings.Contains(line, part) }) {
			t.Errorf("the history does not show %q: %q", part, lines)
		}
	}
	if !strings.Contains(strings.Join(lines, "\n"), "does not have the permission “tickets:list”") {
		t.Errorf("the history does not show the refused request: %q", lines)
	}

	for _, wrong := range []object{{"permissions": []string{"cases:fly"}}, {"permissions": object{"cases": "all"}}, {"permissions": object{"cases": []string{"fly"}}},
		{"permissions": object{"planes": "read"}}, {"permissions": []string{}}, {"colour": "red"}, {"name": ""}, {"description": strings.Repeat("x", 201)}, {"restrictions": object{"lanes": []string{"moon"}}}} {
		if answer := c.patch(address, wrong, http.StatusUnprocessableEntity); answer["code"] != "invalid" {
			t.Errorf("%v: %v", wrong, answer)
		}
	}
}

func TestToken_RollsWithATransition(t *testing.T) {
	c := startAPI(t)
	address, first := c.create("/api/v1/tokens", object{"name": "Script", "permissions": []string{"cases:list"}})
	works := func(secret string, status int) {
		t.Helper()
		c.as(secret, func() { c.call("GET", "/api/v1/cases", nil, status) })
	}
	c.problem("POST", address+"/roll", object{"overlapHours": 25}, http.StatusUnprocessableEntity, "invalid", "0 to 24")
	second := c.call("POST", address+"/roll", object{"overlapHours": 2}, http.StatusOK)["token"].(string)
	works(first, http.StatusOK)
	works(second, http.StatusOK)
	c.wait(2 * time.Hour)
	works(first, http.StatusUnauthorized)
	works(second, http.StatusOK)
	third := c.call("POST", address+"/roll", object{}, http.StatusOK)["token"].(string)
	works(second, http.StatusUnauthorized)
	works(third, http.StatusOK)
	if lines := strings.Join(c.history(address), "\n"); !strings.Contains(lines, "replaced by a new one") || strings.Contains(lines, first) {
		t.Errorf("history: %s", lines)
	}

	// Revoking stops both values.
	fourth := c.call("POST", address+"/roll", object{"overlapHours": 24}, http.StatusOK)["token"].(string)
	c.empty("DELETE", address, nil)
	works(third, http.StatusUnauthorized)
	works(fourth, http.StatusUnauthorized)
	c.problem("POST", address+"/roll", object{}, http.StatusConflict, "conflict", "")
	if answer := c.patch(address, object{"name": "Again"}, http.StatusConflict); answer["code"] != "conflict" {
		t.Errorf("a revoked token was changed: %v", answer)
	}
}

func TestToken_PausesAndWorksAgain(t *testing.T) {
	c := startAPI(t)
	address, secret := c.create("/api/v1/tokens", object{"name": "Script", "permissions": []string{"cases:list"}})
	if token := c.patch(address, object{"paused": true}, http.StatusOK); token["status"] != "paused" {
		t.Errorf("status = %v", token["status"])
	}
	c.as(secret, func() { c.problem("GET", "/api/v1/tokens/verify", nil, http.StatusUnauthorized, "unauthorized", "") })
	c.patch(address, object{"paused": false}, http.StatusOK)
	c.as(secret, func() { c.call("GET", "/api/v1/tokens/verify", nil, http.StatusOK) })
	lines := strings.Join(c.history(address), "\n")
	for _, part := range []string{"paused", "It is paused", "works again"} {
		if !strings.Contains(lines, part) {
			t.Errorf("the history does not show %q: %s", part, lines)
		}
	}
}

func TestToken_NobodyGainsRightsByChanging(t *testing.T) {
	c := startAPI(t)
	strong, strongSecret := c.create("/api/v1/tokens", object{"name": "Strong", "permissions": []string{"cases:list", "users:list"}})
	_, weak := c.create("/api/v1/tokens", object{"name": "Weak", "permissions": []string{"cases:list", "tokens:list-all", "tokens:view", "tokens:update", "tokens:roll", "tokens:manage-others"},
		"restrictions": object{"caseType": "onboarding", "validUntil": c.clock.Load().Add(48 * time.Hour).UTC().Format(time.RFC3339)}})
	c.as(weak, func() {
		own := "/api/v1/tokens/" + number64(c.call("GET", "/api/v1/tokens/verify", nil, http.StatusOK)["id"])
		end := func(d time.Duration) string { return c.clock.Load().Add(d).UTC().Format(time.RFC3339) }
		for name, body := range map[string]object{
			"another right":  {"permissions": []string{"cases:list", "users:list"}},
			"a longer life":  {"restrictions": object{"validUntil": end(72 * time.Hour)}},
			"other cases":    {"restrictions": object{"caseType": "offboarding"}},
			"another object": {"permissions": object{"users": "read"}},
		} {
			if answer := c.patch(own, body, http.StatusUnprocessableEntity); answer["code"] != "invalid" {
				t.Errorf("%s: %v", name, answer)
			}
		}
		// Without a restriction it keeps the one of the token that asks.
		if token := c.patch(own, object{"restrictions": object{"caseType": nil}}, http.StatusOK); token["restrictions"].(object)["caseType"] != "onboarding" {
			t.Errorf("the restriction is gone: %v", token)
		}
		// The new value of a stronger token would be a way to its rights.
		c.problem("POST", strong+"/roll", object{}, http.StatusUnprocessableEntity, "invalid", "users:list")
		c.patch(strong, object{"paused": true}, http.StatusOK)
		c.patch(strong, object{"paused": false}, http.StatusUnprocessableEntity)
	})
	c.patch(strong, object{"paused": false}, http.StatusOK)
	c.as(strongSecret, func() { c.call("GET", "/api/v1/users", nil, http.StatusOK) })
}

func TestToken_OfOthersIsHiddenOrCanOnlyBeStopped(t *testing.T) {
	c := startAPI(t)
	admin := c.request
	service, _ := c.create("/api/v1/tokens", object{"name": "Service", "permissions": []string{"cases:list"}})
	c.owned("reto.frei", model.ViewTokens, model.ListTokens, model.UpdateTokens, model.RollTokens, model.ListAllTokens, model.ManageOtherTokens, model.CreateTokens, model.ListCases)
	own, _ := c.create("/api/v1/profile/tokens", object{"name": "Own", "permissions": []string{"cases:list"}})
	c.call("GET", own, nil, http.StatusOK)
	c.patch(own, object{"name": "Renamed"}, http.StatusOK)
	c.call("POST", own+"/roll", object{}, http.StatusOK)
	c.problem("GET", service, nil, http.StatusNotFound, "not_found", "")
	c.patch(service, object{"paused": true}, http.StatusNotFound)
	c.problem("POST", service+"/roll", object{}, http.StatusNotFound, "not_found", "")

	c.request = admin
	c.call("GET", own, nil, http.StatusOK)
	c.patch(own, object{"permissions": []string{"cases:list", "cases:create"}}, http.StatusUnprocessableEntity)
	c.problem("POST", own+"/roll", object{}, http.StatusUnprocessableEntity, "invalid", "")
	if token := c.patch(own, object{"paused": true}, http.StatusOK); token["status"] != "paused" {
		t.Errorf("an administrator cannot pause it: %v", token)
	}
}

func TestToken_EffectiveRightsFollowTheRolesOfTheOwner(t *testing.T) {
	c := startAPI(t)
	admin := c.request
	c.owned("lina.vogt", model.ListCases, model.ListUsers, model.CompleteTickets)
	view := c.call("GET", "/api/v1/tokens/verify", nil, http.StatusOK)
	if permissions := view["permissions"].([]any); slices.Contains(permissions, any("users:list")) || !slices.Contains(permissions, any("cases:list")) {
		t.Errorf("effective: %v", permissions)
	}
	c.request = admin
	token := c.call("GET", "/api/v1/tokens/"+number64(view["id"]), nil, http.StatusOK)
	if !slices.Contains(token["permissions"].([]any), any("users:list")) || slices.Contains(token["effectivePermissions"].([]any), any("users:list")) {
		t.Errorf("chosen %v, effective %v", token["permissions"], token["effectivePermissions"])
	}
}

func TestToken_PermissionsAndTemplatesAreDescribed(t *testing.T) {
	c := startAPI(t)
	if total := c.total("/api/v1/tokens/permissions"); total != len(model.Permissions) {
		t.Errorf("%d permissions are described, want %d", total, len(model.Permissions))
	}
	for _, row := range c.rows("/api/v1/tokens/permissions?level=sensitive", "permissions") {
		if row["sensitive"] != true || row["description"] == "" {
			t.Errorf("sensitive: %v", row)
		}
	}
	templates := c.rows("/api/v1/tokens/templates", "templates")
	if len(templates) != 6 {
		t.Fatalf("%d templates", len(templates))
	}
	for _, template := range templates {
		// Every template must make a valid token as it is.
		body := object{"name": template["name"], "permissions": template["permissions"], "hrConfirmation": template["hrConfirmation"], "restrictions": object{"lanes": template["lanes"]}}
		_, secret := c.create("/api/v1/tokens", body)
		c.as(secret, func() {
			permissions := c.call("GET", "/api/v1/tokens/verify", nil, http.StatusOK)["permissions"].([]any)
			if len(permissions) != len(template["permissions"].([]any)) {
				t.Errorf("%v has %v", template["template"], permissions)
			}
			if template["template"] == "read_only" && slices.ContainsFunc(permissions, func(p any) bool {
				level := c.permissionLevel(p.(string))
				return level != model.LevelRead
			}) {
				t.Errorf("the template for reading can change something: %v", permissions)
			}
		})
	}
}

func (c *apiClient) permissionLevel(name string) model.Level {
	for _, resource := range model.Resources {
		for _, action := range resource.Actions {
			if string(action.Permission) == name {
				return action.Level
			}
		}
	}
	return ""
}

func TestToken_OwnerIsToldBeforeTheEnd(t *testing.T) {
	c := startAPI(t)
	address, _ := c.create("/api/v1/tokens", object{"name": "Yearly", "permissions": []string{"cases:list"}, "days": 30})
	c.create("/api/v1/tokens", object{"name": "Short", "permissions": []string{"cases:list"}, "days": 5})
	messages := func() (subjects []string) {
		t.Helper()
		if err := c.program.accounts.WarnBeforeExpiry(context.Background()); err != nil {
			t.Fatal(err)
		}
		err := c.program.Tickets.Store.View(context.Background(), func(tx *store.Tx) error {
			all, err := tx.Messages.Find(nil)
			for _, message := range all {
				if strings.Contains(message.Subject, "ends soon") {
					subjects = append(subjects, fmt.Sprint(message.To, message.Subject))
				}
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return subjects
	}
	c.wait(22 * 24 * time.Hour)
	if early := messages(); len(early) != 0 {
		t.Errorf("too early: %q", early)
	}
	c.wait(25 * time.Hour)
	messages()
	if once := messages(); len(once) != 1 || !strings.Contains(once[0], "Yearly") || !strings.Contains(once[0], "@") {
		t.Errorf("messages: %q", once)
	}
	// A new end is a new reason to tell.
	c.patch(address, object{"restrictions": object{"validUntil": c.clock.Load().AddDate(0, 0, 60).UTC().Format(time.RFC3339)}}, http.StatusOK)
	c.wait(55 * 24 * time.Hour)
	if again := messages(); len(again) != 2 {
		t.Errorf("after the extension: %q", again)
	}
}

func TestTokenPages_FromTheTemplateToTheToken(t *testing.T) {
	c := startAPI(t)
	admin := c.browser("admin")
	admin.get("/admin/tokens/new", http.StatusOK, "Finance integration")
	page := admin.get("/admin/tokens/create?template=finance", http.StatusOK, "Choose what it can do")
	for _, field := range []string{`name="level_tickets" value="read" checked`, `name="permission_tickets:complete" value="true" data-level="sensitive" checked`, `name="lane" value="finance" checked`} {
		if !strings.Contains(page, field) {
			t.Errorf("the template does not choose %s", field)
		}
	}
	if strings.Contains(page, `name="level_comments" value="read" checked`) {
		t.Error("the template also reads comments")
	}
	form := url.Values{"name": {"Finance integration"}, "level_tickets": {"read"}, "level_comments": {"custom"}, "permission_comments:create": {"true"}, "permission_tickets:complete": {"true"},
		"level_cases": {"none"}, "permission_cases:list": {"true"}, "caseType": {"all"}, "lane": {"finance"}, "department": {"Finance"}, "allowedFrom": {"127.0.0.0/8"}, "deniedFrom": {"127.0.0.9"},
		"requestsPerMinute": {"20"}, "days": {"date"}, "validUntil": {"2027-03-31"}, "validFrom": {""}}
	form.Set("validUntil", c.clock.Load().AddDate(0, 0, 40).Format(time.DateOnly))
	summary := admin.post("/admin/tokens/review", form, http.StatusOK, "Only tickets of <strong>Finance</strong>")
	for _, part := range []string{"It can <strong>read</strong>: Tickets.", "Only from <strong>127.0.0.0/8</strong>", "23:59", "/api/v1/tickets/{ticketNumber}/complete", "20 requests per minute"} {
		if !strings.Contains(summary, part) {
			t.Errorf("the summary does not contain %q", part)
		}
	}
	if total := c.total("/api/v1/tokens?search=Finance"); total != 0 {
		t.Error("the summary has created a token")
	}
	// The summary carries everything on in hidden fields.
	hidden := url.Values{}
	for _, field := range regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)">`).FindAllStringSubmatch(summary, -1) {
		hidden.Add(field[1], html.UnescapeString(field[2]))
	}
	admin.post("/admin/tokens/create", hidden, http.StatusOK, `name="level_tickets" value="read" checked`)
	secret := secretPattern.FindString(admin.post("/admin/tokens", hidden, http.StatusOK, "Invoke-RestMethod"))
	c.as(secret, func() {
		view := c.call("GET", "/api/v1/tokens/verify", nil, http.StatusOK)
		if got := fmt.Sprint(view["permissions"]); got != "[tickets:list tickets:view tickets:complete comments:create]" {
			t.Errorf("permissions: %s", got)
		}
		limits := view["restrictions"].(object)
		if fmt.Sprint(limits["lanes"], limits["departments"], limits["addresses"], limits["requestsPerMinute"]) != "[finance] [Finance] map[allow:[127.0.0.0/8] deny:[127.0.0.9]] 20" {
			t.Errorf("restrictions: %v", limits)
		}
	})
}

func TestTokenPages_EditPauseRollAndDuplicate(t *testing.T) {
	c := startAPI(t)
	admin := c.browser("admin")
	secret := admin.newToken("/admin/tokens", exactly(model.ListCases))
	path := regexp.MustCompile(`/admin/tokens/\d+`).FindString(admin.get("/admin/tokens", http.StatusOK, "Test"))
	edit := admin.get(path+"/edit", http.StatusOK, "As now, until")
	version := regexp.MustCompile(`name="version" value="(\w+)"`).FindStringSubmatch(edit)[1]
	form := url.Values{"name": {"Renamed"}, "level_tickets": {"read"}, "caseType": {"all"}, "days": {"keep"}, "version": {version}, "id": {path[len("/admin/tokens/"):]}}
	admin.post("/admin/tokens/review", form, http.StatusOK, "Save changes")
	admin.post(path, form, http.StatusOK, "The token has been changed")
	admin.post(path, form, http.StatusPreconditionFailed, "Somebody else has changed this")
	c.as(secret, func() {
		c.call("GET", "/api/v1/tickets", nil, http.StatusOK)
		c.problem("GET", "/api/v1/cases", nil, http.StatusForbidden, "forbidden", "")
	})
	admin.get(path, http.StatusOK, "does not have the permission “cases:list”")
	admin.post(path+"/pause", nil, http.StatusOK, "The token is paused")
	c.as(secret, func() { c.problem("GET", "/api/v1/tickets", nil, http.StatusUnauthorized, "unauthorized", "") })
	admin.post(path+"/resume", nil, http.StatusOK, "The token works again")
	rolled := secretPattern.FindString(admin.post(path+"/roll", url.Values{"overlap": {"1"}}, http.StatusOK, "The old value works until"))
	for _, value := range []string{secret, rolled} {
		c.as(value, func() { c.call("GET", "/api/v1/tickets", nil, http.StatusOK) })
	}
	admin.get("/admin/tokens/create?copy="+form.Get("id"), http.StatusOK, `value="Renamed"`)
	if strings.Contains(admin.get(path, http.StatusOK, "Renamed"), "swt_") {
		t.Error("the page shows a value")
	}
	// Service tokens do not exist in the profile, and tokens of others neither.
	admin.get(strings.Replace(path, "/admin/", "/profile/", 1), http.StatusNotFound, "")
	reto := c.browser("reto.frei")
	reto.newToken("/profile/tokens", exactly(model.ListCases))
	own := regexp.MustCompile(`/profile/tokens/\d+`).FindString(reto.get("/profile/tokens", http.StatusOK, "Test"))
	c.browser("anna.keller").get(own, http.StatusNotFound, "")
	c.browser("anna.keller").post(own+"/roll", nil, http.StatusNotFound, "")
	foreign := strings.Replace(own, "/profile/", "/admin/", 1)
	if page := admin.get(foreign, http.StatusOK, "You can only pause or revoke it"); strings.Contains(page, foreign+"/roll") || strings.Contains(page, foreign+"/edit") {
		t.Error("an administrator can work in the name of somebody else")
	}
	admin.post(foreign+"/roll", nil, http.StatusUnprocessableEntity, "")
}
