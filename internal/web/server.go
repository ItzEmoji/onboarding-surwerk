// Package web serves the German user interface and the REST API.
package web

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

//go:embed templates static
var embedded embed.FS

// Options are the services behind the pages.
type Options struct {
	Tickets  *tickets.Service
	Admin    *admin.Service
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
	directory directoryState
}

// maxBody limits what a client can send.
const maxBody = 1 << 20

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
	s := &Server{Options: options, pages: parsed, sessions: newSessions(options.Tickets.Now)}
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
	mux.HandleFunc("GET /login", s.loginPage)
	mux.HandleFunc("POST /login", s.login)
	mux.HandleFunc("POST /logout", s.logout)
	for _, route := range adminRoutes() {
		mux.HandleFunc(route.pattern, s.page(adminOnly(route.handler)))
	}
	for _, route := range s.pageRoutes() {
		mux.HandleFunc(route.pattern, s.page(route.handler))
	}
	for _, route := range apiRoutes() {
		mux.HandleFunc(route.method+" "+route.path, s.api(route.handler))
	}
	mux.HandleFunc("GET /api/docs", s.apiDocs)
	mux.HandleFunc("GET /api/openapi.json", openAPIFile)
	mux.HandleFunc("/api/", s.api(func(*apiRequest) error {
		return apiProblem(tickets.NotFound, "Diesen Endpunkt gibt es nicht, oder er unterstützt diese Methode nicht")
	}))
	mux.HandleFunc("/", s.page(func(*request) error {
		return &tickets.Error{Code: tickets.NotFound, Message: "Diese Seite gibt es nicht"}
	}))
	// Browsers say where a request comes from. A form on another website can
	// therefore not send anything in the name of a logged-in user.
	s.handler = secure(http.NewCrossOriginProtection().Handler(mux))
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
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		next.ServeHTTP(w, r)
	})
}

// cached lets browsers keep the fonts, so that text does not flicker on every
// page. Everything else is loaded again each time.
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
}

type pageRoute struct {
	pattern string
	handler func(*request) error
}

func (s *Server) pageRoutes() []pageRoute {
	return []pageRoute{
		{"GET /{$}", func(r *request) error { return r.redirect("/tickets", "") }},
		{"GET /tickets", (*request).inbox},
		{"GET /tickets/{number}", (*request).ticket},
		{"POST /tickets/{number}/erledigen", (*request).completeTicket},
		{"POST /tickets/{number}/uebernehmen", (*request).takeTicket},
		{"POST /tickets/{number}/freigeben", (*request).releaseTicket},
		{"POST /tickets/{number}/kommentar", (*request).commentTicket},
		{"POST /tickets/{number}/passwort", (*request).revealPassword},
		{"GET /vorgaenge", (*request).caseList},
		{"GET /vorgaenge/{number}", (*request).casePage},
		{"GET /vorgaenge/{number}/nachweis", (*request).auditPage},
		{"POST /vorgaenge/{number}/abbrechen", (*request).cancelCase},
		{"POST /vorgaenge/{number}/timer/{id}", (*request).fireTimer},
		{"GET /neu/eintritt", (*request).newOnboarding},
		{"POST /neu/eintritt", (*request).startOnboarding},
		{"GET /neu/austritt", (*request).newOffboarding},
		{"POST /neu/austritt", (*request).startOffboarding},
	}
}

// page checks the login and turns errors into a page.
func (s *Server) page(handler func(*request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, httpRequest *http.Request) {
		r := &request{Request: httpRequest, w: w, server: s}
		if !r.authenticate() {
			http.Redirect(w, httpRequest, "/login", http.StatusSeeOther)
			return
		}
		if err := handler(r); err != nil {
			r.showError(err)
		}
	}
}

func (r *request) showError(err error) {
	var known *tickets.Error
	status, message := http.StatusInternalServerError, "Es ist ein interner Fehler aufgetreten. Details stehen im Protokoll des Servers."
	if errors.As(err, &known) {
		status, message = statusOf(known.Code), known.Message
	} else if errors.Is(err, store.ErrNotFound) {
		status, message = http.StatusNotFound, "Diesen Eintrag gibt es nicht"
	} else {
		slog.Error("Anfrage fehlgeschlagen", "pfad", r.URL.Path, "fehler", err)
	}
	r.render(status, "fehler", "Fehler", message)
}

func statusOf(code tickets.Code) int {
	switch code {
	case tickets.Invalid:
		return http.StatusUnprocessableEntity
	case tickets.Forbidden, codeDisabled:
		return http.StatusForbidden
	case tickets.NotFound:
		return http.StatusNotFound
	case tickets.Conflict:
		return http.StatusConflict
	case codeBadRequest:
		return http.StatusBadRequest
	case codeMediaType:
		return http.StatusUnsupportedMediaType
	case codeUnavailable:
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}
