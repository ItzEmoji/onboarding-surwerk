// Package calendar calculates working days and business times in Swiss time.
package calendar

import (
	"time"
	_ "time/tzdata" // Windows Server has no time zone database that Go can read

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

// Zone is the time zone of all business times.
var Zone = func() *time.Location {
	zone, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		panic(err) // cannot happen, the database is embedded
	}
	return zone
}()

// Clock is a time of day.
type Clock struct{ Hour, Minute int }

// ParseClock reads a time of day such as 07:00.
func ParseClock(text string) (Clock, error) {
	t, err := time.Parse("15:04", text)
	return Clock{t.Hour(), t.Minute()}, err
}

// On returns this time of day on the date in Swiss time.
func (c Clock) On(day model.Date) time.Time { return day.At(c.Hour, c.Minute, Zone) }

// Calendar knows the holidays. Working days are Monday to Friday without them.
type Calendar struct{ Holidays map[model.Date]bool }

// Today returns the Swiss date at the given moment.
func Today(now time.Time) model.Date { return model.DateOf(now.In(Zone)) }

// IsWorkday reports whether people work on the day.
func (c Calendar) IsWorkday(day model.Date) bool {
	weekday := day.At(12, 0, time.UTC).Weekday()
	return weekday != time.Saturday && weekday != time.Sunday && !c.Holidays[day]
}

// AddWorkdays moves the date by a number of working days, back if it is
// negative. Zero returns the date itself, even if nobody works on it.
func (c Calendar) AddWorkdays(day model.Date, count int) model.Date {
	step := 1
	if count < 0 {
		step, count = -1, -count
	}
	// Noon in UTC is safe from daylight-saving changes.
	current := day.At(12, 0, time.UTC)
	for count > 0 {
		current = current.AddDate(0, 0, step)
		if c.IsWorkday(model.DateOf(current)) {
			count--
		}
	}
	return model.DateOf(current)
}

// NextWindow returns now if the daily window is open, otherwise the start of
// the next one. The window is open on working days, including the first and
// excluding the last minute.
func (c Calendar) NextWindow(now time.Time, from, to Clock) time.Time {
	day := Today(now)
	if c.IsWorkday(day) {
		if now.Before(from.On(day)) {
			return from.On(day)
		}
		if now.Before(to.On(day)) {
			return now
		}
	}
	return from.On(c.AddWorkdays(day, 1))
}
