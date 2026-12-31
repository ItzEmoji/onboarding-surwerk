package main

import (
	"context"
	"fmt"
	"os"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
)

// serviceName is also used in installer/msi/Package.wxs and installer/modules/Common.ps1.
const serviceName = "SurrwerkTickets"

// runAsService runs start under the control of Windows if the service manager
// has started this process. Otherwise it returns false and does nothing.
func runAsService(start func(context.Context) error) (bool, error) {
	isService, err := svc.IsWindowsService()
	if err != nil || !isService {
		return false, err
	}
	return true, svc.Run(serviceName, &service{start: start, report: reportEvent})
}

type service struct {
	start  func(context.Context) error
	report func(error)
}

// Execute implements svc.Handler. An error leads to an exit code, so that
// Windows restarts the service, for example when MySQL was not ready yet.
func (s *service) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	finished := make(chan error, 1)
	go func() { finished <- s.start(ctx) }()
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case request := <-requests:
			switch request.Cmd {
			case svc.Interrogate:
				status <- request.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending, WaitHint: 15000}
				stop()
			}
		case err := <-finished:
			if err != nil {
				s.report(err)
				return true, 1
			}
			return false, 0
		}
	}
}

// reportEvent writes to the Windows event log, because the log file may be the
// thing that does not work.
func reportEvent(problem error) {
	log, err := eventlog.Open(serviceName)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Event log:", err)
		return
	}
	defer func() { _ = log.Close() }()
	_ = log.Error(1, "Surrwerk Tickets has stopped: "+problem.Error())
}
