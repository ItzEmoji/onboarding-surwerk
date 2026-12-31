package texts

import (
	"bytes"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/locales"
)

var (
	constant = regexp.MustCompile(`(?m)^\t([A-Z]\w*)\s+(?:Text )?= "([a-z_]+\.[a-zA-Z0-9_]+)"`)
	pageText = regexp.MustCompile(`[{(]t "([^"]*)"`)
	anyKey   = regexp.MustCompile(`"([a-z_]+\.[a-zA-Z0-9_]+)"`)
	// What people read outside of {{t}}: between two tags and in some attributes.
	action    = regexp.MustCompile(`\{\{.*?\}\}`)
	code      = regexp.MustCompile(`(?s)<(code|pre|kbd)\b.*?</(code|pre|kbd)>`)
	attribute = regexp.MustCompile(`\b(?:aria-label|placeholder|title|alt)="([^"]*)"`)
	tag       = regexp.MustCompile(`<[^>]*>`)
	word      = regexp.MustCompile(`[A-Za-z]{2,}`)
	product   = regexp.MustCompile(`Surrwerk Tickets|BPMN|OpenAPI|Gravatar|objectGUID|EIN-2027-0001`)
)

// byCode are the tables whose keys are codes of the program, such as the status
// of a ticket. The tests of the packages model and process check them.
var byCode = []string{"account_type", "answer", "case_status", "case_type", "device_kind", "device_status", "lane", "message_status",
	"permission", "permission_level", "resource", "resource_group", "role", "section", "step", "step_status", "ticket_status", "token_kind", "token_status", "token_template", "token_template_help"}

func reference() *locale { return installed.Load().byCode[English] }

func templates(t *testing.T) map[string]string {
	t.Helper()
	files, err := filepath.Glob("../web/templates/*.html")
	if err != nil || len(files) < 20 {
		t.Fatalf("templates = %v (error %v)", files, err)
	}
	pages := map[string]string{}
	for _, name := range files {
		page, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		pages[filepath.Base(name)] = string(page)
	}
	return pages
}

// goFiles returns the code of the program without its tests.
func goFiles(t *testing.T) (all string) {
	t.Helper()
	err := filepath.WalkDir("..", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") || filepath.Base(name) == "texts.go" {
			return err
		}
		content, err := os.ReadFile(name)
		all += string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func TestKeys_ExistInEnglishAndAreUsed(t *testing.T) {
	used, program := map[Text]bool{}, goFiles(t)
	definitions, err := os.ReadFile("texts.go")
	if err != nil {
		t.Fatal(err)
	}
	constants := constant.FindAllStringSubmatch(string(definitions), -1)
	if len(constants) < 400 {
		t.Fatalf("only %d constants found", len(constants))
	}
	for _, match := range constants {
		used[Text(match[2])] = true
		if !regexp.MustCompile(`texts\.` + match[1] + `\b`).MatchString(program) {
			t.Errorf("nobody uses texts.%s", match[1])
		}
	}
	for name, page := range templates(t) {
		for _, match := range pageText.FindAllStringSubmatch(page, -1) {
			used[Text(match[1])] = true
			if !Text(match[1]).Exists() {
				t.Errorf("%s uses %q, which is not in en.toml", name, match[1])
			}
		}
	}
	for _, match := range anyKey.FindAllStringSubmatch(program, -1) {
		used[Text(match[1])] = true // a key that is written directly, such as "answer.yes"
	}
	for _, match := range constants {
		if !Text(match[2]).Exists() {
			t.Errorf("texts.%s has the key %q, which is not in en.toml", match[1], match[2])
		}
	}
	for key := range reference().texts {
		table, _, _ := strings.Cut(string(key), ".")
		if !used[key] && !slices.Contains(byCode, table) {
			t.Errorf("nobody uses %q of en.toml", key)
		}
	}
}

func TestLanguages_AreCompleteAndFaultless(t *testing.T) {
	files, err := fs.Glob(locales.Files, "*.toml")
	if err != nil || len(files) < 2 {
		t.Fatalf("language files = %v (error %v)", files, err)
	}
	for _, name := range files {
		content, err := locales.Files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, problems := Check(content); len(problems) > 0 {
			t.Errorf("%s: %v", name, problems)
		}
	}
	for key, message := range installed.Load().byCode["de"].texts {
		if strings.ContainsAny(message.Other+message.One, "ß“”„") {
			t.Errorf("the German text of %s does not follow the Swiss spelling: %s", key, message.Other)
		}
	}
}

func TestTemplates_ContainNoUntranslatedText(t *testing.T) {
	for name, page := range templates(t) {
		page = code.ReplaceAllString(action.ReplaceAllString(page, "\x00"), "")
		for _, match := range attribute.FindAllStringSubmatch(page, -1) {
			if found := word.FindString(product.ReplaceAllString(match[1], "")); found != "" {
				t.Errorf("%s: the attribute %q must use {{t}}", name, match[1])
			}
		}
		visible := product.ReplaceAllString(tag.ReplaceAllString(page, "\x00"), "")
		if found := word.FindString(strings.ReplaceAll(visible, "\x00", " ")); found != "" {
			t.Errorf("%s: the word %q must be inside {{t}}", name, found)
		}
	}
}

func TestText_FollowsTheLanguage(t *testing.T) {
	t.Cleanup(func() { Use(English) })
	problem := NewError(WrongLogin)
	day := time.Date(2027, 2, 1, 9, 5, 0, 0, time.UTC)
	if WrongLogin.String() != "The user name or password is wrong" || English.Day(day) != "1 Feb 2027" {
		t.Errorf("English is not the default: %q, %q", WrongLogin, English.Day(day))
	}
	Use("de")
	if WrongLogin.String() != "Benutzername oder Passwort ist falsch" || Current().Moment(day) != "01.02.2027 09:05" {
		t.Errorf("the texts do not follow the language: %q, %q", WrongLogin, Current().Moment(day))
	}
	if problem.Error() != "The user name or password is wrong" || Say("de", problem) != "Benutzername oder Passwort ist falsch" {
		t.Error("an error must be English in the log and in the language of the person on the page")
	}
	if Text("GG_IT").String() != "GG_IT" {
		t.Error("a name that is no key must stay as it is")
	}
	if finance := Text("role.finance"); !finance.Matches("finanzen") || !finance.Matches("Finance") || finance.Matches("HR") {
		t.Error("a role must be found by its name in every language")
	}
}

func TestMessage_TranslatesItsValuesAndChoosesThePlural(t *testing.T) {
	for want, message := range map[string]Message{"3 days ago": DaysAgo.With(3), "2,000 days ago": DaysAgo.With(2000)} {
		if got := message.In(English); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	cause := NewError(WrongLogin)
	failed := Errorf(ConnectionFailed, cause)
	if !errors.Is(failed, cause) || !strings.Contains(Say("de", failed), Say("de", cause)) {
		t.Errorf("the cause is lost or not translated: %q", Say("de", failed))
	}
	if got := ConnectionFailed.With("<b>").In(English); !strings.Contains(got, "<b>") {
		t.Errorf("a value was changed: %q; escaping is the task of the page", got)
	}
}

func TestChoose_ProfileThenBrowserThenInstallation(t *testing.T) {
	t.Cleanup(func() { Use(English) })
	Use("de")
	for _, test := range []struct {
		profile Language
		browser string
		want    Language
	}{
		{"en", "de-CH", "en"},
		{"", "de-CH,en;q=0.5", "de"},
		{"", "en-GB,de;q=0.5", "en"},
		{"", "ja", "de"},
		{"", "", "de"},
		{"", "nonsense;;;", "de"},
		{"xx", "en", "en"}, // a language that was removed in the meantime
	} {
		if got := Choose(test.profile, test.browser); got != test.want {
			t.Errorf("Choose(%q, %q) = %q, want %q", test.profile, test.browser, got, test.want)
		}
	}
}

// restore puts the built-in languages back after a test that adds others.
func restore(t *testing.T) {
	t.Helper()
	before := installed.Load()
	t.Cleanup(func() { installed.Store(before) })
}

func capture(t *testing.T) *bytes.Buffer {
	t.Helper()
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	return &log
}

const french = `
[language]
code = "fr"
name = "Français"
direction = "ltr"
author = "Test"
[format]
date = "{day} {month_name} {year}"
time = "{hour2}h{minute}"
months = ["janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"]
[common]
save = "Enregistrer"
nonsense = "Nobody knows this key"
[ticket]
`

func TestLoad_AddsALanguageAndSurvivesFaultyFiles(t *testing.T) {
	restore(t)
	log := capture(t)
	folder := t.TempDir()
	for name, content := range map[string]string{"fr.toml": french, "broken.toml": "[language\ncode =", "it.toml": "[language]\ncode = \"it\"\n",
		"de.toml": strings.NewReplacer(`"fr"`, `"de"`, "Français", "Deutsch", "Enregistrer", "Sichern").Replace(french)} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	Load(folder)
	if got := Languages(); !slices.Equal(got, []Language{"en", "de", "fr"}) {
		t.Fatalf("languages = %v", got)
	}
	day := time.Date(2027, 2, 1, 9, 5, 0, 0, time.UTC)
	save := Text("common.save")
	if save.In("fr") != "Enregistrer" || Language("fr").Moment(day) != "1 février 2027 09h05" {
		t.Errorf("the new language does not work: %q, %q", save.In("fr"), Language("fr").Moment(day))
	}
	if save.In("de") != "Sichern" || WrongLogin.In("de") != "Benutzername oder Passwort ist falsch" {
		t.Error("a file in the folder must replace single texts and keep the others")
	}
	for range 3 {
		if WrongLogin.In("fr") != WrongLogin.In(English) {
			t.Error("a missing text must appear in English")
		}
	}
	if found := strings.Count(log.String(), "A text is not translated"); found != 1 {
		t.Errorf("the missing text was reported %d times", found)
	}
	for _, want := range []string{"broken.toml", "it.toml", "common.nonsense"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("the log does not mention %s", want)
		}
	}
}

func TestCheck_FindsMissingUnknownAndFaultyEntries(t *testing.T) {
	key := Text("")
	for candidate, message := range reference().texts { // any text with a plural
		if message.One != "" && (key == "" || candidate < key) {
			key = candidate
		}
	}
	table, name, _ := strings.Cut(string(key), ".")
	file := french + "[" + table + "]\n" + name + " = { one = \"hier\", other = \"il y a {{.wrong}} jours\" }\n"
	if table == "ticket" {
		file = strings.Replace(file, "[ticket]\n", "", 1)
	}
	summary, problems := Check([]byte(file))
	kinds := map[ProblemKind][]Text{}
	for _, problem := range problems {
		kinds[problem.Kind] = append(kinds[problem.Kind], problem.Key)
	}
	if !strings.Contains(summary, "Français (fr) by Test") || !slices.Contains(kinds[UnknownText], "common.nonsense") ||
		!slices.Contains(kinds[FaultyText], key) || !slices.Contains(kinds[MissingText], WrongLogin) {
		t.Errorf("summary %q, unknown %v, faulty %v, %d missing", summary, kinds[UnknownText], kinds[FaultyText], len(kinds[MissingText]))
	}
}

func TestNewFile_ContainsEveryKeyAndIsValid(t *testing.T) {
	for _, code := range []string{"fr", "ar", "pt-BR"} {
		content, err := NewFile(code)
		if err != nil {
			t.Fatal(err)
		}
		_, problems := Check([]byte(content))
		if len(problems) != len(reference().texts) {
			t.Errorf("%s: %d problems, want every one of the %d texts missing and nothing else", code, len(problems), len(reference().texts))
		}
		for _, problem := range problems {
			if problem.Kind != MissingText {
				t.Errorf("%s: %s", code, problem)
			}
		}
		if !strings.Contains(content, "# \"Save\"\nsave = \"\"\n") {
			t.Errorf("%s: the English text does not stand above its key", code)
		}
	}
	if _, err := NewFile("../x"); err == nil {
		t.Error("a code that is no language must be refused")
	}
}

// A key in the log must not be translated: a text without its values cannot be
// shown, and reporting that would report it again without end.
func TestReports_NameTheKeyItself(t *testing.T) {
	log := capture(t)
	if got := DaysAgo.String(); got != string(DaysAgo) {
		t.Errorf("a text without its values is shown as %q", got)
	}
	if !strings.Contains(log.String(), string(DaysAgo)) {
		t.Errorf("the log does not name the key: %s", log)
	}
	if got := (Problem{MissingText, DaysAgo, ""}).String(); got != "missing: "+string(DaysAgo) {
		t.Errorf("the problem reads %q", got)
	}
}
