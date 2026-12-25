package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/sys/windows/svc"
)

// control runs the service and returns its states and its exit code.
func control(t *testing.T, s *service, requests ...svc.Cmd) (states []svc.State, code uint32) {
	t.Helper()
	commands, status := make(chan svc.ChangeRequest), make(chan svc.Status, 10)
	done := make(chan uint32)
	go func() {
		_, code := s.Execute(nil, commands, status)
		done <- code
	}()
	timeout := time.After(10 * time.Second)
	for _, request := range requests {
		select {
		case commands <- svc.ChangeRequest{Cmd: request, CurrentStatus: svc.Status{State: svc.Running}}:
		case <-timeout:
			t.Fatal("the service does not answer")
		}
	}
	select {
	case code = <-done:
	case <-timeout:
		t.Fatal("the service does not end")
	}
	close(status)
	for s := range status {
		states = append(states, s.State)
	}
	return states, code
}

func TestService_StopsTheProgramOnRequest(t *testing.T) {
	stopped := false
	s := &service{report: func(err error) { t.Errorf("reported %v", err) }, start: func(ctx context.Context) error {
		<-ctx.Done()
		stopped = true
		return nil
	}}
	states, code := control(t, s, svc.Interrogate, svc.Stop)
	if !stopped || code != 0 || states[len(states)-1] != svc.StopPending {
		t.Errorf("stopped = %t, code = %d, states = %v", stopped, code, states)
	}
}

func TestService_ReportsAFailedStart(t *testing.T) {
	var reported error
	failure := errors.New("MySQL ist nicht bereit")
	s := &service{report: func(err error) { reported = err }, start: func(context.Context) error { return failure }}
	if _, code := control(t, s); code == 0 || !errors.Is(reported, failure) {
		t.Errorf("code = %d, reported = %v", code, reported)
	}
}
