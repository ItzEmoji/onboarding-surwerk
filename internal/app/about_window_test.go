package app

import (
	"net/http"
	"strings"
	"testing"
)

// The window needs JavaScript. Its links and the page behind them must work
// without it, for strangers too.
func TestAboutWindow_IsOnEveryPageAndNeedsNoScript(t *testing.T) {
	server := startDemo(t)
	for name, page := range map[string]string{
		"login":   browser{t, server.Client(), server.URL}.get("/login", http.StatusOK, `href="/about"`),
		"tickets": open(t, server, "lina.vogt").get("/tickets", http.StatusOK, `href="/about"`),
	} {
		if strings.Count(page, `<dialog id="about-window"`) != 1 || !strings.Contains(page, `role="tablist"`) {
			t.Errorf("%s: the window is missing", name)
		}
	}
	page := browser{t, server.Client(), server.URL}.get("/about", http.StatusOK, `<article class="about">`)
	for _, part := range []string{`class="lead"`, `id="software"`, `href="/about/license"`, `href="/about/third-party"`} {
		if !strings.Contains(page, part) {
			t.Errorf("app.js needs %s in the page", part)
		}
	}
}
