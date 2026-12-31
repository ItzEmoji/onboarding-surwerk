package app

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

// The permissions of version 0.5. The tests from that time still use them: with
// the converted permissions, everything has to work and to fail as before.
const (
	oldCreateCases      model.Permission = "cases:create"
	oldReadCases        model.Permission = "cases:read"
	oldManageCases      model.Permission = "cases:manage"
	oldReadTickets      model.Permission = "tickets:read"
	oldCompleteTickets  model.Permission = "tickets:complete"
	oldWriteComments    model.Permission = "comments:write"
	oldReadIBAN         model.Permission = "iban:read"
	oldReadRoleProfiles model.Permission = "role-profiles:read"
	oldReadProfile      model.Permission = "profile:read"
	oldWriteProfile     model.Permission = "profile:write"
	oldWriteTokens      model.Permission = "tokens:write"
	oldReadUsers        model.Permission = "users:read"
	oldWriteSettings    model.Permission = "settings:write"
	oldReadOperations   model.Permission = "operations:read"
	oldReadMetrics      model.Permission = "metrics:read"
)

// options ticks what the old permissions have become in the form for a new token.
func options(old ...model.Permission) url.Values { return exactly(model.ConvertPermissions(old)...) }

// exactly ticks these permissions and no others.
func exactly(permissions ...model.Permission) url.Values {
	form := url.Values{}
	for _, permission := range permissions {
		form.Set("permission_"+string(permission), "true")
	}
	return form
}

// also adds other fields to the form.
func also(form url.Values, fields url.Values) url.Values {
	for name, values := range fields {
		form[name] = values
	}
	return form
}

// give creates a service token with exactly these permissions and uses it.
func (c *apiClient) give(permissions ...model.Permission) {
	c.Helper()
	c.with(c.browser("admin").newToken("/admin/tokens", exactly(permissions...)))
}

func TestPermissions_CommentBotDoesNothingElse(t *testing.T) {
	c := startAPI(t)
	number := c.call("POST", "/api/v1/onboardings", newEmployee(nil), http.StatusCreated)["caseNumber"].(string)
	ticket := c.find("/api/v1/tickets?case="+number, "tickets", "element", "T_Rolle")["ticketNumber"].(string)
	c.give(model.ListComments, model.CreateComments)

	c.empty("POST", "/api/v1/tickets/"+ticket+"/comments", object{"text": "Laptop is ready."})
	comment := c.rows("/api/v1/tickets/"+ticket+"/comments", "comments")[0]
	path := "/api/v1/comments/" + number64(comment["id"])
	c.problem("PATCH", path, object{"text": "Changed"}, http.StatusForbidden, "forbidden", "comments:update")
	c.problem("DELETE", path, nil, http.StatusForbidden, "forbidden", "comments:delete")
	c.problem("GET", "/api/v1/tickets/"+ticket, nil, http.StatusForbidden, "forbidden", "tickets:view")
	c.problem("POST", "/api/v1/tickets/"+ticket+"/complete", object{}, http.StatusForbidden, "forbidden", "tickets:complete")
	c.problem("POST", "/api/v1/comments/add", object{"case": number, "text": "On the case"}, http.StatusForbidden, "forbidden", "comments:create-on-cases")
	c.problem("GET", "/api/v1/cases/"+number+"/comments", nil, http.StatusForbidden, "forbidden", "comments:list-on-cases")
}

func TestPermissions_AnswersNameWhatTheTokenMayNotRead(t *testing.T) {
	c := startAPI(t)
	number := c.call("POST", "/api/v1/onboardings", newEmployee(nil), http.StatusCreated)["caseNumber"].(string)
	c.call("POST", "/api/v1/comments/add", object{"case": number, "text": "Only for some"}, http.StatusCreated)
	c.give(model.ViewCases)
	view := c.call("GET", "/api/v1/cases/"+number, nil, http.StatusOK)
	if len(view["history"].([]any)) != 0 || len(view["steps"].([]any)) != 0 || len(view["comments"].([]any)) != 0 || len(view["withheld"].([]any)) != 4 {
		t.Errorf("history, steps, comments or the audit are visible, or not named: %v", view["withheld"])
	}
	c.give(model.ViewCases, model.ViewCaseHistory, model.ListCaseComments, model.ViewAudits)
	view = c.call("GET", "/api/v1/cases/"+number, nil, http.StatusOK)
	if len(view["history"].([]any)) == 0 || len(view["steps"].([]any)) == 0 || len(view["comments"].([]any)) != 1 || len(view["withheld"].([]any)) != 0 {
		t.Errorf("something is missing although the token may read it: %v", view["withheld"])
	}
}

func TestPermissions_SensitiveFieldsOfAUserAreSeparate(t *testing.T) {
	c := startAPI(t)
	users, _ := model.FindResource("users")
	c.give(users.Offers(model.LevelWrite, model.Permissions)...)
	id := number64(c.find("/api/v1/users", "users", "username", "lina.vogt")["id"])
	path := "/api/v1/users/" + id
	if c.change(path, object{"email": "lina@example.com"})["email"] != "lina@example.com" {
		t.Error("the token may change users")
	}
	version := c.answer.Get("ETag")
	defer c.header("If-Match", version)()
	c.problem("PATCH", path, object{"roles": []string{"administrator"}}, http.StatusForbidden, "forbidden", "users:change-roles")
	c.problem("PATCH", path, object{"role_administrator": true}, http.StatusForbidden, "forbidden", "users:change-roles")
	c.problem("PATCH", path, object{"linkedTo": 1}, http.StatusForbidden, "forbidden", "users:change-roles")
	c.problem("PATCH", path, object{"password": "correct horse battery"}, http.StatusForbidden, "forbidden", "users:set-password")
	c.problem("PATCH", path, object{"active": false}, http.StatusForbidden, "forbidden", "users:deactivate")
	c.problem("POST", "/api/v1/users", object{"type": "domain", "name": "Eve", "username": "eve", "roles": []string{"administrator"}}, http.StatusForbidden, "forbidden", "users:change-roles")
	c.call("POST", "/api/v1/users", object{"type": "domain", "name": "Eve", "username": "eve", "roles": []string{}, "active": true}, http.StatusCreated)
}

func TestPermissions_GroupsOfSettingsAreSeparate(t *testing.T) {
	c := startAPI(t)
	c.give(model.ViewProcessSettings, model.UpdateProcessSettings, model.ViewSignInSettings)
	c.call("GET", "/api/v1/settings/process", nil, http.StatusOK)
	c.problem("GET", "/api/v1/settings/language", nil, http.StatusForbidden, "forbidden", "settings:view")
	c.problem("GET", "/api/v1/settings/unknown", nil, http.StatusNotFound, "not_found", "")
	c.change("/api/v1/settings/process", object{"process.reminder_days": 2})
	c.call("GET", "/api/v1/settings/ldap", nil, http.StatusOK)
	c.problem("PATCH", "/api/v1/settings/ldap", object{"ldap.simulation": false}, http.StatusForbidden, "forbidden", "sign-in-settings:change")
	c.problem("PATCH", "/api/v1/settings/passwords", object{"min_length": 1}, http.StatusForbidden, "forbidden", "sign-in-settings:change")
}

func TestPermissions_TokensOfEarlierVersionsAreConvertedOnce(t *testing.T) {
	c := startAPI(t)
	secret, data := c.browser("admin").newToken("/admin/tokens", exactly(model.CreateCases)), c.program.Tickets.Store
	set := func(change func(*model.APIToken)) (token model.APIToken) {
		err := data.Update(context.Background(), func(tx *store.Tx) error {
			tokens, err := tx.APITokens.Find(store.Eq{"name": "Test"})
			if err != nil || len(tokens) != 1 {
				t.Fatalf("tokens = %v, error %v", tokens, err)
			}
			change(&tokens[0])
			token = tokens[0]
			return tx.APITokens.Update(token)
		})
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	set(func(token *model.APIToken) {
		token.Scheme, token.Permissions = 0, []model.Permission{oldReadCases, oldReadMetrics}
	})
	c.with(secret)
	c.problem("GET", "/api/v1/cases", nil, http.StatusUnauthorized, "unauthorized", "") // not before it is converted

	for range 2 {
		if err := c.program.accounts.ConvertTokens(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	c.call("GET", "/api/v1/cases", nil, http.StatusOK)
	c.problem("GET", "/api/v1/tickets", nil, http.StatusForbidden, "forbidden", "tickets:list")
	c.problem("POST", "/api/v1/onboardings", newEmployee(nil), http.StatusForbidden, "forbidden", "cases:create")
	if token := set(func(*model.APIToken) {}); !slices.Equal(token.Permissions, model.ConvertPermissions([]model.Permission{oldReadCases, oldReadMetrics})) {
		t.Errorf("permissions = %v", token.Permissions)
	}
	if log := c.browser("admin").get("/admin/log?search=converted", http.StatusOK, "cases:read, metrics:read"); strings.Count(log, "metrics:read") != 1 {
		t.Error("the token was converted twice")
	}
}
