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
	"github.com/ItzEmoji/onboarding-surwerk/internal/password"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// pages contains the templates by language and name.
type pages map[texts.Language]map[string]*template.Template

// functions returns what templates can call, for one language.
func functions(l texts.Language) template.FuncMap {
	return template.FuncMap{
		"datetime": func(t time.Time) string {
			if t.IsZero() {
				return ""
			}
			return l.Moment(t.In(calendar.Zone))
		},
		"day": func(t time.Time) string {
			if t.IsZero() {
				return texts.NoDueDate.In(l)
			}
			return l.Day(t.In(calendar.Zone))
		},
		"machine":       func(t time.Time) string { return t.UTC().Format(time.RFC3339) },
		"join":          strings.Join,
		"under":         strings.HasPrefix,
		"t":             func(text any, values ...any) string { return say(l, text, values) },
		"rich":          rich,
		"language":      func() texts.Language { return l },
		"direction":     l.Direction,
		"next":          func(i int) int { return i + 1 },
		"passwordrules": func() []password.Rule { return password.Current().Rules() },
		"shortest":      func() int { return password.Current().MinLength },
		"languages":     texts.Languages,
		"comments": func(path string, list []model.Comment, pictures map[int64]string, open bool) commentData {
			return commentData{path, list, pictures, open}
		},
		"newpassword": func(f tickets.Field, bad any) newPassword { return newPassword{f, bad} },
		"avatar":      func(name, url string) avatar { return avatar{name, url} },
		"initials": func(name string) string {
			letters := ""
			for _, part := range strings.Fields(name)[:min(2, len(strings.Fields(name)))] {
				letters += string([]rune(part)[:1])
			}
			return letters
		},
		"ibanwarning": func() texts.Text { return tickets.IBANWarning },
	}
}

// say returns a text of a page: a key in quotation marks, or a phrase such as
// the label of a status.
func say(l texts.Language, text any, values []any) string {
	switch text := text.(type) {
	case string:
		return texts.Text(text).With(values...).In(l)
	case texts.Phrase:
		return text.In(l)
	}
	return ""
}

// commentData is the data of the template "comments".
type commentData struct {
	Path     string // of the ticket or the case
	List     []model.Comment
	Pictures map[int64]string
	Open     bool // the person may add one
}

// newPassword is the data of the template with the same name.
type newPassword struct {
	Field tickets.Field
	Bad   any // true or false for a template: "" also means no
}

// avatar is the data of the template with the same name.
type avatar struct{ Name, URL string }

// parsePages combines every page with the layout and the shared parts, once per language.
func parsePages(files fs.FS) (pages, error) {
	parsed := pages{}
	names, err := fs.Glob(files, "templates/*.html")
	if err != nil {
		return nil, err
	}
	for _, l := range texts.Languages() {
		parsed[l] = map[string]*template.Template{}
		for _, name := range names {
			key := strings.TrimSuffix(path.Base(name), ".html")
			if key == "layout" {
				continue
			}
			parsed[l][key], err = template.New("layout.html").Funcs(functions(l)).ParseFS(files, "templates/layout.html", name)
			if err != nil {
				return nil, err
			}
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
	IsAdmin     bool
	StartsCases bool
	Data        any
}

func (r *request) render(status int, page, title string, data any) {
	f := frame{Title: title, User: r.user, Path: r.URL.Path, Demo: r.server.Demo,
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
	if err := templates[r.lang()][page].Execute(&buffer, f); err != nil {
		slog.Error("Page cannot be rendered", "page", page, "error", err)
		http.Error(r.w, texts.InternalErrorShort.In(r.lang()), http.StatusInternalServerError)
		return
	}
	r.w.Header().Set("Content-Type", "text/html; charset=utf-8")
	r.w.WriteHeader(status)
	_, _ = buffer.WriteTo(r.w) // the browser may have closed the connection
}

// lang is the language of the person: their choice, then the browser, then the installation.
func (r *request) lang() texts.Language {
	return texts.Choose(r.user.Language, r.Header.Get("Accept-Language"))
}

// redirect sends the browser to another page, which shows the message.
func (r *request) redirect(target, message string) error {
	if message != "" {
		r.server.sessions.setFlash(r.session, message)
	}
	http.Redirect(r.w, r.Request, target, http.StatusSeeOther)
	return nil
}

// rich writes the parts of a text between two pairs of asterisks in bold.
func rich(text string) template.HTML {
	var html strings.Builder
	for i, part := range strings.Split(text, "**") {
		if part = template.HTMLEscapeString(part); i%2 == 1 {
			part = "<strong>" + part + "</strong>"
		}
		html.WriteString(part)
	}
	return template.HTML(html.String()) //nolint:gosec // every part is escaped above
}
