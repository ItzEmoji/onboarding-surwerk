package app

import (
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/demo"
)

var links = regexp.MustCompile(`(?:href|src)="(/[^"#]*)`)

// Every page a role can reach by following links renders in the common design.
func TestEveryPageRendersForEveryRole(t *testing.T) {
	server := startDemo(t)
	for _, user := range demo.Users {
		t.Run(user.Username, func(t *testing.T) {
			t.Parallel()
			b := open(t, server, user.Username)
			seen, queue := map[string]bool{}, []string{"/tickets", "/tickets?status=all", "/tickets?view=board", "/cases"}
			for len(queue) > 0 {
				path := html.UnescapeString(queue[0])
				queue = queue[1:]
				if seen[path] {
					continue
				}
				seen[path] = true
				if strings.HasPrefix(path, "/static/") || path == "/api/openapi.json" || strings.HasPrefix(path, "/about/") { // no pages
					b.get(path, http.StatusOK, "")
					continue
				}
				page := b.get(path, http.StatusOK, "</html>")
				for _, part := range []string{"<h1", `src="/static/theme.js"`, `aria-label="Main navigation"`, `name="theme"`} {
					if !strings.Contains(page, part) {
						t.Errorf("%s does not contain %s", path, part)
					}
				}
				if word := german.FindString(original.ReplaceAllString(page, "")); word != "" {
					t.Errorf("%s contains the German word %q", path, word)
				}
				for _, link := range links.FindAllStringSubmatch(page, -1) {
					queue = append(queue, link[1])
				}
			}
			if len(seen) < 5 {
				t.Errorf("only %d pages found", len(seen))
			}
		})
	}
}

// These pages are in English. Only the original label of the BPMN model is German,
// and it is marked as such.
var (
	german   = regexp.MustCompile(`\b(Ja|Nein|und|oder|nicht|mit|wird|Vorgang|Eintritt|Austritt|Benutzer|Passwort|Erledigt|Offen|Hausdienst|Finanzen|Entwicklung)\b`)
	original = regexp.MustCompile(`<[^>]* lang="de"[^>]*>[^<]*<`)
)

// The mode must be set before the browser draws anything, and the server's
// security policy does not allow inline styles or scripts.
func TestTheme(t *testing.T) {
	b := open(t, startDemo(t), "")
	page := b.get("/login", http.StatusOK, "")
	script, style := strings.Index(page, `<script src="/static/theme.js"></script>`), strings.Index(page, `rel="stylesheet"`)
	if script < 0 || style < 0 || script > style {
		t.Error("theme.js must load in the head, before the stylesheet and without defer")
	}
	for _, mode := range []string{"system", "light", "dark"} {
		if !strings.Contains(page, `name="theme" value="`+mode+`"`) {
			t.Errorf("the login page does not offer the mode %s", mode)
		}
	}
	templates, err := filepath.Glob("../web/templates/*.html")
	if err != nil || len(templates) == 0 {
		t.Fatal("no templates found", err)
	}
	inline := regexp.MustCompile(`\sstyle="|<style|<script>|\son[a-z]+="|(?:fill|stroke)="#`)
	for _, name := range templates {
		content, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if found := inline.FindString(string(content)); found != "" {
			t.Errorf("%s contains %q; colours and scripts belong into static files", name, found)
		}
	}
}
