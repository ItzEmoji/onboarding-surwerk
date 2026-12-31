package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/config"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
)

func TestConfigSet_ShowsSavesAndBacksUp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	before := "# remark\n[database]\nuser = \"app\"\npassword = \"old\"\n[security]\nsecret_key = \"" + secret.NewKey() + "\"\n"
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(input string, arguments ...string) string {
		t.Helper()
		var output strings.Builder
		if err := configCommand(strings.NewReader(input), &output, arguments, &config.File{Path: path}, false); err != nil {
			t.Fatal(err)
		}
		return output.String()
	}
	content := func() string {
		t.Helper()
		found, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(found)
	}

	shown := run("very-secret\r\n", "set", "database.password", "-", "--dry-run")
	if !strings.Contains(shown, `+password = "****** (changed)"`) || strings.Contains(shown, "very-secret") || strings.Contains(shown, "Backup") {
		t.Errorf("dry run shows:\n%s", shown)
	}
	if content() != before {
		t.Error("the dry run changed the file")
	}
	shown = run("very-secret\r\n", "set", "database.password", "-")
	_, backup, _ := strings.Cut(shown, "Backup: ")
	backup, _, _ = strings.Cut(backup, "\n")
	if old, err := os.ReadFile(backup); err != nil || string(old) != before {
		t.Errorf("no backup at %q (error %v)", backup, err)
	}
	if want := strings.Replace(before, `"old"`, `"very-secret"`, 1); content() != want {
		t.Errorf("got:\n%s\nwant:\n%s", content(), want)
	}
	if shown = run("", "set", "database.user", "app"); shown != "" {
		t.Errorf("no change shows:\n%s", shown)
	}
	for _, arguments := range [][]string{{"set", "database.port", "x"}, {"set", "nothing", "x"}, {"set", "database.port"}, {"get", "a", "b"}, {"set", "password_policy.min_length", "7"}} {
		if err := configCommand(strings.NewReader(""), &strings.Builder{}, arguments, &config.File{Path: path}, false); err == nil {
			t.Errorf("%v was accepted", arguments)
		}
	}
}

func TestConfigDiff_HidesSecretsOfMySQL(t *testing.T) {
	folder := t.TempDir()
	paths := []string{filepath.Join(folder, "my.ini"), filepath.Join(folder, "new.ini")}
	for i, text := range []string{"[mysqld]\nport=3306\n[client]\npassword=abc\n", "[mysqld]\nport=3307\n[client]\npassword=def\n"} {
		if err := os.WriteFile(paths[i], []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var output strings.Builder
	if err := configCommand(nil, &output, []string{"diff", paths[0], paths[1]}, nil, true); err != nil {
		t.Fatal(err)
	}
	if shown := output.String(); !strings.Contains(shown, "\x1b[32m+port=3307\x1b[0m\n") || strings.Contains(shown, "abc") || strings.Contains(shown, "def") {
		t.Errorf("shown:\n%q", shown)
	}
}
