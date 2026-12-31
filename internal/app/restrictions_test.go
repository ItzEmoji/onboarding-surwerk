package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

var everythingAboutCases = []string{"cases:list", "cases:view", "cases:create", "cases:cancel", "case-history:view", "audit-records:view", "timers:list", "timers:fire",
	"tickets:list", "tickets:view", "tickets:complete", "ticket-assignment:take", "ticket-assignment:release", "ticket-assignment:assign",
	"comments:list", "comments:create", "comments:update", "comments:delete", "comments:list-on-cases", "comments:create-on-cases"}

// limited creates a token with these restrictions through the API. use switches
// to it, and back switches to the token without restrictions.
func (c *apiClient) limited(path string, restrictions object) (use, back func()) {
	c.Helper()
	created := c.call("POST", path, object{"name": "Limited", "permissions": everythingAboutCases, "restrictions": restrictions}, http.StatusCreated)
	before := c.request
	return func() { c.with(created["token"].(string)) }, func() { c.request = before }
}

func (c *apiClient) total(path string) int {
	c.Helper()
	return int(c.call("GET", path, nil, http.StatusOK)["total"].(float64))
}

// hidden checks that nothing tells a case or ticket apart from one that does not exist.
func (c *apiClient) hidden(path, number string) {
	c.Helper()
	unknown := number[:len(number)-1] + "x"
	real := c.problem("GET", fmt.Sprintf(path, number), nil, http.StatusNotFound, "not_found", "")
	other := c.problem("GET", fmt.Sprintf(path, unknown), nil, http.StatusNotFound, "not_found", "")
	if strings.ReplaceAll(real["message"].(string), number, "") != strings.ReplaceAll(other["message"].(string), unknown, "") {
		c.Errorf("the answers differ: %v and %v", real["message"], other["message"])
	}
}

func TestRestriction_LanesHideOtherTicketsEverywhere(t *testing.T) {
	c := startAPI(t)
	number := c.call("POST", "/api/v1/onboardings", newEmployee(nil), http.StatusCreated)["caseNumber"].(string)
	first := number + "-01" // T_Stamm of HR
	c.call("POST", "/api/v1/comments/add", object{"case": number, "text": "On the whole case"}, http.StatusCreated)
	secret := c.call("POST", "/api/v1/comments/add", object{"ticket": first, "text": "Zebra"}, http.StatusCreated)
	all := c.total("/api/v1/tickets?status=all")
	use, back := c.limited("/api/v1/tokens", object{"lanes": []string{"it"}})
	use()

	rows := c.rows("/api/v1/tickets?status=all", "tickets")
	if len(rows) == 0 || len(rows) != c.total("/api/v1/tickets?status=all") || len(rows) >= all {
		t.Errorf("%d tickets of %d are visible", len(rows), all)
	}
	for _, row := range rows {
		if row["lane"] != "it" {
			t.Errorf("a ticket of %v is visible", row["lane"])
		}
	}
	if found := c.total("/api/v1/tickets?status=all&search=" + first); found != 0 {
		t.Errorf("the search finds %d tickets of HR", found)
	}
	if found := c.total("/api/v1/tickets?status=all&lane=hr"); found != 0 {
		t.Errorf("the filter finds %d tickets of HR", found)
	}
	c.hidden("/api/v1/tickets/%s", first)
	c.hidden("/api/v1/tickets/%s/comments", first)
	c.hidden("/api/v1/cases/%s/comments", number)
	c.problem("POST", "/api/v1/tickets/"+first+"/comments", object{"text": "x"}, http.StatusNotFound, "not_found", "")
	c.problem("POST", "/api/v1/comments/add", object{"case": number, "text": "x"}, http.StatusNotFound, "not_found", "")
	c.problem("DELETE", "/api/v1/comments/"+number64(secret["id"]), nil, http.StatusNotFound, "not_found", "")
	c.problem("PATCH", "/api/v1/comments/"+number64(secret["id"]), object{"text": "x"}, http.StatusNotFound, "not_found", "")
	c.problem("POST", "/api/v1/tickets/"+first+"/complete", object{}, http.StatusNotFound, "not_found", "")
	c.problem("POST", "/api/v1/tickets/"+first+"/take", object{}, http.StatusNotFound, "not_found", "")
	c.problem("POST", "/api/v1/cases/"+number+"/cancel", object{"reason": "x"}, http.StatusNotFound, "not_found", "")
	c.problem("GET", "/api/v1/cases/"+number+"/audit", nil, http.StatusNotFound, "not_found", "")
	if timers := c.total("/api/v1/timers"); timers != 0 {
		t.Errorf("%d timers are visible", timers)
	}

	view := c.call("GET", "/api/v1/cases/"+number, nil, http.StatusOK)
	elements := map[any]bool{}
	for _, ticket := range view["tickets"].([]any) {
		elements[ticket.(object)["element"]] = true
		if ticket.(object)["lane"] != "it" {
			t.Errorf("the case shows a ticket of %v", ticket.(object)["lane"])
		}
	}
	for _, part := range []string{"steps", "history"} {
		for _, entry := range view[part].([]any) {
			if !elements[entry.(object)["element"]] {
				t.Errorf("%s shows %v", part, entry)
			}
		}
	}
	if len(view["comments"].([]any))+len(view["timers"].([]any)) != 0 || view["audit"] != nil || !slices.Contains(view["withheld"].([]any), any("timers")) {
		t.Errorf("parts of the whole case are visible: %v", view)
	}
	back()
	c.call("GET", "/api/v1/tickets/"+first, nil, http.StatusOK)

	// A case without a ticket of the team does not exist for the token.
	waiting := c.call("POST", "/api/v1/onboardings", object{"firstName": "Nora", "lastName": "Senn"}, http.StatusCreated)["caseNumber"].(string)
	cases := c.total("/api/v1/cases")
	use()
	c.hidden("/api/v1/cases/%s", waiting)
	if c.total("/api/v1/cases?search=Senn") != 0 || c.total("/api/v1/cases") >= cases {
		t.Error("the list or its total shows the case")
	}
}

func TestRestriction_CaseType(t *testing.T) {
	c := startAPI(t)
	number := c.call("POST", "/api/v1/onboardings", newEmployee(nil), http.StatusCreated)["caseNumber"].(string)
	use, _ := c.limited("/api/v1/tokens", object{"caseType": "offboarding"})
	use()
	c.hidden("/api/v1/cases/%s", number)
	c.hidden("/api/v1/tickets/%s", number+"-01")
	c.hidden("/api/v1/cases/%s/comments", number)
	for _, row := range c.rows("/api/v1/cases", "cases") {
		if row["type"] != "offboarding" {
			t.Errorf("%v is visible", row)
		}
	}
	if c.total("/api/v1/cases?type=onboarding") != 0 || c.total("/api/v1/tickets?status=all&case=EIN") != 0 {
		t.Error("a filter finds onboardings")
	}
	c.problem("POST", "/api/v1/onboardings", newEmployee(object{"firstName": "Tim"}), http.StatusNotFound, "not_found", "Offboarding")
	c.problem("GET", "/api/v1/onboardings/fields", nil, http.StatusNotFound, "not_found", "")
	c.call("GET", "/api/v1/offboardings/fields", nil, http.StatusOK)
}

func TestRestriction_Departments(t *testing.T) {
	c := startAPI(t)
	number := c.call("POST", "/api/v1/onboardings", newEmployee(object{"department": "Administration"}), http.StatusCreated)["caseNumber"].(string)
	use, _ := c.limited("/api/v1/tokens", object{"departments": []string{"Finance"}})
	use()
	c.hidden("/api/v1/cases/%s", number)
	c.hidden("/api/v1/tickets/%s", number+"-01")
	c.problem("POST", "/api/v1/onboardings", newEmployee(object{"firstName": "Tim", "department": "Administration"}), http.StatusUnprocessableEntity, "invalid", "")
	c.problem("POST", "/api/v1/onboardings", object{"firstName": "Tim", "lastName": "Senn"}, http.StatusUnprocessableEntity, "invalid", "department")
	// The same person is there already, but in a case that the token may not know.
	if answer := c.problem("POST", "/api/v1/onboardings", newEmployee(object{"department": "Finance"}), http.StatusConflict, "conflict", "already"); strings.Contains(fmt.Sprint(answer), number) {
		t.Errorf("the answer names the hidden case: %v", answer)
	}
	own := c.call("POST", "/api/v1/onboardings", newEmployee(object{"firstName": "Tim", "department": "Finance"}), http.StatusCreated)["caseNumber"].(string)
	c.call("GET", "/api/v1/cases/"+own, nil, http.StatusOK)
	for _, field := range c.call("GET", "/api/v1/onboardings/fields", nil, http.StatusOK)["fields"].([]any) {
		if field := field.(object); field["name"] == "department" && len(field["options"].([]any)) != 1 {
			t.Errorf("departments to choose from: %v", field["options"])
		}
	}
}

func TestRestriction_OnlyTicketsOfTheOwner(t *testing.T) {
	c := startAPI(t)
	number := c.call("POST", "/api/v1/onboardings", newEmployee(nil), http.StatusCreated)["caseNumber"].(string)
	c.personal("reto.frei", oldWriteTokens, oldReadCases, oldReadTickets, oldCompleteTickets)
	open := c.rows("/api/v1/tickets?case="+number, "tickets")
	mine := open[0]["ticketNumber"].(string)
	created := c.call("POST", "/api/v1/profile/tokens", object{"name": "Mine", "permissions": []string{"tickets:list", "tickets:view", "cases:list",
		"ticket-assignment:release"}, "restrictions": object{"onlyAssigned": true}}, http.StatusCreated)
	c.call("POST", "/api/v1/tickets/"+mine+"/take", object{}, http.StatusOK)
	c.with(created["token"].(string))
	if rows := c.rows("/api/v1/tickets?case="+number, "tickets"); len(rows) != 1 || rows[0]["ticketNumber"] != mine {
		t.Errorf("visible: %v", rows)
	}
	// Afterwards the ticket belongs to nobody, so the answer cannot show it.
	c.empty("POST", "/api/v1/tickets/"+mine+"/release", object{})
	c.hidden("/api/v1/tickets/%s", mine)
	if c.total("/api/v1/tickets?case="+number) != 0 || c.total("/api/v1/cases?search="+number) != 0 {
		t.Error("the ticket or its case is still visible")
	}
}

func TestRestriction_AddressesAndTimesAreRefusedWithoutDetails(t *testing.T) {
	c := startAPI(t)
	now := *c.clock.Load()
	at := func(d time.Duration) string { return now.Add(d).UTC().Format(time.RFC3339) }
	create := func(name string, restrictions object) func() {
		created := c.call("POST", "/api/v1/tokens", object{"name": name, "permissions": []string{"cases:list"}, "restrictions": restrictions}, http.StatusCreated)
		return func() { c.with(created["token"].(string)) }
	}
	denied := create("Denied", object{"addresses": object{"allow": []string{"127.0.0.0/8"}, "deny": []string{"127.0.0.1"}}})
	early := create("Early", object{"validFrom": at(time.Hour), "validUntil": at(2 * time.Hour)})
	demo := c.request
	unauthorized := func(use func()) string {
		use()
		defer func() { c.request = demo }()
		return c.problem("GET", "/api/v1/cases", nil, http.StatusUnauthorized, "unauthorized", "")["message"].(string)
	}
	answers := []string{unauthorized(denied), unauthorized(early), unauthorized(func() { c.with("swt_unknown") })}
	later := now.Add(90 * time.Minute)
	c.clock.Store(&later)
	early()
	c.call("GET", "/api/v1/cases", nil, http.StatusOK)
	c.request = demo
	later = now.Add(3 * time.Hour)
	c.clock.Store(&later)
	answers = append(answers, unauthorized(early), unauthorized(early))
	if len(slices.Compact(answers)) != 1 {
		t.Errorf("the answers tell the reasons apart: %q", answers)
	}
	entries := c.rows("/api/v1/log?search=refused", "entries")
	for _, reason := range []string{"“Denied” refused. Reason: It does not work from this address", "“Early” refused. Reason: It is not valid yet",
		"“Early” refused. Reason: It has expired", "Unknown API token refused"} {
		count := 0
		for _, entry := range entries {
			if strings.Contains(entry["text"].(string), reason) {
				count++
			}
		}
		if count != 1 {
			t.Errorf("the audit log contains %q %d times", reason, count)
		}
	}
}

func TestRestriction_RequestsPerMinute(t *testing.T) {
	c := startAPI(t)
	use, back := c.limited("/api/v1/tokens", object{"requestsPerMinute": 2})
	use()
	c.call("GET", "/api/v1/cases", nil, http.StatusOK)
	c.call("GET", "/api/v1/cases", nil, http.StatusOK)
	c.problem("GET", "/api/v1/cases", nil, http.StatusTooManyRequests, "too_many_requests", "2")
	back()
	c.problem("POST", "/api/v1/tokens", object{"name": "x", "permissions": []string{"cases:list"}, "restrictions": object{"requestsPerMinute": 601}}, 422, "invalid", "600")
}

func TestRestriction_WrongOnesAreRefused(t *testing.T) {
	c := startAPI(t)
	now := c.clock.Load().UTC()
	for _, test := range []struct {
		restrictions object
		permission   model.Permission
		field        string
	}{
		{object{"lane": []string{"it"}}, model.ListCases, "restrictions.lane"},
		{object{"lanes": []string{"kitchen"}}, model.ListCases, "kitchen"},
		{object{"lanes": "it"}, model.ListCases, "restrictions.lanes"},
		{object{"departments": []string{"Kitchen"}}, model.ListCases, "Kitchen"},
		{object{"caseType": "transfer"}, model.ListCases, "transfer"},
		{object{"onlyAssigned": true}, model.ListCases, "no person"},
		{object{"addresses": object{"deny": []string{"10.0.0.0/99"}}}, model.ListCases, "10.0.0.0/99"},
		{object{"addresses": object{"except": []string{"10.0.0.1"}}}, model.ListCases, "restrictions.addresses.except"},
		{object{"validUntil": "tomorrow"}, model.ListCases, "restrictions.validUntil"},
		{object{"validUntil": now.Add(-time.Hour).Format(time.RFC3339)}, model.ListCases, "future"},
		{object{"validUntil": now.AddDate(2, 0, 0).Format(time.RFC3339)}, model.ListCases, "longer"},
		{object{"lanes": []string{"finance"}}, model.ViewMetrics, "metrics:view"},
	} {
		c.problem("POST", "/api/v1/tokens", object{"name": "x", "permissions": []string{string(test.permission)}, "restrictions": test.restrictions},
			http.StatusUnprocessableEntity, "invalid", test.field)
	}
	// A token without an end can create others, as far as the settings allow.
	creator := c.browser("admin").newToken("/admin/tokens", exactly(model.ManageOtherTokens, model.ListCases))
	err := c.program.Tickets.Store.Update(context.Background(), func(tx *store.Tx) error {
		token, err := store.One(tx.APITokens, store.Eq{"name": "Test"})
		token.ExpiresAt = time.Time{}
		return errors.Join(err, tx.APITokens.Update(token))
	})
	if err != nil {
		t.Fatal(err)
	}
	endless := object{"name": "Endless", "permissions": []string{"cases:list"}, "restrictions": object{"validUntil": nil}}
	tooLong := object{"name": "x", "permissions": []string{"cases:list"}, "restrictions": object{"validUntil": now.AddDate(2, 0, 0).Format(time.RFC3339)}}
	c.with(creator)
	c.problem("POST", "/api/v1/tokens", tooLong, http.StatusUnprocessableEntity, "invalid", "365")
	c.problem("POST", "/api/v1/tokens", endless, http.StatusUnprocessableEntity, "invalid", "end")
	c.set(settings.APIEndless, "true")
	if created := c.call("POST", "/api/v1/tokens", endless, http.StatusCreated); created["expiresAt"] != nil {
		t.Errorf("the token ends: %v", created)
	}
	c.problem("POST", "/api/v1/tokens", object{"name": "SCIM", "permissions": []string{"tokens:create-scim"}}, http.StatusUnprocessableEntity, "invalid", "tokens:create-scim")
}

func TestRestriction_AreInheritedByNewTokens(t *testing.T) {
	c := startAPI(t)
	parent := c.call("POST", "/api/v1/tokens", object{"name": "Parent", "permissions": []string{"tokens:manage-others", "tickets:list"},
		"restrictions": object{"lanes": []string{"it"}, "addresses": object{"allow": []string{"127.0.0.0/8"}}}}, http.StatusCreated)
	c.with(parent["token"].(string))
	child := c.call("POST", "/api/v1/tokens", object{"name": "Child", "permissions": []string{"tickets:list"}, "days": 1}, http.StatusCreated)
	if limits := child["restrictions"].(object); fmt.Sprint(limits["lanes"]) != "[it]" || fmt.Sprint(limits["addresses"].(object)["allow"]) != "[127.0.0.0/8]" {
		t.Errorf("the restrictions are not inherited: %v", limits)
	}
	c.problem("POST", "/api/v1/tokens", object{"name": "Wider", "permissions": []string{"tickets:list"}, "days": 1, "restrictions": object{"lanes": []string{"hr"}}},
		http.StatusUnprocessableEntity, "invalid", "lanes")
	c.problem("POST", "/api/v1/tokens", object{"name": "Wider", "permissions": []string{"tickets:list"}, "days": 1, "allowedFrom": []string{"10.0.0.0/8"}},
		http.StatusUnprocessableEntity, "invalid", "addresses")
}
