// Package config reads and writes the bootstrap file. It contains only what the
// program needs before it can reach the database; everything else is a setting
// in the database.
package config

import (
	"bytes"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"

	"github.com/BurntSushi/toml"
	"github.com/go-sql-driver/mysql"

	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// DefaultPath is where the Windows service expects the file.
const DefaultPath = `C:\ProgramData\SurrwerkTickets\config.toml`

// Config is the content of the bootstrap file.
type Config struct {
	Server    Server    `toml:"server"`
	Database  Database  `toml:"database"`
	Log       Log       `toml:"log"`
	Security  Security  `toml:"security"`
	Interface Interface `toml:"interface"`
}

// Server contains the settings of the web server.
type Server struct {
	Listen  string `toml:"listen"`
	TLSCert string `toml:"tls_cert"`
	TLSKey  string `toml:"tls_key"`
}

// Database contains the MySQL connection.
type Database struct {
	Host     string `toml:"host"`
	Port     int    `toml:"port"`
	Name     string `toml:"name"`
	User     string `toml:"user"`
	Password string `toml:"password"`
}

// Log contains the logging settings.
type Log struct {
	Level string `toml:"level"`
	Path  string `toml:"path"`
}

// Security contains the key for stored secrets.
type Security struct {
	SecretKey string `toml:"secret_key"`
}

// Interface contains the settings of the web interface.
type Interface struct {
	// Language is used until an administrator chooses another one.
	Language texts.Language `toml:"language"`
}

// Load reads and checks the file.
func Load(path string) (Config, error) {
	cfg := Config{
		Server:    Server{Listen: "127.0.0.1:8080"},
		Database:  Database{Host: "127.0.0.1", Port: 3306, Name: "surrwerk"},
		Log:       Log{Level: "info"},
		Interface: Interface{Language: texts.English},
	}
	meta, err := toml.DecodeFile(path, &cfg)
	if err != nil {
		return cfg, fmt.Errorf("configuration %s: %w", path, err)
	}
	// A misspelled name would otherwise be ignored without a word.
	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return cfg, fmt.Errorf("configuration %s: unknown entry %q", path, unknown[0].String())
	}
	if err := cfg.Validate(); err != nil {
		return cfg, fmt.Errorf("configuration %s: %w", path, err)
	}
	return cfg, nil
}

// Validate checks the values without connecting to anything.
func (c Config) Validate() error {
	if _, _, err := net.SplitHostPort(c.Server.Listen); err != nil {
		return fmt.Errorf("server.listen is invalid: %w", err)
	}
	if (c.Server.TLSCert == "") != (c.Server.TLSKey == "") {
		return fmt.Errorf("server.tls_cert and server.tls_key must be set together")
	}
	if _, err := c.Log.SlogLevel(); err != nil {
		return err
	}
	if !c.Interface.Language.Known() {
		return fmt.Errorf("interface.language %q is not installed", c.Interface.Language)
	}
	if _, err := secret.NewBox(c.Security.SecretKey); err != nil {
		return fmt.Errorf("security.%w", err)
	}
	return c.Database.Validate()
}

// CheckEncryption refuses plain HTTP that others could reach, because passwords
// and session cookies would cross the network readable for everybody.
func (s Server) CheckEncryption() error {
	host, port, err := net.SplitHostPort(s.Listen)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); s.TLSCert != "" || host == "localhost" || ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("server.listen = %q would make the application reachable from the network without HTTPS. "+
		"Either run powershell/setup/New-WebCertificate.ps1, or set server.tls_cert and server.tls_key in config.toml to a certificate of your own. "+
		"To use the application only on this computer, set server.listen = \"127.0.0.1:%s\"", s.Listen, port)
}

// Validate checks the connection settings.
func (d Database) Validate() error {
	if d.Host == "" || d.Name == "" || d.User == "" {
		return fmt.Errorf("database.host, database.name and database.user are required")
	}
	if d.Port < 1 || d.Port > 65535 {
		return fmt.Errorf("database.port must be between 1 and 65535")
	}
	return nil
}

// MySQL converts the settings for the database driver.
func (d Database) MySQL() *mysql.Config {
	cfg := mysql.NewConfig()
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(d.Host, strconv.Itoa(d.Port))
	cfg.DBName = d.Name
	cfg.User = d.User
	cfg.Passwd = d.Password
	return cfg
}

// SlogLevel converts the configured level.
func (l Log) SlogLevel() (slog.Level, error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(l.Level)); err != nil {
		return level, fmt.Errorf("log.level must be debug, info, warn or error")
	}
	return level, nil
}

// LocaleFolder is where an administrator puts additional language files: next to
// the configuration file.
func LocaleFolder(path string) string { return filepath.Join(filepath.Dir(path), "locales") }

// Save replaces the file. It writes a new file first, so that a failure never
// leaves a half-written configuration behind.
func Save(path string, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	var buffer bytes.Buffer
	if err := toml.NewEncoder(&buffer).Encode(cfg); err != nil {
		return err
	}
	// Truncating the existing file would keep its permissions but risks data
	// loss; a new file in the same protected folder inherits the folder's.
	temporary := filepath.Join(filepath.Dir(path), filepath.Base(path)+".neu")
	if err := os.WriteFile(temporary, buffer.Bytes(), 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}
