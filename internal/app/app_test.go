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
		b.post("/login", url.Values{"username": {username}, "password": {demo.Password}}, http.StatusOK, "Meine Tickets")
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
	b.get("/tickets", http.StatusOK, "Passwort") // redirected to the login
	for name, form := range map[string]url.Values{
		"wrong password": {"username": {"admin"}, "password": {"falsch"}},
		"unknown user":   {"username": {"niemand"}, "password": {demo.Password}},
		"empty password": {"username": {"admin"}, "password": {""}},
	} {
		t.Run(name, func(t *testing.T) {
			b.post("/login", form, http.StatusUnauthorized, "Benutzername oder Passwort ist falsch")
		})
	}
	b = open(t, server, "admin")
	b.post("/logout", nil, http.StatusOK, "Passwort")
	b.get("/tickets", http.StatusOK, "Passwort")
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
	b.get("/tickets", http.StatusOK, "Meine Tickets")
}

func TestPagesRespectPermissions(t *testing.T) {
	server := startDemo(t)
	finance := open(t, server, "monika.graf")
	finance.get("/neu/eintritt", http.StatusForbidden, "Nur HR kann Vorgänge starten")
	finance.post("/neu/eintritt", url.Values{}, http.StatusForbidden, "")
	const foreign = "/tickets/EIN-2027-0006-01"
	page := finance.get(foreign, http.StatusOK, "Sie können dieses Ticket ansehen, aber nicht ändern")
	if _, content, found := strings.Cut(page, "<main"); !found || strings.Contains(content, `method="post"`) {
		t.Error("the page of a foreign ticket offers a change")
	}
	if !strings.Contains(page, `<a href="/vorgaenge" aria-current="page"`) {
		t.Error("the menu does not show a foreign ticket under Vorgänge")
	}
	for _, action := range []string{"erledigen", "uebernehmen", "freigeben", "passwort"} {
		finance.post(foreign+"/"+action, url.Values{}, http.StatusForbidden, "")
	}
	finance.post(foreign+"/kommentar", url.Values{"text": {"Test"}}, http.StatusForbidden, "")
	finance.get("/vorgaenge/EIN-2027-0006", http.StatusOK, `href="`+foreign+`"`)
	finance.post("/vorgaenge/EIN-2027-0004/abbrechen", url.Values{"reason": {"Test"}}, http.StatusForbidden, "")
	finance.get("/gibt-es-nicht", http.StatusNotFound, "Diese Seite gibt es nicht")
	finance.get("/tickets/EIN-2027-9999-01", http.StatusNotFound, "")
}

func TestStartOnboarding(t *testing.T) {
	b := open(t, startDemo(t), "anna.keller")
	b.get("/neu/eintritt", http.StatusOK, `pattern="`)
	form := url.Values{}
	for name, value := range demo.Person("Lea", "Zürcher", "Finanzen", "2027-02-01") {
		form.Set(name, value)
	}
	form.Set("lastName", "Zürcher3")
	page := b.post("/neu/eintritt", form, http.StatusUnprocessableEntity, "Bitte nur Buchstaben")
	if !strings.Contains(page, `value="Zürcher3"`) || !strings.Contains(page, `aria-invalid="true"`) {
		t.Error("the form lost the input or does not mark the wrong field")
	}
	form.Set("lastName", "<b>Zürcher</b>")
	if page = b.post("/neu/eintritt", form, http.StatusUnprocessableEntity, ""); strings.Contains(page, "<b>") {
		t.Error("the page contains unescaped input")
	}
	form.Set("lastName", "Zürcher")
	b.post("/neu/eintritt", form, http.StatusOK, "ist gestartet")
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
	b.post(ticket+"/erledigen", form, http.StatusUnprocessableEntity, "mindestens einer Ziffer")
	form.Set("laptopSerial", good)
	b.post(ticket+"/erledigen", form, http.StatusOK, "ist erledigt")
}

func TestTicketActions(t *testing.T) {
	b := open(t, startDemo(t), "reto.frei")
	const ticket = "/tickets/EIN-2027-0004-04"
	b.post(ticket+"/uebernehmen", nil, http.StatusOK, "In progress")
	b.post(ticket+"/freigeben", nil, http.StatusOK, "Open")
	b.post(ticket+"/kommentar", url.Values{"text": {"Gerät liegt bereit"}}, http.StatusOK, "Gerät liegt bereit")
}

func TestAdminActionsOnCase(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	const path = "/vorgaenge/EIN-2027-0004"
	page := b.get(path, http.StatusOK, "Jetzt auslösen")
	_, rest, _ := strings.Cut(page, `action="`+path+`/timer/`)
	id, _, _ := strings.Cut(rest, `"`)
	b.post(path+"/timer/"+id, nil, http.StatusOK, "Das Zeitereignis ist ausgelöst")
	b.post(path+"/timer/abc", nil, http.StatusNotFound, "")
	b.post(path+"/abbrechen", url.Values{"reason": {""}}, http.StatusUnprocessableEntity, "")
	b.post(path+"/abbrechen", url.Values{"reason": {"Stelle nicht angetreten"}}, http.StatusOK, "Stelle nicht angetreten")
}

func TestAuditPage(t *testing.T) {
	b := open(t, startDemo(t), "admin")
	b.get("/vorgaenge/AUS-2027-0001/nachweis", http.StatusOK, "Simuliert.")
	b.get("/vorgaenge/EIN-2027-0004/nachweis", http.StatusNotFound, "noch keinen Audit-Nachweis")
	b.get("/vorgaenge?suche=Yilmaz", http.StatusOK, "EIN-2027-0004")
	b.get("/neu/austritt", http.StatusOK, "Letzter Arbeitstag")
}
