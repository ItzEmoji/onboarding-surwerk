package web

import (
	"io"
	"net/http"

	"github.com/ItzEmoji/onboarding-surwerk"
	"github.com/ItzEmoji/onboarding-surwerk/internal/about"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/version"
)

type aboutData struct {
	Description, Author, AuthorURL, Repository, License, Copyright, Notice string

	Components []about.Component
	Build      string // only for people who are signed in
}

// aboutPage is open to everybody, so it tells strangers neither the version nor
// anything about the server.
func (s *Server) aboutPage(w http.ResponseWriter, httpRequest *http.Request) {
	r := &request{Request: httpRequest, w: w, server: s}
	data := aboutData{Description: texts.Text("about.description").In(r.lang()), Author: about.Author, AuthorURL: about.AuthorURL, Repository: about.Repository,
		License: about.License, Copyright: about.Copyright, Notice: texts.Text("about.notice").In(r.lang())}
	if r.authenticate() {
		data.Build = version.Text()
	}
	var err error
	if data.Components, err = about.Components(); err != nil {
		r.showError(err)
		return
	}
	r.render(http.StatusOK, "about", texts.About.In(r.lang()), data)
}

func plainText(text string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, text) // the caller may have closed the connection
	}
}

func aboutRoutes(s *Server, mux *http.ServeMux) {
	mux.HandleFunc("GET /about", s.aboutPage)
	mux.HandleFunc("GET /about/license", plainText(onboarding.Licence))
	mux.HandleFunc("GET /about/third-party", plainText(about.Licences))
}
