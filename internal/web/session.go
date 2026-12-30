package web

import (
	"crypto/rand"
	"net/http"
	"sync"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

const (
	cookieName      = "surrwerk_session"
	sessionLifetime = 12 * time.Hour
)

// sessions keeps the logins in memory. After a restart people log in again.
type sessions struct {
	mu   sync.Mutex
	now  func() time.Time
	byID map[string]session
}

type session struct {
	userID  int64
	expires time.Time
	flash   string // message for the next page
}

func newSessions(now func() time.Time) *sessions {
	return &sessions{now: now, byID: map[string]session{}}
}

func (s *sessions) create(userID int64) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, old := range s.byID {
		if old.expires.Before(s.now()) {
			delete(s.byID, id)
		}
	}
	id := rand.Text()
	s.byID[id] = session{userID: userID, expires: s.now().Add(sessionLifetime)}
	return id
}

func (s *sessions) user(id string) (userID int64, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found, ok := s.byID[id]
	return found.userID, ok && found.expires.After(s.now())
}

func (s *sessions) remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.byID, id)
}

func (s *sessions) setFlash(id, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if found, ok := s.byID[id]; ok {
		found.flash = message
		s.byID[id] = found
	}
}

func (s *sessions) takeFlash(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := s.byID[id]
	message := found.flash
	if message != "" {
		found.flash = ""
		s.byID[id] = found
	}
	return message
}

// authenticate loads the user of the session. It reads the user every time, so
// that a changed role or a deactivated account counts at once.
func (r *request) authenticate() bool {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	userID, ok := r.server.sessions.user(cookie.Value)
	if !ok {
		return false
	}
	r.user, err = r.server.Accounts.User(r.Context(), userID)
	r.session = cookie.Value
	return err == nil
}

type loginData struct {
	Username, Error string
	Methods         []loginMethod // only if there is a choice
}

type loginMethod struct {
	Type   model.AccountType
	Chosen bool
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	s.showLogin(w, r, http.StatusOK, loginData{}, "")
}

func (s *Server) showLogin(w http.ResponseWriter, httpRequest *http.Request, status int, data loginData, chosen model.AccountType) {
	r := &request{Request: httpRequest, w: w, server: s}
	domain, err := s.Accounts.DomainLogin(r.Context())
	if err != nil {
		r.showError(err)
		return
	}
	if domain {
		for _, method := range []model.AccountType{model.AccountDomain, model.AccountLocal} {
			data.Methods = append(data.Methods, loginMethod{method, method == chosen})
		}
	}
	r.render(status, "login", texts.SignIn, data)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	username, method := r.PostFormValue("username"), model.AccountType(r.PostFormValue("method"))
	if method == "" { // the page has nothing to choose from
		method = model.AccountLocal
	}
	user, err := s.Accounts.Login(r.Context(), method, username, r.PostFormValue("password"))
	if err != nil {
		s.showLogin(w, r, http.StatusUnauthorized, loginData{Username: username, Error: err.Error()}, method)
		return
	}
	s.setCookie(w, r, s.sessions.create(user.ID), int(sessionLifetime.Seconds()))
	http.Redirect(w, r, "/tickets", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(cookieName); err == nil {
		s.sessions.remove(cookie.Value)
	}
	s.setCookie(w, r, "", -1)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) setCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode})
}

func isAdmin(user model.User) bool { return user.Has(model.RoleAdmin) }

func startsCases(user model.User) bool { return user.Has(model.RoleHR) || isAdmin(user) }
