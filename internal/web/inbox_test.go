package web

import (
	"slices"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

func TestRelativeDay(t *testing.T) {
	now := time.Date(2027, 3, 27, 23, 30, 0, 0, calendar.Zone) // the clocks change in this night
	for want, due := range map[string]time.Time{
		"No due date": {},
		"3 days ago":  now.AddDate(0, 0, -3),
		"yesterday":   time.Date(2027, 3, 26, 0, 0, 0, 0, calendar.Zone),
		"today":       time.Date(2027, 3, 27, 0, 0, 0, 0, calendar.Zone),
		"tomorrow":    time.Date(2027, 3, 28, 0, 0, 0, 0, calendar.Zone),
		"in 10 days":  time.Date(2027, 4, 6, 0, 0, 0, 0, calendar.Zone),
	} {
		if got := relativeDay(due, now, texts.English); got != want {
			t.Errorf("relativeDay(%v) = %q, want %q", due, got, want)
		}
	}
}

func TestStageOf(t *testing.T) {
	got := stageOf(tickets.TicketRow{Ticket: model.Ticket{Element: "T_KST"}, CaseNumber: "EIN-2027-0001"})
	if want := (stage{"section.finance_and_salary_account", 1, 5}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if want := []string{"here", "after", "after", "after", "after"}; !slices.Equal(got.Steps(), want) {
		t.Errorf("got %v, want %v", got.Steps(), want)
	}
	got = stageOf(tickets.TicketRow{Ticket: model.Ticket{Element: "T2_Einzug"}, CaseNumber: "AUS-2027-0001"})
	if want := (stage{"section.badge_and_workplace", 3, 3}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
