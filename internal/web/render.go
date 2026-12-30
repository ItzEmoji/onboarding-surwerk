package web

import (
	"bytes"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
	"github.com/ItzEmoji/onboarding-surwerk/internal/version"
)

type pages map[string]*template.Template

var functions = template.FuncMap{
	"datetime": func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return t.In(calendar.Zone).Format("2 Jan 2006 15:04")
	},
	"day": func(t time.Time) string {
		if t.IsZero() {
			return texts.NoDueDate
		}
		return t.In(calendar.Zone).Format("2 Jan 2006")
	},
	"machine": func(t time.Time) string { return t.UTC().Format(time.RFC3339) },
	"join":    strings.Join,
	"under":   strings.HasPrefix,
	"lower":   strings.ToLower,
	"avatar":  func(name, url string) avatar { return avatar{name, url} },
	"initials": func(name string) string {
		letters := ""
		for _, part := range strings.Fields(name) {
			letters += string([]rune(part)[:1])
		}
		return letters
	},
	"ibanwarning": func() string { return tickets.IBANWarning },
}

// avatar is the data of the template with the same name.
type avatar struct{ Name, URL string }

// parsePages combines every page with the layout and the shared parts.
func parsePages(files fs.FS) (pages, error) {
	parsed := pages{}
	names, err := fs.Glob(files, "templates/*.html")
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		key := strings.TrimSuffix(path.Base(name), ".html")
		if key == "layout" {
			continue
		}
		parsed[key], err = template.New("layout.html").Funcs(functions).ParseFS(files, "templates/layout.html", name)
		if err != nil {
			return nil, err
		}
	}
	return parsed, nil
}

// frame is what the layout needs in addition to the data of the page.
type frame struct {
	Title       string
	User        model.User
	Path        string
	Flash       string
	Demo        bool
	Version     string
	IsAdmin     bool
	StartsCases bool
	Data        any
}

func (r *request) render(status int, page, title string, data any) {
	f := frame{Title: title, User: r.user, Path: r.URL.Path, Demo: r.server.Demo, Version: version.Version,
		IsAdmin: isAdmin(r.user), StartsCases: startsCases(r.user), Data: data}
	if ticket, ok := data.(ticketData); ok && !ticket.Own {
		f.Path = "/cases" // the menu entry through which other teams get here
	}
	if r.session != "" {
		f.Flash = r.server.sessions.takeFlash(r.session)
	}
	templates := r.server.pages
	if r.server.Assets != nil { // development: show changes after a reload
		var err error
		if templates, err = parsePages(r.server.Assets); err != nil {
			http.Error(r.w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	// Render first and send afterwards, so that an error does not leave half a page.
	var buffer bytes.Buffer
	if err := templates[page].Execute(&buffer, f); err != nil {
		slog.Error("Page cannot be rendered", "page", page, "error", err)
		http.Error(r.w, texts.InternalErrorShort, http.StatusInternalServerError)
		return
	}
	r.w.Header().Set("Content-Type", "text/html; charset=utf-8")
	r.w.WriteHeader(status)
	_, _ = buffer.WriteTo(r.w) // the browser may have closed the connection
}

// redirect sends the browser to another page, which shows the message.
func (r *request) redirect(target, message string) error {
	if message != "" {
		r.server.sessions.setFlash(r.session, message)
	}
	http.Redirect(r.w, r.Request, target, http.StatusSeeOther)
	return nil
}
