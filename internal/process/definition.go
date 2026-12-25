// Package process contains the two processes of Surrwerk AG as data and a small
// engine that moves tokens along their flows. It implements only the element
// types that the BPMN model uses.
package process

import (
	"slices"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

// Kind is the type of an element. The values are the BPMN tag names.
type Kind string

// The element types of the model.
const (
	StartEvent    Kind = "startEvent"
	EndEvent      Kind = "endEvent"
	CatchEvent    Kind = "intermediateCatchEvent"
	BoundaryEvent Kind = "boundaryEvent"
	UserTask      Kind = "userTask"
	ManualTask    Kind = "manualTask"
	ServiceTask   Kind = "serviceTask"
	SendTask      Kind = "sendTask"
	Exclusive     Kind = "exclusiveGateway"
	Parallel      Kind = "parallelGateway"
)

// Trigger is what an event waits for.
type Trigger string

// The triggers of the model.
const (
	Timer   Trigger = "timer"
	Message Trigger = "message"
)

// The lanes of the model.
const (
	LaneHR          = "HR"
	LanePlatform    = "Onboarding-Plattform (automatisiert)"
	LaneDepartment  = "Fachabteilung (Vorgesetzte)"
	LaneDevelopment = "Entwicklung"
	LaneIT          = "IT"
	LaneFacility    = "Hausdienst"
	LaneFinance     = "Finanzen"
)

// Element is one node of the model.
type Element struct {
	ID, Name   string
	Kind       Kind
	Lane       string
	Trigger    Trigger // events only
	AttachedTo string  // boundary events only
}

// IsTask reports whether the element is work, done by people or by the system.
func (e Element) IsTask() bool {
	return e.IsHuman() || e.Kind == ServiceTask || e.Kind == SendTask
}

// IsHuman reports whether the element creates a ticket.
func (e Element) IsHuman() bool { return e.Kind == UserTask || e.Kind == ManualTask }

// Flow is a sequence flow. Only flows that leave a decision have a label.
type Flow struct{ From, To, Label string }

// The labels of the decisions in the model.
const (
	Yes = "Ja"
	No  = "Nein"
)

// Definition is one complete process.
type Definition struct {
	Type     model.CaseType
	Elements []Element
	Flows    []Flow
}

// For returns the definition of the case type.
func For(caseType model.CaseType) *Definition {
	if caseType == model.Offboarding {
		return &offboarding
	}
	return &onboarding
}

// Element returns the element with the ID.
func (d *Definition) Element(id string) (Element, bool) {
	index := slices.IndexFunc(d.Elements, func(e Element) bool { return e.ID == id })
	if index < 0 {
		return Element{}, false
	}
	return d.Elements[index], true
}

func (d *Definition) start() Element {
	index := slices.IndexFunc(d.Elements, func(e Element) bool { return e.Kind == StartEvent })
	return d.Elements[index]
}

func (d *Definition) outgoing(id string) []Flow {
	return slices.DeleteFunc(slices.Clone(d.Flows), func(f Flow) bool { return f.From != id })
}

func (d *Definition) incoming(id string) []Flow {
	return slices.DeleteFunc(slices.Clone(d.Flows), func(f Flow) bool { return f.To != id })
}

func (d *Definition) attached(taskID string) []Element {
	return slices.DeleteFunc(slices.Clone(d.Elements), func(e Element) bool { return e.Kind != BoundaryEvent || e.AttachedTo != taskID })
}
