package process

import (
	"fmt"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// Run is one change to one case. The caller must have locked the case, so that
// two paths cannot reach the same join at the same time.
type Run struct {
	Tx    *store.Tx
	Case  *model.Case
	Now   time.Time
	Actor string
}

// Log writes a line into the case history.
func (r *Run) Log(element string, text texts.Text, values ...any) error {
	return r.Tx.Log.Insert(&model.LogEntry{At: r.Now, CaseID: r.Case.ID, Element: element,
		Actor: r.Actor, Text: text.With(values...).String()})
}

// Behaviour is what the elements do. The engine knows the order of the steps,
// the behaviour knows their meaning.
type Behaviour interface {
	// OpenTicket creates the ticket for a user or manual task.
	OpenTicket(run *Run, token model.Token, element Element) error
	// Automatic runs a service or send task. It returns false if the task was
	// only stored as a job and the token has to wait for its result.
	Automatic(run *Run, token model.Token, element Element) (finished bool, err error)
	// Decide returns the label of the flow to take at an exclusive gateway.
	Decide(run *Run, element Element) (label string, err error)
	// DueAt returns when a timer event fires.
	DueAt(run *Run, element Element) (time.Time, error)
	// Arrived reports whether the message of a message event is already there.
	// If it is not, the behaviour creates the ticket that records its arrival.
	Arrived(run *Run, token model.Token, element Element) (bool, error)
	// Finish closes the case after its last token has ended.
	Finish(run *Run) error
}

// Engine moves the tokens of a case.
type Engine struct{ Behaviour Behaviour }

// Start puts the first token on the start event.
func (e *Engine) Start(run *Run) error {
	return e.enter(run, For(run.Case.Type).start(), "")
}

// Continue ends the wait of a token: its ticket was completed, its job has
// succeeded or its message has arrived.
func (e *Engine) Continue(run *Run, tokenID int64) error {
	token, err := run.Tx.Tokens.Get(tokenID)
	if err != nil {
		return err
	}
	if !token.Active {
		return fmt.Errorf("%s is already finished", token.Element)
	}
	return e.leave(run, token)
}

// Fire ends a timer. It does nothing if the timer is no longer waiting.
func (e *Engine) Fire(run *Run, timerID int64) error {
	timer, err := run.Tx.Timers.Get(timerID)
	if err != nil {
		return err
	}
	if timer.Status != model.TimerWaiting {
		return nil
	}
	timer.Status = model.TimerFired
	if err := run.Tx.Timers.Update(timer); err != nil {
		return err
	}
	element, _ := For(run.Case.Type).Element(timer.Element)
	if element.Kind == BoundaryEvent {
		// Non-interrupting: the task keeps its token, the event gets its own.
		return e.enter(run, element, element.AttachedTo)
	}
	return e.Continue(run, timer.TokenID)
}

// enter puts a new token on an element and carries it on as far as possible.
func (e *Engine) enter(run *Run, element Element, via string) error {
	token := model.Token{CaseID: run.Case.ID, Element: element.ID, Via: via, Active: true, StartedAt: run.Now}
	if err := run.Tx.Tokens.Insert(&token); err != nil {
		return err
	}
	switch element.Kind {
	case UserTask, ManualTask:
		if err := e.Behaviour.OpenTicket(run, token, element); err != nil {
			return err
		}
		for _, event := range For(run.Case.Type).attached(element.ID) {
			if err := e.wait(run, token, event); err != nil {
				return err
			}
		}
		return nil
	case ServiceTask, SendTask:
		finished, err := e.Behaviour.Automatic(run, token, element)
		if err != nil || !finished {
			return err
		}
	case CatchEvent:
		if element.Trigger == Timer {
			return e.wait(run, token, element)
		}
		arrived, err := e.Behaviour.Arrived(run, token, element)
		if err != nil || !arrived {
			return err
		}
	case Parallel:
		return e.join(run, element)
	}
	return e.leave(run, token)
}

// wait starts a timer. A timer whose time has passed fires at once.
func (e *Engine) wait(run *Run, token model.Token, event Element) error {
	due, err := e.Behaviour.DueAt(run, event)
	if err != nil {
		return err
	}
	timer := model.Timer{CaseID: run.Case.ID, TokenID: token.ID, Element: event.ID, DueAt: due, Status: model.TimerWaiting}
	if err := run.Tx.Timers.Insert(&timer); err != nil {
		return err
	}
	if due.After(run.Now) {
		return nil
	}
	return e.Fire(run, timer.ID)
}

// join waits until every incoming flow has delivered a token and then continues
// once. A split is a parallel gateway with one incoming flow, so it never waits.
func (e *Engine) join(run *Run, gateway Element) error {
	waiting, err := run.Tx.Tokens.Find(store.Eq{"case_id": run.Case.ID, "element": gateway.ID, "active": true})
	if err != nil {
		return err
	}
	arrived := map[string]bool{}
	for _, token := range waiting {
		arrived[token.Via] = true
	}
	if len(arrived) < len(For(run.Case.Type).incoming(gateway.ID)) {
		return nil
	}
	for _, token := range waiting {
		if err := e.end(run, token); err != nil {
			return err
		}
	}
	return e.follow(run, gateway, For(run.Case.Type).outgoing(gateway.ID))
}

// leave ends the token and follows the outgoing flows of its element.
func (e *Engine) leave(run *Run, token model.Token) error {
	if err := e.end(run, token); err != nil {
		return err
	}
	definition := For(run.Case.Type)
	element, ok := definition.Element(token.Element)
	if !ok {
		return fmt.Errorf("unknown process element %s", token.Element)
	}
	flows := definition.outgoing(element.ID)
	if element.Kind == Exclusive && len(flows) > 1 {
		label, err := e.Behaviour.Decide(run, element)
		if err != nil {
			return err
		}
		for _, flow := range flows {
			if flow.Label == label {
				if err := run.Log(element.ID, texts.CaseHeading, element.Title(), flow.Answer()); err != nil {
					return err
				}
				return e.follow(run, element, []Flow{flow})
			}
		}
		return fmt.Errorf("%s has no exit %q", element.ID, label)
	}
	return e.follow(run, element, flows)
}

func (e *Engine) follow(run *Run, from Element, flows []Flow) error {
	for _, flow := range flows {
		next, ok := For(run.Case.Type).Element(flow.To)
		if !ok {
			return fmt.Errorf("unknown process element %s", flow.To)
		}
		if err := e.enter(run, next, from.ID); err != nil {
			return err
		}
	}
	if from.Kind != EndEvent {
		return nil
	}
	// An end event ends only its own path. The case ends with its last token.
	active, err := run.Tx.Tokens.Find(store.Eq{"case_id": run.Case.ID, "active": true})
	if err != nil || len(active) > 0 {
		return err
	}
	return e.Behaviour.Finish(run)
}

// end closes the token and the timers that are attached to its task.
func (e *Engine) end(run *Run, token model.Token) error {
	token.Active = false
	token.EndedAt = run.Now
	if err := run.Tx.Tokens.Update(token); err != nil {
		return err
	}
	timers, err := run.Tx.Timers.Find(store.Eq{"token_id": token.ID, "status": model.TimerWaiting})
	if err != nil {
		return err
	}
	for _, timer := range timers {
		timer.Status = model.TimerCancelled
		if err := run.Tx.Timers.Update(timer); err != nil {
			return err
		}
	}
	return nil
}
