package calendar

import (
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

func swiss(t *testing.T, text string) time.Time {
	t.Helper()
	at, err := time.ParseInLocation("2006-01-02 15:04", text, Zone)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func TestAddWorkdays(t *testing.T) {
	calendar := Calendar{map[model.Date]bool{"2027-01-01": true}}
	cases := map[string]struct {
		from  model.Date
		count int
		want  model.Date
	}{
		"ten days back":                  {"2027-02-01", -10, "2027-01-18"},
		"over a weekend":                 {"2027-01-08", 1, "2027-01-11"},
		"back over holiday and weekend":  {"2027-01-04", -1, "2026-12-31"},
		"zero keeps the day":             {"2027-01-09", 0, "2027-01-09"},
		"from a Saturday to next Monday": {"2027-01-09", 1, "2027-01-11"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			if got := calendar.AddWorkdays(test.from, test.count); got != test.want {
				t.Errorf("got %s, want %s", got, test.want)
			}
		})
	}
}

func TestNextWindow_I_Fenster(t *testing.T) {
	calendar := Calendar{map[model.Date]bool{"2027-03-26": true, "2027-03-29": true}} // Easter
	cases := map[string]struct{ now, want string }{
		"before the window":                 {"2027-01-12 06:59", "2027-01-12 07:00"},
		"at the first minute":               {"2027-01-12 07:00", "2027-01-12 07:00"},
		"inside the window":                 {"2027-01-12 08:15", "2027-01-12 08:15"},
		"at the end":                        {"2027-01-12 09:30", "2027-01-13 07:00"},
		"Friday afternoon":                  {"2027-01-15 14:00", "2027-01-18 07:00"},
		"Sunday inside the hours":           {"2027-01-17 08:00", "2027-01-18 07:00"},
		"Easter and start of daylight time": {"2027-03-25 10:00", "2027-03-30 07:00"},
		"end of daylight time":              {"2027-10-29 10:00", "2027-11-01 07:00"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			got := calendar.NextWindow(swiss(t, test.now).UTC(), Clock{7, 0}, Clock{9, 30})
			if want := swiss(t, test.want); !got.Equal(want) {
				t.Errorf("got %s, want %s", got.In(Zone), want)
			}
		})
	}
}

func TestToday_UsesSwissTime(t *testing.T) {
	if got := Today(time.Date(2027, 1, 31, 23, 30, 0, 0, time.UTC)); got != "2027-02-01" {
		t.Errorf("got %s, want 2027-02-01, because it is already past midnight in Zurich", got)
	}
}
