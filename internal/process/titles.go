package process

import "github.com/ItzEmoji/onboarding-surwerk/internal/texts"

// The model is German and stays the source of truth: Name and Lane are its
// original labels. What the interface shows comes from the language files, from
// the tables [step] and [lane]. A test compares the German file with the model.

var lanes = map[string]texts.Text{
	LaneHR: "lane.hr", LanePlatform: "lane.platform", LaneDepartment: "lane.department", LaneDevelopment: "lane.development",
	LaneIT: "lane.it", LaneFacility: "lane.facility", LaneFinance: "lane.finance",
}

// Title returns the name of the element for people.
func (e Element) Title() texts.Text { return texts.Text("step." + e.ID) }

// Team returns the name of the lane for people.
func (e Element) Team() texts.Text { return lanes[e.Lane] }

// Answer returns the text of a flow that leaves a decision.
func (f Flow) Answer() texts.Text {
	switch f.Label {
	case Yes:
		return "answer.yes"
	case No:
		return "answer.no"
	}
	return texts.Text(f.Label)
}
