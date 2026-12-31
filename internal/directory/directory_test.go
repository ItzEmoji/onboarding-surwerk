package directory

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

func TestLoginName(t *testing.T) {
	const standard = "{firstname}.{lastname}"
	cases := map[string]struct {
		pattern, first, last string
		number               int
		want                 string
	}{
		"plain":                    {standard, "Hans", "Meier", 1, "hans.meier"},
		"umlauts":                  {standard, "Jürg", "Müller", 1, "juerg.mueller"},
		"umlaut as two characters": {standard, "Ju\u0308rg", "Meier", 1, "juerg.meier"},
		"accents":                  {standard, "Zoë", "Lefèvre", 1, "zoe.lefevre"},
		"other letters":            {standard, "Łukasz", "Øster", 1, "lukasz.oster"},
		"spaces and apostrophe":    {standard, "Anna Maria", "D'Angelo", 1, "anna-maria.dangelo"},
		"collision":                {standard, "Hans", "Meier", 2, "hans.meier2"},
		"too long":                 {standard, "Maximiliane", "Hohenstein-Gruber", 1, "maximiliane.hohenste"},
		"too long with collision":  {standard, "Maximiliane", "Hohenstein-Gruber", 12, "maximiliane.hohens12"},
		"cut at a separator":       {standard, "Abcdefghijklmnopqrs", "Meier", 1, "abcdefghijklmnopqrs"},
		"initial":                  {"{initial}{lastname}", "Hans", "Meier", 1, "hmeier"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			got := LoginName(test.pattern, test.first, test.last, test.number)
			if got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
			if len(got) > MaxLogin {
				t.Errorf("%q is longer than %d characters", got, MaxLogin)
			}
		})
	}
}

func TestNewPassword_ContainsEveryClassAndDiffers(t *testing.T) {
	first := NewPassword()
	for _, set := range []string{"ABCDEFGHJKLMNPQRSTUVWXYZ", "abcdefghijkmnpqrstuvwxyz", "23456789", "!?+-=%"} {
		if !strings.ContainsAny(first, set) {
			t.Errorf("password has no character from %q", set)
		}
	}
	if first == NewPassword() {
		t.Error("two passwords are the same")
	}
}

func TestSimulation_AccountLifecycle(t *testing.T) {
	ctx := context.Background()
	simulation := Simulation{store.NewMemory()}
	person := Person{FirstName: "Lea", LastName: "Müller", EmployeeNo: "10001", LoginPattern: "{firstname}.{lastname}", Domain: "surrwerk.local"}
	account, err := simulation.CreateAccount(ctx, person)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := simulation.CreateAccount(ctx, person); err != nil || again.GUID != account.GUID {
		t.Errorf("repeating the step returned %+v (error %v), want the same account", again, err)
	}
	person.EmployeeNo = "10002"
	if other, err := simulation.CreateAccount(ctx, person); err != nil || other.Login != "lea.mueller2" {
		t.Errorf("person with the same name got login %q (error %v), want lea.mueller2", other.Login, err)
	}
	for range 2 {
		if err := simulation.AddToGroups(ctx, account.GUID, []string{"GG_Office"}); err != nil {
			t.Fatal(err)
		}
	}
	state, err := simulation.State(ctx, account.GUID)
	if err != nil || !state.Enabled || !slices.Equal(state.Groups, []string{"GG_Office"}) {
		t.Errorf("state = %+v (error %v), want enabled with one group", state, err)
	}
	if err := simulation.Revoke(ctx, account.GUID); err != nil {
		t.Fatal(err)
	}
	state, err = simulation.State(ctx, account.GUID)
	if err != nil || state.Enabled || len(state.Groups) != 0 {
		t.Errorf("state = %+v (error %v), want disabled without groups", state, err)
	}
	if _, err := simulation.State(ctx, "sim-unknown"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown account: got error %v, want ErrNotFound", err)
	}
}
