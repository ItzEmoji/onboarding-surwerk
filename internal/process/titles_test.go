package process

import (
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

func TestTitles_EverythingThatIsShownHasAnEnglishText(t *testing.T) {
	known := map[string]bool{}
	for _, caseType := range []model.CaseType{model.Onboarding, model.Offboarding} {
		definition := For(caseType)
		for _, element := range definition.Elements {
			known[element.ID] = true
			if element.Name != "" && titles[element.ID] == "" {
				t.Errorf("%s (%s) has no English title", element.ID, element.Name)
			}
			if laneTitles[element.Lane] == "" {
				t.Errorf("the lane %s has no English name", element.Lane)
			}
		}
		for _, flow := range definition.Flows {
			if flow.Label != "" && flow.Answer() == flow.Label {
				t.Errorf("the answer %s has no English text", flow.Label)
			}
		}
	}
	for id := range titles {
		if !known[id] {
			t.Errorf("there is a title for %s, but no element", id)
		}
	}
}
