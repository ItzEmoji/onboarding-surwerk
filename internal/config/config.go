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
)

// DefaultPath is where the Windows service expects the file.
const DefaultPath = `C:\ProgramData\SurrwerkTickets\config.toml`

// Config is the content of the bootstrap file.
type Config struct {
	Server   Server   `toml:"server"`
	Database Database `toml:"database"`
	Log      Log      `toml:"log"`
	Security Security `toml:"security"`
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

// Load reads and checks the file.
func Load(path string) (Config, error) {
	cfg := Config{
		Server:   Server{Listen: ":8080"},
		Database: Database{Host: "127.0.0.1", Port: 3306, Name: "surrwerk"},
		Log:      Log{Level: "info"},
	}
	meta, err := toml.DecodeFile(path, &cfg)
	if err != nil {
		return cfg, fmt.Errorf("Konfiguration %s: %w", path, err)
	}
	// A misspelled name would otherwise be ignored without a word.
	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return cfg, fmt.Errorf("Konfiguration %s: unbekannter Eintrag %q", path, unknown[0].String())
	}
	if err := cfg.Validate(); err != nil {
		return cfg, fmt.Errorf("Konfiguration %s: %w", path, err)
	}
	return cfg, nil
}

// Validate checks the values without connecting to anything.
func (c Config) Validate() error {
	if _, _, err := net.SplitHostPort(c.Server.Listen); err != nil {
		return fmt.Errorf("server.listen ist ungültig: %w", err)
	}
	if (c.Server.TLSCert == "") != (c.Server.TLSKey == "") {
		return fmt.Errorf("server.tls_cert und server.tls_key müssen zusammen gesetzt sein")
	}
	if _, err := c.Log.SlogLevel(); err != nil {
		return err
	}
	if _, err := secret.NewBox(c.Security.SecretKey); err != nil {
		return fmt.Errorf("security.%w", err)
	}
	return c.Database.Validate()
}

// Validate checks the connection settings.
func (d Database) Validate() error {
	if d.Host == "" || d.Name == "" || d.User == "" {
		return fmt.Errorf("database.host, database.name und database.user sind Pflicht")
	}
	if d.Port < 1 || d.Port > 65535 {
		return fmt.Errorf("database.port muss zwischen 1 und 65535 liegen")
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
		return level, fmt.Errorf("log.level muss debug, info, warn oder error sein")
	}
	return level, nil
}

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
