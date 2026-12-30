package texts

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

var (
	placeholder = regexp.MustCompile(`%(\[\d\])?[a-z]|\{[a-z]+\}`)
	pageText    = regexp.MustCompile(`[{(]t ("(?:[^"\\]|\\.)*")`)
	// What people read outside of {{t}}: between two tags and in some attributes.
	action    = regexp.MustCompile(`\{\{.*?\}\}`)
	code      = regexp.MustCompile(`(?s)<(code|pre|kbd)\b.*?</(code|pre|kbd)>`)
	attribute = regexp.MustCompile(`\b(?:aria-label|placeholder|title|alt)="([^"]*)"`)
	tag       = regexp.MustCompile(`<[^>]*>`)
	word      = regexp.MustCompile(`[A-Za-z]{2,}`)
	names     = regexp.MustCompile(`Surrwerk Tickets|BPMN|OpenAPI|Gravatar|objectGUID|EIN-2027-0001`)
)

// used collects every text of the program with the place where it stands.
func used(t *testing.T) map[Text]string {
	t.Helper()
	found := map[Text]string{}
	for _, name := range []string{"texts.go", "../model/labels.go", "../process/progress.go"} {
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		collect := func(expression ast.Expr) {
			if literal, ok := expression.(*ast.BasicLit); ok && literal.Kind == token.STRING {
				value, _ := strconv.Unquote(literal.Value)
				found[Text(value)] = name
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ValueSpec: // a constant of texts.go
				if name != "texts.go" {
					return true
				}
				for _, value := range n.Values {
					collect(value)
				}
			case *ast.KeyValueExpr: // a label
				collect(n.Value)
			case *ast.CompositeLit: // the title of a section
				if _, nested := last(n.Elts).(*ast.CompositeLit); nested && len(n.Elts) == 3 {
					collect(n.Elts[0])
				}
			}
			return true
		})
	}
	for name, page := range templates(t) {
		for _, match := range pageText.FindAllStringSubmatch(page, -1) {
			value, err := strconv.Unquote(match[1])
			if err != nil {
				t.Fatalf("%s: %s: %v", name, match[1], err)
			}
			found[Text(value)] = name
		}
	}
	if len(found) < 700 {
		t.Fatalf("only %d texts found", len(found))
	}
	return found
}

func last(list []ast.Expr) ast.Expr {
	if len(list) == 0 {
		return nil
	}
	return list[len(list)-1]
}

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

func TestGerman_TranslatesEveryText(t *testing.T) {
	found := used(t)
	for text, place := range found {
		translated, ok := german[text]
		if !ok {
			t.Errorf("%s: no German text for %q", place, text)
			continue
		}
		wanted, got := placeholder.FindAllString(string(text), -1), placeholder.FindAllString(translated, -1)
		slices.Sort(wanted)
		slices.Sort(got)
		if !slices.Equal(wanted, got) {
			t.Errorf("%q has the placeholders %v, its German text has %v", text, wanted, got)
		}
		if strings.ContainsAny(translated, "ß“”„") {
			t.Errorf("%q does not follow the Swiss spelling", translated)
		}
		// The history hides lines with this word from other teams.
		if strings.Contains(string(text), "IBAN") && !strings.Contains(translated, "IBAN") {
			t.Errorf("%q has lost the word IBAN", translated)
		}
	}
	for text := range german {
		if _, ok := found[text]; !ok && !strings.Contains(string(text), "Surrwerk AG") { // these come from package about
			t.Errorf("german.go translates %q, which nobody uses", text)
		}
	}
}

func TestTemplates_ContainNoUntranslatedText(t *testing.T) {
	for name, page := range templates(t) {
		page = code.ReplaceAllString(action.ReplaceAllString(page, "\x00"), "")
		for _, match := range attribute.FindAllStringSubmatch(page, -1) {
			if found := word.FindString(names.ReplaceAllString(match[1], "")); found != "" {
				t.Errorf("%s: the attribute %q must use {{t}}", name, match[1])
			}
		}
		visible := names.ReplaceAllString(tag.ReplaceAllString(page, "\x00"), "")
		if found := word.FindString(strings.ReplaceAll(visible, "\x00", " ")); found != "" {
			t.Errorf("%s: the word %q must be inside {{t}}", name, found)
		}
	}
}

func TestText_FollowsTheLanguage(t *testing.T) {
	t.Cleanup(func() { Use(English) })
	// An error that exists from the start must not keep its first language.
	problem := NewError(WrongLogin)
	day := time.Date(2027, 2, 1, 9, 5, 0, 0, time.UTC)
	if problem.Error() != string(WrongLogin) || Day(day) != "1 Feb 2027" || Inline("Department") != "department" {
		t.Error("English is not the default")
	}
	Use(German)
	if problem.Error() != "Benutzername oder Passwort ist falsch" || Moment(day) != "01.02.2027 09:05" || Inline("Abteilung") != "Abteilung" {
		t.Error("the texts do not follow the language")
	}
	if T("Completed by %s on %s.", "Reto Frei", "heute") != "Erledigt von Reto Frei am heute." || Text("GG_IT").String() != "GG_IT" {
		t.Error("a text of a page or a name is wrong")
	}
	if !Text("Finance").Matches("finanzen") || !Text("Finance").Matches("Finance") || Text("Finance").Matches("HR") {
		t.Error("a role must be found by its name in both languages")
	}
}
