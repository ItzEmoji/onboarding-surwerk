// Package web serves the user interface and the REST API.
package web

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/pictures"
	"github.com/ItzEmoji/onboarding-surwerk/internal/scim"
	"github.com/ItzEmoji/onboarding-surwerk/internal/sso"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

//go:embed templates static
var embedded embed.FS

// Options are the services behind the pages.
type Options struct {
	Metrics  http.Handler // answers GET /metrics once the token is checked
	Tickets  *tickets.Service
	Admin    *admin.Service
	Accounts *accounts.Service
	Pictures *pictures.Service
	SSO      *sso.Service
	SCIM     http.Handler
	LoadDemo func(ctx context.Context) error // adds the sample data, or resets it in demo mode
	Demo     bool
	Database *admin.Database // nil in demo mode
	Assets   fs.FS           // templates and static files for development; nil uses the embedded ones
}

// Server answers all HTTP requests.
type Server struct {
	Options
	pages     pages
	sessions  *sessions
	handler   http.Handler
	endpoints []endpointDoc
	limiter   *limiter
	setup     setupGate
}

// maxBody limits what a client can send.
const maxBody = 1 << 20

// maxUpload leaves some room for the other parts of the form.
const maxUpload = pictures.MaxBytes + 64<<10

// New prepares the pages and routes.
func New(options Options) (*Server, error) {
	var files fs.FS = embedded
	if options.Assets != nil {
		files = options.Assets
	}
	parsed, err := parsePages(files)
	if err != nil {
		return nil, err
	}
	s := &Server{Options: options, pages: parsed, sessions: newSessions(options.Tickets.Now), limiter: &limiter{now: options.Tickets.Now}}
	if s.endpoints, err = describeEndpoints(); err != nil {
		return nil, err
	}
	static, err := fs.Sub(files, "static")
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.Handle("GET /static/fonts/", http.StripPrefix("/static/", cached(http.FileServerFS(static))))
	mux.Handle("GET /static/swagger-ui-5.36.0/", http.StripPrefix("/static/", cached(http.FileServerFS(static))))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	aboutRoutes(s, mux)
	mux.HandleFunc("GET /login", s.loginPage)
	mux.HandleFunc("POST /login", s.login)
	mux.HandleFunc("POST /logout", s.logout)
	mux.HandleFunc("GET "+ssoPath, s.startSSO)
	mux.HandleFunc("GET "+ssoPath+"/callback", s.finishSSO)
	mux.HandleFunc("GET "+ssoPath+"/logout", s.logoutSSO)
	for _, route := range adminRoutes() {
		mux.HandleFunc(route.pattern, s.page(adminOnly(route.handler)))
	}
	for _, route := range append(s.pageRoutes(), profileRoutes()...) {
		mux.HandleFunc(route.pattern, s.page(route.handler))
	}
	mux.HandleFunc("POST "+setupPath, s.enterSetup)
	for _, route := range setupRoutes() {
		mux.HandleFunc(route.pattern, s.setupAccess(route.handler))
	}
	for _, route := range apiRoutes() {
		mux.HandleFunc(route.method+" "+route.path, s.api(route))
	}
	for _, old := range []string{"/vorgaenge", "/neu", "/verwaltung"} {
		mux.HandleFunc("GET "+old, redirectOldAddress)
		mux.HandleFunc("GET "+old+"/", redirectOldAddress)
	}
	mux.HandleFunc("GET /metrics", s.api(apiRoute{permission: model.ReadMetrics, handler: func(r *apiRequest) error {
		s.Metrics.ServeHTTP(r.w, r.Request)
		return nil
	}}))
	mux.Handle(scim.Path+"/", options.SCIM)
	mux.HandleFunc("GET /api/docs", s.apiDocs)
	mux.HandleFunc("GET /api/openapi.json", openAPIFile)
	mux.HandleFunc("/api/", s.api(apiRoute{handler: func(*apiRequest) error {
		return apiProblem(tickets.NotFound, texts.EndpointUnknown)
	}}))
	mux.HandleFunc("/", s.page(func(*request) error {
		return &tickets.Error{Code: tickets.NotFound, Message: texts.PageUnknown}
	}))
	// Browsers say where a request comes from. A form on another website can
	// therefore not send anything in the name of a logged-in user.
	s.handler = secure(http.NewCrossOriginProtection().Handler(s.setupFirst(mux)))
	return s, nil
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "same-origin")
		header.Set("Cache-Control", "no-store")
		limit := int64(maxBody)
		switch r.URL.Path {
		case uploadPath:
			limit = maxUpload
		case apiPicturePath: // Base64 needs a third more
			limit = maxUpload * 4 / 3
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

// cached lets browsers keep the fonts, so that text does not flicker on every
// page, and Swagger UI, because it is large. Everything else is loaded again each time.
func cached(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=604800")
		next.ServeHTTP(w, r)
	})
}

// request is one request of a logged-in user.
type request struct {
	*http.Request
	w       http.ResponseWriter
	server  *Server
	session string
	user    model.User
	chosen  texts.Language // in the profile; user.Language is the one in use
}

type pageRoute struct {
	pattern string
	handler func(*request) error
}

func (s *Server) pageRoutes() []pageRoute {
	return []pageRoute{
		{"GET /{$}", func(r *request) error { return r.redirect("/tickets", "") }},
		{"GET " + passwordPath, (*request).passwordPage},
		{"POST " + passwordPath, (*request).changePassword},
		{"POST /introduction/close", (*request).closeIntroduction},
		{"GET /tickets", (*request).inbox},
		{"GET /tickets/{number}", (*request).ticket},
		{"POST /tickets/{number}/complete", (*request).completeTicket},
		{"POST /tickets/{number}/take", (*request).takeTicket},
		{"POST /tickets/{number}/release", (*request).releaseTicket},
		{"POST /tickets/{number}/comment", (*request).commentTicket},
		{"POST /tickets/{number}/password", (*request).revealPassword},
		{"POST /api/docs/token", (*request).createTestToken},
		{"POST /api/docs/token/{id}/revoke", (*request).revokeTestToken},
		{"GET /cases", (*request).caseList},
		{"GET /cases/{number}", (*request).casePage},
		{"GET /cases/{number}/audit", (*request).auditPage},
		{"POST /cases/{number}/comment", (*request).commentCase},
		{"POST /cases/{number}/cancel", (*request).cancelCase},
		{"POST /cases/{number}/timers/{id}", (*request).fireTimer},
		{"GET /new/onboarding", (*request).newOnboarding},
		{"POST /new/onboarding", (*request).startOnboarding},
		{"GET /new/offboarding", (*request).newOffboarding},
		{"POST /new/offboarding", (*request).startOffboarding},
	}
}

// page checks the login and turns errors into a page.
func (s *Server) page(handler func(*request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, httpRequest *http.Request) {
		r := &request{Request: httpRequest, w: w, server: s}
		if !r.authenticate() {
			target := "/login"
			if httpRequest.Method == http.MethodGet && httpRequest.URL.Path != "/" {
				target += "?next=" + url.QueryEscape(httpRequest.URL.RequestURI())
			}
			http.Redirect(w, httpRequest, target, http.StatusSeeOther)
			return
		}
		if r.user.MustChangePassword && r.URL.Path != passwordPath {
			http.Redirect(w, httpRequest, passwordPath, http.StatusSeeOther)
			return
		}
		if err := handler(r); err != nil {
			r.showError(err)
		}
	}
}

func (r *request) showError(err error) {
	var known *tickets.Error
	status, message := http.StatusInternalServerError, texts.InternalError.In(r.lang())
	if errors.As(err, &known) {
		status, message = statusOf(known.Code), known.In(r.lang())
	} else if errors.Is(err, store.ErrNotFound) {
		status, message = http.StatusNotFound, texts.EntryUnknown.In(r.lang())
	} else {
		slog.Error("Request failed", "path", r.URL.Path, "error", err)
	}
	r.render(status, "error", texts.ErrorTitle.In(r.lang()), message)
}

func statusOf(code tickets.Code) int {
	switch code {
	case tickets.Invalid:
		return http.StatusUnprocessableEntity
	case tickets.Forbidden, codeDisabled:
		return http.StatusForbidden
	case codeUnauthorized:
		return http.StatusUnauthorized
	case tickets.NotFound:
		return http.StatusNotFound
	case tickets.Conflict:
		return http.StatusConflict
	case codeBadRequest:
		return http.StatusBadRequest
	case codeMediaType:
		return http.StatusUnsupportedMediaType
	case codeNeedsVersion:
		return http.StatusPreconditionRequired
	case admin.OldVersion:
		return http.StatusPreconditionFailed
	case codeTooMany:
		return http.StatusTooManyRequests
	case codeUnavailable:
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}
