package web

import (
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

const cookieName = "surrwerk_session"

// sessions keeps the logins in memory. After a restart people log in again.
type sessions struct {
	mu   sync.Mutex
	now  func() time.Time
	byID map[string]session
}

type session struct {
	userID        int64
	epoch         int64 // of the user at login; a higher one ends the session
	created, seen time.Time
	flash         string // message for the next page
}

func newSessions(now func() time.Time) *sessions {
	return &sessions{now: now, byID: map[string]session{}}
}

func (s *sessions) create(user model.User) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for id, old := range s.byID {
		if now.Sub(old.created) > settings.MaxSessionHours*time.Hour {
			delete(s.byID, id)
		}
	}
	id := rand.Text()
	s.byID[id] = session{userID: user.ID, epoch: user.SessionEpoch, created: now, seen: now}
	return id
}

func (s *sessions) get(id string) (session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found, ok := s.byID[id]
	return found, ok
}

// use notes the activity of a session. It returns false and removes the
// session if it has ended.
func (s *sessions) use(id string, user model.User, limits accounts.SessionLimits) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	found, ok := s.byID[id]
	now := s.now()
	if !ok || found.epoch != user.SessionEpoch || now.Sub(found.seen) >= limits.Idle || now.Sub(found.created) >= limits.Lifetime {
		delete(s.byID, id)
		return false
	}
	found.seen = now
	s.byID[id] = found
	return true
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
	found, ok := r.server.sessions.get(cookie.Value)
	if !ok {
		return false
	}
	user, limits, err := r.server.Accounts.User(r.Context(), found.userID)
	if err != nil || !r.server.sessions.use(cookie.Value, user, limits) {
		return false
	}
	r.user, r.session = user, cookie.Value
	return true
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
	user, err := s.Accounts.Login(r.Context(), method, username, r.PostFormValue("password"), clientAddress(r))
	if err != nil {
		status := http.StatusUnauthorized
		if errors.Is(err, accounts.ErrTooManyAttempts) {
			status = http.StatusTooManyRequests
		}
		s.showLogin(w, r, status, loginData{Username: username, Error: err.Error()}, method)
		return
	}
	s.startSession(w, r, user)
	http.Redirect(w, r, "/tickets", http.StatusSeeOther)
}

// startSession always creates a new ID, so that an ID from before the login is
// worth nothing.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, user model.User) {
	if cookie, err := r.Cookie(cookieName); err == nil {
		s.sessions.remove(cookie.Value)
	}
	s.setCookie(w, r, s.sessions.create(user), 0)
}

// clientAddress is the other end of the connection. Headers such as
// X-Forwarded-For could be invented.
func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(cookieName); err == nil {
		s.sessions.remove(cookie.Value)
	}
	s.setCookie(w, r, "", -1)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// setCookie without an age lasts until the browser is closed. The server decides
// on its own when a session ends.
func (s *Server) setCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode})
}

func isAdmin(user model.User) bool { return user.Has(model.RoleAdmin) }

func startsCases(user model.User) bool { return user.Has(model.RoleHR) || isAdmin(user) }
