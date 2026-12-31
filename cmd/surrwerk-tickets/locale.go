package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

var errLocaleUsage = errors.New("use: locale new CODE, or: locale check CODE. CODE is a language such as fr or pt-BR")

// localeCommand helps translators, see docs/translations.md. It works in the
// current folder; check also finds a file that is already installed.
func localeCommand(output io.Writer, arguments []string, installed string) error {
	if len(arguments) != 2 {
		return errLocaleUsage
	}
	code := arguments[1]
	content, err := texts.NewFile(code) // also refuses a code that would be a strange file name
	if err != nil {
		return err
	}
	name := code + ".toml"
	switch arguments[0] {
	case "new":
		file, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s exists already and is not overwritten", name)
		}
		if err != nil {
			return err
		}
		_, err = file.WriteString(content)
		if err := errors.Join(err, file.Close()); err != nil {
			return err
		}
		_, err = fmt.Fprintf(output, "Created %s. Translate the texts, then run: locale check %s\n", name, code)
		return err
	case "check":
		found, err := os.ReadFile(name)
		if errors.Is(err, fs.ErrNotExist) {
			name = filepath.Join(installed, name)
			found, err = os.ReadFile(name)
		}
		if err != nil {
			return err
		}
		return checkLocale(output, name, found)
	}
	return errLocaleUsage
}

// checkLocale lists the problems. Missing texts are allowed, they appear in English.
func checkLocale(output io.Writer, name string, content []byte) error {
	summary, problems := texts.Check(content)
	count := map[texts.ProblemKind]int{}
	for _, problem := range problems {
		count[problem.Kind]++
		if _, err := fmt.Fprintln(output, problem); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(output, "%s\n%s\n%d missing, %d unknown, %d faulty\n", name, summary,
		count[texts.MissingText], count[texts.UnknownText], count[texts.FaultyText]); err != nil {
		return err
	}
	if count[texts.UnknownText]+count[texts.FaultyText] > 0 {
		return errors.New("the file has entries that cannot be used")
	}
	return nil
}
