package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"
)

// Serve answers requests and does the background work until the context ends.
// Running requests may finish first.
func (a *App) Serve(ctx context.Context, listener net.Listener, certFile, keyFile string) error {
	if err := a.admin.ApplyLanguage(ctx); err != nil {
		return err
	}
	server := &http.Server{Handler: a.Handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	worker := make(chan struct{})
	go func() {
		defer close(worker)
		a.Work(ctx, time.Second)
	}()
	stopped := make(chan error, 1)
	go func() {
		<-ctx.Done()
		grace, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		stopped <- server.Shutdown(grace)
	}()
	var err error
	if certFile != "" {
		err = server.ServeTLS(listener, certFile, keyFile)
	} else {
		err = server.Serve(listener)
	}
	cancel()
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	err = errors.Join(err, <-stopped)
	<-worker
	return err
}
