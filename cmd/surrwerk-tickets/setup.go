package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/app"
	"github.com/ItzEmoji/onboarding-surwerk/internal/config"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/web"
)

// keepCode writes the one-time code of the setup next to config.toml. Only
// administrators and the service account can read that folder. An empty code
// removes the file.
func keepCode(path, code string) error {
	if code == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return os.WriteFile(path, []byte(code+"\n"), 0o600)
}

// waitForConfig keeps a page open that says what to do, until the installer has
// written the configuration file. The service starts this way after an
// installation with the MSI alone.
func waitForConfig(ctx context.Context, path, address string) error {
	missing := func() bool {
		_, err := os.Stat(path)
		return errors.Is(err, fs.ErrNotExist)
	}
	if !missing() {
		return nil
	}
	handler, err := web.Unconfigured()
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("configuration %s does not exist, and the page about it cannot be shown: %w", path, err)
	}
	slog.Warn("There is no configuration yet. Run install.ps1 as administrator", "file", path, "page", "http://"+listener.Addr().String())
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(listener) }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for missing() && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-ticker.C:
		case err := <-stopped:
			return err
		}
	}
	return server.Close()
}

var errSettingsUsage = errors.New(`use: settings import. It reads a JSON object such as {"ldap.simulation": "true"} from the standard input`)

// settingsCommand takes over the answers of the installer. They come through the
// standard input, because other programs can read the command line.
func settingsCommand(ctx context.Context, input io.Reader, output io.Writer, arguments []string, configPath string) error {
	if len(arguments) != 1 || arguments[0] != "import" {
		return errSettingsUsage
	}
	content, err := io.ReadAll(input)
	if err != nil {
		return err
	}
	var values map[string]string
	if err := json.Unmarshal([]byte(trimMark(string(content))), &values); err != nil {
		return fmt.Errorf("%w (%w)", errSettingsUsage, err)
	}
	texts.Load(config.LocaleFolder(configPath))
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	box, err := secret.NewBox(cfg.Security.SecretKey)
	if err != nil {
		return err
	}
	db, err := store.OpenMySQL(ctx, cfg.Database.MySQL())
	if err != nil {
		return err
	}
	if err = db.Migrate(ctx); err == nil {
		err = (&admin.Service{Store: db, Secrets: box, Now: app.Clock}).ImportSettings(ctx, values)
	}
	if err = errors.Join(err, db.Close()); err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "%d settings saved.\n", len(values))
	return err
}

// trimMark removes the byte order mark that Windows PowerShell can add.
func trimMark(text string) string {
	const mark = "\ufeff"
	if len(text) >= len(mark) && text[:len(mark)] == mark {
		return text[len(mark):]
	}
	return text
}
