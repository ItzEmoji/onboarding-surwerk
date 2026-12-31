package web

import (
	"crypto/rand"
	"errors"
	"maps"
	"net"
	"net/http"
	"slices"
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
	userID         int64
	epoch          int64 // of the user at login; a higher one ends the session
	created, seen  time.Time
	agent, address string
	flash          string // message for the next page
	pending        *pendingConfig
}

func newSessions(now func() time.Time) *sessions {
	return &sessions{now: now, byID: map[string]session{}}
}

func (s *sessions) create(user model.User, r *http.Request) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for id, old := range s.byID {
		if now.Sub(old.created) > settings.MaxSessionHours*time.Hour {
			delete(s.byID, id)
		}
	}
	id := rand.Text()
	s.byID[id] = session{userID: user.ID, epoch: user.SessionEpoch, created: now, seen: now, agent: r.UserAgent(), address: clientAddress(r)}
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
	if !ok || !found.valid(user, now, limits) {
		delete(s.byID, id)
		return false
	}
	found.seen = now
	s.byID[id] = found
	return true
}

// list returns the sessions of a user that are still valid, the last used first.
func (s *sessions) list(user model.User, current string, limits accounts.SessionLimits) (rows []sessionRow) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for id, found := range s.byID {
		if found.userID == user.ID && found.valid(user, now, limits) {
			rows = append(rows, sessionRow{device(found.agent, user.Language), found.address, found.created, found.seen, id == current})
		}
	}
	slices.SortFunc(rows, func(a, b sessionRow) int { return b.Seen.Compare(a.Seen) })
	return rows
}

func (s *sessions) removeOthers(userID int64, current string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.DeleteFunc(s.byID, func(id string, found session) bool { return found.userID == userID && id != current })
}

func (s session) valid(user model.User, now time.Time, limits accounts.SessionLimits) bool {
	return s.epoch == user.SessionEpoch && now.Sub(s.seen) < limits.Idle && now.Sub(s.created) < limits.Lifetime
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
	r.user, r.session, r.chosen = user, cookie.Value, user.Language
	r.user.Language = r.lang() // the services speak the same language as the page
	return true
}

type loginData struct {
	Username, Error string
	Methods         []loginMethod // only if there is a choice
	Next            string        // the page to open afterwards
	Provider        string        // name of the SSO provider, empty if there is none
	SignedOut       bool          // the session at the provider may still exist
}

type loginMethod struct {
	Type   model.AccountType
	Chosen bool
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	s.showLogin(w, r, http.StatusOK, loginData{Next: r.URL.Query().Get("next"), SignedOut: r.URL.Query().Has("signed-out")}, "")
}

func (s *Server) showLogin(w http.ResponseWriter, httpRequest *http.Request, status int, data loginData, chosen model.AccountType) {
	r := &request{Request: httpRequest, w: w, server: s}
	values, err := s.Admin.Settings(r.Context())
	if err != nil {
		r.showError(err)
		return
	}
	data.Next = localPath(data.Next)
	if values.Bool(settings.SSOEnabled) {
		data.Provider = values[settings.SSOName]
	}
	if values.Bool(settings.ADLogin) {
		for _, method := range []model.AccountType{model.AccountDomain, model.AccountLocal} {
			data.Methods = append(data.Methods, loginMethod{method, method == chosen})
		}
	}
	r.render(status, "login", texts.SignIn.In(r.lang()), data)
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
		s.showLogin(w, r, status, loginData{Username: username, Error: texts.Say((&request{Request: r}).lang(), err), Next: r.PostFormValue("next")}, method)
		return
	}
	s.startSession(w, r, user)
	http.Redirect(w, r, localPath(r.PostFormValue("next")), http.StatusSeeOther)
}

// startSession always creates a new ID, so that an ID from before the login is
// worth nothing.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, user model.User) {
	if cookie, err := r.Cookie(cookieName); err == nil {
		s.sessions.remove(cookie.Value)
	}
	s.setCookie(w, r, s.sessions.create(user, r), 0)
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

func (s *Server) logout(w http.ResponseWriter, httpRequest *http.Request) {
	r := &request{Request: httpRequest, w: w, server: s}
	target := "/login"
	if r.authenticate() && r.user.Type == model.AccountSSO {
		values, err := s.Admin.Settings(r.Context())
		if err == nil && values.Bool(settings.SSOLogout) {
			target += "?signed-out"
		}
	}
	if cookie, err := r.Cookie(cookieName); err == nil {
		s.sessions.remove(cookie.Value)
	}
	s.setCookie(w, httpRequest, "", -1)
	http.Redirect(w, httpRequest, target, http.StatusSeeOther)
}

// setCookie without an age lasts until the browser is closed. The server decides
// on its own when a session ends.
func (s *Server) setCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode})
}

func isAdmin(user model.User) bool { return user.Has(model.RoleAdmin) }

func startsCases(user model.User) bool { return user.Has(model.RoleHR) || isAdmin(user) }

func (s *sessions) setPending(id string, change *pendingConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if found, ok := s.byID[id]; ok {
		found.pending = change
		s.byID[id] = found
	}
}

// takePending returns the change once, so that a second click does nothing.
func (s *sessions) takePending(id string) *pendingConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := s.byID[id]
	if found.pending == nil {
		return nil
	}
	pending := found.pending
	found.pending = nil
	s.byID[id] = found
	return pending
}
