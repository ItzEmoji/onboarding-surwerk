package process

import (
	"os"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// The document maps every BPMN ID to its German label and its English title.
func TestDocument_ListsEveryElementWithBothNames(t *testing.T) {
	content, err := os.ReadFile("../../docs/process.md")
	if err != nil {
		t.Fatal(err)
	}
	orDash := func(text string) string {
		if text == "" {
			return "–"
		}
		return text
	}
	for _, caseType := range []model.CaseType{model.Onboarding, model.Offboarding} {
		for _, element := range For(caseType).Elements {
			title := element.Title().In(texts.English)
			if element.Name == "" {
				title = "" // gateways without a label are not shown to people
			}
			row := "| `" + element.ID + "` | " + orDash(element.Name) + " | " + orDash(title) + " |"
			if !strings.Contains(string(content), row) {
				t.Errorf("docs/process.md has no row that starts with %s", row)
			}
		}
	}
}
