package app

import (
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/demo"
)

var now = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

// browser is a client with cookies that follows redirects, like a real browser.
type browser struct {
	*testing.T
	client *http.Client
	base   string
}

func startDemo(t *testing.T) *httptest.Server {
	t.Helper()
	program, err := NewDemo(context.Background(), func() time.Time { return now }, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(program.Handler)
	t.Cleanup(server.Close)
	return server
}

func open(t *testing.T, server *httptest.Server, username string) browser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	b := browser{t, &http.Client{Jar: jar}, server.URL}
	if username != "" {
		b.post("/login", url.Values{"username": {username}, "password": {demo.Password}}, http.StatusOK, "My tickets")
	}
	return b
}

func (b browser) check(response *http.Response, err error, status int, contains string) string {
	b.Helper()
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		b.Fatal(err)
	}
	page := string(body)
	if response.StatusCode != status {
		b.Fatalf("%s answered %d, want %d", response.Request.URL.Path, response.StatusCode, status)
	}
	if !strings.Contains(page, contains) {
		b.Fatalf("%s does not contain %q:\n%s", response.Request.URL.Path, contains, page)
	}
	return page
}

func (b browser) get(path string, status int, contains string) string {
	b.Helper()
	response, err := b.client.Get(b.base + path)
	return b.check(response, err, status, contains)
}

func (b browser) post(path string, form url.Values, status int, contains string) string {
	b.Helper()
	response, err := b.client.PostForm(b.base+path, form)
	return b.check(response, err, status, contains)
}

func TestLogin(t *testing.T) {
	server := startDemo(t)
	b := open(t, server, "")
	b.get("/tickets", http.StatusOK, "Password") // redirected to the login
	for name, form := range map[string]url.Values{
		"wrong password": {"username": {"admin"}, "password": {"falsch"}},
		"unknown user":   {"username": {"niemand"}, "password": {demo.Password}},
		"empty password": {"username": {"admin"}, "password": {""}},
	} {
		t.Run(name, func(t *testing.T) {
			b.post("/login", form, http.StatusUnauthorized, "The user name or password is wrong")
		})
	}
	b = open(t, server, "admin")
	b.post("/logout", nil, http.StatusOK, "Password")
	b.get("/tickets", http.StatusOK, "Password")
}

func TestForeignWebsiteCannotSendForms(t *testing.T) {
	server := startDemo(t)
	b := open(t, server, "admin")
	request, err := http.NewRequest(http.MethodPost, server.URL+"/logout", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	response, err := b.client.Do(request)
	b.check(response, err, http.StatusForbidden, "")
	b.get("/tickets", http.StatusOK, "My tickets")
}

func TestPagesRespectPermissions(t *testing.T) {
	server := startDemo(t)
	finance := open(t, server, "monika.graf")
	finance.get("/new/onboarding", http.StatusForbidden, "Only HR can start cases")
	finance.post("/new/onboarding", url.Values{}, http.StatusForbidden, "")
	const foreign = "/tickets/EIN-2027-0006-01"
	page := finance.get(foreign, http.StatusOK, "You can view this ticket, but not change it")
	// Everybody may comment on what they can read, but nothing else.
	if _, content, found := strings.Cut(page, "<main"); !found || strings.Count(content, `method="post"`) != 1 || !strings.Contains(content, `action="`+foreign+`/comment"`) {
		t.Error("the page of a foreign ticket offers another change than a comment")
	}
	if !strings.Contains(page, `<a href="/cases" aria-current="page"`) {
		t.Error("the menu does not show a foreign ticket under Cases")
	}
	for _, action := range []string{"complete", "take", "release", "password"} {
		finance.post(foreign+"/"+action, url.Values{}, http.StatusForbidden, "")
	}
	finance.post(foreign+"/comment", url.Values{"text": {"From Finance"}}, http.StatusOK, "From Finance")
	finance.get("/cases/EIN-2027-0006", http.StatusOK, `href="`+foreign+`"`)
	finance.post("/cases/EIN-2027-0004/cancel", url.Values{"reason": {"Test"}}, http.StatusForbidden, "")
	finance.get("/missing", http.StatusNotFound, "This page does not exist")
	finance.get("/tickets/EIN-2027-9999-01", http.StatusNotFound, "")
}

func TestStartOnboarding(t *testing.T) {
	b := open(t, startDemo(t), "anna.keller")
	b.get("/new/onboarding", http.StatusOK, `pattern="`)
	form := url.Values{}
	for name, value := range demo.Person("Lea", "Zürcher", "Finance", "2027-02-01") {
		form.Set(name, value)
	}
	form.Set("lastName", "Zürcher3")
	page := b.post("/new/onboarding", form, http.StatusUnprocessableEntity, "Please use only letters")
	if !strings.Contains(page, `value="Zürcher3"`) || !strings.Contains(page, `aria-invalid="true"`) {
		t.Error("the form lost the input or does not mark the wrong field")
	}
	form.Set("lastName", "<b>Zürcher</b>")
	if page = b.post("/new/onboarding", form, http.StatusUnprocessableEntity, ""); strings.Contains(page, "<b>") {
		t.Error("the page contains unescaped input")
	}
	form.Set("lastName", "Zürcher")
	b.post("/new/onboarding", form, http.StatusOK, "is started")
}

func TestDeliveryNeedsRealSerialNumbers(t *testing.T) {
	b := open(t, startDemo(t), "reto.frei")
	const ticket = "/tickets/EIN-2027-0001-05"
	// The page names the original label, so that the way back to the model stays visible.
	page := b.get(ticket, http.StatusOK, "Delivery arrived")
	if !strings.Contains(page, "BPMN: I_Lieferung") || !strings.Contains(page, "«Lieferung eingetroffen»") {
		t.Error("the ticket does not show the label of the BPMN model")
	}
	form := url.Values{}
	for name, value := range demo.Answers("I_Lieferung", "EIN-2027-0001", "2027-01-04") {
		form.Set(name, value)
	}
	good := form.Get("laptopSerial")
	form.Set("laptopSerial", "irgendetwas")
	b.post(ticket+"/complete", form, http.StatusUnprocessableEntity, "at least one digit")
	form.Set("laptopSerial", good)
	b.post(ticket+"/complete", form, http.StatusOK, "is done")
}

func TestTicketActions(t *testing.T) {
	b := open(t, startDemo(t), "reto.frei")
	const ticket = "/tickets/EIN-2027-0004-04"
	b.post(ticket+"/take", nil, http.StatusOK, "In progress")
	b.post(ticket+"/release", nil, http.StatusOK, "Open")
	b.post(ticket+"/comment", url.Values{"text": {"The device is ready"}}, http.StatusOK, "The device is ready")
}

func TestAdminActionsOnCase(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	const path = "/cases/EIN-2027-0004"
	page := b.get(path, http.StatusOK, "Trigger now")
	_, rest, _ := strings.Cut(page, `action="`+path+`/timers/`)
	id, _, _ := strings.Cut(rest, `"`)
	b.post(path+"/timers/"+id, nil, http.StatusOK, "The timer is triggered")
	b.post(path+"/timers/abc", nil, http.StatusNotFound, "")
	b.post(path+"/cancel", url.Values{"reason": {""}}, http.StatusUnprocessableEntity, "")
	b.post(path+"/cancel", url.Values{"reason": {"Did not start the job"}}, http.StatusOK, "Did not start the job")
}

func TestAuditPage(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	b.get("/cases/AUS-2027-0001/audit", http.StatusOK, "Simulated.")
	b.get("/cases/EIN-2027-0004/audit", http.StatusNotFound, "no audit record")
	b.get("/cases?search=Yilmaz", http.StatusOK, "EIN-2027-0004")
	b.get("/new/offboarding", http.StatusOK, "Last working day")
}
