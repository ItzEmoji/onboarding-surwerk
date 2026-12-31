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
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/app"
	"github.com/ItzEmoji/onboarding-surwerk/internal/config"
	"github.com/ItzEmoji/onboarding-surwerk/internal/demo"
	"github.com/ItzEmoji/onboarding-surwerk/internal/password"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/version"
	"github.com/ItzEmoji/onboarding-surwerk/internal/web"
)

func main() {
	configPath := flag.String("config", config.DefaultPath, "path to the configuration file")
	showVersion := flag.Bool("version", false, "show the version and exit")
	demoMode := flag.Bool("demo", false, "start the demo with sample data, without a database or Active Directory")
	port := flag.Int("port", 8080, "port for demo mode")
	assets := flag.String("assets", "", "only with --demo: read templates and styles from this folder on every request, e.g. internal/web")
	setup := flag.Bool("setup", false, "only with --demo: start as a new installation with the first-run setup")
	newAdmin := flag.String("create-admin", "", "set up an administrator with this user name and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version.Version)
		return
	}
	if (*assets != "" || *setup) && !*demoMode {
		fmt.Fprintln(os.Stderr, "Error: --assets and --setup are only allowed together with --demo")
		os.Exit(2)
	}
	var command func() error
	switch flag.Arg(0) {
	case "locale":
		command = func() error {
			return localeCommand(os.Stdout, flag.Args()[1:], config.LocaleFolder(*configPath))
		}
	case "settings":
		command = func() error {
			return settingsCommand(context.Background(), os.Stdin, os.Stdout, flag.Args()[1:], *configPath)
		}
	case "certificate":
		command = func() error { return certificateCommand(os.Stdout, flag.Args()[1:], time.Now()) }
	case "config":
		command = func() error {
			return configCommand(os.Stdin, os.Stdout, flag.Args()[1:], &config.File{Path: *configPath}, colours(os.Stdout))
		}
	}
	if command != nil {
		if err := command(); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		return
	}
	start := func(ctx context.Context) error { return run(ctx, *configPath, *newAdmin) }
	if *demoMode {
		start = func(ctx context.Context) error {
			return runDemo(ctx, *port, *setup, *assets, config.LocaleFolder(*configPath))
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	isService, err := runAsService(start)
	if !isService && err == nil {
		err = start(ctx)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		stop()
		os.Exit(1)
	}
}

// runDemo needs no configuration, no rights and no other service. It listens
// on this computer only.
func runDemo(ctx context.Context, port int, setup bool, assets, locales string) error {
	texts.Load(locales)
	var files fs.FS
	if assets != "" {
		files = os.DirFS(assets)
	}
	newDemo := app.NewDemo
	if setup {
		newDemo = func(_ context.Context, now func() time.Time, files fs.FS) (*app.App, error) {
			return app.NewEmptyDemo(now, files)
		}
	}
	program, err := newDemo(ctx, app.Clock, files)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("port %d is in use, choose another one with --port: %w", port, err)
	}
	if setup {
		fmt.Printf("Demo mode with an empty installation. Stop with Ctrl+C. The data is only in memory.\n\n")
		_, err := program.OpenSetup(ctx, func(code string) error {
			if code != "" {
				fmt.Printf("Setup: http://%s/setup#%s\n", listener.Addr(), code)
			}
			return nil
		})
		return errors.Join(err, program.Serve(ctx, listener, "", ""))
	}
	fmt.Printf("Demo mode: http://%s\nStop with Ctrl+C. Password of all users: %s\n\n", listener.Addr(), demo.Password)
	for _, user := range demo.Users {
		roles := "no team, can be an onboarding buddy"
		if len(user.Roles) > 0 {
			roles = user.Roles[0].Label().In(texts.English)
		}
		fmt.Printf("  %-12s  %s (%s)\n", user.Username, user.Name, roles)
	}
	fmt.Printf("\nAPI token for this start: %s\nIn PowerShell: $env:SURRWERK_API_TOKEN = '<token>'\n", program.DemoToken)
	return program.Serve(ctx, listener, "", "")
}

func run(ctx context.Context, configPath, newAdmin string) (err error) {
	texts.Load(config.LocaleFolder(configPath)) // first, because the configuration names a language
	if newAdmin == "" {
		if err := waitForConfig(ctx, configPath, "127.0.0.1:8080"); err != nil || ctx.Err() != nil {
			return err
		}
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	closeLog, err := setupLog(cfg.Log)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, closeLog()) }()
	password.Use(cfg.Passwords)
	db, err := store.OpenMySQL(ctx, cfg.Database.MySQL())
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	if err := db.Migrate(ctx); err != nil {
		return err
	}
	if err := (&accounts.Service{Store: db, Now: app.Clock}).ConvertTokens(ctx); err != nil {
		return err
	}
	box, err := secret.NewBox(cfg.Security.SecretKey)
	if err != nil {
		return err
	}
	if newAdmin != "" {
		initial, err := (&accounts.Service{Store: db, Now: app.Clock}).EnsureAdmin(ctx, newAdmin)
		if err == nil {
			fmt.Printf("Administrator: %s\nPassword: %s\nPlease change it after the first sign-in.\n", newAdmin, initial)
		}
		return err
	}
	if err := cfg.Server.CheckEncryption(); err != nil {
		return err
	}
	program, err := app.New(app.Options{Store: db, Secrets: box, Now: app.Clock, Language: cfg.Interface.Language,
		Directory: app.FromSettings(db, box), Connect: app.Connect(db, box), Database: &admin.Database{Version: db.SchemaVersion}, File: &config.File{Path: configPath}})
	if err != nil {
		return err
	}
	codeFile := web.SetupCodeFile(configPath)
	needed, err := program.OpenSetup(ctx, func(code string) error { return keepCode(codeFile, code) })
	if err != nil {
		return err
	}
	if needed {
		slog.Info("The first-run setup waits at /setup on this server", "code", "see "+codeFile)
	} else if exists, err := (&accounts.Service{Store: db}).HasAdministrator(ctx); err != nil {
		return err
	} else if !exists {
		slog.Warn("No local administrator exists. Create one with --create-admin, so that somebody can sign in when Active Directory fails")
	}
	listener, err := net.Listen("tcp", cfg.Server.Listen)
	if err != nil {
		return err
	}
	slog.Info("Started", "address", listener.Addr().String(), "version", version.Version)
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
			return nil, fmt.Errorf("log file: %w", err)
		}
		// The file comes first: a Windows service has no console, and a failed
		// write to it would otherwise stop the write to the file.
		output, closeLog = io.MultiWriter(file, os.Stderr), file.Close
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(output, &slog.HandlerOptions{Level: level})))
	return closeLog, nil
}
