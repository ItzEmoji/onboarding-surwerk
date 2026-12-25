// Command surrwerk-tickets is the onboarding and offboarding ticket system of
// the fictional company Surrwerk AG.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strconv"

	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/app"
	"github.com/ItzEmoji/onboarding-surwerk/internal/config"
	"github.com/ItzEmoji/onboarding-surwerk/internal/demo"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/version"
)

func main() {
	configPath := flag.String("config", config.DefaultPath, "Pfad zur Konfigurationsdatei")
	showVersion := flag.Bool("version", false, "Version anzeigen und beenden")
	demoMode := flag.Bool("demo", false, "Demo mit Beispieldaten starten, ohne Datenbank und Active Directory")
	port := flag.Int("port", 8080, "Port für den Demo-Modus")
	assets := flag.String("assets", "", "Nur mit --demo: Vorlagen und Stile bei jedem Aufruf aus diesem Ordner lesen, z. B. internal/web")
	newAdmin := flag.String("create-admin", "", "Administrator mit diesem Benutzernamen einrichten und beenden")
	flag.Parse()
	if *showVersion {
		fmt.Println(version.Version)
		return
	}
	if *assets != "" && !*demoMode {
		fmt.Fprintln(os.Stderr, "Fehler: --assets ist nur zusammen mit --demo erlaubt")
		os.Exit(2)
	}
	start := func(ctx context.Context) error { return run(ctx, *configPath, *newAdmin) }
	if *demoMode {
		start = func(ctx context.Context) error { return runDemo(ctx, *port, *assets) }
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	isService, err := runAsService(start)
	if !isService && err == nil {
		err = start(ctx)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		stop()
		os.Exit(1)
	}
}

// runDemo needs no configuration, no rights and no other service. It listens
// on this computer only.
func runDemo(ctx context.Context, port int, assets string) error {
	var files fs.FS
	if assets != "" {
		files = os.DirFS(assets)
	}
	program, err := app.NewDemo(ctx, app.Clock, files)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("Port %d ist belegt, mit --port einen anderen wählen: %w", port, err)
	}
	fmt.Printf("Demo-Modus: http://%s\nBeenden mit Ctrl+C. Passwort für alle Benutzer: %s\n\n", listener.Addr(), demo.Password)
	for _, user := range demo.Users {
		roles := "ohne Team, kann Einführungsperson sein"
		if len(user.Roles) > 0 {
			roles = string(user.Roles[0])
		}
		fmt.Printf("  %-12s  %s (%s)\n", user.Username, user.Name, roles)
	}
	return program.Serve(ctx, listener, "", "")
}

func run(ctx context.Context, configPath, newAdmin string) (err error) {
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
	box, err := secret.NewBox(cfg.Security.SecretKey)
	if err != nil {
		return err
	}
	if newAdmin != "" {
		password, err := (&admin.Service{Store: db, Secrets: box, Now: app.Clock}).EnsureAdmin(ctx, newAdmin)
		if err == nil {
			fmt.Printf("Administrator: %s\nPasswort: %s\nBitte nach der ersten Anmeldung ändern.\n", newAdmin, password)
		}
		return err
	}
	program, err := app.New(app.Options{Store: db, Secrets: box, Now: app.Clock,
		Directory: app.FromSettings(db, box), Database: &admin.Database{Path: configPath, Version: db.SchemaVersion}})
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", cfg.Server.Listen)
	if err != nil {
		return err
	}
	slog.Info("Gestartet", "adresse", listener.Addr().String(), "version", version.Version)
	return program.Serve(ctx, listener, cfg.Server.TLSCert, cfg.Server.TLSKey)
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
