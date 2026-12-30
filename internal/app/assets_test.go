package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// With --assets, a changed template or stylesheet appears after a reload.
func TestAssetsFromDisk(t *testing.T) {
	directory := t.TempDir()
	if err := os.CopyFS(directory, os.DirFS("../web")); err != nil {
		t.Fatal(err)
	}
	program, err := NewDemo(context.Background(), func() time.Time { return now }, os.DirFS(directory))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(program.Handler)
	t.Cleanup(server.Close)
	b := open(t, server, "")
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	b.get("/login", http.StatusOK, "User name")
	write("templates/login.html", `{{define "content"}}New version{{end}}`)
	b.get("/login", http.StatusOK, "New version")
	write("static/app.css", "/* new */")
	b.get("/static/app.css", http.StatusOK, "/* new */")
	write("templates/login.html", `{{define "content"}}{{`)
	b.get("/login", http.StatusInternalServerError, "login.html")
}
