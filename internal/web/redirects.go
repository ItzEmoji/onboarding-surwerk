package web

import (
	"net/http"
	"net/url"
	"strings"
)

// The addresses were German up to version 0.2. Links in old emails and
// bookmarks still work. These maps can only turn a fixed word into another one,
// so the target is always a page of this program.
var (
	oldPaths = map[string]string{
		"vorgaenge": "cases", "nachweis": "audit",
		"neu": "new", "eintritt": "onboarding", "austritt": "offboarding",
		"verwaltung": "admin", "benutzer": "users", "rollenprofile": "role-profiles", "zugang": "access",
		"abteilungen": "departments", "standorte": "locations", "kostenstellen": "cost-centres", "geraete": "devices",
		"feiertage": "holidays", "prozess": "process", "postausgang": "outbox", "verzeichnis": "directory",
		"datenbank": "database", "protokoll": "log",
	}
	oldQueries = map[string]string{"suche": "search", "typ": "type"}
)

// redirectOldAddress sends the browser from a German address to the English one.
func redirectOldAddress(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	for i, part := range parts {
		if name, ok := oldPaths[part]; ok {
			parts[i] = name
		}
		parts[i] = url.PathEscape(parts[i])
	}
	query := url.Values{}
	for name, values := range r.URL.Query() {
		if english, ok := oldQueries[name]; ok {
			name = english
		}
		query[name] = values
	}
	target := url.URL{Path: "/" + strings.Join(parts, "/"), RawQuery: query.Encode()}
	target.RawPath = target.Path
	target.Path, _ = url.PathUnescape(target.RawPath)
	http.Redirect(w, r, target.String(), http.StatusMovedPermanently)
}
