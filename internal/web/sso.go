package web

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/sso"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

const (
	ssoPath    = "/login/sso"
	flowCookie = "surrwerk_sso"
	homePath   = "/tickets"
)

// localPath accepts only pages of this application, so that a link to the
// sign-in page cannot send anybody to a foreign website afterwards.
func localPath(next string) string {
	address, err := url.Parse(next)
	if err != nil || address.IsAbs() || address.Host != "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.Contains(next, `\`) {
		return homePath
	}
	return next
}

func baseAddress(r *http.Request) string { return (&apiRequest{Request: r}).base() }

func (r *request) ssoRedirect() string { return baseAddress(r.Request) + ssoPath + "/callback" }

// setFlow keeps the state of the sign-in in the browser. It is encrypted, so
// strangers who start many sign-ins do not fill the memory of the server.
func (s *Server) setFlow(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	// The provider sends people back from another website, which Lax allows.
	http.SetCookie(w, &http.Cookie{Name: flowCookie, Value: value, Path: ssoPath, MaxAge: maxAge,
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode})
}

func (s *Server) startSSO(w http.ResponseWriter, httpRequest *http.Request) {
	r := &request{Request: httpRequest, w: w, server: s}
	address, flow, err := s.SSO.Start(r.Context(), r.ssoRedirect(), localPath(r.URL.Query().Get("next")))
	if err != nil {
		s.refuseSSO(w, httpRequest, err, flow.Next)
		return
	}
	text, err := json.Marshal(flow)
	if err != nil {
		r.showError(err)
		return
	}
	s.setFlow(w, httpRequest, s.Tickets.Secrets.Encrypt(string(text)), int(sso.FlowTime.Seconds()))
	http.Redirect(w, httpRequest, address, http.StatusSeeOther)
}

func (s *Server) finishSSO(w http.ResponseWriter, r *http.Request) {
	var flow sso.Flow // stays empty without a valid cookie, and Finish refuses it
	if cookie, err := r.Cookie(flowCookie); err == nil {
		if text, err := s.Tickets.Secrets.Decrypt(cookie.Value); err == nil {
			_ = json.Unmarshal([]byte(text), &flow)
		}
	}
	s.setFlow(w, r, "", -1) // an answer counts once
	person, err := s.SSO.Finish(r.Context(), flow, r.URL.Query())
	if err != nil {
		s.refuseSSO(w, r, err, flow.Next)
		return
	}
	user, err := s.Accounts.SSOLogin(r.Context(), person, clientAddress(r))
	if err != nil {
		s.refuseSSO(w, r, err, flow.Next)
		return
	}
	s.startSession(w, r, user)
	http.Redirect(w, r, localPath(flow.Next), http.StatusSeeOther)
}

// refuseSSO shows the sign-in page again. Only known problems are explained;
// the details of all others are for the log.
func (s *Server) refuseSSO(w http.ResponseWriter, r *http.Request, err error, next string) {
	status, message := http.StatusBadGateway, sso.ErrFailed
	for known, code := range map[error]int{sso.ErrDisabled: http.StatusNotFound, sso.ErrExpired: http.StatusBadRequest, sso.ErrRefused: http.StatusUnauthorized,
		accounts.ErrNoAccess: http.StatusForbidden, accounts.ErrTooManyGroups: http.StatusForbidden} {
		if errors.Is(err, known) {
			status, message = code, known
		}
	}
	slog.Warn("Single sign-on failed", "address", clientAddress(r), "error", err)
	s.showLogin(w, r, status, loginData{Error: texts.Say((&request{Request: r}).lang(), message), Next: next}, "")
}

// logoutSSO is a link on the sign-in page and no automatic step: the Content
// Security Policy does not let a form lead to another website.
func (s *Server) logoutSSO(w http.ResponseWriter, r *http.Request) {
	address, err := s.SSO.LogoutURL(r.Context(), baseAddress(r)+"/login")
	if err != nil {
		slog.Warn("The provider cannot end the session", "error", err)
	}
	if address == "" {
		address = "/login"
	}
	http.Redirect(w, r, address, http.StatusSeeOther)
}

func (r *request) testSSO() error {
	message := texts.SSOReachable.In(r.lang())
	if err := r.server.SSO.Test(r.Context()); err != nil {
		message = texts.ConnectionTestFailed.With(err).In(r.lang())
	}
	return r.redirect("/admin/sso", message)
}
