package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/config"
)

var errConfigUsage = errors.New("use: config set KEY VALUE [--dry-run], or: config diff OLD-FILE NEW-FILE. A VALUE of - is read from the standard input")

// configCommand changes config.toml and shows the difference. The installer
// uses it too, also to compare the my.ini of MySQL.
func configCommand(input io.Reader, output io.Writer, arguments []string, file *config.File, coloured bool) error {
	dryRun := slices.Contains(arguments, "--dry-run")
	arguments = slices.DeleteFunc(slices.Clone(arguments), func(a string) bool { return a == "--dry-run" })
	if len(arguments) != 3 {
		return errConfigUsage
	}
	switch arguments[0] {
	case "diff":
		before, err := os.ReadFile(arguments[1])
		if err != nil {
			return err
		}
		after, err := os.ReadFile(arguments[2])
		if err != nil {
			return err
		}
		return printDiff(output, config.Diff(arguments[1], arguments[1]+" (new)", before, after), coloured)
	case "set":
		return setConfig(input, output, file, arguments[1], arguments[2], dryRun, coloured)
	}
	return errConfigUsage
}

func setConfig(input io.Reader, output io.Writer, file *config.File, key, value string, dryRun, coloured bool) error {
	if value == "-" { // other programs can read the command line, so a password is better sent this way
		content, err := io.ReadAll(input)
		if err != nil {
			return err
		}
		value = strings.TrimRight(string(content), "\r\n")
	}
	change, err := config.ParseChange(key, value)
	if err != nil {
		return err
	}
	plan, err := file.Plan(change)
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
