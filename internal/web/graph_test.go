package web

import (
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

func testGraph(caseType model.CaseType, tokens ...model.Token) graph {
	view := tickets.CaseView{Steps: process.Progress(process.For(caseType), tokens)}
	view.Type = caseType
	return newGraph(view)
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
