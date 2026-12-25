package process

import "github.com/ItzEmoji/onboarding-surwerk/internal/model"

// State says how far a step of a case is.
type State string

// The states of a step, as shown on the case page.
const (
	StateDone    State = "Erledigt"
	StateActive  State = "Läuft"
	StatePlanned State = "Geplant"
	StateSkipped State = "Nicht nötig"
)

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
