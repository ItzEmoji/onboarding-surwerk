// Command surrwerk-tickets is the onboarding and offboarding ticket system of
// the fictional company Surrwerk AG.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/ItzEmoji/onboarding-surwerk/internal/config"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/version"
)

func main() {
	configPath := flag.String("config", config.DefaultPath, "Pfad zur Konfigurationsdatei")
	showVersion := flag.Bool("version", false, "Version anzeigen und beenden")
	flag.Parse()
	if *showVersion {
		fmt.Println(version.Version)
		return
	}
	if err := run(context.Background(), *configPath); err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, configPath string) (err error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	closeLog, err := setupLog(cfg.Log)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, closeLog()) }()
	db, err := store.OpenMySQL(ctx, cfg.Database.MySQL())
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	if err := db.Migrate(ctx); err != nil {
		return err
	}
	slog.Info("Datenbank bereit")
	return nil
}

// setupLog writes the log to the console and, if configured, to a file.
func setupLog(cfg config.Log) (closeLog func() error, err error) {
	level, err := cfg.SlogLevel()
	if err != nil {
		return nil, err
	}
	var output io.Writer = os.Stderr
	closeLog = func() error { return nil }
	if cfg.Path != "" {
		file, err := os.OpenFile(cfg.Path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, fmt.Errorf("Protokolldatei: %w", err)
		}
		// The file comes first: a Windows service has no console, and a failed
		// write to it would otherwise stop the write to the file.
		output, closeLog = io.MultiWriter(file, os.Stderr), file.Close
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(output, &slog.HandlerOptions{Level: level})))
	return closeLog, nil
}
