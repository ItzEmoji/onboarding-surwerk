package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/demo"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/password"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
)

// options ticks the permissions in the form for a new token.
func options(permissions ...model.Permission) url.Values {
	form := url.Values{}
	for _, permission := range permissions {
		form.Set("permission_"+string(permission), "true")
	}
	return form
}

// personal creates a personal token and uses it for the next requests.
func (c *apiClient) personal(username string, permissions ...model.Permission) string {
	c.Helper()
	token := c.browser(username).newToken("/profile/tokens", options(permissions...))
	c.with(token)
	return token
}

// header adds a header to the next requests, besides the present token.
func (c *apiClient) header(name, value string) (remove func()) {
	before := c.request
	c.request = func(r *http.Request) {
		before(r)
		r.Header.Set(name, value)
	}
	return func() { c.request = before }
}

// change reads the version of an entry and changes it.
func (c *apiClient) change(path string, body object) object {
	c.Helper()
	c.call("GET", path, nil, http.StatusOK)
	defer c.header("If-Match", c.answer.Get("ETag"))()
	return c.call("PATCH", path, body, http.StatusOK)
}

// empty sends a request whose answer has no content.
func (c *apiClient) empty(method, path string, body object) {
	c.Helper()
	content, contentType := "", ""
	if body != nil {
		encoded, _ := json.Marshal(body)
		content, contentType = string(encoded), jsonType
	}
	if method != "GET" && method != "DELETE" {
		contentType = jsonType
	}
	if status, text := c.raw(method, path, contentType, content); status != http.StatusNoContent || text != "" {
		c.Errorf("%s %s answered %d, want 204: %s", method, path, status, text)
	}
}

func (c *apiClient) rows(path, name string) (rows []object) {
	c.Helper()
	for _, row := range c.call("GET", path, nil, http.StatusOK)[name].([]any) {
		rows = append(rows, row.(object))
	}
	return rows
}

func (c *apiClient) find(path, name, field, value string) object {
	c.Helper()
	for _, row := range c.rows(path, name) {
		if row[field] == value {
			return row
		}
	}
	c.Fatalf("%s has no entry with %s = %s", path, field, value)
	return nil
}

// choices answers the questions that have no obvious answer.
var choices = map[string]string{"roleProfile": demo.OfficeProfile, "workplace": "2nd floor, desk 14", "trainingBy": "Kim Volt", "iban": "CH5604835012345678009",
	"laptopModel": "ThinkPad T14", "phoneModel": "Pixel 10", "laptopSerial": "API-LAP-0001", "phoneSerial": "API-TEL-0001"}

// until works on a case until the element has a ticket and returns its number.
func (c *apiClient) until(caseNumber, element string) string {
	c.Helper()
	for range 60 {
		if err := c.program.runDue(context.Background()); err != nil {
			c.Fatal(err)
		}
		open := c.rows("/api/v1/tickets?case="+caseNumber, "tickets")
		for _, ticket := range open {
			if ticket["element"] == element {
				return ticket["ticketNumber"].(string)
			}
		}
		if len(open) == 0 {
			tomorrow := c.clock.Load().AddDate(0, 0, 1)
			c.clock.Store(&tomorrow)
		}
		for _, ticket := range open {
			path := "/api/v1/tickets/" + ticket["ticketNumber"].(string)
			c.call("POST", path+"/complete", object{"fields": c.answers(c.call("GET", path, nil, http.StatusOK), choices)}, http.StatusOK)
		}
	}
	c.Fatalf("%s gets no ticket", element)
	return ""
}

func TestComments_EverybodyCommentsAndOnlyOnOwnBehalf(t *testing.T) {
	c := startAPI(t)
	number := c.call("POST", "/api/v1/onboardings", newEmployee(nil), http.StatusCreated)["caseNumber"].(string)
	ticket := c.find("/api/v1/tickets?case="+number, "tickets", "element", "T_Rolle")["ticketNumber"].(string)

	c.personal("lina.vogt", model.WriteComments, model.ReadTickets, model.ReadCases) // belongs to no team
	comment := c.call("POST", "/api/v1/comments/add", object{"ticket": ticket, "text": "Laptop is ready for pickup."}, http.StatusCreated)
	if author := comment["author"].(string); !strings.HasPrefix(author, "Lina Vogt") || comment["own"] != true {
		t.Errorf("wrong author: %v", comment)
	}
	c.problem("POST", "/api/v1/comments/add", object{"ticket": ticket, "text": "Hello", "author": "Hans Meier"}, 422, "invalid", "author")
	c.problem("POST", "/api/v1/comments/add", object{"text": "Hello"}, 422, "invalid", "either a ticket or a case")
	c.problem("POST", "/api/v1/comments/add", object{"ticket": ticket, "case": number, "text": "Hello"}, 422, "invalid", "either")
	c.problem("POST", "/api/v1/comments/add", object{"ticket": ticket, "text": " "}, 422, "invalid", "2000")
	c.problem("POST", "/api/v1/comments/add", object{"case": "EIN-2027-9999", "text": "Hello"}, 404, "not_found", "")

	onCase := c.call("POST", "/api/v1/comments/add", object{"case": number, "text": "About the whole case"}, http.StatusCreated)
	if rows := c.rows("/api/v1/cases/"+number+"/comments", "comments"); len(rows) != 1 || rows[0]["text"] != "About the whole case" {
		t.Errorf("comments on the case: %v", rows)
	}
	// The old address does the same and answers with the ticket.
	view := c.call("POST", "/api/v1/tickets/"+ticket+"/comments", object{"text": "Second"}, http.StatusOK)
	if len(view["comments"].([]any)) != 2 {
		t.Errorf("the ticket shows %v", view["comments"])
	}

	address := "/api/v1/comments/" + number64(comment["id"])
	edited := c.call("PATCH", address, object{"text": "Laptop is ready since Monday."}, http.StatusOK)
	if edited["editedAt"] == nil || edited["text"] != "Laptop is ready since Monday." {
		t.Errorf("after the change: %v", edited)
	}
	c.personal("reto.frei", model.WriteComments)
	c.problem("PATCH", address, object{"text": "Not mine"}, 403, "forbidden", "your own")
	c.problem("DELETE", address, nil, 403, "forbidden", "your own")

	c.personal("lina.vogt", model.WriteComments, model.ReadCases)
	c.empty("DELETE", address, nil)
	c.empty("DELETE", "/api/v1/comments/"+number64(onCase["id"]), nil)
	c.problem("DELETE", address, nil, 404, "not_found", "")
	history, _ := json.Marshal(c.call("GET", "/api/v1/cases/"+number, nil, http.StatusOK)["history"])
	for _, line := range []string{"Own comment on " + ticket + " changed", "Own comment on " + ticket + " deleted", "Own comment on " + number + " deleted"} {
		if !strings.Contains(string(history), line) {
			t.Errorf("the history does not say %q", line)
		}
	}
	// The page shows the form to everybody as well.
	browser := c.browser("lina.vogt")
	browser.post("/cases/"+number+"/comment", url.Values{"text": {"From the page"}}, http.StatusOK, "From the page")
	browser.post("/tickets/"+ticket+"/comment", url.Values{"text": {"Also from the page"}}, http.StatusOK, "Also from the page")
}

func number64(id any) string {
	text, _ := json.Marshal(id)
	return string(text)
}

func TestComments_AboutTheIBANStayHidden(t *testing.T) {
	c := startAPI(t)
	number := c.call("POST", "/api/v1/onboardings", newEmployee(object{"iban": "CH9300762011623852958"}), http.StatusCreated)["caseNumber"].(string)
	ticket := c.until(number, "I_IBAN")
	c.personal("lina.vogt", model.WriteComments, model.ReadTickets)
	if status, _ := c.raw("POST", "/api/v1/comments/add", jsonType, `{"ticket":"`+ticket+`","text":"What is wrong?"}`); status != http.StatusForbidden && status != http.StatusNotFound {
		t.Errorf("a comment on the ticket about the IBAN answered %d", status)
	}
	if status, _ := c.raw("GET", "/api/v1/tickets/"+ticket+"/comments", "", ""); status != http.StatusForbidden && status != http.StatusNotFound {
		t.Errorf("the comments about the IBAN answered %d", status)
	}
}

func TestIBAN_NeedsThePermissionAndTheRole(t *testing.T) {
	const iban = "CH9300762011623852958" // wrong, so Finance gets a ticket that shows it
	c := startAPI(t)
	number := c.call("POST", "/api/v1/onboardings", newEmployee(object{"iban": iban}), http.StatusCreated)["caseNumber"].(string)
	path := "/api/v1/tickets/" + c.until(number, "I_IBAN")
	shows := func() bool {
		_, text := c.raw("GET", path, "", "")
		return strings.Contains(strings.ReplaceAll(text, " ", ""), iban)
	}
	if shows() {
		t.Error("the token of the demo mode sees the IBAN")
	}
	for _, test := range []struct {
		user        string
		permissions []model.Permission
		want        bool
	}{
		{"monika.graf", []model.Permission{model.ReadTickets}, false},
		{"monika.graf", []model.Permission{model.ReadTickets, model.ReadIBAN}, true},
	} {
		c.personal(test.user, test.permissions...)
		if got := shows(); got != test.want {
			t.Errorf("%s with %v sees the IBAN: %v, want %v", test.user, test.permissions, got, test.want)
		}
	}
	// The page does not offer the permission to others, and it has no effect for them.
	reto := c.browser("reto.frei")
	if strings.Contains(reto.get("/profile/tokens", http.StatusOK, "cases:read"), "iban:read") {
		t.Error("the page offers iban:read to IT")
	}
	c.with(reto.newToken("/profile/tokens", options(model.ReadTickets, model.ReadIBAN)))
	if shows() {
		t.Error("IT sees the IBAN")
	}
}

func TestTickets_TakeReleaseAssignRetry(t *testing.T) {
	c := startAPI(t)
	number := c.call("POST", "/api/v1/onboardings", newEmployee(nil), http.StatusCreated)["caseNumber"].(string)
	facility := c.find("/api/v1/tickets?status=all&lane=department&case="+number, "tickets", "element", "T_Rolle")["ticketNumber"].(string)
	c.problem("POST", "/api/v1/tickets/"+facility+"/take", nil, 403, "forbidden", "personal token")
	c.problem("POST", "/api/v1/tickets/"+facility+"/retry", nil, 409, "conflict", "no failed step")

	// A ticket of a team, not of one person
	const member = "beat.huber"
	path := "/api/v1/tickets/" + c.until(number, "T_Badge")
	c.problem("POST", path+"/assign", object{"username": "lina.vogt"}, 422, "invalid", "responsible team")
	if view := c.call("POST", path+"/assign", object{"username": member}, http.StatusOK); view["status"] != "in_progress" || view["assignee"] == nil {
		t.Errorf("after the assignment: %v", view)
	}
	c.call("POST", path+"/release", nil, http.StatusOK)
	c.personal(member, model.CompleteTickets, model.ReadTickets)
	if view := c.call("POST", path+"/take", nil, http.StatusOK); view["status"] != "in_progress" {
		t.Errorf("after taking it: %v", view["status"])
	}
	c.personal(member, model.CompleteTickets)
	c.empty("POST", path+"/release", nil) // without tickets:read there is nothing to show
	c.personal("lina.vogt", model.CompleteTickets)
	c.problem("POST", path+"/take", nil, 403, "forbidden", "")
}

func TestCases_TimersCancelAndAudit(t *testing.T) {
	c := startAPI(t)
	number := c.call("POST", "/api/v1/onboardings", newEmployee(nil), http.StatusCreated)["caseNumber"].(string)
	c.problem("GET", "/api/v1/cases/"+number+"/audit", nil, 404, "not_found", "audit record")
	timers := c.rows("/api/v1/timers?search="+number, "timers")
	if len(timers) == 0 {
		t.Fatal("no timer is waiting")
	}
	fire := "/api/v1/cases/" + number + "/timers/" + number64(timers[0]["id"]) + "/fire"
	c.call("POST", fire, nil, http.StatusOK)
	c.problem("POST", fire, nil, 409, "conflict", "")
	c.problem("POST", "/api/v1/cases/"+number+"/cancel", object{"reason": ""}, 422, "invalid", "")
	if view := c.call("POST", "/api/v1/cases/"+number+"/cancel", object{"reason": "Contract was not signed"}, http.StatusOK); view["status"] != "cancelled" {
		t.Errorf("the case is %v", view["status"])
	}
	if fields := c.call("GET", "/api/v1/onboardings/fields", nil, http.StatusOK)["fields"].([]any); len(fields) < 5 {
		t.Errorf("only %d fields", len(fields))
	}
	c.call("GET", "/api/v1/offboardings/fields", nil, http.StatusOK)

	c.personal("anna.keller", model.ManageCases)
	c.problem("GET", "/api/v1/timers", nil, 403, "forbidden", "administrator")
}

func TestLists_HaveTheSameParameters(t *testing.T) {
	c := startAPI(t)
	all := c.call("GET", "/api/v1/users?sort=username", nil, http.StatusOK)
	total := int(all["total"].(float64))
	names := func(answer object) (names []string) {
		for _, user := range answer["users"].([]any) {
			names = append(names, user.(object)["username"].(string))
		}
		return names
	}
	everybody := names(all)
	if len(everybody) != total || !slices.IsSorted(everybody) {
		t.Errorf("total %d, users %v", total, everybody)
	}
	if got := names(c.call("GET", "/api/v1/users?sort=username&pageSize=2&page=2", nil, http.StatusOK)); !slices.Equal(got, everybody[2:4]) {
		t.Errorf("page 2 is %v, want %v", got, everybody[2:4])
	}
	if got := names(c.call("GET", "/api/v1/users?sort=-username&pageSize=1", nil, http.StatusOK)); got[0] != everybody[total-1] {
		t.Errorf("the reversed list starts with %v", got)
	}
	if got := names(c.call("GET", "/api/v1/users?search=KELLER", nil, http.StatusOK)); !slices.Equal(got, []string{"anna.keller"}) {
		t.Errorf("the search finds %v", got)
	}
	if got := names(c.call("GET", "/api/v1/users?roles=it", nil, http.StatusOK)); !slices.Equal(got, []string{"reto.frei"}) {
		t.Errorf("the filter finds %v", got)
	}
	if got := c.call("GET", "/api/v1/users?page=999", nil, http.StatusOK)["users"].([]any); len(got) != 0 {
		t.Errorf("a page behind the end has %d users", len(got))
	}
	c.problem("GET", "/api/v1/users?pageSize=501", nil, 422, "invalid", "pageSize")
	c.problem("GET", "/api/v1/users?page=0", nil, 422, "invalid", "page")
	c.problem("GET", "/api/v1/users?sort=password", nil, 422, "invalid", "username")

	for _, path := range []string{"cases", "tickets?status=all", "timers", "role-profiles", "departments", "locations", "cost-centres", "devices", "holidays", "tokens", "log", "outbox"} {
		separator := "?"
		if strings.Contains(path, "?") {
			separator = "&"
		}
		answer := c.call("GET", "/api/v1/"+path+separator+"pageSize=1", nil, http.StatusOK)
		if answer["pageSize"] != 1.0 || answer["page"] != 1.0 {
			t.Errorf("%s: %v", path, answer)
		}
	}
}

func TestErrors_FollowTheStandard(t *testing.T) {
	c := startAPI(t)
	answer := c.call("POST", "/api/v1/departments", object{"name": ""}, http.StatusUnprocessableEntity)
	if c.answer.Get("Content-Type") != "application/problem+json" {
		t.Errorf("content type %q", c.answer.Get("Content-Type"))
	}
	if answer["status"] != 422.0 || answer["code"] != "invalid" || answer["field"] != "name" || answer["title"] == "" || answer["detail"] != answer["error"].(object)["message"] {
		t.Errorf("got %v", answer)
	}
}

func TestMasterData_VersionsProtectChanges(t *testing.T) {
	c := startAPI(t)
	created := c.call("POST", "/api/v1/departments", object{"name": "Logistics"}, http.StatusCreated)
	path := "/api/v1/departments/" + number64(created["id"])
	if created["active"] != true || c.answer.Get("ETag") == "" {
		t.Errorf("created: %v with the version %q", created, c.answer.Get("ETag"))
	}
	version := c.answer.Get("ETag")
	c.problem("PATCH", path, object{"name": "Warehouse"}, 428, "precondition_required", "If-Match")
	remove := c.header("If-Match", version)
	if changed := c.call("PATCH", path, object{"development": true}, http.StatusOK); changed["name"] != "Logistics" || changed["development"] != true {
		t.Errorf("a field that was not sent has changed: %v", changed)
	}
	c.problem("PATCH", path, object{"name": "Warehouse"}, 412, "precondition_failed", "in the meantime")
	remove()
	c.change(path, object{"active": false})
	c.problem("POST", "/api/v1/departments", object{"name": "Logistics"}, 422, "invalid", "already exists")
	c.problem("GET", "/api/v1/departments/99999", nil, 404, "not_found", "")
	c.problem("POST", "/api/v1/departments", object{"name": "X1", "colour": "red"}, 422, "invalid", "colour")

	holiday := c.call("POST", "/api/v1/holidays", object{"day": "2027-08-02", "name": "Day after the national day"}, http.StatusCreated)
	defer c.header("If-Match", "*")()
	c.empty("DELETE", "/api/v1/holidays/"+number64(holiday["id"]), nil)
	if status, _ := c.raw("DELETE", path, "", ""); status == http.StatusNoContent {
		t.Error("a department was deleted")
	}
}

func TestMasterData_RoleProfilesAndDevices(t *testing.T) {
	c := startAPI(t)
	profile := c.call("POST", "/api/v1/role-profiles", object{"name": "Tester", "groups": []string{"GG_Office", "GG_Lab"}, "highVoltage": true}, http.StatusCreated)
	if profile["requiresTraining"] != true || len(profile["groups"].([]any)) != 2 {
		t.Errorf("created: %v", profile)
	}
	path := "/api/v1/role-profiles/" + number64(profile["id"])
	c.change(path, object{"active": false})
	for _, row := range c.rows("/api/v1/role-profiles", "roleProfiles") {
		if row["name"] == "Tester" {
			t.Error("the list of profiles that can be chosen contains an inactive one")
		}
	}
	c.find("/api/v1/role-profiles?active=false", "roleProfiles", "name", "Tester")

	device := c.call("POST", "/api/v1/devices", object{"kind": "laptop", "model": "ThinkPad T14", "serial": "PF4X9K21"}, http.StatusCreated)
	if device["status"] != "in_stock" {
		t.Errorf("the new device is %v", device["status"])
	}
	defer c.header("If-Match", "*")()
	c.problem("PATCH", "/api/v1/devices/"+number64(device["id"]), object{"status": "issued"}, 422, "invalid", "")
	if got := c.call("PATCH", "/api/v1/devices/"+number64(device["id"]), object{"status": "retired"}, http.StatusOK); got["status"] != "retired" {
		t.Errorf("the device is %v", got["status"])
	}
}

func TestUsers_RolesSessionsAndTheLastAdministrator(t *testing.T) {
	c := startAPI(t)
	user := c.call("POST", "/api/v1/users", object{"type": "local", "name": "Nina Roth", "username": "nina.roth", "password": "Sommer-Regen-42!", "roles": []string{"it"}}, http.StatusCreated)
	if user["mustChangePassword"] != true || user["roles"].([]any)[0] != "it" {
		t.Errorf("created: %v", user)
	}
	path := "/api/v1/users/" + number64(user["id"])
	if got := c.change(path, object{"roles": []string{"it", "facility"}}); len(got["roles"].([]any)) != 2 || got["name"] != "Nina Roth" {
		t.Errorf("changed: %v", got)
	}
	defer c.header("If-Match", "*")()
	c.problem("PATCH", path, object{"roles": []string{"boss"}}, 422, "invalid", "administrator")
	c.problem("PATCH", path, object{"password": "short"}, 422, "invalid", "")
	admin := c.find("/api/v1/users?username=admin", "users", "username", "admin")
	c.problem("PATCH", "/api/v1/users/"+number64(admin["id"]), object{"active": false}, 422, "invalid", "")
	c.problem("PATCH", "/api/v1/users/"+number64(admin["id"]), object{"roles": []string{}}, 422, "invalid", "")

	reto := c.browser("reto.frei")
	id := number64(c.find("/api/v1/users?username=reto.frei", "users", "username", "reto.frei")["id"])
	c.empty("DELETE", "/api/v1/users/"+id+"/sessions", nil)
	reto.get("/tickets", http.StatusOK, "Sign in")
	c.empty("DELETE", "/api/v1/users/"+id+"/picture", nil)
	if entries := c.call("GET", "/api/v1/directory?search=frei", nil, http.StatusOK); entries["simulated"] != true {
		t.Errorf("directory: %v", entries)
	}
	log := c.rows("/api/v1/log?search=nina.roth", "entries")
	if len(log) == 0 || !strings.Contains(log[0]["actor"].(string), "via API token") {
		t.Errorf("the audit log does not name the token: %v", log)
	}
}

func TestSettings_PreviewChangeAndSecrets(t *testing.T) {
	const secret = "smtp-Secret-4711"
	t.Cleanup(func() { password.Use(password.Default()) })
	c := startAPI(t)
	c.passwords = append(c.passwords, secret)
	groups := c.call("GET", "/api/v1/settings", nil, http.StatusOK)["groups"].([]any)
	for _, group := range groups {
		c.call("GET", "/api/v1/settings/"+group.(string), nil, http.StatusOK)
	}
	diff := c.call("POST", "/api/v1/settings/mail/preview", object{settings.SMTPPort: 587, settings.SMTPPassword: secret}, http.StatusOK)["diff"].(string)
	if !strings.Contains(diff, `+mail.port = "587"`) && !strings.Contains(diff, `"587"`) || strings.Contains(diff, secret) || !strings.Contains(diff, "******") {
		t.Errorf("the preview is\n%s", diff)
	}
	if c.call("GET", "/api/v1/settings/mail", nil, http.StatusOK)["values"].(object)[settings.SMTPPort] == 587.0 {
		t.Error("the preview has changed the setting")
	}
	changed := c.change("/api/v1/settings/mail", object{settings.SMTPPort: 587, settings.SMTPPassword: secret})
	if changed["values"].(object)[settings.SMTPPort] != 587.0 || changed["secrets"].(object)[settings.SMTPPassword] != true {
		t.Errorf("after the change: %v", changed)
	}
	c.problem("PATCH", "/api/v1/settings/mail", object{settings.SMTPPort: 25}, 428, "precondition_required", "")

	rules := c.change("/api/v1/settings/passwords", object{"min_length": 14})
	if rules["values"].(object)["min_length"] != 14.0 {
		t.Errorf("password rules: %v", rules)
	}
	if result := c.call("POST", "/api/v1/settings/ldap/test", nil, http.StatusOK); result["ok"] != true {
		t.Errorf("the test of the simulated directory: %v", result)
	}
	if result := c.call("POST", "/api/v1/settings/sso/test", nil, http.StatusOK); result["ok"] != false || result["message"] == "" {
		t.Errorf("the test of a missing provider: %v", result)
	}
	c.problem("POST", "/api/v1/settings/api/test", nil, 404, "not_found", "")
	c.problem("GET", "/api/v1/settings/colours", nil, 404, "not_found", "")
	c.problem("POST", "/api/v1/settings/database/preview", object{"host": "db"}, 409, "conflict", "")
	if strings.Contains(c.responses.String(), secret) {
		t.Error("an answer contains the secret")
	}
}

func TestIdempotencyKey_CreatesOnlyOnce(t *testing.T) {
	c := startAPI(t)
	remove := c.header("Idempotency-Key", "import-1")
	first := c.call("POST", "/api/v1/onboardings", newEmployee(nil), http.StatusCreated)
	second := c.call("POST", "/api/v1/onboardings", newEmployee(nil), http.StatusCreated)
	if first["caseNumber"] != second["caseNumber"] || c.answer.Get("Idempotency-Replayed") != "true" {
		t.Errorf("got %v and %v", first, second)
	}
	c.problem("POST", "/api/v1/onboardings", newEmployee(object{"lastName": "Sommer"}), 422, "invalid", "another request")
	// Another token has its own keys.
	demoToken := c.request
	c.personal("anna.keller", model.CreateCases)
	other := c.header("Idempotency-Key", "import-1")
	if got := c.call("POST", "/api/v1/onboardings", newEmployee(object{"lastName": "Sommer"}), http.StatusCreated); got["caseNumber"] == first["caseNumber"] {
		t.Error("the key of another token was used")
	}
	other()
	c.request = demoToken
	remove()

	// A refused request does not use up the key, and after a day the key is free.
	defer c.header("Idempotency-Key", "import-2")()
	c.call("POST", "/api/v1/departments", object{"name": ""}, http.StatusUnprocessableEntity)
	c.call("POST", "/api/v1/departments", object{"name": "Logistics"}, http.StatusCreated)
	later := c.clock.Load().Add(25 * time.Hour)
	c.clock.Store(&later)
	c.call("POST", "/api/v1/departments", object{"name": "Warehouse"}, http.StatusCreated)
}

func TestLimit_StopsTooManyRequests(t *testing.T) {
	c := startAPI(t)
	c.set(settings.APILimit, "10")
	for range 10 {
		c.call("GET", "/api/v1/status", nil, http.StatusOK)
	}
	c.problem("GET", "/api/v1/status", nil, 429, "too_many_requests", "10")
	if wait := c.answer.Get("Retry-After"); wait == "" || wait == "0" {
		t.Errorf("Retry-After is %q", wait)
	}
	demoToken := c.request
	c.personal("anna.keller", model.ReadCases)
	c.call("GET", "/api/v1/cases", nil, http.StatusOK) // the limit counts every token on its own
	c.request = demoToken
	later := c.clock.Load().Add(time.Minute)
	c.clock.Store(&later)
	c.call("GET", "/api/v1/status", nil, http.StatusOK)
}

func TestTokens_NeverPassOnMoreRights(t *testing.T) {
	c := startAPI(t)
	c.personal("anna.keller", model.WriteTokens, model.ReadProfile, model.ReadCases)
	c.problem("POST", "/api/v1/profile/tokens", object{"name": "More", "permissions": []string{"tickets:complete"}, "days": 5}, 422, "invalid", "tickets:complete")
	c.problem("POST", "/api/v1/profile/tokens", object{"name": "Longer", "permissions": []string{"cases:read"}, "days": 200}, 422, "invalid", "longer")
	c.problem("POST", "/api/v1/tokens", object{"name": "Service", "permissions": []string{"cases:read"}, "days": 5}, 403, "forbidden", "administrator")
	c.problem("POST", "/api/v1/tokens/scim", nil, 403, "forbidden", "")
	created := c.call("POST", "/api/v1/profile/tokens", object{"name": "Reporting", "permissions": []string{"cases:read"}, "days": 5}, http.StatusCreated)
	creator := c.request
	c.with(created["token"].(string))
	c.call("GET", "/api/v1/cases", nil, http.StatusOK)
	c.problem("GET", "/api/v1/profile", nil, 403, "forbidden", "profile:read")
	c.request = creator
	if rows := c.rows("/api/v1/profile/tokens", "tokens"); len(rows) != 2 {
		t.Errorf("own tokens: %v", rows)
	}
	c.empty("DELETE", "/api/v1/profile/tokens/"+number64(created["id"]), nil)
	c.with(created["token"].(string))
	c.problem("GET", "/api/v1/cases", nil, 401, "unauthorized", "")

	// Rights of administrators have no effect in the hands of others.
	c.personal("anna.keller", model.ReadUsers, model.WriteSettings, model.ReadOperations)
	for _, path := range []string{"users", "log", "outbox", "tokens"} {
		c.problem("GET", "/api/v1/"+path, nil, 403, "forbidden", "administrator")
	}
}

func TestServiceTokens_CreateAndRevoke(t *testing.T) {
	c := startAPI(t)
	service := c.call("POST", "/api/v1/tokens", object{"name": "Export", "permissions": []string{"cases:read"}, "allowedFrom": []string{"127.0.0.1"}, "days": 5}, http.StatusCreated)
	c.empty("DELETE", "/api/v1/tokens/"+number64(service["id"]), nil)
	if row := c.find("/api/v1/tokens?revoked=true", "tokens", "name", "Export"); row["token"] != nil {
		t.Error("the list shows the token")
	}
	c.call("POST", "/api/v1/tokens/scim", nil, http.StatusCreated)
	c.problem("GET", "/api/v1/profile", nil, 403, "forbidden", "personal token")
}

func TestProfile_ReadAndChange(t *testing.T) {
	c := startAPI(t)
	c.personal("anna.keller", model.ReadProfile, model.WriteProfile)
	if profile := c.call("GET", "/api/v1/profile", nil, http.StatusOK); profile["username"] != "anna.keller" || profile["pictureSource"] != "initials" {
		t.Errorf("profile: %v", profile)
	}
	if profile := c.call("PATCH", "/api/v1/profile", object{"language": "de"}, http.StatusOK); profile["language"] != "de" {
		t.Errorf("language: %v", profile)
	}
	c.call("PATCH", "/api/v1/profile", object{"language": "en"}, http.StatusOK)
	c.problem("PATCH", "/api/v1/profile", object{"language": "xx"}, 422, "invalid", "")
	c.problem("PATCH", "/api/v1/profile", object{"name": "Boss"}, 422, "invalid", "name")

	var file bytes.Buffer
	if err := png.Encode(&file, image.NewGray(image.Rect(0, 0, 30, 20))); err != nil {
		t.Fatal(err)
	}
	profile := c.call("PUT", "/api/v1/profile/picture", object{"source": "upload", "data": base64.StdEncoding.EncodeToString(file.Bytes())}, http.StatusOK)
	address, found := strings.CutPrefix(profile["pictureUrl"].(string), "http://localhost:8080")
	if !found {
		t.Fatalf("picture: %v", profile)
	}
	if status, content := c.raw("GET", address, "", ""); status != http.StatusOK || !strings.HasPrefix(content, "\xff\xd8") {
		t.Errorf("the picture answered %d", status)
	}
	c.problem("PUT", "/api/v1/profile/picture", object{"source": "upload", "data": "bm90IGEgcGljdHVyZQ=="}, 422, "invalid", "")
	c.problem("PUT", "/api/v1/profile/picture", object{"source": "gravatar"}, 422, "invalid", "administrator")
	c.call("PUT", "/api/v1/profile/picture", object{"source": "initials"}, http.StatusOK)

	anna := c.browser("anna.keller")
	if sessions := c.rows("/api/v1/profile/sessions", "sessions"); len(sessions) == 0 {
		t.Error("no session is listed")
	}
	c.empty("DELETE", "/api/v1/profile/sessions", nil)
	anna.get("/tickets", http.StatusOK, "Sign in")
}

func TestStatus_ShowsVersionAndDemo(t *testing.T) {
	c := startAPI(t)
	if status := c.call("GET", "/api/v1/status", nil, http.StatusOK); status["demo"] != true || status["version"] == "" {
		t.Errorf("status: %v", status)
	}
	c.problem("POST", "/api/v1/outbox/99999/send", nil, 409, "conflict", "switch on sending")
}
