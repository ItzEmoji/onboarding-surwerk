package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/ItzEmoji/onboarding-surwerk/internal/demo"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

type object = map[string]any

const jsonType = "application/json; charset=utf-8"

// demoCaller is how the history names the token of the demo mode.
const demoCaller = "Alex Admin via API token “Demo”"

// apiClient runs the demo program with a clock that the test controls and uses
// it only through the REST API.
type apiClient struct {
	*testing.T
	program *App
	clock   atomic.Pointer[time.Time]
	doc     *openapi3.T
	// request changes the next requests, for example their sender.
	request   func(*http.Request)
	answer    http.Header // of the last answer
	responses strings.Builder
	passwords []string // initial passwords that no answer may contain
}

func startAPI(t *testing.T) *apiClient {
	t.Helper()
	c := &apiClient{T: t, request: func(*http.Request) {}}
	start := now
	c.clock.Store(&start)
	var err error
	c.program, err = NewDemo(context.Background(), func() time.Time { return *c.clock.Load() }, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, description := c.raw("GET", "/api/openapi.json", "", "")
	if c.doc, err = openapi3.NewLoader().LoadFromData([]byte(description)); err != nil {
		t.Fatal(err)
	}
	c.responses.Reset() // the description contains a sample IBAN
	return c
}

func (c *apiClient) raw(method, path, contentType, body string) (int, string) {
	c.Helper()
	request := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body))
	request.RemoteAddr = "127.0.0.1:50000"
	request.Header.Set("Authorization", "Bearer "+c.program.DemoToken)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	c.request(request)
	recorder := httptest.NewRecorder()
	c.program.Handler.ServeHTTP(recorder, request)
	content, err := io.ReadAll(recorder.Body)
	if err != nil {
		c.Fatal(err)
	}
	c.responses.Write(content)
	c.answer = recorder.Header()
	return recorder.Code, string(content)
}

// call sends a request, checks the status and compares the answer with the
// OpenAPI file. The schemas forbid unknown fields, so nothing stays undocumented.
func (c *apiClient) call(method, path string, body object, status int) object {
	c.Helper()
	content := ""
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			c.Fatal(err)
		}
		content = string(encoded)
	}
	contentType := ""
	if method != "GET" && method != "DELETE" {
		contentType = jsonType
	}
	got, text := c.raw(method, path, contentType, content)
	if got != status {
		c.Fatalf("%s %s answered %d, want %d: %s", method, path, got, status, text)
	}
	var answer object
	if err := json.Unmarshal([]byte(text), &answer); err != nil {
		c.Fatalf("%s %s: %v in %s", method, path, err, text)
	}
	plain, _, _ := strings.Cut(path, "?")
	for pattern, item := range c.doc.Paths.Map() {
		if !fits(pattern, plain) || pattern != plain && c.doc.Paths.Value(plain) != nil { // tokens/verify is not tokens/{id}
			continue
		}
		if item.GetOperation(method) == nil {
			continue
		}
		response, kind := item.GetOperation(method).Responses.Status(status), "application/json"
		if status >= 400 {
			kind = "application/problem+json"
		}
		if response == nil {
			c.Fatalf("%s %s: status %d is not documented", method, pattern, status)
		}
		if err := response.Value.Content[kind].Schema.Value.VisitJSON(answer); err != nil {
			c.Errorf("%s %s does not match the documentation: %v", method, pattern, err)
		}
		return answer
	}
	c.Fatalf("%s is not documented", path)
	return nil
}

func fits(pattern, path string) bool {
	want, got := strings.Split(pattern, "/"), strings.Split(path, "/")
	return slices.EqualFunc(want, got, func(w, g string) bool { return w == g || strings.HasPrefix(w, "{") })
}

// problem sends a request that must fail and returns the error.
func (c *apiClient) problem(method, path string, body object, status int, code, message string) object {
	c.Helper()
	problem := c.call(method, path, body, status)["error"].(object)
	if problem["code"] != code || !strings.Contains(problem["message"].(string), message) {
		c.Errorf("%s %s: got error %v, want code %s with %q", method, path, problem, code, message)
	}
	return problem
}

// answers fills in the fields of a ticket the way a careful person would.
func (c *apiClient) answers(ticket object, choices map[string]string) object {
	fields := object{}
	for _, entry := range ticket["fields"].([]any) {
		field := entry.(object)
		name := field["name"].(string)
		if choice, chosen := choices[name]; chosen {
			fields[name] = choice
			continue
		}
		switch field["type"] {
		case "checkbox":
			fields[name] = true
		case "number":
			fields[name] = 100
		case "date":
			fields[name] = c.clock.Load().Format(time.DateOnly)
		case "select":
			fields[name] = field["options"].([]any)[0].(object)["value"]
		default:
			c.Fatalf("%v: no answer for the field %s", ticket["element"], name)
		}
	}
	return fields
}

// finish works on the case until it ends. It completes every ticket that
// appears and moves the clock to the next timer when there is nothing to do.
func (c *apiClient) finish(caseNumber string, choices map[string]string) (view object, elements []string) {
	c.Helper()
	for range 100 {
		if err := c.program.runDue(context.Background()); err != nil {
			c.Fatal(err)
		}
		c.notePasswords()
		open := c.call("GET", "/api/v1/tickets?case="+caseNumber, nil, http.StatusOK)["tickets"].([]any)
		for _, entry := range open {
			path := "/api/v1/tickets/" + entry.(object)["ticketNumber"].(string)
			ticket := c.call("GET", path, nil, http.StatusOK)
			done := c.call("POST", path+"/complete", object{"fields": c.answers(ticket, choices)}, http.StatusOK)
			if done["status"] != "done" || done["completedBy"] != demoCaller {
				c.Fatalf("completed ticket is %v by %v", done["status"], done["completedBy"])
			}
			elements = append(elements, ticket["element"].(string))
		}
		if len(open) > 0 {
			continue
		}
		view = c.call("GET", "/api/v1/cases/"+caseNumber, nil, http.StatusOK)
		if view["status"] != "running" {
			return view, elements
		}
		timers := view["timers"].([]any)
		if len(timers) == 0 {
			continue // an automatic step has just moved the case
		}
		next := time.Time{}
		for _, entry := range timers {
			due, err := time.Parse(time.RFC3339, entry.(object)["dueAt"].(string))
			if err != nil {
				c.Fatal(err)
			}
			if next.IsZero() || due.Before(next) {
				next = due
			}
		}
		if next.After(*c.clock.Load()) {
			c.clock.Store(&next)
		}
	}
	c.Fatalf("the case %s does not end", caseNumber)
	return nil, nil
}

func newEmployee(changes object) object {
	employee := object{"firstName": "Lea", "lastName": "Müller", "entryDate": "2027-02-01", "function": "Sachbearbeiterin",
		"department": "Finance", "supervisor": "hans.meier", "workload": 80, "location": "Headquarters", "iban": "CH9300762011623852957"}
	for name, value := range changes {
		employee[name] = value
	}
	return employee
}

// notePasswords reads what the automatic step T_AD has stored.
func (c *apiClient) notePasswords() {
	c.Helper()
	err := c.program.Tickets.Store.View(context.Background(), func(tx *store.Tx) error {
		employees, err := tx.Employees.Find(nil)
		for _, employee := range employees {
			if employee.InitialPassword == "" {
				continue
			}
			password, err := c.program.Tickets.Secrets.Decrypt(employee.InitialPassword)
			if err != nil {
				return err
			}
			c.passwords = append(c.passwords, password)
		}
		return err
	})
	if err != nil {
		c.Fatal(err)
	}
}

func (c *apiClient) employee(number string) (employee model.Employee) {
	c.Helper()
	err := c.program.Tickets.Store.View(context.Background(), func(tx *store.Tx) (err error) {
		employee, err = store.One(tx.Employees, store.Eq{"personnel_no": number})
		return err
	})
	if err != nil {
		c.Fatal(err)
	}
	return employee
}

func TestAPI_OnboardingAndOffboardingFromStartToEnd(t *testing.T) {
	cases := map[string]struct {
		employee object
		choices  map[string]string
		visited  []string
		avoided  []string
		groups   []string
	}{
		"outside Development": {object{}, map[string]string{"roleProfile": demo.OfficeProfile},
			[]string{"T_Rolle", "T_Badge", "T_Konten", "T_Personal", "T_Begr"}, []string{"T_NDA", "T_HV", "I_IBAN"}, []string{"GG_Office", "GG_Printers"}},
		"Development with an invalid IBAN": {object{"department": "Development", "iban": "CH9300762011623852958"},
			map[string]string{"roleProfile": demo.VehicleProfile},
			[]string{"T_NDA", "T_HV", "I_IBAN", "T_Badge", "T_Begr"}, nil, []string{"GG_HighVoltage"}},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			c := startAPI(t)
			test.choices["workplace"], test.choices["trainingBy"], test.choices["iban"] = "2nd floor, desk 14", "Kim Volt", "CH5604835012345678009"
			test.choices["laptopModel"], test.choices["phoneModel"] = "ThinkPad T14", "Pixel 10"
			test.choices["laptopSerial"], test.choices["phoneSerial"] = "API-LAP-0001", "API-TEL-0001"
			started := c.call("POST", "/api/v1/onboardings", newEmployee(test.employee), http.StatusCreated)
			number := started["caseNumber"].(string)
			if started["status"] != "running" || started["url"] != "http://localhost:8080/cases/"+number {
				t.Errorf("started = %v", started)
			}

			personnel := started["personnelNumber"].(string)
			view, elements := c.finish(number, test.choices)
			if view["status"] != "done" {
				t.Fatalf("the onboarding ended as %v", view["status"])
			}
			for _, element := range test.visited {
				if !slices.Contains(elements, element) {
					t.Errorf("%s got no ticket; tickets: %v", element, elements)
				}
			}
			for _, element := range test.avoided {
				if slices.Contains(elements, element) {
					t.Errorf("%s got a ticket", element)
				}
			}
			directory, err := c.program.Tickets.Directory(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			employee := c.employee(personnel)
			state, err := directory.State(context.Background(), employee.ObjectGUID)
			if err != nil || !state.Enabled {
				t.Errorf("the account is not enabled (error %v)", err)
			}
			for _, group := range test.groups {
				if !slices.Contains(state.Groups, group) {
					t.Errorf("the account is not in %s, only in %v", group, state.Groups)
				}
			}

			today := *c.clock.Load()
			leaving := c.call("POST", "/api/v1/offboardings", object{"login": employee.Login, "exitDate": today.AddDate(0, 0, 30).Format(time.DateOnly),
				"lastWorkDay": today.AddDate(0, 0, 20).Format(time.DateOnly)}, http.StatusCreated)
			view, _ = c.finish(leaving["caseNumber"].(string), nil)
			audit, _ := view["audit"].(object)
			if view["status"] != "done" || audit == nil {
				t.Fatalf("the offboarding ended as %v with audit record %v", view["status"], audit)
			}
			if audit["enabled"] != false || len(audit["groupsAfter"].([]any)) != 0 || len(audit["removedGroups"].([]any)) != len(state.Groups) {
				t.Errorf("audit record = %v", audit)
			}
			if state, err = directory.State(context.Background(), employee.ObjectGUID); err != nil || state.Enabled || len(state.Groups) != 0 {
				t.Errorf("after the offboarding the account is %+v (error %v)", state, err)
			}

			if len(c.passwords) == 0 {
				t.Error("the test has not seen an initial password")
			}
			answers := c.responses.String()
			for _, secret := range append(c.passwords, employee.IBAN, "CH9300762011623852958") {
				if strings.Contains(answers, secret) {
					t.Errorf("an answer contains the secret %q", secret)
				}
			}
		})
	}
}

func TestAPI_StartOnboarding(t *testing.T) {
	c := startAPI(t)
	const path = "/api/v1/onboardings"
	first := c.call("POST", path, newEmployee(object{"iban": "CH00"}), http.StatusCreated)
	if warnings := first["warnings"].([]any); len(warnings) != 1 || !strings.Contains(warnings[0].(string), "IBAN") {
		t.Errorf("warnings = %v, want one about the IBAN", warnings)
	}
	if again := c.problem("POST", path, newEmployee(nil), http.StatusConflict, "conflict", "already"); again["caseNumber"] != first["caseNumber"] {
		t.Errorf("the conflict names %v, want %v", again["caseNumber"], first["caseNumber"])
	}
	if history := c.call("GET", "/api/v1/cases/"+first["caseNumber"].(string), nil, http.StatusOK)["history"].([]any); history[0].(object)["actor"] != demoCaller {
		t.Errorf("actor = %v", history[0].(object)["actor"])
	}
	partial := c.call("POST", path, object{"firstName": "Jan", "lastName": "Teil"}, http.StatusCreated)
	open := c.call("GET", "/api/v1/tickets?lane=HR&case="+partial["caseNumber"].(string), nil, http.StatusOK)["tickets"].([]any)
	if len(open) != 1 || open[0].(object)["element"] != "T_Stamm" {
		t.Errorf("incomplete data led to %v, want one T_Stamm ticket", open)
	}
	if problem := c.problem("POST", path, newEmployee(object{"workload": 180}), http.StatusUnprocessableEntity, "invalid", "Workload"); problem["field"] != "workload" {
		t.Errorf("field = %v", problem["field"])
	}
	c.problem("POST", path, newEmployee(object{"salary": 1}), http.StatusUnprocessableEntity, "invalid", "salary")
	c.problem("POST", path, newEmployee(object{"function": []string{"a"}}), http.StatusUnprocessableEntity, "invalid", "function")
	c.problem("POST", path, newEmployee(object{"actor": "Anna Keller"}), http.StatusUnprocessableEntity, "invalid", "actor")
	c.problem("POST", "/api/v1/offboardings", object{"login": "nobody"}, http.StatusNotFound, "not_found", "nobody")
	c.problem("POST", "/api/v1/offboardings", object{}, http.StatusUnprocessableEntity, "invalid", "personnel number")
}

func TestAPI_ListsAndErrors(t *testing.T) {
	c := startAPI(t)
	if profiles := c.call("GET", "/api/v1/role-profiles", nil, http.StatusOK)["roleProfiles"].([]any); len(profiles) == 0 {
		t.Error("no role profiles")
	}
	all := len(c.call("GET", "/api/v1/cases", nil, http.StatusOK)["cases"].([]any))
	count := 0
	for _, caseType := range []string{"onboarding", "offboarding"} {
		for _, entry := range c.call("GET", "/api/v1/cases?type="+caseType, nil, http.StatusOK)["cases"].([]any) {
			count++
			if entry.(object)["type"] != caseType {
				t.Errorf("the filter %s returned %v", caseType, entry)
			}
		}
	}
	if all == 0 || count != all {
		t.Errorf("the filters return %d cases, all are %d", count, all)
	}
	c.problem("GET", "/api/v1/cases?type=urlaub", nil, http.StatusUnprocessableEntity, "invalid", "offboarding, onboarding")
	c.problem("GET", "/api/v1/cases?status=offen", nil, http.StatusUnprocessableEntity, "invalid", "running")
	c.problem("GET", "/api/v1/cases/EIN-1999-0001", nil, http.StatusNotFound, "not_found", "EIN-1999-0001")
	c.problem("GET", "/api/v1/tickets?status=offen", nil, http.StatusUnprocessableEntity, "invalid", "in_progress")
	c.problem("GET", "/api/v1/tickets/T-0", nil, http.StatusNotFound, "not_found", "T-0")
	c.problem("POST", "/api/v1/tickets/T-0/complete", object{}, http.StatusNotFound, "not_found", "T-0")

	ticket := c.call("GET", "/api/v1/tickets", nil, http.StatusOK)["tickets"].([]any)[0].(object)
	path := "/api/v1/tickets/" + ticket["ticketNumber"].(string)
	c.problem("POST", path+"/complete", object{"confirmed": true}, http.StatusUnprocessableEntity, "invalid", "fields")
	c.problem("POST", path+"/complete", object{"fields": "alle"}, http.StatusUnprocessableEntity, "invalid", "fields")
	c.problem("POST", path+"/comments", object{"text": " "}, http.StatusUnprocessableEntity, "invalid", "comment")
	comments := c.call("POST", path+"/comments", object{"text": "Greetings"}, http.StatusOK)["comments"].([]any)
	if last := comments[len(comments)-1].(object); last["text"] != "Greetings" || last["author"] != demoCaller {
		t.Errorf("comment = %v", last)
	}
}

// The rule has no exception, and a direct call is not a way around it (T_Rolle, T_HV).
func TestAPI_HighVoltageRuleApplies(t *testing.T) {
	c := startAPI(t)
	number := c.call("POST", "/api/v1/onboardings", newEmployee(nil), http.StatusCreated)["caseNumber"].(string)
	for _, entry := range c.call("GET", "/api/v1/tickets?case="+number, nil, http.StatusOK)["tickets"].([]any) {
		if ticket := entry.(object); ticket["element"] == "T_Rolle" {
			c.problem("POST", "/api/v1/tickets/"+ticket["ticketNumber"].(string)+"/complete",
				object{"fields": object{"roleProfile": demo.VehicleProfile}}, http.StatusUnprocessableEntity, "invalid", "high voltage")
			return
		}
	}
	t.Fatal("no ticket for T_Rolle")
}

func (c *apiClient) set(key, value string) {
	c.Helper()
	err := c.program.Tickets.Store.Update(context.Background(), func(tx *store.Tx) error {
		return tx.Settings.Insert(&model.Setting{Key: key, Value: value})
	})
	if err != nil {
		c.Fatal(err)
	}
}

func TestAPI_OnlyAllowedCallers(t *testing.T) {
	c := startAPI(t)
	from := func(address string) {
		c.request = func(r *http.Request) {
			r.RemoteAddr = address
			r.Header.Set("X-Forwarded-For", "127.0.0.1")
		}
	}
	want := func(name string, status int) {
		t.Helper()
		if got, answer := c.raw("GET", "/api/v1/cases", "", ""); got != status || status != http.StatusOK && !strings.Contains(answer, `"error"`) {
			t.Errorf("%s: got status %d, want %d", name, got, status)
		}
	}
	from("203.0.113.7:5000")
	want("another computer with a token", http.StatusOK)
	c.set(settings.APIRestricted, "true")
	want("another computer with an invented header", http.StatusForbidden)
	from("[::1]:5000")
	want("the server itself over IPv6", http.StatusOK)
	c.set(settings.APIAllowed, "203.0.113.0/24")
	from("[::ffff:203.0.113.7]:5000")
	want("an allowed address in IPv6 form", http.StatusOK)
	from("198.51.100.1:5000")
	want("an address outside the network", http.StatusForbidden)
	c.set(settings.APIEnabled, "false")
	from("127.0.0.1:5000")
	want("the API is switched off", http.StatusForbidden)
}

func TestAPI_AcceptsOnlyJSON(t *testing.T) {
	c := startAPI(t)
	const path = "/api/v1/onboardings"
	for name, test := range map[string]struct {
		contentType, body string
		status            int
	}{
		"form":          {"application/x-www-form-urlencoded", "firstName=Lea", http.StatusUnsupportedMediaType},
		"plain text":    {"text/plain", "{}", http.StatusUnsupportedMediaType},
		"no type":       {"", "{}", http.StatusUnsupportedMediaType},
		"other charset": {"application/json; charset=iso-8859-1", "{}", http.StatusUnsupportedMediaType},
		"wrong bytes":   {jsonType, "{\"firstName\":\"J\xfcrg\"}", http.StatusBadRequest},
		"no JSON":       {jsonType, "firstName", http.StatusBadRequest},
		"a list":        {jsonType, "[]", http.StatusBadRequest},
		"null":          {jsonType, "null", http.StatusBadRequest},
		"two objects":   {jsonType, "{}{}", http.StatusBadRequest},
		"too large":     {jsonType, `{"firstName":"` + strings.Repeat("x", 1<<20) + `"}`, http.StatusBadRequest},
	} {
		if status, answer := c.raw("POST", path, test.contentType, test.body); status != test.status || !strings.Contains(answer, `"error"`) {
			t.Errorf("%s: got status %d, want %d: %.200s", name, status, test.status, answer)
		}
	}
	for _, request := range [][2]string{{"DELETE", "/api/v1/cases"}, {"GET", "/api/v2/cases"}} {
		if status, answer := c.raw(request[0], request[1], "", ""); status != http.StatusNotFound || !strings.Contains(answer, `"not_found"`) {
			t.Errorf("%s %s: got status %d", request[0], request[1], status)
		}
	}
	examples := 1 // for the token, then PowerShell and curl
	for _, item := range c.doc.Paths.Map() {
		examples += 2 * len(item.Operations())
	}
	if status, page := c.raw("GET", "/api/docs", "", ""); status != http.StatusOK || strings.Count(page, `class="example"`) != examples || strings.Contains(page, "https://") {
		t.Errorf("the description has status %d, or an example is missing, or it needs the internet", status)
	}
}
