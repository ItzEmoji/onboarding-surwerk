package tickets

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/iban"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// IBANWarning marks an invalid number in tickets, lists and API responses.
const IBANWarning = texts.InvalidIBAN

// Started is the result of starting a case.
type Started struct {
	CaseNumber  string
	PersonnelNo string
	Status      model.CaseStatus
	Warnings    []string
}

// StartOnboarding starts a case for a new employee (S_Start). Complete master
// data also completes T_Stamm. Otherwise HR gets a ticket with what is known.
func (s *Service) StartOnboarding(ctx context.Context, actor Actor, input map[string]string) (started Started, err error) {
	if !actor.may(model.CreateCases) {
		return started, fail(Forbidden, texts.OnlyHROnboarding)
	}
	if err := actor.mayStart(model.Onboarding); err != nil {
		return started, err
	}
	err = s.start(ctx, actor, model.Onboarding, func(tx *store.Tx) (int64, func(*work) error, error) {
		started = Started{} // the transaction may run again
		fields, err := masterFields(tx, calendar.Today(s.Now()), actor.language())
		if err != nil {
			return 0, nil, err
		}
		if err := actor.offer(tx, fields); err != nil {
			return 0, nil, err
		}
		values, problems := check(fields, input)
		var missing []string
		for _, p := range problems {
			if p.field == "department" && len(actor.limits().Departments) > 0 { // HR would get a case that the token may not start
				return 0, nil, invalidField("department", texts.TokenNeedsDepartment)
			}
			if !p.incomplete || p.field == "firstName" || p.field == "lastName" {
				return 0, nil, p.err()
			}
			missing = append(missing, p.message.In(actor.language()))
		}
		if err := noOpenOnboarding(tx, actor, values); err != nil {
			return 0, nil, err
		}
		employee := model.Employee{FirstName: values["firstName"], LastName: values["lastName"]}
		if err := tx.Employees.Insert(&employee); err != nil {
			return 0, nil, err
		}
		return employee.ID, func(w *work) error {
			if len(missing) == 0 && !actor.waitsForHR() {
				if err := w.completeFirst("T_Stamm", values, actor); err != nil {
					return err
				}
			} else {
				if err := w.fillMaster(values); err != nil {
					return err
				}
				if err := w.keepInput("T_Stamm", values); err != nil {
					return err
				}
				if len(missing) > 0 {
					started.Warnings = append(started.Warnings, texts.MasterDataIncomplete.With(strings.Join(missing, "; ")).In(w.lang))
				} else {
					started.Warnings = append(started.Warnings, texts.WaitsForHR.In(w.lang))
				}
			}
			if w.employee.IBANInvalid {
				started.Warnings = append(started.Warnings, texts.InvalidIBANBecause.With(iban.Check(w.employee.IBAN)).In(w.lang))
			}
			started.CaseNumber, started.PersonnelNo, started.Status = w.Case.Number, w.employee.PersonnelNo, w.Case.Status
			return nil
		}, nil
	})
	return started, err
}

// StartOffboarding starts a case for an existing employee (S2_Start). The input
// names the person by personnelNumber or login and may contain both dates.
func (s *Service) StartOffboarding(ctx context.Context, actor Actor, input map[string]string) (started Started, err error) {
	if !actor.may(model.CreateCases) {
		return started, fail(Forbidden, texts.OnlyHROffboarding)
	}
	if err := actor.mayStart(model.Offboarding); err != nil {
		return started, err
	}
	err = s.start(ctx, actor, model.Offboarding, func(tx *store.Tx) (int64, func(*work) error, error) {
		started = Started{}
		fields := append(dateFields(calendar.Today(s.Now()), actor.language()),
			Field{Name: "personnelNumber", Label: texts.PersonnelNumber.In(actor.language()), Kind: TextField},
			Field{Name: "login", Label: texts.LoginName.In(actor.language()), Kind: TextField})
		values, problems := check(fields, input)
		for _, p := range problems {
			if !p.incomplete {
				return 0, nil, p.err()
			}
		}
		employee, err := findEmployee(tx, actor, values)
		if err != nil {
			return 0, nil, err
		}
		return employee.ID, func(w *work) error {
			dates := map[string]string{"exitDate": values["exitDate"], "lastWorkDay": values["lastWorkDay"]}
			var err error
			switch {
			case len(problems) > 0:
				started.Warnings = append(started.Warnings, texts.DatesIncomplete.In(w.lang))
				err = w.keepInput("T2_Datum", dates)
			case actor.waitsForHR():
				started.Warnings = append(started.Warnings, texts.WaitsForHR.In(w.lang))
				err = w.keepInput("T2_Datum", dates)
			default:
				err = w.completeFirst("T2_Datum", dates, actor)
			}
			started.CaseNumber, started.PersonnelNo, started.Status = w.Case.Number, w.employee.PersonnelNo, w.Case.Status
			return err
		}, nil
	})
	return started, err
}

// start creates the case and puts it on the start event. prepare finds or
// creates the employee and returns what happens after the start.
func (s *Service) start(ctx context.Context, actor Actor, caseType model.CaseType,
	prepare func(*store.Tx) (employeeID int64, after func(*work) error, err error)) error {
	err := s.Store.Update(ctx, func(tx *store.Tx) error {
		// One start at a time, so that two equal requests cannot both pass the
		// check for duplicates.
		if _, err := tx.Next("lock:start"); err != nil {
			return err
		}
		employeeID, after, err := prepare(tx)
		if err != nil {
			return err
		}
		year := calendar.Today(s.Now())[:4]
		number, err := tx.Next(fmt.Sprintf("case:%s-%s", caseType, year))
		if err != nil {
			return err
		}
		c := model.Case{Number: fmt.Sprintf("%s-%s-%04d", caseType, year, number), Type: caseType,
			Status: model.CaseRunning, EmployeeID: employeeID, CreatedAt: s.Now()}
		if err := tx.Cases.Insert(&c); err != nil {
			return err
		}
		w, err := s.newWork(tx, &c, actor)
		if err != nil {
			return err
		}
		if err := w.Log("", texts.LogCaseStarted, c.Number); err != nil {
			return err
		}
		if err := w.engine().Start(&w.Run); err != nil {
			return err
		}
		if err := after(w); err != nil {
			return err
		}
		return w.save()
	})
	if err == nil && s.Wake != nil {
		s.Wake()
	}
	return err
}

// waitsForHR reports whether HR must check the data of a new case first. Until
// then, T_Stamm or T2_Datum stays open, and nothing happens to any account.
func (a Actor) waitsForHR() bool { return a.token != nil && a.token.HRConfirmation }

func (w *work) firstTicket(element string) (model.Ticket, error) {
	return store.One(w.Tx.Tickets, store.Eq{"case_id": w.Case.ID, "element": element})
}

func (w *work) completeFirst(element string, values map[string]string, actor Actor) error {
	ticket, err := w.firstTicket(element)
	if err != nil {
		return err
	}
	return w.complete(ticket, values, actor)
}

// keepInput stores incomplete input on the open ticket, so that HR continues
// where the caller stopped. The IBAN stays on the employee only.
func (w *work) keepInput(element string, values map[string]string) error {
	ticket, err := w.firstTicket(element)
	if err != nil {
		return err
	}
	ticket.Data = withoutIBAN(values)
	ticket.DueAt = w.dueAt(element)
	return w.Tx.Tickets.Update(ticket)
}

// noOpenOnboarding prevents a second case for the same person and entry date.
func noOpenOnboarding(tx *store.Tx, actor Actor, values map[string]string) error {
	running, err := tx.Cases.Find(store.Eq{"type": model.Onboarding, "status": model.CaseRunning})
	if err != nil {
		return err
	}
	for _, c := range running {
		employee, err := tx.Employees.Get(c.EmployeeID)
		if err != nil {
			return err
		}
		if strings.EqualFold(employee.FirstName, values["firstName"]) && strings.EqualFold(employee.LastName, values["lastName"]) &&
			employee.EntryDate == model.Date(values["entryDate"]) {
			return caseConflict(tx, actor, c, texts.OnboardingExists, employee)
		}
	}
	return nil
}

// findEmployee looks for the person who leaves. A person with a running case
// cannot leave: the onboarding must end first, and one offboarding is enough.
func findEmployee(tx *store.Tx, actor Actor, values map[string]string) (employee model.Employee, err error) {
	where, field := store.Eq{"personnel_no": values["personnelNumber"]}, "personnelNumber"
	if values["personnelNumber"] == "" {
		where, field = store.Eq{"login": strings.ToLower(values["login"])}, "login"
	}
	if values[field] == "" {
		return employee, invalidField("personnelNumber", texts.PersonNeeded)
	}
	found, err := tx.Employees.Find(where)
	if err != nil {
		return employee, err
	}
	if len(found) == 0 {
		return employee, &Error{Code: NotFound, Field: field, Message: texts.PersonUnknown.With(values[field])}
	}
	employee = found[len(found)-1]
	if !actor.seesPerson(employee) {
		return model.Employee{}, &Error{Code: NotFound, Field: field, Message: texts.PersonUnknown.With(values[field])}
	}
	running, err := store.One(tx.Cases, store.Eq{"employee_id": employee.ID, "status": model.CaseRunning})
	if err == nil {
		return employee, caseConflict(tx, actor, running, texts.CaseExists, employee)
	}
	if !errors.Is(err, store.ErrNotFound) {
		return employee, err
	}
	if !employee.Active {
		return employee, fail(Conflict, texts.NotEmployed, employee.Name())
	}
	return employee, nil
}

func withoutIBAN(values map[string]string) map[string]string {
	kept := map[string]string{}
	for name, value := range values {
		if name != "iban" && value != "" {
			kept[name] = value
		}
	}
	return kept
}
