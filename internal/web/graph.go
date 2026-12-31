package web

import (
	"fmt"
	"slices"

	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// The sizes of the workflow graph in pixels.
const (
	nodeWidth, nodeHeight = 208, 84
	gapX, gapY            = 48, 36
	graphMargin           = 24
)

type place struct{ column, row int }

// graphPlaces is where each step stands in the graph. Every step needs its own
// place; a test compares the list with the processes.
var graphPlaces = map[string]place{
	"S_Start": {0, 3}, "T_Stamm": {1, 3}, "T_Nr": {2, 3}, "T_Dossier": {3, 3},
	"B_Frist": {5, 0}, "T_Mahnen": {6, 0}, "E_Gemahnt": {7, 0},
	"T_NDA": {6, 1}, "T_HV": {7, 1},
	"T_Rolle": {4, 2}, "T_Einf": {5, 2}, "T_AD": {8, 2}, "T_Rechte": {9, 2},
	"I_Fenster": {8, 3}, "T_Badge": {9, 3}, "T_Kaffee": {10, 3},
	"T_KST": {4, 4}, "T_IBAN": {5, 4}, "I_IBAN": {6, 4}, "T_Test": {7, 4}, "T_Konten": {8, 4},
	"T_Lager": {4, 5}, "T_Aufsetzen": {8, 5}, "T_Budget": {5, 6}, "T_Bestellen": {6, 6}, "I_Lieferung": {7, 6},
	"T_Personal": {11, 3}, "T_Status": {12, 3}, "I_Tag1": {13, 3}, "T_Begr": {14, 3}, "E_Ende": {15, 3},

	"S2_Start": {0, 1}, "T2_Datum": {1, 1}, "T2_Verteilen": {2, 1},
	"T2_Fin": {3, 0}, "T2_Ablauf": {3, 1}, "I2_HD": {4, 1}, "T2_Einzug": {5, 1},
	"I2_IT": {3, 2}, "T2_Sperren": {4, 2}, "T2_Geraete": {5, 2},
	"T2_Audit": {6, 1}, "E2_Ende": {7, 1},
}

// link connects two steps. Gateways are not drawn, the links pass through them.
type link struct {
	from, to string
	choice   bool       // the link leaves a decision
	Label    texts.Text // the answer to the decision, if it is the only one
	Class    string
	Live     bool   // the way to a step that is open now
	Path     string // SVG path data
	TextX    int
	TextY    int
}

// To and Column tell the animation where the line arrives and when.
func (l link) To() string  { return l.to }
func (l link) Column() int { return graphPlaces[l.to].column }

func (l link) back() bool { return graphPlaces[l.to].column <= graphPlaces[l.from].column }

type node struct {
	process.Step
	X, Y  int
	Class string // done, open, failed, planned or skipped
	Icon  string
	Note  string
	Link  string // the ticket, if this person may open it
}

// Column is the position from left to right, for the animation.
func (n node) Column() int { return graphPlaces[n.ID].column }

// graph is the workflow as boxes and lines.
type graph struct {
	Width, Height         int
	NodeWidth, NodeHeight int
	Nodes                 []node
	Links                 []link
}

// links returns the connections between the steps of a process.
func links(definition *process.Definition) (found []link) {
	var follow func(from, at string, choice bool, label texts.Text, seen []string)
	follow = func(from, at string, choice bool, label texts.Text, seen []string) {
		for _, flow := range definition.Flows {
			if flow.From != at || slices.Contains(seen, flow.To) {
				continue
			}
			next, _ := definition.Element(flow.To)
			answer := label
			if flow.Label != "" {
				answer = flow.Answer()
			}
			choice := choice || flow.Label != ""
			if next.Kind == process.Exclusive || next.Kind == process.Parallel {
				follow(from, next.ID, choice, answer, append(slices.Clone(seen), next.ID))
				continue
			}
			found = append(found, link{from: from, to: next.ID, choice: choice, Label: answer})
		}
	}
	for _, element := range definition.Elements {
		if element.Kind == process.Exclusive || element.Kind == process.Parallel {
			continue
		}
		if element.AttachedTo != "" {
			found = append(found, link{from: element.AttachedTo, to: element.ID})
		}
		follow(element.ID, element.ID, false, "", nil)
	}
	return found
}

func reached(step process.Step) bool {
	return step.State == process.StateDone || step.State == process.StateActive
}

func newGraph(view tickets.CaseView, l texts.Language) graph {
	g := graph{NodeWidth: nodeWidth, NodeHeight: nodeHeight}
	byID := map[string]process.Step{}
	for _, step := range view.Steps {
		byID[step.ID] = step
		at := graphPlaces[step.ID]
		n := describeNode(step, view, l)
		n.X = graphMargin + at.column*(nodeWidth+gapX)
		n.Y = graphMargin + at.row*(nodeHeight+gapY)
		g.Nodes = append(g.Nodes, n)
		g.Width = max(g.Width, n.X+nodeWidth+graphMargin)
		g.Height = max(g.Height, n.Y+nodeHeight+graphMargin)
	}
	all := links(process.For(view.Type))
	labelled := map[string]bool{}
	for _, l := range all {
		if labelled[l.from+string(l.Label)] {
			l.Label = "" // one answer can lead to several parallel steps
		} else {
			labelled[l.from+string(l.Label)] = true
		}
		l.Class = linkClass(l, all, byID)
		l.Live = l.Class == "done" && byID[l.to].State == process.StateActive
		l.draw()
		g.Links = append(g.Links, l)
	}
	// Lines that were taken lie on top of the others.
	slices.SortStableFunc(g.Links, func(a, b link) int {
		switch {
		case a.Class == b.Class:
			return 0
		case a.Class == "done":
			return 1
		case b.Class == "done":
			return -1
		}
		return 0
	})
	return g
}

// linkClass says whether the case went this way. A decision can lead past some
// steps to a later one; that way was taken only if the steps between were not.
func linkClass(l link, all []link, steps map[string]process.Step) string {
	from, to := steps[l.from], steps[l.to]
	if from.State == process.StateSkipped || to.State == process.StateSkipped {
		return "skipped"
	}
	// A reminder starts while the step it belongs to is still open.
	left := from.State == process.StateDone || to.AttachedTo == from.ID
	if !left || !reached(to) || l.back() {
		return "planned"
	}
	if l.choice {
		for _, other := range all {
			if other.from == l.from && !other.back() && reached(steps[other.to]) &&
				graphPlaces[other.to].column < graphPlaces[l.to].column {
				return "skipped"
			}
		}
	}
	return "done"
}

// draw sets the line: straight in its own row, with a curve in the last gap.
func (l *link) draw() {
	center := func(id string) (x, y int) {
		at := graphPlaces[id]
		return graphMargin + at.column*(nodeWidth+gapX) + nodeWidth/2, graphMargin + at.row*(nodeHeight+gapY) + nodeHeight/2
	}
	x1, y1 := center(l.from)
	x2, y2 := center(l.to)
	if l.back() {
		y1, y2 = y1+nodeHeight/2, y2+nodeHeight/2
		l.Path = fmt.Sprintf("M%d %dC%d %d %d %d %d %d", x1, y1, x1, y1+gapY, x2, y2+gapY, x2, y2)
		l.TextX, l.TextY = (x1+x2)/2, y1+gapY/2
		return
	}
	x1, x2 = x1+nodeWidth/2, x2-nodeWidth/2
	bend := x2 - gapX
	l.Path = fmt.Sprintf("M%d %dH%dC%d %d %d %d %d %d", x1, y1, bend, x2-gapX/2, y1, x2-gapX/2, y2, x2, y2)
	l.TextX, l.TextY = x2-gapX/2, (y1+y2)/2
}

// settle corrects the steps of a cancelled case. The process only knows that
// they are over, but what was still open is not done.
func settle(view tickets.CaseView) []process.Step {
	if view.Status != model.CaseCancelled {
		return view.Steps
	}
	open, states := map[string]bool{}, map[string]process.Step{}
	for _, ticket := range view.Tickets { // the last ticket counts
		open[ticket.Element] = ticket.Status == model.TicketCancelled
	}
	for _, step := range view.Steps {
		states[step.ID] = step
		if step.Trigger == process.Timer {
			open[step.ID] = true // unless the process went on from here
		}
	}
	for _, l := range links(process.For(view.Type)) {
		if states[l.from].Trigger == process.Timer && reached(states[l.to]) {
			open[l.from] = false
		}
	}
	steps := slices.Clone(view.Steps)
	for i, step := range steps {
		if step.State == process.StateDone && open[step.ID] {
			steps[i].State = process.StateCancelled
		}
	}
	return steps
}

func describeNode(step process.Step, view tickets.CaseView, l texts.Language) node {
	n := node{Step: step}
	automatic := step.Kind == process.ServiceTask || step.Kind == process.SendTask
	switch step.State {
	case process.StateDone:
		n.Class, n.Icon, n.Note = "done", "done", step.State.Label().In(l)
		if automatic {
			n.Note = texts.DoneAutomatically.In(l)
		}
	case process.StateActive:
		n.Class, n.Icon, n.Note = "open", "open", model.TicketOpen.Label().In(l)+", "+step.Team().In(l)
		if automatic {
			n.Note = texts.RunningAutomatically.In(l)
		}
	case process.StateSkipped, process.StateCancelled:
		n.Class, n.Icon, n.Note = "skipped", "skip", step.State.Label().In(l)
	default:
		n.Class, n.Icon, n.Note = "planned", "planned", step.State.Label().In(l)
		if automatic {
			n.Note = texts.PlannedAutomatic.In(l)
		}
	}
	for _, timer := range view.Timers {
		if timer.Element == step.ID {
			n.Icon, n.Note = "clock", texts.WaitingUntil.With(l.Day(timer.DueAt.In(calendar.Zone))).In(l)
		}
	}
	for _, ticket := range view.Tickets { // the last ticket counts, a loop can create several
		if ticket.Element != step.ID {
			continue
		}
		n.Link = "/tickets/" + ticket.Number
		if step.State != process.StateActive {
			continue
		}
		who := ticket.Assignee
		if who == "" {
			who = texts.TeamOf.With(ticket.Role.Label()).In(l)
		}
		n.Note = ticket.Status.Label().In(l) + ", " + who
		if ticket.Status == model.TicketFailed {
			n.Class, n.Icon = "failed", "alert"
		}
	}
	return n
}
