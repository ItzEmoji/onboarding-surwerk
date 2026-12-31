package app

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/ItzEmoji/onboarding-surwerk/internal/demo"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/locales"
)

var (
	technical = regexp.MustCompile(`(?s)<(code|pre|kbd|small)\b.*?</(code|pre|kbd|small)>|<span lang="en">.*?</span>`)
	labels    = regexp.MustCompile(`\b(?:aria-label|placeholder|title)="([^"]*)"`)
	tags      = regexp.MustCompile(`<[^>]*>`)
)

const inGerman texts.Language = "de"

// translations maps the English texts without placeholders to their German ones.
// A text that several keys share is left out if one of them is the same in German.
func translations(t *testing.T) map[string]string {
	t.Helper()
	read := func(name string) map[string]string {
		content, err := locales.Files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var tables map[string]map[string]any
		if _, err := toml.Decode(string(content), &tables); err != nil {
			t.Fatal(err)
		}
		found := map[string]string{}
		for table, entries := range tables {
			for key, value := range entries {
				if text, ok := value.(string); ok && table != "language" && table != "format" {
					found[table+"."+key] = text
				}
			}
		}
		return found
	}
	english, translated := read("en.toml"), read("de.toml")
	result, same := map[string]string{}, map[string]bool{}
	for _, text := range translated {
		same[text] = true // also a German word
	}
	for key, text := range english {
		if !same[text] {
			result[text] = translated[key]
		}
	}
	return result
}

// An administrator changes the language of the running program. Afterwards no
// page that any role can reach contains an English text.
func TestLanguage_GermanOnEveryPage(t *testing.T) {
	t.Cleanup(func() { texts.Use(texts.English) })
	english := translations(t)
	server := startDemo(t)
	admin := open(t, server, "admin")
	admin.get("/admin/language", http.StatusOK, "Language of the installation (English)")
	admin.post("/admin/language", url.Values{settings.Language: {"xx"}}, http.StatusUnprocessableEntity, "")
	page := admin.post("/admin/language", url.Values{settings.Language: {"de"}}, http.StatusOK, "Die Einstellungen sind gespeichert.")
	if !strings.Contains(page, `<html lang="de" dir="ltr">`) {
		t.Error("the page does not say that it is German")
	}
	// The history keeps its language, so load the samples again in German.
	admin.post("/admin/demo/load", nil, http.StatusOK, `<html lang="de" dir="ltr">`)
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
			page := b.get(path, http.StatusOK, `<html lang="de" dir="ltr">`)
			visible := tags.Split(technical.ReplaceAllString(page, "<>"), -1)
			for _, label := range labels.FindAllStringSubmatch(page, -1) {
				visible = append(visible, label[1])
			}
			for _, text := range visible {
				text = strings.TrimSpace(html.UnescapeString(text))
				if text == "Development" || text == "Finance" {
					continue // the departments of the sample data have these names
				}
				if translated := english[text]; translated != "" {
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
	program, err := New(Options{Store: store.NewMemory(), Now: func() time.Time { return now }, Language: inGerman})
	if err != nil {
		t.Fatal(err)
	}
	if err := program.admin.ApplyLanguage(ctx); err != nil || texts.Current() != inGerman {
		t.Errorf("start: language = %s (error %v)", texts.Current(), err)
	}
	boss := model.User{Name: "Boss", Roles: []model.Role{model.RoleAdmin}, Active: true}
	for _, step := range []struct {
		choice string
		want   texts.Language
	}{{"en", texts.English}, {settings.LanguageFromConfig, inGerman}} {
		err := program.admin.SaveSettings(ctx, boss, settings.Interface, map[string]string{settings.Language: step.choice})
		if err != nil || texts.Current() != step.want {
			t.Errorf("choice %q: language = %s (error %v), want %s", step.choice, texts.Current(), err, step.want)
		}
	}
}

// The profile decides, then the browser, then the installation. An email to a
// person has the language of the profile.
func TestLanguage_IsChosenForEachPerson(t *testing.T) {
	server := startDemo(t)
	page := func(b browser, accept string) string {
		t.Helper()
		request, err := http.NewRequest(http.MethodGet, server.URL+"/profile/appearance", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Accept-Language", accept)
		response, err := b.client.Do(request)
		return b.check(response, err, http.StatusOK, "")
	}
	b := open(t, server, "anna.keller")
	if !strings.Contains(page(b, "de-CH"), `<html lang="de" dir="ltr">`) || !strings.Contains(page(b, "ja"), `<html lang="en" dir="ltr">`) {
		t.Error("without a choice, the browser decides and then the installation")
	}
	b.post("/profile/language", url.Values{"language": {"de"}}, http.StatusOK, "Ihre Sprache ist gespeichert.")
	if !strings.Contains(page(b, "en"), "Meine Tickets") {
		t.Error("the choice in the profile must come before the browser")
	}
	if !strings.Contains(page(open(t, server, "reto.frei"), ""), "My tickets") {
		t.Error("the choice of one person must not change the page of another")
	}
	b.post("/profile/language", url.Values{"language": {""}}, http.StatusOK, "Your language is saved.")
}

// pseudo is the usual code for an artificial language. Its texts are about half
// as long again, as in many languages compared with English.
const pseudo, mark = "en-XA", "·····"

var entry = regexp.MustCompile(`= "(?:[^"\\\n]|\\.)+"`)

func longer(english string) string {
	start, body, _ := strings.Cut(english, "[format]")
	format, body, _ := strings.Cut(body, "\n\n")
	body = entry.ReplaceAllStringFunc(body, func(value string) string {
		end := strings.LastIndex(value, `"`)
		return value[:end] + " " + strings.Repeat("·", 5+end/2) + value[end:]
	})
	return strings.Replace(start, `"en"`, `"`+pseudo+`"`, 1) + "[format]" + format + "\n\n" + body
}

// The artificial language has texts that are much longer. Every page must work with it.
func TestLanguage_LongTextsOnEveryPage(t *testing.T) {
	folder := t.TempDir()
	content, err := locales.Files.ReadFile("en.toml")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "long.toml"), []byte(longer(string(content))), 0o600); err != nil {
		t.Fatal(err)
	}
	texts.Load(folder)
	t.Cleanup(func() { texts.Use(texts.English) })
	server := startDemo(t)
	texts.Use(pseudo)
	b := open(t, server, "")
	b.post("/login", url.Values{"username": {"admin"}, "password": {demo.Password}}, http.StatusOK, pseudo)
	for _, path := range []string{"/tickets", "/tickets?view=board", "/cases", "/new/onboarding", "/admin/users", "/admin/mail", "/profile/security", "/api/docs"} {
		b.get(path, http.StatusOK, mark)
	}
}
