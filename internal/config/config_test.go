package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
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
	if cfg.Server.Listen != ":8080" || cfg.Database.MySQL().Addr != "127.0.0.1:3306" {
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

func TestSave_CanBeLoadedAgain(t *testing.T) {
	path := write(t, "[security]\nsecret_key = \""+secret.NewKey()+"\"\n[database]\nuser = \"app\"\n")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Password = `mit "Zeichen" \ und ä`
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if again, err := Load(path); err != nil || again != cfg {
		t.Errorf("got %+v (error %v), want %+v", again, err, cfg)
	}
}
