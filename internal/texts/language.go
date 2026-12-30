package texts

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

// Language is a language of the interface.
type Language string

// The languages. English is the language of the source; german.go contains the
// German translation of every text.
const (
	English Language = "en"
	German  Language = "de"
)

// Languages lists all languages with their own name.
var Languages = []struct {
	Code Language
	Name string
}{{English, "English"}, {German, "Deutsch"}}

// Name returns the name of the language in the language itself.
func (l Language) Name() string {
	for _, language := range Languages {
		if language.Code == l {
			return language.Name
		}
	}
	return string(l)
}

// Known reports whether the interface exists in this language.
func (l Language) Known() bool { return l == English || l == German }

// The language applies to the whole program. An administrator can change it
// while requests are being answered.
var current atomic.Value

// Use sets the language of the interface.
func Use(language Language) { current.Store(language) }

// Current returns the language of the interface.
func Current() Language {
	language, _ := current.Load().(Language)
	if language == "" {
		return English
	}
	return language
}

// Text is a text of the interface, written in English. String returns it in
// the current language. So call String only when the text is needed: a value
// that is calculated once at the start would keep its language.
type Text string

// String returns the text in the current language.
func (t Text) String() string { return t.In(Current()) }

// In returns the text in a language. A text without a translation, such as a
// name, stays as it is.
func (t Text) In(language Language) string {
	if language == German {
		if translated, ok := german[t]; ok {
			return translated
		}
	}
	return string(t)
}

// Matches reports whether somebody means this text, in any language.
func (t Text) Matches(input string) bool {
	for _, language := range Languages {
		if strings.EqualFold(input, t.In(language.Code)) {
			return true
		}
	}
	return false
}

// T translates a text of a page and fills in its placeholders.
func T(text string, args ...any) string {
	translated := Text(text).String()
	if len(args) == 0 {
		return translated
	}
	return fmt.Sprintf(translated, args...)
}

// Inline returns a name for use inside a sentence. German keeps the capital
// letters of its nouns.
func Inline(name string) string {
	if Current() == German {
		return name
	}
	return strings.ToLower(name)
}

// Day writes a date in the way of the current language.
func Day(t time.Time) string {
	if Current() == German {
		return t.Format("02.01.2006")
	}
	return t.Format("2 Jan 2006")
}

// Moment writes a date with the time of day.
func Moment(t time.Time) string { return Day(t) + t.Format(" 15:04") }

// NewError returns an error whose message follows the language, for errors
// that exist from the start of the program.
func NewError(text Text) error { return &translatedError{text} }

type translatedError struct{ text Text }

func (e *translatedError) Error() string { return e.text.String() }
