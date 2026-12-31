package process

import (
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

func TestTitles_EverythingThatIsShownHasAText(t *testing.T) {
	for _, caseType := range []model.CaseType{model.Onboarding, model.Offboarding} {
		definition := For(caseType)
		for _, element := range definition.Elements {
			if element.Name == "" {
				continue
			}
			title := element.Title()
			if !title.Exists() || !element.Team().Exists() {
				t.Errorf("%s (%s) has no title or no team", element.ID, element.Name)
			}
			// German people see the label of the model, apart from its line breaks.
			if german := title.In("de"); german != strings.Join(strings.Fields(element.Name), " ") && german != element.Name {
				t.Errorf("%s is called %q in de.toml and %q in the model", element.ID, german, element.Name)
			}
		}
		for _, flow := range definition.Flows {
			if flow.Label != "" && (!flow.Answer().Exists() || flow.Answer().In("de") != flow.Label) {
				t.Errorf("the answer %s has no text", flow.Label)
			}
		}
		for _, section := range Sections(caseType, Progress(definition, nil)) {
			if !section.Title.Exists() {
				t.Errorf("the section %s has no title", section.Title)
			}
		}
	}
	for _, state := range []State{StateDone, StateActive, StateSkipped, StatePlanned, StateCancelled} {
		if !state.Label().Exists() || state.Label().In(texts.English) == "" {
			t.Errorf("the state %s has no label", state)
		}
	}
}
