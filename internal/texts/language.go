package texts

import (
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/text/language"
)

// Language is the code of a language of the interface, such as "en" or "pt-BR".
type Language string

// English is the reference: a text that another language does not have appears
// in English.
const English Language = "en"

// Languages lists the installed languages, English first.
func Languages() []Language {
	var list []Language
	for _, locale := range installed.Load().ordered {
		list = append(list, locale.code)
	}
	return list
}

// Name returns the name of the language in the language itself.
func (l Language) Name() string {
	if !l.Known() {
		return string(l)
	}
	return l.locale().Name
}

// Direction is "ltr" or "rtl", for the attribute dir of HTML.
func (l Language) Direction() string { return l.locale().Direction }

// Known reports whether the language is installed.
func (l Language) Known() bool { return installed.Load().byCode[l] != nil }

func (l Language) locale() *locale {
	all := installed.Load()
	if found := all.byCode[l]; found != nil {
		return found
	}
	return all.byCode[English]
}

// The language of the installation applies to everything that is not written for
// one person: the history, records, and requests without a language. An
// administrator can change it while requests are being answered.
var current atomic.Value

// Use sets the language of the installation.
func Use(language Language) { current.Store(language) }

// Current returns the language of the installation.
func Current() Language {
	language, _ := current.Load().(Language)
	if !language.Known() {
		return English
	}
	return language
}

// Choose returns the language for one person: the choice in the profile, then
// what the browser asks for (the header Accept-Language), then the language of
// the installation.
func Choose(profile Language, browser string) Language {
	if profile.Known() {
		return profile
	}
	wanted, _, err := language.ParseAcceptLanguage(browser)
	if err == nil && len(wanted) > 0 {
		all := installed.Load()
		if _, index, confidence := all.matcher.Match(wanted...); confidence > language.No {
			return all.ordered[index].code
		}
	}
	return Current()
}

// Day writes a date in the way of the language.
func (l Language) Day(t time.Time) string { return l.locale().format(l.locale().Date, t) }

// Moment writes a date with the time of day.
func (l Language) Moment(t time.Time) string {
	return l.Day(t) + " " + l.locale().format(l.locale().Time, t)
}

func (l *locale) format(pattern string, t time.Time) string {
	return strings.NewReplacer(
		"{day}", t.Format("2"), "{day2}", t.Format("02"), "{month}", t.Format("1"), "{month2}", t.Format("01"),
		"{month_name}", l.Months[t.Month()-1], "{year}", t.Format("2006"),
		"{hour}", strings.TrimPrefix(t.Format("15"), "0"), "{hour2}", t.Format("15"), "{hour12}", t.Format("3"),
		"{minute}", t.Format("04"), "{ampm}", t.Format("PM")).Replace(pattern)
}
