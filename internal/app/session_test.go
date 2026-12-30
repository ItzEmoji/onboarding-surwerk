package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/demo"
)

// demoWithClock starts the demo with a clock that the test can move.
func demoWithClock(t *testing.T) (server *httptest.Server, move func(time.Duration)) {
	t.Helper()
	clock := now
	program, err := NewDemo(context.Background(), func() time.Time { return clock }, nil)
	if err != nil {
		t.Fatal(err)
	}
	server = httptest.NewServer(program.Handler)
	t.Cleanup(server.Close)
	return server, func(d time.Duration) { clock = clock.Add(d) }
}

const signInPage = "<h1>Sign in</h1>"

func TestSession_EndsWithoutActivityAndAfterItsLifetime(t *testing.T) {
	server, move := demoWithClock(t)
	b := open(t, server, "reto.frei")
	move(59 * time.Minute)
	b.get("/cases", http.StatusOK, "<h1>Cases</h1>")
	move(60 * time.Minute)
	b.get("/cases", http.StatusOK, signInPage)

	b = open(t, server, "reto.frei")
	for range 14 { // always active, 50 minutes apart
		move(50 * time.Minute)
		b.get("/cases", http.StatusOK, "<h1>Cases</h1>")
	}
	move(50 * time.Minute)
	b.get("/cases", http.StatusOK, signInPage)
}

func TestLogin_CreatesANewSessionID(t *testing.T) {
	server := startDemo(t)
	b := open(t, server, "reto.frei")
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	before := b.client.Jar.Cookies(address)
	b.post("/login", url.Values{"username": {"reto.frei"}, "password": {demo.Password}}, http.StatusOK, "My tickets")
	after := b.client.Jar.Cookies(address)
	if len(before) != 1 || len(after) != 1 || before[0].Value == after[0].Value {
		t.Fatalf("cookies before %v and after %v the second login", before, after)
	}
	b.client.Jar.SetCookies(address, before)
	b.get("/tickets", http.StatusOK, signInPage)
}

func TestOneTimePassword_MustBeChangedFirst(t *testing.T) {
	server := startDemo(t)
	admin := open(t, server, "admin")
	admin.post("/admin/users/new", url.Values{"type": {"local"}, "name": {"Mia New"}, "username": {"mia.new"}, "password": {"quiet-river-lantern"},
		"role_hr": {"true"}, "active": {"true"}}, http.StatusOK, "User saved")
	b := open(t, server, "")
	b.post("/login", url.Values{"username": {"mia.new"}, "password": {"quiet-river-lantern"}}, http.StatusOK, "Somebody else set your current password")
	b.get("/cases", http.StatusOK, "Somebody else set your current password")
	change := func(current, next, repeat string, status int, contains string) {
		t.Helper()
		b.post("/password", url.Values{"current": {current}, "new": {next}, "repeat": {repeat}}, status, contains)
	}
	const next = "seven green bicycles"
	change("wrong", next, next, http.StatusUnprocessableEntity, "The current password is wrong")
	change("quiet-river-lantern", next, "something else", http.StatusUnprocessableEntity, "are different")
	change("quiet-river-lantern", "Password2027!", "Password2027!", http.StatusUnprocessableEntity, "too easy to guess")
	other := open(t, server, "")
	other.post("/login", url.Values{"username": {"mia.new"}, "password": {"quiet-river-lantern"}}, http.StatusOK, "")
	change("quiet-river-lantern", next, next, http.StatusOK, "Your password is changed")
	b.get("/cases", http.StatusOK, "<h1>Cases</h1>")
	other.get("/password", http.StatusOK, signInPage)
}

func TestSession_ChangesByAnAdministratorCountAtOnce(t *testing.T) {
	server := startDemo(t)
	admin, b := open(t, server, "admin"), open(t, server, "reto.frei")
	page := admin.get("/admin/users", http.StatusOK, "reto.frei")
	before, _, _ := strings.Cut(page, ">Reto Frei<")
	id := before[strings.LastIndex(before, "/admin/users/")+len("/admin/users/"):]
	id = strings.TrimRight(id, `"`)
	path := "/admin/users/" + id

	admin.post(path+"/sessions", nil, http.StatusOK, "All sessions of the user are ended")
	b.get("/cases", http.StatusOK, signInPage)
	b = open(t, server, "reto.frei")
	user := url.Values{"name": {"Reto Frei"}, "username": {"reto.frei"}, "role_it": {"true"}}
	admin.post(path, user, http.StatusOK, "User saved")
	b.get("/cases", http.StatusOK, signInPage)
	user.Set("active", "true")
	admin.post(path, user, http.StatusOK, "User saved")
	b.get("/cases", http.StatusOK, signInPage) // the old session stays ended
}

func TestLogin_TooManyAttempts(t *testing.T) {
	b := open(t, startDemo(t), "")
	wrong := url.Values{"username": {"reto.frei"}, "password": {"wrong"}}
	for range 4 {
		b.post("/login", wrong, http.StatusUnauthorized, "The user name or password is wrong")
	}
	b.post("/login", url.Values{"username": {"reto.frei"}, "password": {demo.Password}}, http.StatusTooManyRequests, "Too many attempts")
}

func TestSessionCookie_IsProtected(t *testing.T) {
	program, err := NewDemo(context.Background(), func() time.Time { return now }, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, https := range []bool{false, true} {
		server := httptest.NewUnstartedServer(program.Handler)
		if https {
			server.StartTLS()
		} else {
			server.Start()
		}
		defer server.Close()
		client := server.Client()
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		response, err := client.PostForm(server.URL+"/login", url.Values{"username": {"admin"}, "password": {demo.Password}})
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		cookies := response.Cookies()
		if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].Secure != https {
			t.Errorf("HTTPS %v: cookies %v", https, cookies)
		}
	}
}
