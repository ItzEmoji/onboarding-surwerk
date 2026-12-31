package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWaitForConfig_ShowsAPageUntilTheFileExists(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0") // finds a free port
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- waitForConfig(ctx, path, address) }()

	var page string
	for ctx.Err() == nil && page == "" {
		response, err := http.Get("http://" + address + "/tickets")
		if err != nil {
			continue // it is still starting
		}
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("status %d", response.StatusCode)
		}
		page = string(body)
	}
	if !strings.Contains(page, "install.ps1") {
		t.Error("the page does not say what to do")
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := <-finished; err != nil || ctx.Err() != nil {
		t.Errorf("the program did not continue: %v", err)
	}
}

func TestKeepCode_RemovesTheFileAtTheEnd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup-code.txt")
	if err := keepCode(path, "ABCD"); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(path); err != nil || strings.TrimSpace(string(content)) != "ABCD" {
		t.Errorf("content %q, %v", content, err)
	}
	for range 2 { // removing it again is no problem
		if err := keepCode(path, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("the file is still there")
	}
}

func TestSettingsCommand_ExplainsWrongUse(t *testing.T) {
	for _, input := range []string{"", "[]", `{"ldap.port": 636}`} {
		if err := settingsCommand(context.Background(), strings.NewReader(input), io.Discard, []string{"import"}, "missing.toml"); err == nil || !strings.Contains(err.Error(), "settings import") {
			t.Errorf("%q: %v", input, err)
		}
	}
}
