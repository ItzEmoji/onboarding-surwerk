package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
)

var key = secret.NewKey()

var sample = `# My own remark
[server]
listen = "127.0.0.1:8080" # only here
tls_cert = ''

[database]
user = "app"
password = "old-secret"

[security]
secret_key = "` + key + `"
`

func open(t *testing.T, content string) *File {
	t.Helper()
	return &File{Path: write(t, content), Now: func() time.Time { return time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC) }}
}

func TestPlan_ChangesOnlyTheWantedLines(t *testing.T) {
	for _, newline := range []string{"\n", "\r\n"} {
		f := open(t, strings.ReplaceAll(sample, "\n", newline))
		plan, err := f.Plan(Change{"server.listen", "0.0.0.0:8443"}, Change{"server.tls_cert", `C:\x\web.pem`}, Change{"server.tls_key", `C:\x\web.key`},
			Change{"database.port", 3307}, Change{"password_policy.min_length", 14}, Change{"password_policy.require_digit", true})
		if err != nil {
			t.Fatal(err)
		}
		backup, err := f.Apply(plan)
		if err != nil || filepath.Base(backup) != "config.toml.20270102-030405.bak" {
			t.Fatalf("backup %q, error %v", backup, err)
		}
		want := `# My own remark
[server]
listen = "0.0.0.0:8443" # only here
tls_cert = 'C:\x\web.pem'
tls_key = 'C:\x\web.key'

[database]
user = "app"
password = "old-secret"
port = 3307

[security]
secret_key = "` + key + `"

[password_policy]
min_length = 14
require_digit = true
`
		got, err := os.ReadFile(f.Path)
		if err != nil || string(got) != strings.ReplaceAll(want, "\n", newline) {
			t.Errorf("got (error %v):\n%s\nwant:\n%s", err, got, want)
		}
		if old, err := os.ReadFile(backup); err != nil || string(old) != strings.ReplaceAll(sample, "\n", newline) {
			t.Errorf("the backup is not the old file (error %v)", err)
		}
		if cfg, err := f.Load(); err != nil || cfg.Passwords.MinLength != 14 || !cfg.Passwords.BlockCommon || cfg.Database.Port != 3307 {
			t.Errorf("loaded %+v (error %v)", cfg, err)
		}
	}
}

func TestPlan_ShowsADiffWithoutSecrets(t *testing.T) {
	plan, err := open(t, sample).Plan(Change{"server.listen", "[::1]:80"}, Change{"database.password", "new-secret"})
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ := strings.Cut(plan.Diff, "\n+++ ")
	_, body, _ = strings.Cut(body, "\n")
	want := `@@ -1,11 +1,11 @@
 # My own remark
 [server]
-listen = "127.0.0.1:8080" # only here
+listen = "[::1]:80" # only here
 tls_cert = ''
 
 [database]
 user = "app"
-password = "******"
+password = "****** (changed)"
 
 [security]
 secret_key = "******"
`
	if body != want {
		t.Errorf("got:\n%s\nwant:\n%s", body, want)
	}
	if strings.Contains(plan.Diff, "secret\"") || strings.Contains(plan.Diff, key) {
		t.Error("the diff contains a secret")
	}
}

func TestDiff_SeparateBlocksAndNewFiles(t *testing.T) {
	var numbers []string
	for i := range 30 {
		numbers = append(numbers, strings.Repeat("x", i+1))
	}
	before := strings.Join(numbers, "\n") + "\n"
	numbers[1], numbers[25] = "two", "twenty-six"
	got := Diff("a", "b", []byte(before), []byte(strings.Join(numbers, "\n")+"\n"))
	if !strings.HasPrefix(got, "--- a\n+++ b\n@@ -1,5 +1,5 @@\n") || !strings.Contains(got, "\n@@ -23,7 +23,7 @@\n") || strings.Count(got, "@@ -") != 2 {
		t.Errorf("wrong blocks:\n%s", got)
	}
	if got := Diff("a", "b", nil, []byte("x\ny\n")); got != "--- a\n+++ b\n@@ -0,0 +1,2 @@\n+x\n+y\n" {
		t.Errorf("a new file gives:\n%s", got)
	}
	if got := Diff("a", "b", []byte("x\r\n"), []byte("x\n")); got != "" {
		t.Errorf("equal files give:\n%s", got)
	}
}

func TestPlan_NothingChanges(t *testing.T) {
	f := open(t, sample)
	plan, err := f.Plan(Change{"server.listen", "127.0.0.1:8080"}, Change{"server.tls_cert", ""})
	if err != nil || plan.Diff != "" {
		t.Errorf("diff %q, error %v", plan.Diff, err)
	}
	if backup, err := f.Apply(plan); backup != "" || err != nil {
		t.Errorf("backup %q, error %v", backup, err)
	}
}

func TestPlan_CreatesAMissingFileFromTheTemplate(t *testing.T) {
	f := &File{Path: filepath.Join(t.TempDir(), "config.toml")}
	plan, err := f.Plan(Change{"database.password", "x"})
	if err != nil {
		t.Fatal(err)
	}
	if backup, err := f.Apply(plan); backup != "" || err != nil {
		t.Errorf("backup %q, error %v", backup, err)
	}
	if cfg, err := f.Load(); err != nil || cfg.Database.Password != "x" || cfg.Security.SecretKey == "" {
		t.Errorf("loaded %+v (error %v)", cfg, err)
	}
	if !strings.Contains(plan.Diff, "@@ -0,0 +1,") {
		t.Errorf("the diff does not show a new file:\n%s", plan.Diff)
	}
}

func TestPlan_RefusesWhatWouldNotStart(t *testing.T) {
	for name, change := range map[string]Change{"port": {"database.port", 0}, "unknown": {"database.pasword", "x"}, "short": {"password_policy.min_length", 7},
		"no key": {"server.tls_cert", "a.pem"}, "table": {"database", "x"}} {
		if _, err := open(t, sample).Plan(change); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	// A table that only looks like one must not lead to a damaged file.
	strange := strings.Replace(sample, `user = "app"`, "user = \"\"\"\n[server]\napp\"\"\"", 1)
	if _, err := open(t, strange).Plan(Change{"database.user", "x"}); err == nil {
		t.Error("a value of several lines was replaced")
	}
}

func TestApply_RefusesAPlanForAnOlderFile(t *testing.T) {
	f := open(t, sample)
	first, err := f.Plan(Change{"log.level", "debug"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.Plan(Change{"log.level", "warn"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Apply(first); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Apply(second); err != ErrChanged {
		t.Errorf("error = %v", err)
	}
}

func TestParseChange_UsesTheTypeOfTheEntry(t *testing.T) {
	for _, test := range []struct {
		key, text string
		want      any
	}{{"database.port", "3307", 3307}, {"password_policy.block_common", "false", false}, {"server.listen", "x", "x"}, {"interface.language", "de", "de"}} {
		if got, err := ParseChange(test.key, test.text); err != nil || got.Value != test.want {
			t.Errorf("%s: %#v (error %v)", test.key, got.Value, err)
		}
	}
	for _, key := range []string{"database.port", "server.nothing", "x"} {
		if _, err := ParseChange(key, "abc"); err == nil {
			t.Errorf("%s was accepted", key)
		}
	}
}

func TestDemoFile_StaysInMemory(t *testing.T) {
	f := NewDemoFile()
	plan, err := f.Plan(Change{"password_policy.min_length", 20})
	if err != nil {
		t.Fatal(err)
	}
	if backup, err := f.Apply(plan); backup != "" || err != nil {
		t.Errorf("backup %q, error %v", backup, err)
	}
	if cfg, err := f.Load(); err != nil || cfg.Passwords.MinLength != 20 {
		t.Errorf("loaded %+v (error %v)", cfg.Passwords, err)
	}
}
