// Package app connects the parts of the program: storage, business logic,
// directory, background work and web server.
package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/demo"
	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
	"github.com/ItzEmoji/onboarding-surwerk/internal/web"
)

// App is the running program.
type App struct {
	Tickets *tickets.Service
	Handler http.Handler
	wake    chan struct{}
}

// Options select the parts that differ between normal operation and demo mode.
type Options struct {
	Store     store.Store
	Secrets   *secret.Box
	Now       func() time.Time
	Directory func(ctx context.Context) (directory.Directory, error)
	ResetDemo func(ctx context.Context) error // demo mode only
}

// Clock returns the current time with the precision that MySQL can store.
func Clock() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

// New connects the parts.
func New(options Options) (*App, error) {
	a := &App{wake: make(chan struct{}, 1)}
	a.Tickets = &tickets.Service{Store: options.Store, Secrets: options.Secrets, Now: options.Now,
		Directory: options.Directory, Wake: a.wakeUp}
	server, err := web.New(web.Options{
		Tickets:   a.Tickets,
		Admin:     &admin.Service{Store: options.Store, Secrets: options.Secrets, Directory: options.Directory, Now: options.Now},
		ResetDemo: options.ResetDemo,
	})
	if err != nil {
		return nil, err
	}
	a.Handler = server
	return a, nil
}

// NewDemo returns the program in demo mode: data in memory and a simulated
// directory. It contains no code path to a database or an LDAP server.
func NewDemo(ctx context.Context, now func() time.Time) (*App, error) {
	box, err := secret.NewBox(secret.NewKey())
	if err != nil {
		return nil, err
	}
	data := store.NewMemory()
	reset := func(ctx context.Context) error {
		// Build the samples aside and swap them in, so that no page ever shows
		// a half-loaded state.
		fresh := store.NewMemory()
		if err := demo.Load(ctx, &tickets.Service{Store: fresh, Secrets: box, Now: now, Directory: simulated(fresh)}); err != nil {
			return err
		}
		data.CopyFrom(fresh)
		return nil
	}
	if err := reset(ctx); err != nil {
		return nil, err
	}
	return New(Options{Store: data, Secrets: box, Now: now, Directory: simulated(data), ResetDemo: reset})
}

func simulated(data store.Store) func(context.Context) (directory.Directory, error) {
	return func(context.Context) (directory.Directory, error) { return directory.Simulation{Store: data}, nil }
}

func (a *App) wakeUp() {
	select {
	case a.wake <- struct{}{}:
	default: // the worker already knows
	}
}

// Work runs timers and jobs until the context ends. It looks for due work
// after every change and at the given interval.
func (a *App) Work(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := a.Tickets.RunDue(ctx); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("Hintergrundarbeit fehlgeschlagen", "fehler", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-a.wake:
		case <-ticker.C:
		}
	}
}
