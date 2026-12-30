package app

import (
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/about"
)

func TestAbout_IsOpenButKeepsTheBuildPrivate(t *testing.T) {
	server := startDemo(t)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	stranger := browser{t, &http.Client{Jar: jar}, server.URL}
	page := stranger.get("/about", http.StatusOK, about.Repository)
	for _, want := range []string{about.AuthorURL, about.Copyright, about.License, "no warranty", "github.com/go-ldap/ldap/v3", "Barlow", about.Notice} {
		if !strings.Contains(page, want) {
			t.Errorf("the page does not show %q", want)
		}
	}
	if strings.Contains(page, "Development build") {
		t.Error("a stranger sees the build")
	}
	if strings.Contains(page, `src="http`) {
		t.Error("the page loads something from the internet")
	}
	stranger.get("/about/license", http.StatusOK, "GNU GENERAL PUBLIC LICENSE")
	stranger.get("/about/third-party", http.StatusOK, "SIL OPEN FONT LICENSE")
	stranger.get("/login", http.StatusOK, `href="/about"`)
	open(t, server, "lina.vogt").get("/about", http.StatusOK, "Development build")
}

func TestAbout_AuthorAndRepositoryAreTheSameEverywhere(t *testing.T) {
	for _, name := range []string{"../../README.md", "../../docs/de/README.md", "../web/openapi.json"} {
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{about.Repository, about.AuthorURL, about.License} {
			if !strings.Contains(string(text), want) {
				t.Errorf("%s does not contain %q", name, want)
			}
		}
	}
}
