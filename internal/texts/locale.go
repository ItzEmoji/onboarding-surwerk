package texts

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/BurntSushi/toml"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/ItzEmoji/onboarding-surwerk/locales"
)

// header is the start of a language file: the tables [language] and [format].
type header struct {
	Code, Name, Direction, Author string
	Date, Time                    string
	Months                        []string
}

// locale is one installed language.
type locale struct {
	header
	code      Language
	tag       language.Tag
	texts     map[Text]*i18n.Message
	localizer *i18n.Localizer
}

type localeSet struct {
	byCode  map[Language]*locale
	ordered []*locale // English first, then by name
	matcher language.Matcher
}

var (
	installed atomic.Pointer[localeSet]
	// placeholders are the names in the English texts, in the order of their
	// first appearance.
	placeholders map[Text][]string
)

func init() {
	set := localeSet{byCode: map[Language]*locale{}}
	files, _ := fs.Glob(locales.Files, "*.toml")
	for _, name := range files {
		content, err := locales.Files.ReadFile(name)
		if err != nil {
			panic(err)
		}
		found, err := parse(content)
		if err != nil {
			panic(name + ": " + err.Error())
		}
		set.byCode[found.code] = found
	}
	placeholders = map[Text][]string{}
	for key, message := range set.byCode[English].texts {
		placeholders[key] = names(message.Other)
	}
	set.finish()
}

// finish prepares the languages for use and installs them.
func (s *localeSet) finish() {
	s.ordered = nil
	for _, l := range s.byCode {
		bundle := i18n.NewBundle(l.tag)
		for _, message := range l.texts {
			// The texts were checked, so they can only fail if a file is changed by a programming error.
			if err := bundle.AddMessages(l.tag, message); err != nil {
				slog.Error("A text is faulty", "language", l.code, "text", message.ID, "error", err)
			}
		}
		l.localizer = i18n.NewLocalizer(bundle, l.tag.String())
		s.ordered = append(s.ordered, l)
	}
	slices.SortFunc(s.ordered, func(a, b *locale) int {
		if (a.code == English) != (b.code == English) {
			if a.code == English {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	var tags []language.Tag
	for _, l := range s.ordered {
		tags = append(tags, l.tag)
	}
	s.matcher = language.NewMatcher(tags)
	installed.Store(s)
}

// Load adds the language files of a folder to those of the program. A file for a
// language that exists already replaces single texts of it. Faulty files and
// texts are reported in the log and left out; they never stop the program.
func Load(folder string) {
	files, err := filepath.Glob(filepath.Join(folder, "*.toml"))
	if err != nil || len(files) == 0 {
		return
	}
	old := installed.Load()
	set := localeSet{byCode: map[Language]*locale{}}
	for code, l := range old.byCode {
		clone := *l
		clone.texts = map[Text]*i18n.Message{}
		for key, message := range l.texts {
			clone.texts[key] = message
		}
		set.byCode[code] = &clone
	}
	for _, name := range files {
		content, err := os.ReadFile(name)
		if err != nil {
			slog.Error("A language file cannot be read", "file", name, "error", err)
			continue
		}
		added, problems := check(content)
		for _, problem := range problems {
			if problem.Kind != MissingText { // a missing text is reported when somebody needs it
				slog.Warn("Problem in a language file", "file", name, "problem", problem)
			}
		}
		if added == nil {
			continue
		}
		if before := set.byCode[added.code]; before != nil {
			for key, message := range before.texts {
				if added.texts[key] == nil {
					added.texts[key] = message
				}
			}
		}
		set.byCode[added.code] = added
	}
	set.finish()
}

// parse reads a language file. The error concerns the whole file.
func parse(content []byte) (*locale, error) {
	var tables map[string]any
	if _, err := toml.Decode(strings.TrimPrefix(string(content), "\ufeff"), &tables); err != nil {
		return nil, err
	}
	var start struct{ Language, Format header }
	if _, err := toml.Decode(strings.TrimPrefix(string(content), "\ufeff"), &start); err != nil {
		return nil, err
	}
	l := &locale{header: start.Language, texts: map[Text]*i18n.Message{}}
	l.Date, l.Time, l.Months = start.Format.Date, start.Format.Time, start.Format.Months
	tag, err := language.Parse(l.Code)
	switch {
	case l.Code == "" || err != nil:
		return nil, fmt.Errorf("[language] code: %q is not a language code such as fr or pt-BR", l.Code)
	case l.Name == "":
		return nil, errors.New("[language] name is missing")
	case l.Direction != "ltr" && l.Direction != "rtl":
		return nil, errors.New(`[language] direction must be "ltr" or "rtl"`)
	case l.Date == "" || l.Time == "" || len(l.Months) != 12:
		return nil, errors.New("[format] needs date, time and 12 months")
	}
	l.tag, l.code = tag, Language(l.Code)
	delete(tables, "language")
	delete(tables, "format")
	return l, l.collect("", tables)
}

// collect turns nested tables into keys such as "ticket.closed". A table with
// the entry "other" is a text with plural forms.
func (l *locale) collect(prefix string, table map[string]any) error {
	for name, value := range table {
		key := prefix + name
		switch value := value.(type) {
		case string:
			if value != "" { // not translated yet
				l.texts[Text(key)] = &i18n.Message{ID: key, Other: value}
			}
		case map[string]any:
			if other, ok := value["other"].(string); ok {
				if other == "" {
					continue
				}
				form := func(name string) string { text, _ := value[name].(string); return text }
				l.texts[Text(key)] = &i18n.Message{ID: key, Zero: form("zero"), One: form("one"), Two: form("two"), Few: form("few"),
					Many: form("many"), Other: other}
				continue
			}
			if err := l.collect(key+".", value); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s must be a text in quotation marks", key)
		}
	}
	return nil
}

var (
	placeholder = regexp.MustCompile(`\{\{\.([a-z]+)\}\}`)
	single      = regexp.MustCompile(`\{[a-z]+\}`)
)

// names returns the placeholders of a text without repetitions.
func names(text string) (list []string) {
	for _, match := range placeholder.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(list, match[1]) {
			list = append(list, match[1])
		}
	}
	return list
}

// ProblemKind says what is wrong with an entry.
type ProblemKind string

// The problems of a language file.
const (
	MissingText ProblemKind = "missing"
	UnknownText ProblemKind = "unknown"
	FaultyText  ProblemKind = "faulty"
)

// Problem is one finding of Check.
type Problem struct {
	Kind   ProblemKind
	Key    Text // empty if it concerns the whole file
	Detail string
}

func (p Problem) String() string {
	return strings.TrimSpace(fmt.Sprintf("%s: %s %s", p.Kind, string(p.Key), p.Detail))
}

// Check compares a language file with the English texts, for translators. The
// summary is empty if the file cannot be used at all.
func Check(content []byte) (summary string, problems []Problem) {
	l, problems := check(content)
	if l == nil {
		return "", problems
	}
	return fmt.Sprintf("%s (%s) by %s: %d of %d texts can be used", l.Name, l.code, l.Author, len(l.texts), len(placeholders)), problems
}

// check returns the texts of a file that have no fault, or nil if the whole
// file is unusable.
func check(content []byte) (*locale, []Problem) {
	l, err := parse(content)
	if err != nil {
		return nil, []Problem{{FaultyText, "", err.Error()}}
	}
	var problems []Problem
	reference := installed.Load().byCode[English].texts
	for key, english := range reference {
		message := l.texts[key]
		if message == nil {
			problems = append(problems, Problem{MissingText, key, ""})
			continue
		}
		if detail := compare(key, english, message, l.tag); detail != "" {
			problems = append(problems, Problem{FaultyText, key, detail})
			delete(l.texts, key)
		}
	}
	for key := range l.texts {
		if reference[key] == nil {
			problems = append(problems, Problem{UnknownText, key, ""})
			delete(l.texts, key)
		}
	}
	slices.SortFunc(problems, func(a, b Problem) int {
		return strings.Compare(string(a.Kind)+string(a.Key), string(b.Kind)+string(b.Key))
	})
	return l, problems
}

func compare(key Text, english, message *i18n.Message, tag language.Tag) string {
	wanted := append(names(english.Other), single.FindAllString(placeholder.ReplaceAllString(english.Other, ""), -1)...)
	slices.Sort(wanted)
	for _, form := range forms(message) {
		if form.text == "" {
			continue
		}
		rest := placeholder.ReplaceAllString(form.text, "")
		if strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
			return "only placeholders such as {{.name}} may stand in double braces"
		}
		got := append(names(form.text), single.FindAllString(rest, -1)...)
		slices.Sort(got)
		// "one" may leave out the number: "yesterday" instead of "1 day ago".
		if form.name != "other" && !slices.Contains(got, "count") {
			got = append(got, "count")
			slices.Sort(got)
		}
		if !slices.Equal(slices.Compact(slices.Clone(wanted)), slices.Compact(got)) {
			return fmt.Sprintf("needs the placeholders %v, but has %v", wanted, got)
		}
	}
	// By this word the history hides lines about the bank account from other teams.
	if strings.Contains(english.Other, "IBAN") && !strings.Contains(message.Other, "IBAN") {
		return "must contain the word IBAN"
	}
	if english.One != "" {
		have := map[string]bool{}
		for _, form := range forms(message) {
			have[form.name] = form.text != ""
		}
		for _, name := range pluralForms(tag) {
			if !have[name] {
				return fmt.Sprintf("the plural form %q is missing", name)
			}
		}
	}
	return ""
}

type form struct{ name, text string }

func forms(m *i18n.Message) []form {
	return []form{{"zero", m.Zero}, {"one", m.One}, {"two", m.Two}, {"few", m.Few}, {"many", m.Many}, {"other", m.Other}}
}

// pluralForms returns the forms that a language needs for whole numbers.
func pluralForms(tag language.Tag) (list []string) {
	name := map[plural.Form]string{plural.Zero: "zero", plural.One: "one", plural.Two: "two", plural.Few: "few", plural.Many: "many", plural.Other: "other"}
	needed := map[string]bool{"other": true}
	for number := range 1001 {
		needed[name[plural.Cardinal.MatchPlural(tag, number, 0, 0, 0, 0)]] = true
	}
	for _, form := range []string{"zero", "one", "two", "few", "many", "other"} {
		if needed[form] {
			list = append(list, form)
		}
	}
	return list
}

var entry = regexp.MustCompile("^([a-zA-Z0-9_]+) = (.*)$")

const newFile = `# Surrwerk Tickets, language file for %s. Instructions: docs/translations.md
#
# Write each translation between the quotation marks. The English text stands above it.
# Keep placeholders such as {{.name}} and {name} exactly as they are; their order does not matter.
# An empty entry appears in English.

[language]
code = %q
name = %q # the name of the language in the language itself
direction = "ltr" # "rtl" for languages that are written from right to left
author = ""

`

// NewFile returns an empty language file: every key with its English text as a
// comment above it.
func NewFile(code string) (string, error) {
	tag, err := language.Parse(code)
	if err != nil {
		return "", fmt.Errorf("%q is not a language code such as fr or pt-BR", code)
	}
	english, err := locales.Files.ReadFile("en.toml")
	if err != nil {
		return "", err
	}
	_, body, _ := strings.Cut(strings.ReplaceAll(string(english), "\r", ""), "\n[format]\n")
	format, body, _ := strings.Cut(body, "\n[") // the rest starts with the first table of texts
	var b strings.Builder
	fmt.Fprintf(&b, newFile, code, code, display.Self.Name(tag))
	b.WriteString("[format]\n" + format + "\n")
	pending := "" // the entry after a comment of several lines
	for line := range strings.Lines("[" + body) {
		line = strings.TrimSuffix(line, "\n")
		match := entry.FindStringSubmatch(line)
		switch {
		case pending != "":
			b.WriteString("# " + line + "\n")
			if strings.HasSuffix(line, `"""`) {
				b.WriteString(pending)
				pending = ""
			}
		case match == nil:
			b.WriteString(line + "\n")
		case match[2] == `"""`:
			b.WriteString("# English:\n")
			pending = match[1] + " = \"\"\"\n\"\"\"\n"
		case strings.HasPrefix(match[2], "{"):
			var empty []string
			for _, form := range pluralForms(tag) {
				empty = append(empty, form+` = ""`)
			}
			fmt.Fprintf(&b, "# %s\n%s = { %s }\n", match[2], match[1], strings.Join(empty, ", "))
		default:
			fmt.Fprintf(&b, "# %s\n%s = \"\"\n", match[2], match[1])
		}
	}
	return b.String(), nil
}
