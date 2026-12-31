package texts

import (
	"errors"
	"log/slog"
	"strings"
	"sync"

	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/message"
)

// Phrase is anything that can be said in every language.
type Phrase interface{ In(Language) string }

// Text is the key of a text in the language files, such as "ticket.closed".
type Text string

// In returns the text in a language. A value that is no key, such as the code of
// an unknown status, stays as it is, so that nothing disappears from an old record.
func (t Text) In(l Language) string { return t.With().In(l) }

// String returns the text in the language of the installation.
func (t Text) String() string { return t.In(Current()) }

// With adds the values for the placeholders, in the order in which they first
// appear in locales/en.toml. A Phrase or an error among them is translated too.
func (t Text) With(values ...any) Message { return Message{t, values} }

// Matches reports whether somebody means this text, in any language.
func (t Text) Matches(input string) bool {
	for _, l := range Languages() {
		if strings.EqualFold(input, t.In(l)) {
			return true
		}
	}
	return false
}

// Message is a text with its values. The language is chosen when it is shown.
type Message struct {
	Text   Text
	Values []any
}

// String returns the message in the language of the installation.
func (m Message) String() string { return m.In(Current()) }

// In returns the message in a language, or in English if it has no such text.
func (m Message) In(l Language) string {
	reference := installed.Load().byCode[English]
	if _, known := reference.texts[m.Text]; !known {
		return string(m.Text)
	}
	locale := l.locale()
	if _, translated := locale.texts[m.Text]; translated {
		text, err := m.fill(locale)
		if err == nil {
			return text
		}
		once("A text cannot be shown", locale.code, m.Text, err)
	} else {
		once("A text is not translated", locale.code, m.Text, nil)
	}
	text, err := m.fill(reference)
	if err != nil {
		slog.Error("The English text is faulty", "text", string(m.Text), "error", err)
		return string(m.Text)
	}
	return text
}

func (m Message) fill(l *locale) (string, error) {
	data := map[string]any{}
	config := &i18n.LocalizeConfig{MessageID: string(m.Text), TemplateData: data}
	for i, name := range placeholders[m.Text] {
		if i >= len(m.Values) {
			return "", errors.New("the value for " + name + " is missing")
		}
		switch value := m.Values[i].(type) {
		case int:
			data[name] = message.NewPrinter(l.tag).Sprint(value)
			if name == "count" {
				config.PluralCount = value
			}
		case error:
			data[name] = Say(l.code, value)
		case Phrase:
			data[name] = value.In(l.code)
		default:
			data[name] = value
		}
	}
	return l.localizer.Localize(config)
}

// reported remembers what is already in the log, so that a missing text does
// not fill it.
var reported sync.Map

func once(problem string, l Language, text Text, err error) {
	if _, before := reported.LoadOrStore(problem+string(l)+string(text), true); !before {
		slog.Warn(problem+", English is used", "language", l, "text", string(text), "error", err)
	}
}

// Error is an error whose message can be said in every language. Error returns
// it in English, for the server log.
type Error struct{ Phrase }

// NewError returns an error for people. An error among the values of a message
// can be found with errors.Is and errors.As.
func NewError(phrase Phrase) error { return &Error{phrase} }

func (e *Error) Error() string { return e.In(English) }

// Unwrap returns the errors among the values.
func (e *Error) Unwrap() (causes []error) {
	if message, ok := e.Phrase.(Message); ok {
		for _, value := range message.Values {
			if cause, ok := value.(error); ok {
				causes = append(causes, cause)
			}
		}
	}
	return causes
}

// Say returns the message of an error in a language. Errors of the system and of
// libraries exist in one language only.
func Say(l Language, err error) string {
	if phrase, ok := err.(Phrase); ok {
		return phrase.In(l)
	}
	return err.Error()
}

// Exists reports whether the key is in the language files.
func (t Text) Exists() bool {
	_, known := installed.Load().byCode[English].texts[t]
	return known
}

// Errorf returns an error for people whose text has placeholders.
func Errorf(text Text, values ...any) error { return NewError(text.With(values...)) }

// Quote turns an error into a phrase.
func Quote(err error) Phrase { return quoted{err} }

type quoted struct{ error }

func (q quoted) In(l Language) string { return Say(l, q.error) }
