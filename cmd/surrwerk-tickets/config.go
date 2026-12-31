package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/config"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

var errConfigUsage = errors.New(`use: config set KEY VALUE [KEY VALUE ...] [--dry-run], config get KEY, config check, or config diff OLD-FILE NEW-FILE. A VALUE of - is read from the standard input`)

// configCommand changes config.toml and shows the difference. The installer
// uses it too, also to compare the my.ini of MySQL.
func configCommand(input io.Reader, output io.Writer, arguments []string, file *config.File, coloured bool) error {
	dryRun := slices.Contains(arguments, "--dry-run")
	arguments = slices.DeleteFunc(slices.Clone(arguments), func(a string) bool { return a == "--dry-run" })
	command := strings.Join(arguments[:min(1, len(arguments))], "")
	switch {
	case command == "check" && len(arguments) == 1:
		return checkConfig(output, file)
	case command == "get" && len(arguments) == 2:
		cfg, err := file.Load()
		if err != nil {
			return err
		}
		value, ok := cfg.Get(arguments[1])
		if !ok {
			return errConfigUsage
		}
		_, err = fmt.Fprintln(output, value)
		return err
	case command == "diff" && len(arguments) == 3:
		before, err := os.ReadFile(arguments[1])
		if err != nil {
			return err
		}
		after, err := os.ReadFile(arguments[2])
		if err != nil {
			return err
		}
		return printDiff(output, config.Diff(arguments[1], arguments[1]+" (new)", before, after), coloured)
	case command == "set" && len(arguments) > 1 && len(arguments)%2 == 1:
		return setConfig(input, output, file, arguments[1:], dryRun, coloured)
	}
	return errConfigUsage
}

// checkResult is for the installer. An empty text means that all is well.
type checkResult struct {
	Config   string `json:"config"`
	Database string `json:"database"`
	Pending  int    `json:"pending"` // migrations that the next start applies
}

func checkConfig(output io.Writer, file *config.File) error {
	var result checkResult
	cfg, err := file.Load()
	if err != nil {
		result.Config = err.Error()
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		db, err := store.OpenMySQL(ctx, cfg.Database.MySQL())
		if err == nil {
			result.Pending, err = db.Pending(ctx)
			err = errors.Join(err, db.Close())
		}
		if err != nil {
			result.Database = err.Error()
		}
	}
	return json.NewEncoder(output).Encode(result)
}

func setConfig(input io.Reader, output io.Writer, file *config.File, pairs []string, dryRun, coloured bool) error {
	var changes []config.Change
	for pair := range slices.Chunk(pairs, 2) {
		value := pair[1]
		if value == "-" { // other programs can read the command line, so a password is better sent this way
			content, err := io.ReadAll(input)
			if err != nil {
				return err
			}
			value = strings.TrimRight(trimMark(string(content)), "\r\n")
		}
		change, err := config.ParseChange(pair[0], value)
		if err != nil {
			return err
		}
		changes = append(changes, change)
	}
	plan, err := file.Plan(changes...)
	if err != nil {
		return err
	}
	if err := printDiff(output, plan.Diff, coloured); err != nil || dryRun || plan.Diff == "" {
		return err
	}
	backup, err := file.Apply(plan)
	if err != nil {
		return err
	}
	if backup != "" {
		if _, err := fmt.Fprintln(output, "Backup:", backup); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintln(output, "Saved. Restart the service to use it.")
	return err
}

func printDiff(output io.Writer, diff string, coloured bool) error {
	if coloured {
		var b strings.Builder
		for line := range strings.Lines(diff) {
			colour := ""
			switch {
			case strings.HasPrefix(line, "--- "), strings.HasPrefix(line, "+++ "):
				colour = "\x1b[1m"
			case line[0] == '-':
				colour = "\x1b[31m"
			case line[0] == '+':
				colour = "\x1b[32m"
			case line[0] == '@':
				colour = "\x1b[36m"
			}
			if colour != "" {
				line = colour + strings.TrimSuffix(line, "\n") + "\x1b[0m\n"
			}
			b.WriteString(line)
		}
		diff = b.String()
	}
	_, err := io.WriteString(output, diff)
	return err
}
