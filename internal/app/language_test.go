package app

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/demo"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

var (
	technical = regexp.MustCompile(`(?s)<(code|pre|kbd|small)\b.*?</(code|pre|kbd|small)>|<span lang="en">.*?</span>`)
	labels    = regexp.MustCompile(`\b(?:aria-label|placeholder|title)="([^"]*)"`)
	tags      = regexp.MustCompile(`<[^>]*>`)
)

// An administrator changes the language of the running program. Afterwards no
// page that any role can reach contains an English text.
func TestLanguage_GermanOnEveryPage(t *testing.T) {
	t.Cleanup(func() { texts.Use(texts.English) })
	server := startDemo(t)
	admin := open(t, server, "admin")
	admin.get("/admin/language", http.StatusOK, "Language of the installation (English)")
	admin.post("/admin/language", url.Values{settings.Language: {"fr"}}, http.StatusUnprocessableEntity, "")
	page := admin.post("/admin/language", url.Values{settings.Language: {"de"}}, http.StatusOK, "Die Einstellungen sind gespeichert.")
	if !strings.Contains(page, `<html lang="de">`) {
		t.Error("the page does not say that it is German")
	}
	// The history keeps its language, so load the samples again in German.
	admin.post("/admin/demo/load", nil, http.StatusOK, `<html lang="de">`)
	for _, user := range demo.Users {
		b := open(t, server, "")
		b.post("/login", url.Values{"username": {user.Username}, "password": {demo.Password}}, http.StatusOK, "Meine Tickets")
		seen, queue := map[string]bool{}, []string{"/tickets", "/tickets?status=all", "/tickets?view=board", "/cases"}
		for len(queue) > 0 {
			path := html.UnescapeString(queue[0])
			queue = queue[1:]
			if seen[path] || strings.HasPrefix(path, "/static/") || strings.HasPrefix(path, "/pictures/") || path == "/api/openapi.json" || strings.HasPrefix(path, "/about/") {
				continue
			}
			seen[path] = true
			page := b.get(path, http.StatusOK, `<html lang="de">`)
			visible := tags.Split(technical.ReplaceAllString(page, "<>"), -1)
			for _, label := range labels.FindAllStringSubmatch(page, -1) {
				visible = append(visible, label[1])
			}
			for _, text := range visible {
				text = strings.TrimSpace(html.UnescapeString(text))
				if text == "Development" || text == "Finance" {
					continue // the departments of the sample data have these names
				}
				if translated := texts.Text(text).In(texts.German); translated != text {
					t.Errorf("%s shows %q instead of %q", path, text, translated)
				}
			}
			for _, link := range links.FindAllStringSubmatch(page, -1) {
				queue = append(queue, link[1])
			}
		}
		if len(seen) < 5 {
			t.Errorf("%s: only %d pages found", user.Username, len(seen))
		}
	}
}

// config.toml decides until an administrator chooses a language, and again
// after the administrator has given the choice back.
func TestLanguage_AdministrationComesBeforeConfig(t *testing.T) {
	t.Cleanup(func() { texts.Use(texts.English) })
	ctx := context.Background()
	program, err := New(Options{Store: store.NewMemory(), Now: func() time.Time { return now }, Language: texts.German})
	if err != nil {
		t.Fatal(err)
	}
	if err := program.admin.ApplyLanguage(ctx); err != nil || texts.Current() != texts.German {
		t.Errorf("start: language = %s (error %v)", texts.Current(), err)
	}
	boss := model.User{Name: "Boss", Roles: []model.Role{model.RoleAdmin}, Active: true}
	for _, step := range []struct {
		choice string
		want   texts.Language
	}{{"en", texts.English}, {settings.LanguageFromConfig, texts.German}} {
		err := program.admin.SaveSettings(ctx, boss, settings.Interface, map[string]string{settings.Language: step.choice})
		if err != nil || texts.Current() != step.want {
			t.Errorf("choice %q: language = %s (error %v), want %s", step.choice, texts.Current(), err, step.want)
		}
	}
}
