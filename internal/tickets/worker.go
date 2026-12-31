package tickets

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// RunDue fires all timers whose time has come and runs all waiting jobs. Only
// one goroutine may call it at a time.
func (s *Service) RunDue(ctx context.Context) error {
	return errors.Join(s.runTimers(ctx), s.runJobs(ctx))
}

func (s *Service) runTimers(ctx context.Context) error {
	var timers []model.Timer
	err := s.Store.View(ctx, func(tx *store.Tx) (err error) {
		timers, err = tx.Timers.Find(store.Eq{"status": model.TimerWaiting})
		return err
	})
	if err != nil {
		return err
	}
	var failures error
	for _, timer := range timers {
		if timer.DueAt.After(s.Now()) {
			continue
		}
		err := s.change(ctx, timer.CaseID, system, func(w *work) error {
			element, _ := process.For(w.Case.Type).Element(timer.Element)
			if err := w.Log(timer.Element, texts.LogTimer, element.Title()); err != nil {
				return err
			}
			return w.engine().Fire(&w.Run, timer.ID)
		})
		// A problem in one case must not stop the timers of the others.
		if err != nil && !isConflict(err) {
			failures = errors.Join(failures, fmt.Errorf("timer %s: %w", timer.Element, err))
		}
	}
	return failures
}

func isConflict(err error) bool {
	var known *Error
	return errors.As(err, &known) && known.Code == Conflict
}

func (s *Service) runJobs(ctx context.Context) error {
	var jobs []model.Job
	err := s.Store.View(ctx, func(tx *store.Tx) error {
		// This is the only worker, so a job that is already running was
		// interrupted by a restart. All steps can be repeated safely.
		interrupted, err := tx.Jobs.Find(store.Eq{"status": model.JobRunning})
		if err != nil {
			return err
		}
		pending, err := tx.Jobs.Find(store.Eq{"status": model.JobPending})
		jobs = append(interrupted, pending...)
		return err
	})
	var failures error
	for _, job := range jobs {
		if err := s.runJob(ctx, job.ID, job.CaseID); err != nil && !isConflict(err) {
			failures = errors.Join(failures, err)
		}
	}
	return errors.Join(err, failures)
}

// runJob claims a job, calls the directory without an open transaction and
// then records the result.
func (s *Service) runJob(ctx context.Context, jobID, caseID int64) error {
	var job model.Job
	var employee model.Employee
	var profile model.RoleProfile
	var person directory.Person
	claimed := false
	err := s.change(ctx, caseID, system, func(w *work) (err error) {
		if job, err = w.Tx.Jobs.Lock(jobID); err != nil {
			return err
		}
		if job.Status != model.JobPending && job.Status != model.JobRunning {
			return nil
		}
		claimed = true
		job.Status = model.JobRunning
		job.Attempts++
		employee = w.employee
		if profile, _, err = w.profile(); err != nil {
			return err
		}
		if job.Element == "T_AD" {
			if person, err = w.person(); err != nil {
				return err
			}
		}
		return w.Tx.Jobs.Update(job)
	})
	if err != nil || !claimed {
		return err
	}
	var record func(*work) error
	var stepErr error
	switch job.Element {
	case "T_AD":
		record, stepErr = s.createAccount(ctx, person)
	case "T_Rechte":
		record, stepErr = s.grantRights(ctx, employee, profile)
	case "T2_Sperren":
		record, stepErr = s.revokeAccess(ctx, employee, caseID)
	default:
		stepErr = fmt.Errorf("unknown step %s", job.Element)
	}
	if stepErr == nil {
		stepErr = s.change(ctx, caseID, system, func(w *work) error {
			if err := record(w); err != nil {
				return err
			}
			return w.finishJob(job)
		})
	}
	if stepErr == nil {
		return nil
	}
	return s.change(ctx, caseID, system, func(w *work) error {
		slog.Warn("Automatic step failed", "case", w.Case.Number, "step", job.Element, "error", stepErr)
		return w.failJob(job, stepErr)
	})
}

func (w *work) person() (person directory.Person, err error) {
	department, err := w.Tx.Departments.Get(w.employee.DepartmentID)
	if err != nil {
		return person, err
	}
	location, err := w.Tx.Locations.Get(w.employee.LocationID)
	if err != nil {
		return person, err
	}
	supervisor, err := w.Tx.Users.Get(w.employee.SupervisorID)
	if supervisor.Type != model.AccountDomain {
		// An account with the same name in AD may belong to somebody else.
		supervisor.Username = ""
	}
	return directory.Person{FirstName: w.employee.FirstName, LastName: w.employee.LastName, EmployeeNo: w.employee.PersonnelNo,
		Title: w.employee.Function, Department: department.Name, Location: location.Name, ManagerLogin: supervisor.Username,
		LoginPattern: w.values[settings.LoginPattern], Domain: w.values[settings.MailDomain]}, err
}

// either marks a history line if nothing has really changed in Active Directory.
func either(d directory.Directory, simulated, real texts.Text) texts.Text {
	if d.Simulated() {
		return simulated
	}
	return real
}

func (s *Service) createAccount(ctx context.Context, person directory.Person) (func(*work) error, error) {
	d, err := s.Directory(ctx)
	if err != nil {
		return nil, err
	}
	account, err := d.CreateAccount(ctx, person)
	if err != nil {
		return nil, err
	}
	return func(w *work) error {
		w.employee.ObjectGUID, w.employee.Login, w.employee.Mail = account.GUID, account.Login, account.Mail
		w.employee.InitialPassword = s.Secrets.Encrypt(account.InitialPassword)
		for _, note := range account.Notes {
			if err := w.Log("T_AD", note.Text, note.Values...); err != nil {
				return err
			}
		}
		return w.Log("T_AD", either(d, texts.LogAccountCreatedSimulated, texts.LogAccountCreated), account.Login, account.Mail)
	}, nil
}

func (s *Service) grantRights(ctx context.Context, employee model.Employee, profile model.RoleProfile) (func(*work) error, error) {
	if profile.NeedsTraining() && !employee.Trained() {
		return nil, errTraining()
	}
	d, err := s.Directory(ctx)
	if err != nil {
		return nil, err
	}
	if err := d.AddToGroups(ctx, employee.ObjectGUID, profile.Groups); err != nil {
		return nil, err
	}
	return func(w *work) error {
		return w.Log("T_Rechte", either(d, texts.LogGroupsGrantedSimulated, texts.LogGroupsGranted), profile.Name, orNone(profile.Groups, texts.Current()))
	}, nil
}

// revokeAccess disables the account and proves it. The groups are stored before
// they are removed, so that a repeated attempt does not forget any of them.
func (s *Service) revokeAccess(ctx context.Context, employee model.Employee, caseID int64) (func(*work) error, error) {
	d, err := s.Directory(ctx)
	if err != nil {
		return nil, err
	}
	before, err := d.State(ctx, employee.ObjectGUID)
	if err != nil {
		return nil, err
	}
	err = s.change(ctx, caseID, system, func(w *work) error {
		// The access to this application ends first, even if AD then fails.
		closed, err := accounts.Offboard(w.Tx, employee.ObjectGUID, before.Login)
		if err != nil {
			return err
		}
		if err := w.Log("T2_Sperren", texts.LogAppAccounts, strings.Join(closed, "; ")); err != nil {
			return err
		}
		return w.updateAudit(func(record *model.AuditRecord) {
			record.Login, record.Simulated, record.AppAccounts = before.Login, d.Simulated(), closed
			for _, group := range before.Groups {
				if !slices.Contains(record.RemovedGroups, group) {
					record.RemovedGroups = append(record.RemovedGroups, group)
				}
			}
		})
	})
	if err != nil {
		return nil, err
	}
	if err := d.Revoke(ctx, employee.ObjectGUID); err != nil {
		return nil, err
	}
	disabledAt := s.Now()
	after, err := d.State(ctx, employee.ObjectGUID)
	if err != nil {
		return nil, texts.Errorf(texts.CheckAfterLock, err)
	}
	if after.Enabled || len(after.Groups) > 0 {
		return nil, texts.Errorf(texts.LockNotConfirmed, after.Enabled, orNone(after.Groups, texts.Current()))
	}
	return func(w *work) error {
		var removed []string
		err := w.updateAudit(func(record *model.AuditRecord) {
			record.DisabledAt, record.ReadBackAt = disabledAt, w.Now
			record.Enabled, record.GroupsAfter = after.Enabled, after.Groups
			removed = record.RemovedGroups
		})
		if err != nil {
			return err
		}
		return w.Log("T2_Sperren", either(d, texts.LogAccountLockedSimulated, texts.LogAccountLocked), after.Login, orNone(removed, texts.Current()))
	}, nil
}

func (w *work) updateAudit(fn func(*model.AuditRecord)) error {
	record, err := w.audit()
	if errors.Is(err, store.ErrNotFound) {
		record = model.AuditRecord{CaseID: w.Case.ID, CaseNumber: w.Case.Number, EmployeeName: w.employee.Name(),
			PersonnelNo: w.employee.PersonnelNo, ObjectGUID: w.employee.ObjectGUID, Enabled: true}
		err = w.Tx.Audits.Insert(&record)
	}
	if err != nil {
		return err
	}
	fn(&record)
	return w.Tx.Audits.Update(record)
}

func (w *work) finishJob(job model.Job) error {
	job.Status, job.Error = model.JobDone, ""
	if err := w.Tx.Jobs.Update(job); err != nil {
		return err
	}
	ticket, err := store.One(w.Tx.Tickets, store.Eq{"token_id": job.TokenID})
	if err == nil { // an earlier attempt had failed
		ticket.Status, ticket.Error = model.TicketDone, ""
		ticket.CompletedAt, ticket.CompletedBy = w.Now, w.Actor
		err = w.Tx.Tickets.Update(ticket)
	} else if errors.Is(err, store.ErrNotFound) {
		err = nil
	}
	if err != nil {
		return err
	}
	return w.engine().Continue(&w.Run, job.TokenID)
}

// failJob stops only this path of the case and gives IT a ticket to retry.
func (w *work) failJob(job model.Job, cause error) error {
	job.Status, job.Error = model.JobFailed, texts.Say(texts.Current(), cause)
	if err := w.Tx.Jobs.Update(job); err != nil {
		return err
	}
	ticket, err := store.One(w.Tx.Tickets, store.Eq{"token_id": job.TokenID})
	if errors.Is(err, store.ErrNotFound) {
		element, _ := process.For(w.Case.Type).Element(job.Element)
		token, getErr := w.Tx.Tokens.Get(job.TokenID)
		if getErr != nil {
			return getErr
		}
		ticket, err = w.openTicket(token, element, model.RoleIT, nil)
	}
	if err != nil {
		return err
	}
	ticket.Status, ticket.Error = model.TicketFailed, texts.Say(texts.Current(), cause)
	if err := w.Tx.Tickets.Update(ticket); err != nil {
		return err
	}
	return w.Log(job.Element, texts.LogStepFailed, job.Attempts, cause)
}

func (w *work) retry(ticket model.Ticket) error {
	job, err := store.One(w.Tx.Jobs, store.Eq{"token_id": ticket.TokenID, "status": model.JobFailed})
	if err != nil {
		return err
	}
	job.Status = model.JobPending
	ticket.Status, ticket.Error = model.TicketInProgress, ""
	return errors.Join(w.Tx.Jobs.Update(job), w.Tx.Tickets.Update(ticket),
		w.Log(ticket.Element, texts.LogRetry))
}
