package web

import (
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

func testGraph(caseType model.CaseType, tokens ...model.Token) graph {
	view := tickets.CaseView{Steps: process.Progress(process.For(caseType), tokens)}
	view.Type = caseType
	return newGraph(view, texts.English)
}

func (g graph) class(t *testing.T, from, to string) string {
	t.Helper()
	for _, l := range g.Links {
		if l.from == from && l.to == to {
			return l.Class
		}
	}
	t.Fatalf("there is no link from %s to %s", from, to)
	return ""
}

func TestGraph_PlacesEveryStepOnce(t *testing.T) {
	for _, caseType := range []model.CaseType{model.Onboarding, model.Offboarding} {
		taken, linked := map[place]string{}, map[string]bool{}
		g := testGraph(caseType)
		for _, l := range g.Links {
			linked[l.from], linked[l.to] = true, true
		}
		for _, n := range g.Nodes {
			at, ok := graphPlaces[n.ID]
			if !ok {
				t.Errorf("%s has no place in the graph", n.ID)
			}
			if other := taken[at]; other != "" {
				t.Errorf("%s and %s have the same place", n.ID, other)
			}
			taken[at] = n.ID
			if !linked[n.ID] {
				t.Errorf("%s has no line", n.ID)
			}
		}
	}
}

func TestGraph_OnlyWaysToOpenStepsAreLive(t *testing.T) {
	g := testGraph(model.Onboarding, model.Token{Element: "T_Rolle"}, model.Token{Element: "T_Einf", Active: true})
	for _, l := range g.Links {
		if want := l.from == "T_Rolle" && l.to == "T_Einf"; l.Live != want {
			t.Errorf("the line from %s to %s: live is %v", l.from, l.to, l.Live)
		}
	}
}

func TestGraph_ShowsTheWayTaken(t *testing.T) {
	done := func(ids ...string) (tokens []model.Token) {
		for _, id := range ids {
			tokens = append(tokens, model.Token{Element: id})
		}
		return tokens
	}
	active := model.Token{Element: "T_AD", Active: true}

	other := testGraph(model.Onboarding, append(done("T_Rolle", "T_Einf"), active)...)
	if got := other.class(t, "T_Einf", "T_AD"); got != "done" {
		t.Errorf("without high voltage the direct line is %s", got)
	}
	if got := other.class(t, "T_Einf", "T_NDA"); got != "skipped" {
		t.Errorf("without high voltage the line to the agreement is %s", got)
	}
	development := testGraph(model.Onboarding, append(done("T_Rolle", "T_Einf", "T_NDA", "T_HV"), active)...)
	if got := development.class(t, "T_Einf", "T_AD"); got != "skipped" {
		t.Errorf("in development the direct line is %s", got)
	}
	if got := development.class(t, "T_HV", "T_AD"); got != "done" {
		t.Errorf("in development the line from the training is %s", got)
	}
	if got := development.class(t, "T_AD", "T_Rechte"); got != "planned" {
		t.Errorf("the line after the open step is %s", got)
	}
}

func TestSettle_CancelledCaseShowsNothingAsDoneThatNobodyDid(t *testing.T) {
	view := tickets.CaseView{Steps: process.Progress(process.For(model.Onboarding),
		[]model.Token{{Element: "T_KST"}, {Element: "T_Rolle"}, {Element: "B_Frist"}})}
	view.Type = model.Onboarding
	view.Tickets = make([]tickets.TicketRow, 2)
	view.Tickets[0].Element, view.Tickets[0].Status = "T_KST", model.TicketDone
	view.Tickets[1].Element, view.Tickets[1].Status = "T_Rolle", model.TicketCancelled

	states := func() map[string]process.State {
		all := map[string]process.State{}
		for _, step := range settle(view) {
			all[step.ID] = step.State
		}
		return all
	}
	view.Status = model.CaseRunning
	if got := states(); got["T_Rolle"] != process.StateDone {
		t.Errorf("a running case must stay as it is, got %q", got["T_Rolle"])
	}
	view.Status = model.CaseCancelled
	got := states()
	for id, want := range map[string]process.State{"T_KST": process.StateDone, "T_Rolle": process.StateCancelled,
		"B_Frist": process.StateCancelled, "T_Einf": process.StateSkipped} {
		if got[id] != want {
			t.Errorf("%s: got %q, want %q", id, got[id], want)
		}
	}
}
