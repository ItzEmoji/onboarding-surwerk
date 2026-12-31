// Package demo contains the fictional sample data of Surrwerk AG. Demo mode
// and the tests use it.
package demo

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"golang.org/x/crypto/bcrypt"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// Password is the password of all demo users.
const Password = "demo"

// Admin is the user name of the demo administrator.
const Admin = "admin"

// Users has one person for every role. Lina Vogt has no team: she shows that
// any active user can be the introduction person.
var Users = []model.User{
	{Username: Admin, Name: "Alex Admin", Roles: []model.Role{model.RoleAdmin}},
	{Username: "anna.keller", Name: "Anna Keller", Roles: []model.Role{model.RoleHR}},
	{Username: "hans.meier", Name: "Hans Meier", Roles: []model.Role{model.RoleSupervisor}},
	{Username: "petra.wolf", Name: "Petra Wolf", Roles: []model.Role{model.RoleSupervisor}},
	{Username: "reto.frei", Name: "Reto Frei", Roles: []model.Role{model.RoleIT}},
	{Username: "beat.huber", Name: "Beat Huber", Roles: []model.Role{model.RoleFacility}},
	{Username: "monika.graf", Name: "Monika Graf", Roles: []model.Role{model.RoleFinance}},
	{Username: "sven.arnold", Name: "Sven Arnold", Roles: []model.Role{model.RoleDevelopment}},
	{Username: "lina.vogt", Name: "Lina Vogt"},
}

// The names of the sample profiles.
const (
	OfficeProfile  = "Office Standard"
	FinanceProfile = "Finance"
	VehicleProfile = "Vehicle Engineering"
)

var holidays = []model.Holiday{
	{Day: "2026-12-25", Name: "Christmas Day"}, {Day: "2026-12-26", Name: "St Stephen's Day"},
	{Day: "2027-01-01", Name: "New Year's Day"}, {Day: "2027-01-02", Name: "Berchtold Day"},
	{Day: "2027-03-26", Name: "Good Friday"}, {Day: "2027-03-29", Name: "Easter Monday"},
	{Day: "2027-05-06", Name: "Ascension Day"}, {Day: "2027-05-17", Name: "Whit Monday"},
	{Day: "2027-08-01", Name: "Swiss National Day"}, {Day: "2027-12-25", Name: "Christmas Day"},
	{Day: "2027-12-26", Name: "St Stephen's Day"}, {Day: "2028-01-01", Name: "New Year's Day"},
}

func insertAll[T any](table store.Table[T], rows []T) error {
	for _, row := range rows { // row is a copy, so the sample data stays unchanged
		// Loading the samples into a system that is already set up keeps what is there.
		if err := table.Insert(&row); err != nil && !errors.Is(err, store.ErrConflict) {
			return err
		}
	}
	return nil
}

// Master loads users, profiles and all other master data without any devices.
func Master(tx *store.Tx) error {
	// The lowest cost is enough for a password that is printed on the screen.
	hash, err := bcrypt.GenerateFromPassword([]byte(Password), bcrypt.MinCost)
	if err != nil {
		return err
	}
	users := slices.Clone(Users)
	for i := range users {
		users[i].Email = users[i].Username + "@surrwerk.local"
		users[i].Type, users[i].PasswordHash, users[i].Active = model.AccountLocal, string(hash), true
	}
	for _, insert := range []func() error{
		func() error {
			for _, user := range users {
				if err := accounts.Insert(tx, &user); err != nil && !errors.Is(err, store.ErrConflict) {
					return err
				}
			}
			return nil
		},
		func() error {
			return insertAll(tx.Departments, []model.Department{{Name: "Administration", Active: true},
				{Name: "Finance", Active: true}, {Name: "Development", IsDevelopment: true, Active: true}})
		},
		func() error {
			return insertAll(tx.Locations, []model.Location{{Name: "Headquarters", Active: true}, {Name: "North Plant", Active: true}})
		},
		func() error {
			return insertAll(tx.CostCenters, []model.CostCenter{{Number: "1000", Name: "Administration", Active: true},
				{Number: "2000", Name: "Finance", Active: true}, {Number: "3000", Name: "Development", Active: true}})
		},
		func() error {
			return insertAll(tx.RoleProfiles, []model.RoleProfile{
				{Name: OfficeProfile, Groups: []string{"GG_Office", "GG_Printers"}, Software: []string{"Office", "Teams"},
					Floors: []string{"Ground floor", "1st floor"}, Active: true},
				{Name: FinanceProfile, Groups: []string{"GG_Office", "GG_Finance"}, Software: []string{"Office", "ERP client"},
					Floors: []string{"Ground floor", "2nd floor"}, Active: true},
				{Name: VehicleProfile, Groups: []string{"GG_Development", "GG_Workshop", "GG_HighVoltage"},
					Software: []string{"Office", "CAD", "Diagnostic Suite"}, Floors: []string{"Ground floor", "Basement workshop"},
					Workshop: true, ChargingStation: true, HighVoltage: true, Active: true}})
		},
		func() error { return insertAll(tx.Holidays, holidays) },
	} {
		if err := insert(); err != nil {
			return err
		}
	}
	return nil
}

// Stock puts a number of laptops and phones into the inventory.
func Stock(tx *store.Tx, count int) error {
	for i := range count {
		if err := insertAll(tx.Devices, []model.Device{
			{Kind: model.Laptop, Model: "ThinkPad T14", Serial: fmt.Sprintf("LT-%04d", 1001+i), Status: model.DeviceInStock},
			{Kind: model.Phone, Model: "Pixel 9a", Serial: fmt.Sprintf("MT-%04d", 1001+i), Status: model.DeviceInStock},
		}); err != nil {
			return err
		}
	}
	return nil
}

// ValidIBAN is a well-formed number from the public documentation of the
// standard. It belongs to nobody.
const ValidIBAN = "CH9300762011623852957"

// Person returns complete master data for a new employee.
func Person(first, last, department string, entry model.Date) map[string]string {
	supervisor := "hans.meier"
	if department == "Development" {
		supervisor = "petra.wolf"
	}
	return map[string]string{"firstName": first, "lastName": last, "entryDate": string(entry), "function": "Administrative assistant",
		"department": department, "supervisor": supervisor, "workload": "80", "location": "Headquarters", "iban": ValidIBAN}
}

// Answers returns a valid input for every ticket. The serial number of ordered
// devices contains the case number, because it must be unique.
func Answers(element, caseNumber string, today model.Date) map[string]string {
	switch element {
	case "T_Rolle":
		return map[string]string{"roleProfile": OfficeProfile}
	case "T_Einf":
		return map[string]string{"introducer": "lina.vogt"}
	case "T_NDA":
		return map[string]string{"ndaDate": string(today)}
	case "T_HV":
		return map[string]string{"trainingDate": string(today), "trainingBy": "Sven Arnold"}
	case "T_Kaffee":
		return map[string]string{"workplace": "2nd floor, desk 14", "confirmed": "true"}
	case "T_Budget":
		return map[string]string{"amount": "2400"}
	case "I_Lieferung":
		return map[string]string{"laptopModel": "ThinkPad T14", "laptopSerial": "LT-" + caseNumber,
			"phoneModel": "Pixel 9a", "phoneSerial": "MT-" + caseNumber}
	case "T_KST":
		return map[string]string{"costCenter": "2000"}
	case "I_IBAN":
		return map[string]string{"iban": ValidIBAN}
	}
	return map[string]string{"confirmed": "true"}
}

type loader struct {
	ctx     context.Context
	service *tickets.Service
	admin   model.User
	hr      model.User
}

// Load fills an empty store with master data and cases at different stages.
func Load(ctx context.Context, service *tickets.Service) error {
	if err := service.Store.Update(ctx, Master); err != nil {
		return err
	}
	l := loader{ctx: ctx, service: service}
	err := service.Store.View(ctx, func(tx *store.Tx) (err error) {
		if l.admin, err = store.One(tx.Users, store.Eq{"type": model.AccountLocal, "username": Admin}); err != nil {
			return err
		}
		l.hr, err = store.One(tx.Users, store.Eq{"type": model.AccountLocal, "username": "anna.keller"})
		return err
	})
	if err != nil {
		return err
	}
	return l.cases()
}

func (l loader) cases() error {
	today := calendar.Today(l.service.Now())
	soon := calendar.Calendar{}.AddWorkdays(today, 25)
	past := calendar.Calendar{}.AddWorkdays(today, -40)

	// There are no devices yet, so this case has to order some.
	waiting, err := l.onboard(Person("Noah", "Steiner", "Development", soon))
	if err != nil {
		return err
	}
	if err := l.complete(waiting, "T_Budget", "T_KST"); err != nil {
		return err
	}
	if err := l.service.Store.Update(l.ctx, func(tx *store.Tx) error { return Stock(tx, 8) }); err != nil {
		return err
	}
	// Two people who already work here: one has left, one can still leave.
	for _, name := range []string{"Marco", "Sara"} {
		number, err := l.onboard(Person(name, "Brunner", "Administration", past))
		if err != nil {
			return err
		}
		if err := l.finish(number); err != nil {
			return err
		}
	}
	left, err := l.service.StartOffboarding(l.ctx, tickets.As(l.hr), map[string]string{
		"login": "marco.brunner", "exitDate": string(today), "lastWorkDay": string(calendar.Calendar{}.AddWorkdays(today, -1))})
	if err != nil {
		return err
	}
	if err := l.finish(left.CaseNumber); err != nil {
		return err
	}
	invalid := Person("Elif", "Yilmaz", "Finance", soon)
	invalid["iban"] = "CH9300762011623852958"
	flagged, err := l.onboard(invalid)
	if err != nil {
		return err
	}
	if err := l.complete(flagged, "T_KST"); err != nil {
		return err
	}
	if _, err := l.onboard(Person("Jürg", "Müller", "Administration", soon)); err != nil {
		return err
	}
	_, err = l.onboard(map[string]string{"firstName": "Chiara", "lastName": "Rossi", "entryDate": string(soon)})
	return err
}

func (l loader) onboard(input map[string]string) (string, error) {
	started, err := l.service.StartOnboarding(l.ctx, tickets.As(l.hr), input)
	return started.CaseNumber, err
}

func (l loader) complete(caseNumber string, elements ...string) error {
	for _, element := range elements {
		view, err := l.service.Case(l.ctx, tickets.As(l.admin), caseNumber)
		if err != nil {
			return err
		}
		for _, ticket := range view.Tickets {
			if ticket.Element == element && !ticket.Status.Closed() {
				if err := l.answer(ticket); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (l loader) answer(ticket tickets.TicketRow) error {
	return l.service.Complete(l.ctx, tickets.As(l.admin), ticket.Number,
		Answers(ticket.Element, ticket.CaseNumber, calendar.Today(l.service.Now())))
}

// finish completes everything that opens until the case is done.
func (l loader) finish(caseNumber string) error {
	for range 50 { // far more rounds than the process has steps
		if err := l.service.RunDue(l.ctx); err != nil {
			return err
		}
		view, err := l.service.Case(l.ctx, tickets.As(l.admin), caseNumber)
		if err != nil {
			return err
		}
		if view.Status != model.CaseRunning {
			return nil
		}
		for _, timer := range view.Timers {
			if timer.Element == "B_Frist" {
				continue
			}
			if err := l.service.FireTimer(l.ctx, tickets.As(l.admin), caseNumber, timer.ID); err != nil {
				return err
			}
		}
		for _, ticket := range view.Tickets {
			if !ticket.Status.Closed() {
				if err := l.answer(ticket); err != nil {
					return err
				}
			}
		}
	}
	return fmt.Errorf("case %s was not finished", caseNumber)
}
