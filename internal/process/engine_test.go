package process

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

var today = time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)

// script is a Behaviour that follows prepared answers.
type script struct {
	decisions map[string][]string  // answers of a gateway, in order
	due       map[string]time.Time // default: already past
	jobs      map[string]bool      // tasks that wait for a job
	missing   map[string]bool      // messages that have not arrived
	broken    string               // element whose step returns an error
	finished  int
}

var errBroken = errors.New("broken step")

func (s *script) OpenTicket(_ *Run, _ model.Token, e Element) error { return s.check(e) }

func (s *script) Automatic(_ *Run, _ model.Token, e Element) (bool, error) {
	return !s.jobs[e.ID], s.check(e)
}

func (s *script) Decide(_ *Run, e Element) (string, error) {
	answers := s.decisions[e.ID]
	if len(answers) == 0 {
		return "", errors.New("no answer for " + e.ID)
	}
	s.decisions[e.ID] = answers[1:]
	return answers[0], nil
}

func (s *script) DueAt(_ *Run, e Element) (time.Time, error) { return s.due[e.ID], s.check(e) }

func (s *script) Arrived(_ *Run, _ model.Token, e Element) (bool, error) {
	return !s.missing[e.ID], s.check(e)
}

func (s *script) Finish(*Run) error { s.finished++; return nil }

func (s *script) check(e Element) error {
	if e.ID == s.broken {
		return errBroken
	}
	return nil
}

type fixture struct {
	t      *testing.T
	store  store.Store
	script *script
	caseID int64
}

func start(t *testing.T, caseType model.CaseType, s *script) *fixture {
	t.Helper()
	f := &fixture{t: t, store: store.NewMemory(), script: s}
	err := f.store.Update(context.Background(), func(tx *store.Tx) error {
		c := model.Case{Number: "X-1", Type: caseType, Status: model.CaseRunning}
		if err := tx.Cases.Insert(&c); err != nil {
			return err
		}
		f.caseID = c.ID
		return f.engine().Start(&Run{Tx: tx, Case: &c, Now: today, Actor: "Test"})
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) engine() *Engine { return &Engine{f.script} }

func (f *fixture) change(fn func(*Run) error) error {
	return f.store.Update(context.Background(), func(tx *store.Tx) error {
		c, err := tx.Cases.Lock(f.caseID)
		if err != nil {
			return err
		}
		return fn(&Run{Tx: tx, Case: &c, Now: today, Actor: "Test"})
	})
}

// complete ends the wait of the given elements, one after the other.
func (f *fixture) complete(ids ...string) {
	f.t.Helper()
	for _, id := range ids {
		if err := f.tryComplete(id); err != nil {
			f.t.Fatalf("completing %s: %v", id, err)
		}
	}
}

func (f *fixture) tryComplete(id string) error {
	return f.change(func(run *Run) error {
		token, err := store.One(run.Tx.Tokens, store.Eq{"element": id, "active": true})
		if err != nil {
			return err
		}
		return f.engine().Continue(run, token.ID)
	})
}

func (f *fixture) fire(id string) {
	f.t.Helper()
	err := f.change(func(run *Run) error {
		timer, err := store.One(run.Tx.Timers, store.Eq{"element": id})
		if err != nil {
			return err
		}
		return f.engine().Fire(run, timer.ID)
	})
	if err != nil {
		f.t.Fatalf("firing %s: %v", id, err)
	}
}

func (f *fixture) tokens() (tokens []model.Token) {
	f.t.Helper()
	err := f.store.View(context.Background(), func(tx *store.Tx) (err error) {
		tokens, err = tx.Tokens.Find(nil)
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return tokens
}

// waitsAt checks at which elements the case is waiting.
func (f *fixture) waitsAt(want ...string) {
	f.t.Helper()
	var got []string
	for _, token := range f.tokens() {
		if token.Active {
			got = append(got, token.Element)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		f.t.Fatalf("the case waits at %v, want %v", got, want)
	}
}

func (f *fixture) visits(id string) (count int) {
	for _, token := range f.tokens() {
		if token.Element == id {
			count++
		}
	}
	return count
}

func TestOnboarding_OutsideDevelopmentWithStock_TakesShortPaths(t *testing.T) {
	s := &script{decisions: map[string][]string{"G_Entw": {No}, "G_Lager": {Yes}, "G_Test": {Yes}}}
	f := start(t, model.Onboarding, s)
	f.waitsAt("T_Stamm")
	f.complete("T_Stamm")
	f.waitsAt("T_Rolle", "T_KST", "T_Aufsetzen")
	f.complete("T_Rolle", "T_Einf", "T_Badge", "T_Kaffee", "T_KST", "T_Konten", "T_Aufsetzen")
	f.waitsAt("T_Personal")
	f.complete("T_Personal", "T_Begr")
	f.waitsAt()
	if s.finished != 1 {
		t.Errorf("the case was closed %d times, want once", s.finished)
	}
	for _, id := range []string{"T_NDA", "T_HV", "T_Budget", "T_Bestellen", "I_Lieferung"} {
		if f.visits(id) != 0 {
			t.Errorf("%s was visited, but no flow should lead there", id)
		}
	}
}

func TestOnboarding_DevelopmentWithoutStock_TakesLongPaths(t *testing.T) {
	f := start(t, model.Onboarding, &script{
		decisions: map[string][]string{"G_Entw": {Yes}, "G_Lager": {No}, "G_Test": {Yes}},
		missing:   map[string]bool{"I_Lieferung": true},
	})
	f.complete("T_Stamm")
	f.waitsAt("T_Rolle", "T_KST", "T_Budget")
	f.complete("T_Rolle", "T_Einf", "T_NDA")
	f.waitsAt("T_HV", "T_KST", "T_Budget")
	f.complete("T_HV", "T_Budget")
	f.waitsAt("T_Badge", "G_Join2", "T_KST", "I_Lieferung")
	f.complete("I_Lieferung")
	f.waitsAt("T_Badge", "G_Join2", "T_KST", "T_Aufsetzen")
}

func TestJoins_ThreePathsInAnyOrder_ContinueExactlyOnce(t *testing.T) {
	paths := map[string][]string{
		"role": {"T_Rolle", "T_Einf", "T_Badge", "T_Kaffee"}, "finance": {"T_KST", "T_Konten"}, "devices": {"T_Aufsetzen"},
	}
	for _, order := range [][]string{
		{"role", "finance", "devices"}, {"role", "devices", "finance"}, {"finance", "role", "devices"},
		{"finance", "devices", "role"}, {"devices", "role", "finance"}, {"devices", "finance", "role"},
	} {
		t.Run(order[0]+"-"+order[1]+"-"+order[2], func(t *testing.T) {
			f := start(t, model.Onboarding, &script{decisions: map[string][]string{"G_Entw": {No}, "G_Lager": {Yes}, "G_Test": {Yes}}})
			f.complete("T_Stamm")
			for i, path := range order {
				if f.visits("T_Personal") != 0 {
					t.Fatalf("the join continued after %d of 3 paths", i)
				}
				f.complete(paths[path]...)
			}
			f.waitsAt("T_Personal")
			if f.visits("T_Personal") != 1 {
				t.Errorf("T_Personal was reached %d times, want once", f.visits("T_Personal"))
			}
		})
	}
}

func TestJoins_ThreePathsAtTheSameTime_ContinueExactlyOnce(t *testing.T) {
	f := start(t, model.Offboarding, &script{})
	f.complete("T2_Datum", "T2_Ablauf")
	f.waitsAt("T2_Fin", "T2_Einzug", "T2_Geraete")
	var group sync.WaitGroup
	for _, id := range []string{"T2_Fin", "T2_Einzug", "T2_Geraete"} {
		group.Go(func() {
			if err := f.tryComplete(id); err != nil {
				t.Errorf("%s: %v", id, err)
			}
		})
	}
	group.Wait()
	f.waitsAt()
	if f.visits("T2_Audit") != 1 || f.script.finished != 1 {
		t.Errorf("audit ran %d times and the case closed %d times, want once each", f.visits("T2_Audit"), f.script.finished)
	}
}

func TestReminder_FiresWhenLate_AndLeavesTaskOpen(t *testing.T) {
	f := start(t, model.Onboarding, &script{
		due:       map[string]time.Time{"B_Frist": today.Add(time.Hour)},
		decisions: map[string][]string{"G_Lager": {Yes}},
	})
	f.complete("T_Stamm")
	if f.visits("T_Mahnen") != 0 {
		t.Fatal("the reminder was sent before its time")
	}
	f.fire("B_Frist")
	f.waitsAt("T_Rolle", "T_KST", "T_Aufsetzen")
	if f.visits("E_Gemahnt") != 1 || f.script.finished != 0 {
		t.Error("the reminder must end its own path only")
	}
	f.fire("B_Frist")
	if f.visits("T_Mahnen") != 1 {
		t.Error("a timer that fired already fired again")
	}
}

func TestReminder_IsCancelledWhenTaskIsDoneInTime(t *testing.T) {
	f := start(t, model.Onboarding, &script{
		due:       map[string]time.Time{"B_Frist": today.Add(time.Hour)},
		decisions: map[string][]string{"G_Lager": {Yes}},
	})
	f.complete("T_Stamm", "T_Rolle")
	f.fire("B_Frist")
	if f.visits("T_Mahnen") != 0 {
		t.Error("the reminder was sent although T_Rolle was completed in time")
	}
}

func TestIBANLoop_RunsUntilCheckPasses(t *testing.T) {
	f := start(t, model.Onboarding, &script{decisions: map[string][]string{"G_Lager": {Yes}, "G_Test": {No, No, Yes}}})
	f.complete("T_Stamm", "T_KST")
	f.waitsAt("T_Rolle", "T_Aufsetzen", "T_Konten")
	if f.visits("I_IBAN") != 3 {
		t.Errorf("the loop ran %d times, want 3", f.visits("I_IBAN"))
	}
}

func TestTimer_WaitsForItsTime(t *testing.T) {
	f := start(t, model.Offboarding, &script{due: map[string]time.Time{"I2_IT": today.Add(time.Hour), "I2_HD": today.Add(time.Hour)}})
	f.complete("T2_Datum", "T2_Ablauf")
	f.waitsAt("T2_Fin", "I2_HD", "I2_IT")
	f.fire("I2_IT")
	f.waitsAt("T2_Fin", "I2_HD", "T2_Geraete")
}

func TestJob_HoldsOnlyItsOwnPath(t *testing.T) {
	f := start(t, model.Offboarding, &script{jobs: map[string]bool{"T2_Sperren": true}})
	f.complete("T2_Datum", "T2_Ablauf", "T2_Fin", "T2_Einzug")
	f.waitsAt("T2_Sperren", "G2_Join", "G2_Join")
	f.complete("T2_Sperren", "T2_Geraete")
	f.waitsAt()
}

func TestFailedStep_ChangesNothing(t *testing.T) {
	for _, broken := range []string{"T_Rolle", "T_Dossier", "B_Frist"} {
		t.Run(broken, func(t *testing.T) {
			f := start(t, model.Onboarding, &script{broken: broken})
			if err := f.tryComplete("T_Stamm"); !errors.Is(err, errBroken) {
				t.Fatalf("got error %v, want the error of the step", err)
			}
			f.waitsAt("T_Stamm")
		})
	}
}

func TestContinue_RefusesFinishedToken(t *testing.T) {
	f := start(t, model.Offboarding, &script{})
	first := f.tokens()[1] // T2_Datum
	f.complete("T2_Datum")
	err := f.change(func(run *Run) error { return f.engine().Continue(run, first.ID) })
	if err == nil {
		t.Error("a completed step was completed again")
	}
}

func TestProgress_ShowsDoneActivePlannedAndSkippedSteps(t *testing.T) {
	f := start(t, model.Onboarding, &script{
		due:       map[string]time.Time{"B_Frist": today.Add(time.Hour)},
		decisions: map[string][]string{"G_Lager": {Yes}},
	})
	f.complete("T_Stamm")
	states := map[string]State{}
	for _, step := range Progress(For(model.Onboarding), f.tokens()) {
		states[step.ID] = step.State
	}
	for id, want := range map[string]State{
		"T_Stamm": StateDone, "T_Rolle": StateActive, "T_Mahnen": StatePlanned,
		"T_NDA": StatePlanned, "T_Begr": StatePlanned, "T_Budget": StateSkipped,
	} {
		if states[id] != want {
			t.Errorf("%s is %q, want %q", id, states[id], want)
		}
	}
	if _, shown := states["G_Split1"]; shown {
		t.Error("gateways are not steps that users need to see")
	}
}

func TestSections_ShowEveryStepOnce(t *testing.T) {
	for _, caseType := range []model.CaseType{model.Onboarding, model.Offboarding} {
		steps := Progress(For(caseType), nil)
		shown := map[string]int{}
		for _, section := range Sections(caseType, steps) {
			for _, step := range section.Steps {
				shown[step.ID]++
			}
		}
		for _, step := range steps {
			if shown[step.ID] != 1 {
				t.Errorf("%s appears %d times on the case page, want once", step.ID, shown[step.ID])
			}
		}
		if len(shown) != len(steps) {
			t.Errorf("the case page shows %d steps, the process has %d", len(shown), len(steps))
		}
	}
}
