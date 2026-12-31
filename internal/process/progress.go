package process

import (
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// State says how far a step of a case is.
type State string

// The states of a step. StateCancelled marks a step that was open when its case
// was cancelled.
const (
	StateDone      State = "done"
	StateActive    State = "active"
	StatePlanned   State = "planned"
	StateSkipped   State = "skipped"
	StateCancelled State = "cancelled"
)

// Label returns the state for people.
func (s State) Label() texts.Text { return texts.Text("step_status." + string(s)) }

// Step is a task or event of a process with its current state.
type Step struct {
	Element
	State State
}

// Progress returns every step of the process in model order. The tokens of the
// case say which steps were visited; the flows say which can still come.
func Progress(definition *Definition, tokens []model.Token) []Step {
	visited, active, ahead := map[string]bool{}, map[string]bool{}, map[string]bool{}
	var look func(id string)
	look = func(id string) {
		for _, flow := range definition.outgoing(id) {
			if !ahead[flow.To] {
				ahead[flow.To] = true
				look(flow.To)
			}
		}
	}
	for _, token := range tokens {
		visited[token.Element] = true
		if token.Active {
			active[token.Element] = true
			look(token.Element)
			for _, event := range definition.attached(token.Element) {
				ahead[event.ID] = true
				look(event.ID)
			}
		}
	}
	var steps []Step
	for _, element := range definition.Elements {
		if element.Kind == Exclusive || element.Kind == Parallel {
			continue
		}
		step := Step{element, StateSkipped}
		switch {
		case active[element.ID]:
			step.State = StateActive
		case visited[element.ID]:
			step.State = StateDone
		case ahead[element.ID]:
			step.State = StatePlanned
		}
		steps = append(steps, step)
	}
	return steps
}

// Section is a part of a process on the case page. Parallel sections run side
// by side, as they do in the model.
type Section struct {
	Title    texts.Text
	Parallel bool
	Steps    []Step
}

type sectionPlan struct {
	title    texts.Text
	parallel bool
	elements []string
}

var onboardingSections = []sectionPlan{
	{"section.start", false, []string{"S_Start", "T_Stamm", "T_Nr", "T_Dossier"}},
	{"section.role_and_access", true, []string{"T_Rolle", "B_Frist", "T_Mahnen", "E_Gemahnt", "T_Einf", "T_NDA", "T_HV",
		"T_AD", "T_Rechte", "I_Fenster", "T_Badge", "T_Kaffee"}},
	{"section.finance_and_salary_account", true, []string{"T_KST", "T_IBAN", "I_IBAN", "T_Test", "T_Konten"}},
	{"section.devices", true, []string{"T_Lager", "T_Budget", "T_Bestellen", "I_Lieferung", "T_Aufsetzen"}},
	{"section.completion", false, []string{"T_Personal", "T_Status", "I_Tag1", "T_Begr", "E_Ende"}},
}

var offboardingSections = []sectionPlan{
	{"section.start", false, []string{"S2_Start", "T2_Datum", "T2_Verteilen"}},
	{"section.finance", true, []string{"T2_Fin"}},
	{"section.badge_and_workplace", true, []string{"T2_Ablauf", "I2_HD", "T2_Einzug"}},
	{"section.account_and_devices", true, []string{"I2_IT", "T2_Sperren", "T2_Geraete"}},
	{"section.completion", false, []string{"T2_Audit", "E2_Ende"}},
}

// Sections groups the steps of a case for display.
func Sections(caseType model.CaseType, steps []Step) []Section {
	plans := onboardingSections
	if caseType == model.Offboarding {
		plans = offboardingSections
	}
	byID := map[string]Step{}
	for _, step := range steps {
		byID[step.ID] = step
	}
	var sections []Section
	for _, plan := range plans {
		section := Section{Title: plan.title, Parallel: plan.parallel}
		for _, id := range plan.elements {
			section.Steps = append(section.Steps, byID[id])
		}
		sections = append(sections, section)
	}
	return sections
}
