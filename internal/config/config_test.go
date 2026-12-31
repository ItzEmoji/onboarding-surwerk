package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoad_ExampleFileWorksOnceTheKeyIsSet(t *testing.T) {
	example, err := os.ReadFile("../../config.example.toml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Load(write(t, string(example))); err == nil {
		t.Error("the example without secret_key was accepted")
	}
	ready := strings.Replace(string(example), `secret_key = ""`, `secret_key = "`+secret.NewKey()+`"`, 1)
	cfg, err := Load(write(t, ready))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Interface.Language != texts.English {
		t.Errorf("language = %q", cfg.Interface.Language)
	}
	if cfg.Server.Listen != "127.0.0.1:8080" || cfg.Server.CheckEncryption() != nil || cfg.Database.MySQL().Addr != "127.0.0.1:3306" {
		t.Errorf("unexpected values: %+v", cfg)
	}
}

func TestLoad_ReportsMistakes(t *testing.T) {
	key := "[security]\nsecret_key = \"" + secret.NewKey() + "\"\n"
	user := "[database]\nuser = \"app\"\n"
	cases := map[string]struct{ content, want string }{
		"misspelled entry":    {key + user + "pasword = \"x\"", "database.pasword"},
		"bad log level":       {key + user + "[log]\nlevel = \"laut\"", "log.level"},
		"certificate, no key": {key + user + "[server]\ntls_cert = \"a.pem\"", "tls_key"},
		"port out of range":   {key + user + "port = 70000", "database.port"},
		"unknown language":    {key + user + "[interface]\nlanguage = \"fr\"", "interface.language"},
		"no database user":    {key, "database.user"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Load(write(t, test.content))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got error %v, want one that names %s", err, test.want)
			}
		})
	}
}

func TestPlan_AcceptsEveryCharacterInAPassword(t *testing.T) {
	path := write(t, "[security]\nsecret_key = \""+secret.NewKey()+"\"\n[database]\nuser = \"app\"\n")
	f := File{Path: path}
	for _, password := range []string{`mit "Zeichen" \ und ä`, `C:\path # no remark`, "it's \\ both", "tab\tand\nline"} {
		plan, err := f.Plan(Change{"database.password", password})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Apply(plan); err != nil {
			t.Fatal(err)
		}
		if again, err := Load(path); err != nil || again.Database.Password != password {
			t.Errorf("got %q (error %v), want %q", again.Database.Password, err, password)
		}
	}
}

func TestCheckEncryption_PlainHTTPOnlyOnThisComputer(t *testing.T) {
	for _, listen := range []string{"127.0.0.1:8080", "[::1]:8080", "localhost:8080", "127.0.0.2:80"} {
		if err := (Server{Listen: listen}).CheckEncryption(); err != nil {
			t.Errorf("%s: %v", listen, err)
		}
	}
	for _, listen := range []string{":8080", "0.0.0.0:8080", "[::]:8080", "192.0.2.10:8080", "srv01.surrwerk.local:8080"} {
		err := (Server{Listen: listen}).CheckEncryption()
		if err == nil || !strings.Contains(err.Error(), "tls_cert") || !strings.Contains(err.Error(), `"127.0.0.1:8080"`) && strings.HasSuffix(listen, "8080") {
			t.Errorf("%s: got error %v, want one that explains the solution", listen, err)
		}
		if err := (Server{Listen: listen, TLSCert: "a.pem", TLSKey: "a.key"}).CheckEncryption(); err != nil {
			t.Errorf("%s with a certificate: %v", listen, err)
		}
	}
}
