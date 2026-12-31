package tickets_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/demo"
	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// brokenDirectory is the simulation with faults that a test can switch on.
type brokenDirectory struct {
	directory.Simulation
	offline      bool // no answer at all
	staysEnabled bool // the account survives the lock
	calls        int
}

func (b *brokenDirectory) CreateAccount(ctx context.Context, person directory.Person) (directory.Account, error) {
	b.calls++
	if b.offline {
		return directory.Account{}, errors.New("LDAP server is not reachable")
	}
	return b.Simulation.CreateAccount(ctx, person)
}

func (b *brokenDirectory) Revoke(ctx context.Context, guid string) error {
	if b.staysEnabled {
		return nil
	}
	return b.Simulation.Revoke(ctx, guid)
}

type fixture struct {
	t         *testing.T
	ctx       context.Context
	now       time.Time
	service   *tickets.Service
	directory *brokenDirectory
	users     map[string]model.User
}

// setup returns a service with the sample data. The clock shows a Tuesday at
// 08:00, inside the badge window.
func setup(t *testing.T, devices int) *fixture {
	t.Helper()
	box, err := secret.NewBox(secret.NewKey())
	if err != nil {
		t.Fatal(err)
	}
	data := store.NewMemory()
	f := &fixture{t: t, ctx: context.Background(), now: time.Date(2027, 1, 12, 8, 0, 0, 0, calendar.Zone),
		directory: &brokenDirectory{Simulation: directory.Simulation{Store: data}}, users: map[string]model.User{}}
	f.service = &tickets.Service{Store: data, Secrets: box, Now: func() time.Time { return f.now },
		Directory: func(context.Context) (directory.Directory, error) { return f.directory, nil }}
	f.update(func(tx *store.Tx) error {
		if err := demo.Master(tx); err != nil {
			return err
		}
		users, err := tx.Users.Find(nil)
		for _, user := range users {
			f.users[user.Username] = user
		}
		return errors.Join(err, demo.Stock(tx, devices))
	})
	return f
}

func (f *fixture) update(fn func(*store.Tx) error) {
	f.t.Helper()
	if err := f.service.Store.Update(f.ctx, fn); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) as(username string) tickets.Actor { return tickets.As(f.users[username]) }

// script is a request with a service token that may do everything.
func (f *fixture) script() tickets.Actor {
	return tickets.ViaToken(model.APIToken{Kind: model.ServiceToken, Name: "Script", Permissions: model.Permissions}, f.users[demo.Admin])
}

func (f *fixture) onboard(input map[string]string) string {
	f.t.Helper()
	started, err := f.service.StartOnboarding(f.ctx, f.as("anna.keller"), input)
	if err != nil {
		f.t.Fatal(err)
	}
	return started.CaseNumber
}

func (f *fixture) view(caseNumber string) tickets.CaseView {
	f.t.Helper()
	view, err := f.service.Case(f.ctx, f.as(demo.Admin), caseNumber)
	if err != nil {
		f.t.Fatal(err)
	}
	return view
}

// ticket returns the newest ticket for an element.
func (f *fixture) ticket(caseNumber, element string) tickets.TicketRow {
	f.t.Helper()
	list := f.view(caseNumber).Tickets
	for _, ticket := range slices.Backward(list) {
		if ticket.Element == element {
			return ticket
		}
	}
	f.t.Fatalf("%s has no ticket for %s", caseNumber, element)
	return tickets.TicketRow{}
}

func (f *fixture) open(caseNumber string) (elements []string) {
	f.t.Helper()
	for _, ticket := range f.view(caseNumber).Tickets {
		if !ticket.Status.Closed() {
			elements = append(elements, ticket.Element)
		}
	}
	slices.Sort(elements)
	return elements
}

func (f *fixture) wantOpen(caseNumber string, want ...string) {
	f.t.Helper()
	slices.Sort(want)
	if got := f.open(caseNumber); !slices.Equal(got, want) {
		f.t.Fatalf("open tickets are %v, want %v", got, want)
	}
}

func (f *fixture) complete(username, caseNumber, element string, input map[string]string) error {
	f.t.Helper()
	return f.service.Complete(f.ctx, f.as(username), f.ticket(caseNumber, element).Number, input)
}

// do completes tickets with the sample answers and runs the due work.
func (f *fixture) do(caseNumber string, elements ...string) {
	f.t.Helper()
	for _, element := range elements {
		if err := f.complete(demo.Admin, caseNumber, element, demo.Answers(element, caseNumber, calendar.Today(f.now))); err != nil {
			f.t.Fatalf("%s: %v", element, err)
		}
		f.run()
	}
}

func (f *fixture) run() {
	f.t.Helper()
	// Twice: a finished job can start the next one.
	for range 2 {
		if err := f.service.RunDue(f.ctx); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *fixture) history(caseNumber string) string {
	var text strings.Builder
	for _, entry := range f.view(caseNumber).History {
		text.WriteString(entry.Actor + ": " + entry.Text + "\n")
	}
	return text.String()
}

func (f *fixture) wantHistory(caseNumber string, parts ...string) {
	f.t.Helper()
	history := f.history(caseNumber)
	for _, part := range parts {
		if !strings.Contains(history, part) {
			f.t.Errorf("the history does not mention %q:\n%s", part, history)
		}
	}
}

func wantCode(t *testing.T, err error, code tickets.Code) tickets.Error {
	t.Helper()
	var known *tickets.Error
	if !errors.As(err, &known) || known.Code != code {
		t.Fatalf("got error %v, want code %s", err, code)
	}
	return *known
}

func (f *fixture) state(caseNumber string) directory.State {
	f.t.Helper()
	var employee model.Employee
	err := f.service.Store.View(f.ctx, func(tx *store.Tx) error {
		c, err := store.One(tx.Cases, store.Eq{"number": caseNumber})
		if err != nil {
			return err
		}
		employee, err = tx.Employees.Get(c.EmployeeID)
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	state, err := f.directory.State(f.ctx, employee.ObjectGUID)
	if err != nil {
		f.t.Fatal(err)
	}
	return state
}

const entry = "2027-02-01"

// hired returns the case number of a complete onboarding.
func (f *fixture) hired(first string) string {
	f.t.Helper()
	number := f.onboard(demo.Person(first, "Brunner", "Administration", "2027-01-08"))
	f.do(number, "T_KST", "T_Konten", "T_Aufsetzen", "T_Rolle", "T_Einf", "T_Badge", "T_Kaffee", "T_Personal", "T_Begr")
	if status := f.view(number).Status; status != model.CaseDone {
		f.t.Fatalf("the onboarding has status %s, want done", status)
	}
	return number
}

func TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups(t *testing.T) {
	f := setup(t, 1)
	number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
	if number != "EIN-2027-0001" {
		t.Errorf("case number is %s, want EIN-2027-0001", number)
	}
	f.wantOpen(number, "T_Rolle", "T_KST", "T_Aufsetzen")
	f.do(number, "T_Rolle", "T_Einf")
	f.wantOpen(number, "T_KST", "T_Aufsetzen", "T_Badge")
	f.do(number, "T_Badge", "T_Kaffee", "T_KST", "T_Konten", "T_Aufsetzen")
	f.wantOpen(number, "T_Personal")
	f.do(number, "T_Personal")
	f.wantOpen(number) // waits for the first working day
	f.now = time.Date(2027, 2, 1, 7, 0, 0, 0, calendar.Zone)
	f.run()
	welcome := f.ticket(number, "T_Begr")
	if welcome.Assignee != "Lina Vogt" || welcome.Role != model.RoleIntroducer {
		t.Errorf("T_Begr went to %q (%s), want the introduction person Lina Vogt", welcome.Assignee, welcome.Role)
	}
	f.do(number, "T_Begr")
	if status := f.view(number).Status; status != model.CaseDone {
		t.Errorf("status is %s, want done", status)
	}
	state := f.state(number)
	if state.Login != "lea.mueller" || !state.Enabled || !slices.Equal(state.Groups, []string{"GG_Office", "GG_Printers"}) {
		t.Errorf("account = %+v, want lea.mueller enabled with the groups of the profile", state)
	}
	f.wantHistory(number, "Personnel number 10001", "Joining Development? No", "Devices in stock? Yes", "Transfer arrived? Yes")
}

func TestOnboarding_DevelopmentWithoutDevices_OrdersAndTrains(t *testing.T) {
	f := setup(t, 0)
	number := f.onboard(demo.Person("Noah", "Steiner", "Development", entry))
	f.wantOpen(number, "T_Rolle", "T_KST", "T_Budget")
	if err := f.complete("petra.wolf", number, "T_Rolle", map[string]string{"roleProfile": demo.VehicleProfile}); err != nil {
		t.Fatal(err)
	}
	f.do(number, "T_Einf", "T_NDA")
	if slices.Contains(f.open(number), "T_Badge") {
		t.Error("the badge ticket exists before the training")
	}
	f.do(number, "T_HV", "T_Budget")
	f.wantHistory(number, "Order B-"+number, "1 × Laptop, 1 × Mobile phone")
	f.wantOpen(number, "T_KST", "T_Badge", "I_Lieferung")
	f.do(number, "I_Lieferung", "T_Aufsetzen", "T_Badge", "T_Kaffee", "T_KST", "T_Konten")
	f.wantOpen(number, "T_Personal")
	if groups := f.state(number).Groups; !slices.Contains(groups, "GG_HighVoltage") {
		t.Errorf("groups are %v, want GG_Hochvolt after the training", groups)
	}
	badge, err := f.service.Ticket(f.ctx, f.as("beat.huber"), f.ticket(number, "T_Badge").Number)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(badge.Details, tickets.Detail{Label: "High-voltage area", Value: "Yes"}) {
		t.Errorf("badge details = %v, want high-voltage access", badge.Details)
	}
}

func TestOnboarding_OnlyOneDeviceMissing_OrdersOnlyThatOne(t *testing.T) {
	f := setup(t, 0)
	f.update(func(tx *store.Tx) error {
		return tx.Devices.Insert(&model.Device{Kind: model.Phone, Serial: "MT-1", Status: model.DeviceInStock})
	})
	number := f.onboard(demo.Person("Noah", "Steiner", "Administration", entry))
	f.do(number, "T_Budget")
	delivery, err := f.service.Ticket(f.ctx, f.as("reto.frei"), f.ticket(number, "I_Lieferung").Number)
	if err != nil {
		t.Fatal(err)
	}
	if len(delivery.Fields) != 2 || delivery.Fields[0].Name != "laptopModel" {
		t.Errorf("fields = %v, want model and serial number of the laptop only", delivery.Fields)
	}
}

func TestIBAN_InvalidNumberIsFlagged_AndOtherPathsContinue(t *testing.T) {
	f := setup(t, 1)
	input := demo.Person("Elif", "Yilmaz", "Finance", entry)
	input["iban"] = "CH9300762011623852958"
	started, err := f.service.StartOnboarding(f.ctx, f.as("anna.keller"), input)
	if err != nil {
		t.Fatal(err)
	}
	if len(started.Warnings) != 1 || !strings.Contains(started.Warnings[0], tickets.IBANWarning.String()) {
		t.Errorf("warnings = %v, want the IBAN marker", started.Warnings)
	}
	number := started.CaseNumber
	f.do(number, "T_KST", "T_Rolle", "T_Einf")
	f.wantOpen(number, "I_IBAN", "T_Aufsetzen", "T_Badge")
	if !f.view(number).IBANFlag {
		t.Error("the case is not marked")
	}
	// A wrong correction runs through the loop once more.
	if err := f.complete("monika.graf", number, "I_IBAN", map[string]string{"iban": "CH00"}); err != nil {
		t.Fatal(err)
	}
	f.wantOpen(number, "I_IBAN", "T_Aufsetzen", "T_Badge")
	f.do(number, "I_IBAN")
	f.wantOpen(number, "T_Konten", "T_Aufsetzen", "T_Badge")
	if f.view(number).IBANFlag {
		t.Error("the marker is still there after the correction")
	}
	f.wantHistory(number, "check failed (CH** **** 2958)", "Transfer arrived? No", "IBAN check passed (CH** **** 2957)")
	if strings.Contains(f.history(number), "00762011623852") {
		t.Error("the history contains an unmasked IBAN")
	}
}

// inEveryLanguage repeats a test, because the history hides lines by a word.
func inEveryLanguage(t *testing.T, test func(t *testing.T)) {
	t.Helper()
	t.Cleanup(func() { texts.Use(texts.English) })
	for _, language := range texts.Languages() {
		texts.Use(language)
		t.Run(language.Name(), test)
	}
}

func TestIBAN_IsHiddenFromOtherTeams(t *testing.T) {
	inEveryLanguage(t, func(t *testing.T) {
		f := setup(t, 1)
		input := demo.Person("Elif", "Yilmaz", "Finance", entry)
		input["iban"] = "CH00"
		number := f.onboard(input)
		for username, want := range map[string]bool{"anna.keller": true, "monika.graf": true, demo.Admin: true, "reto.frei": false, "hans.meier": false} {
			view, err := f.service.Case(f.ctx, f.as(username), number)
			if err != nil {
				t.Fatal(err)
			}
			mentioned := slices.ContainsFunc(view.Details, func(d tickets.Detail) bool { return d.Label == "IBAN" }) ||
				slices.ContainsFunc(view.History, func(e model.LogEntry) bool { return strings.Contains(e.Text, "IBAN") })
			if view.IBANFlag != want || mentioned != want {
				t.Errorf("%s: marker %t, IBAN mentioned %t, want %t", username, view.IBANFlag, mentioned, want)
			}
		}
	})
}

func TestReminder_B_Frist(t *testing.T) {
	messages := func(f *fixture) (list []model.Message) {
		f.update(func(tx *store.Tx) (err error) {
			list, err = tx.Messages.Find(nil)
			return err
		})
		return list
	}
	t.Run("fires ten working days before the entry and leaves the ticket open", func(t *testing.T) {
		f := setup(t, 1)
		number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
		f.now = time.Date(2027, 1, 17, 23, 59, 0, 0, calendar.Zone)
		f.run()
		if len(messages(f)) != 0 {
			t.Fatal("the reminder was sent too early")
		}
		f.now = f.now.Add(time.Minute)
		f.run()
		sent := messages(f)
		if len(sent) != 1 || !slices.Equal(sent[0].To, []string{"hans.meier@surrwerk.local"}) ||
			!slices.Equal(sent[0].Cc, []string{"anna.keller@surrwerk.local"}) || !strings.Contains(sent[0].Body, "Lea Müller") {
			t.Errorf("messages = %+v, want one to the supervisor with HR in copy", sent)
		}
		f.wantOpen(number, "T_Rolle", "T_KST", "T_Aufsetzen")
	})
	t.Run("does not fire when the profile was chosen in time", func(t *testing.T) {
		f := setup(t, 1)
		number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
		f.do(number, "T_Rolle")
		f.now = time.Date(2027, 1, 29, 8, 0, 0, 0, calendar.Zone)
		f.run()
		if len(messages(f)) != 0 {
			t.Error("a reminder was sent")
		}
	})
	t.Run("fires at once when the entry is near", func(t *testing.T) {
		f := setup(t, 1)
		f.onboard(demo.Person("Lea", "Müller", "Finance", "2027-01-15"))
		if len(messages(f)) != 1 {
			t.Error("no reminder although the deadline has passed")
		}
	})
}

func TestBadgeWindow_TicketAppearsWhenTheWindowOpens(t *testing.T) {
	f := setup(t, 1)
	f.now = time.Date(2027, 1, 15, 10, 0, 0, 0, calendar.Zone) // Friday, after the window
	number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
	f.do(number, "T_Rolle", "T_Einf")
	f.wantOpen(number, "T_KST", "T_Aufsetzen")
	f.now = time.Date(2027, 1, 18, 7, 0, 0, 0, calendar.Zone)
	f.run()
	f.wantOpen(number, "T_KST", "T_Aufsetzen", "T_Badge")
}

func TestOnboarding_OutsideDevelopment_RefusesHighVoltageProfile(t *testing.T) {
	f := setup(t, 1)
	number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
	for name, actor := range map[string]tickets.Actor{
		"supervisor": f.as("hans.meier"), "administrator": f.as(demo.Admin), "API": f.script(),
	} {
		t.Run(name, func(t *testing.T) {
			err := f.service.Complete(f.ctx, actor, f.ticket(number, "T_Rolle").Number, map[string]string{"roleProfile": demo.VehicleProfile})
			if known := wantCode(t, err, tickets.Invalid); known.Field != "roleProfile" {
				t.Errorf("the error names field %q, want roleProfile", known.Field)
			}
		})
	}
	f.wantOpen(number, "T_Rolle", "T_KST", "T_Aufsetzen")
}

// The profile gets the high-voltage flag after it was chosen, so the check in
// T_Rolle could not see it. The later checks must.
func TestOnboarding_WithoutTraining_RefusesWorkshopAccess(t *testing.T) {
	f := setup(t, 1)
	number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
	f.do(number, "T_Rolle")
	f.update(func(tx *store.Tx) error {
		profile, err := store.One(tx.RoleProfiles, store.Eq{"name": demo.OfficeProfile})
		profile.HighVoltage, profile.Workshop = true, true
		return errors.Join(err, tx.RoleProfiles.Update(profile))
	})
	f.do(number, "T_Einf")
	rights := f.ticket(number, "T_Rechte")
	if rights.Status != model.TicketFailed || !strings.Contains(rights.Error, "high-voltage training") {
		t.Errorf("T_Rechte is %s with error %q, want a failure that names the training", rights.Status, rights.Error)
	}
	if groups := f.state(number).Groups; len(groups) != 0 {
		t.Errorf("groups %v were granted", groups)
	}
	f.do(number, "T_Rechte") // a retry by the administrator changes nothing
	if status := f.ticket(number, "T_Rechte").Status; status != model.TicketFailed {
		t.Errorf("after the retry T_Rechte is %s, want failed", status)
	}
	badge, err := f.service.Ticket(f.ctx, f.as("beat.huber"), f.ticket(number, "T_Badge").Number)
	if err != nil {
		t.Fatal(err)
	}
	for _, detail := range badge.Details {
		if (detail.Label == "Workshop" || detail.Label == "High-voltage area") && !strings.HasPrefix(detail.Value, "Locked") {
			t.Errorf("the badge ticket says %s: %s", detail.Label, detail.Value)
		}
	}
}

func TestPermissions_EveryoneReadsButOnlyTheTeamChanges(t *testing.T) {
	f := setup(t, 1)
	number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
	finance := f.ticket(number, "T_KST").Number
	for username, own := range map[string]bool{"beat.huber": false, "petra.wolf": false, "monika.graf": true, demo.Admin: true} {
		view, err := f.service.Ticket(f.ctx, f.as(username), finance)
		if err != nil {
			t.Fatalf("%s cannot read the ticket: %v", username, err)
		}
		if view.Own != own || view.CanComplete != own {
			t.Errorf("%s: own %t, can complete %t, want %t", username, view.Own, view.CanComplete, own)
		}
	}
	wantCode(t, f.service.Complete(f.ctx, f.as("beat.huber"), finance, map[string]string{"costCenter": "1000"}), tickets.Forbidden)
	wantCode(t, f.service.Take(f.ctx, f.as("beat.huber"), finance), tickets.Forbidden)
	if _, err := f.service.AddComment(f.ctx, f.as("beat.huber"), tickets.CommentOn{Ticket: finance}, "Hello"); err != nil {
		t.Errorf("everybody may comment on what they can read: %v", err)
	}
	wantCode(t, f.service.Release(f.ctx, f.as("beat.huber"), finance), tickets.Forbidden)
	if _, err := f.service.Case(f.ctx, f.as("beat.huber"), number); err != nil {
		t.Errorf("Facility services cannot read a case in which it has no ticket yet: %v", err)
	}
	if rows, err := f.service.Cases(f.ctx, f.as("beat.huber"), number, "", ""); err != nil || len(rows) != 1 {
		t.Errorf("Facility services finds %d cases (error %v), want 1", len(rows), err)
	}
	// The other supervisor is not responsible for this person.
	wantCode(t, f.complete("petra.wolf", number, "T_Rolle", map[string]string{"roleProfile": demo.OfficeProfile}), tickets.Forbidden)
	_, err := f.service.StartOnboarding(f.ctx, f.as("reto.frei"), demo.Person("X", "Y", "Finance", entry))
	wantCode(t, err, tickets.Forbidden)
	wantCode(t, f.service.Cancel(f.ctx, f.as("anna.keller"), number, "Error"), tickets.Forbidden)
	for username, want := range map[string][]string{
		"monika.graf": {"T_KST"}, "reto.frei": {"T_Aufsetzen"}, "hans.meier": {"T_Rolle"}, "petra.wolf": nil, "beat.huber": nil, "anna.keller": nil,
	} {
		rows, err := f.service.Tickets(f.ctx, f.as(username), tickets.TicketFilter{})
		var got []string
		for _, row := range rows {
			got = append(got, row.Element)
		}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s sees %v (error %v), want %v", username, got, err, want)
		}
	}
}

// Hans Meier signs in with SSO. The ticket is addressed to the domain account.
func TestPermissions_LinkedSSOAccountCompletesPersonalTickets(t *testing.T) {
	f := setup(t, 1)
	number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
	f.users["linked"] = model.User{ID: 901, Type: model.AccountSSO, Name: "Hans Meier", LinkedTo: f.users["hans.meier"].ID, MappedRoles: []model.Role{model.RoleSupervisor}, Active: true}
	f.users["not linked"] = model.User{ID: 902, Type: model.AccountSSO, Name: "Hans Meier", MappedRoles: []model.Role{model.RoleSupervisor}, Active: true}
	profile := map[string]string{"roleProfile": demo.OfficeProfile}
	wantCode(t, f.complete("not linked", number, "T_Rolle", profile), tickets.Forbidden)
	if err := f.complete("linked", number, "T_Rolle", profile); err != nil {
		t.Errorf("the linked account cannot complete the ticket: %v", err)
	}
}

// Everyone may read every ticket, but the bank account stays with three roles.
func TestReading_KeepsTheIBANProtected(t *testing.T) {
	f := setup(t, 1)
	input := demo.Person("Elif", "Yilmaz", "Finance", entry)
	input["iban"] = "CH00"
	number := f.onboard(input)
	f.do(number, "T_KST")
	correction := f.ticket(number, "I_IBAN").Number
	if _, err := f.service.AddComment(f.ctx, f.as("monika.graf"), tickets.CommentOn{Ticket: correction}, "New number: CH93"); err != nil {
		t.Fatal(err)
	}
	for username, want := range map[string]bool{"anna.keller": true, "monika.graf": true, demo.Admin: true, "reto.frei": false, "hans.meier": false} {
		view, err := f.service.Ticket(f.ctx, f.as(username), correction)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{
			"number":   slices.ContainsFunc(view.Fields, func(field tickets.Field) bool { return field.Value != "" }),
			"result":   strings.Contains(view.Instruction, "failed"),
			"comments": len(view.Comments) > 0,
			"marker":   view.IBANFlag,
		}
		for name, seen := range got {
			if seen != want {
				t.Errorf("%s sees the %s: %t, want %t", username, name, seen, want)
			}
		}
	}
}

// Two people can open the same ticket at once. What one of them sees must not
// appear on the page of the other.
func TestReading_DoesNotShareFieldsBetweenPeople(t *testing.T) {
	f := setup(t, 1)
	input := demo.Person("Elif", "Yilmaz", "Finance", entry)
	input["iban"] = "CH00"
	number := f.onboard(input)
	f.do(number, "T_KST")
	correction := f.ticket(number, "I_IBAN").Number
	other, err := f.service.Ticket(f.ctx, f.as("reto.frei"), correction)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Ticket(f.ctx, f.as("monika.graf"), correction); err != nil {
		t.Fatal(err)
	}
	if value := other.Fields[0].Value; value != "" {
		t.Errorf("the page of IT got the IBAN %q from the page of Finance", value)
	}
}

func TestTicket_TakeAndRelease(t *testing.T) {
	f := setup(t, 1)
	number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
	ticket := f.ticket(number, "T_KST").Number
	if err := f.service.Take(f.ctx, f.as("monika.graf"), ticket); err != nil {
		t.Fatal(err)
	}
	if row := f.ticket(number, "T_KST"); row.Status != model.TicketInProgress || row.Assignee != "Monika Graf" {
		t.Errorf("after taking: %s, %q", row.Status, row.Assignee)
	}
	wantCode(t, f.service.Take(f.ctx, f.as(demo.Admin), ticket), tickets.Conflict)
	if err := f.service.Release(f.ctx, f.as("monika.graf"), ticket); err != nil {
		t.Fatal(err)
	}
	if row := f.ticket(number, "T_KST"); row.Status != model.TicketOpen || row.Assignee != "" {
		t.Errorf("after releasing: %s, %q", row.Status, row.Assignee)
	}
	wantCode(t, f.service.Take(f.ctx, f.as("hans.meier"), f.ticket(number, "T_Rolle").Number), tickets.Conflict)
}

func TestComplete_ChecksInputOnTheServer(t *testing.T) {
	f := setup(t, 0)
	number := f.onboard(demo.Person("Noah", "Steiner", "Development", entry))
	f.do(number, "T_Rolle", "T_Einf")
	cases := map[string]struct {
		element string
		input   map[string]string
		field   string
	}{
		"missing":         {"T_KST", nil, "costCenter"},
		"unknown choice":  {"T_KST", map[string]string{"costCenter": "9999"}, "costCenter"},
		"unknown field":   {"T_KST", map[string]string{"costCenter": "1000", "extra": "x"}, "extra"},
		"zero amount":     {"T_Budget", map[string]string{"amount": "0"}, "amount"},
		"bad date":        {"T_NDA", map[string]string{"ndaDate": "31.12.2026"}, "ndaDate"},
		"date in future":  {"T_NDA", map[string]string{"ndaDate": "2027-12-31"}, "ndaDate"},
		"text far longer": {"T_KST", map[string]string{"costCenter": strings.Repeat("x", 500)}, "costCenter"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			if known := wantCode(t, f.complete(demo.Admin, number, test.element, test.input), tickets.Invalid); known.Field != test.field {
				t.Errorf("the error names field %q, want %q", known.Field, test.field)
			}
		})
	}
	f.do(number, "T_KST")
	wantCode(t, f.complete(demo.Admin, number, "T_KST", map[string]string{"costCenter": "1000"}), tickets.Conflict)
}

func TestComplete_RejectsImplausibleText(t *testing.T) {
	f := setup(t, 0)
	number := f.onboard(demo.Person("Noah", "Steiner", "Development", entry))
	f.do(number, "T_Budget", "T_Rolle", "T_Einf", "T_NDA")
	delivery := func(field, value string) map[string]string {
		input := demo.Answers("I_Lieferung", number, "2027-01-12")
		input[field] = value
		return input
	}
	cases := map[string]struct {
		element, field string
		input          map[string]string
	}{
		"serial number is a word":       {"I_Lieferung", "laptopSerial", delivery("laptopSerial", "irgendetwas")},
		"serial number with spaces":     {"I_Lieferung", "laptopSerial", delivery("laptopSerial", "LT 1234")},
		"serial number too short":       {"I_Lieferung", "phoneSerial", delivery("phoneSerial", "A1")},
		"serial number too long":        {"I_Lieferung", "phoneSerial", delivery("phoneSerial", strings.Repeat("1", 31))},
		"same serial number twice":      {"I_Lieferung", "phoneSerial", delivery("phoneSerial", "lt-"+number)},
		"model without letters":         {"I_Lieferung", "laptopModel", delivery("laptopModel", "---")},
		"trainer with digits":           {"T_HV", "trainingBy", map[string]string{"trainingDate": "2027-01-12", "trainingBy": "Sven 123"}},
		"training more than a year ago": {"T_HV", "trainingDate", map[string]string{"trainingDate": "2020-01-12", "trainingBy": "Sven Arnold"}},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			if known := wantCode(t, f.complete(demo.Admin, number, test.element, test.input), tickets.Invalid); known.Field != test.field {
				t.Errorf("the error names field %q, want %q", known.Field, test.field)
			}
		})
	}
	if err := f.complete(demo.Admin, number, "I_Lieferung", delivery("laptopSerial", "pf-4k7x21")); err != nil {
		t.Fatal(err)
	}
	f.wantHistory(number, "serial number PF-4K7X21")
}

func TestStart_RejectsImplausibleMasterData(t *testing.T) {
	f := setup(t, 1)
	for name, test := range map[string]struct{ field, value string }{
		"digits in the name":    {"lastName", "Müller3"},
		"symbols as function":   {"function", "??"},
		"year mistyped":         {"entryDate", "2207-02-01"},
		"entry long ago":        {"entryDate", "2017-02-01"},
		"workload over maximum": {"workload", "120"},
	} {
		t.Run(name, func(t *testing.T) {
			input := demo.Person("Lea", "Müller", "Finance", entry)
			input[test.field] = test.value
			_, err := f.service.StartOnboarding(f.ctx, f.as("anna.keller"), input)
			if known := wantCode(t, err, tickets.Invalid); known.Field != test.field {
				t.Errorf("the error names field %q, want %q", known.Field, test.field)
			}
		})
	}
	for _, name := range []string{"D'Angelo", "Hohenstein-Gruber", "von der Mühll", "Łukasz", "St. Clair"} {
		if _, err := f.service.StartOnboarding(f.ctx, f.as("anna.keller"), demo.Person("Zoë", name, "Finance", entry)); err != nil {
			t.Errorf("the real name %q was rejected: %v", name, err)
		}
	}
}

func TestLDAPFailure_StopsOnlyItsPath_AndCanBeRetried(t *testing.T) {
	f := setup(t, 1)
	f.directory.offline = true
	number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
	f.do(number, "T_Rolle", "T_Einf")
	failed := f.ticket(number, "T_AD")
	if failed.Status != model.TicketFailed || failed.Role != model.RoleIT || !strings.Contains(failed.Error, "not reachable") {
		t.Errorf("T_AD = %+v, want a failed ticket for IT with the reason", failed.Ticket)
	}
	f.do(number, "T_Badge", "T_Kaffee", "T_KST", "T_Konten", "T_Aufsetzen")
	f.wantOpen(number, "T_AD")
	if f.directory.calls != 1 {
		t.Errorf("the step ran %d times without a retry", f.directory.calls)
	}
	f.directory.offline = false
	if err := f.complete("reto.frei", number, "T_AD", nil); err != nil {
		t.Fatal(err)
	}
	f.run()
	if status := f.ticket(number, "T_AD").Status; status != model.TicketDone {
		t.Errorf("T_AD is %s after the retry, want done", status)
	}
	f.wantOpen(number, "T_Personal")
}

func TestRestart_TimersAndInterruptedJobsContinue(t *testing.T) {
	f := setup(t, 1)
	number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
	for _, element := range []string{"T_Rolle", "T_Einf"} {
		if err := f.complete(demo.Admin, number, element, demo.Answers(element, number, "2027-01-12")); err != nil {
			t.Fatal(err)
		}
	}
	// The program stopped in the middle of T_AD.
	f.update(func(tx *store.Tx) error {
		job, err := store.One(tx.Jobs, store.Eq{"element": "T_AD"})
		job.Status = model.JobRunning
		return errors.Join(err, tx.Jobs.Update(job))
	})
	restarted := *f.service
	f.service = &restarted
	f.do(number, "T_Badge", "T_Kaffee", "T_KST", "T_Konten", "T_Aufsetzen", "T_Personal")
	f.now = time.Date(2027, 2, 1, 0, 0, 0, 0, calendar.Zone)
	f.run()
	f.wantOpen(number, "T_Begr")
}

func TestInitialPassword_IsShownOnceAndDeleted(t *testing.T) {
	f := setup(t, 1)
	number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
	f.do(number, "T_Rolle", "T_Einf", "T_Badge", "T_Kaffee", "T_KST", "T_Konten", "T_Aufsetzen")
	ticket := f.ticket(number, "T_Personal").Number
	wantCode(t, func() error { _, err := f.service.RevealPassword(f.ctx, f.users["monika.graf"], ticket); return err }(), tickets.Forbidden)
	password, err := f.service.RevealPassword(f.ctx, f.users["reto.frei"], ticket)
	if err != nil || len(password) < 12 {
		t.Fatalf("password has %d characters (error %v)", len(password), err)
	}
	_, err = f.service.RevealPassword(f.ctx, f.users["reto.frei"], ticket)
	wantCode(t, err, tickets.Conflict)
	if strings.Contains(f.history(number), password) {
		t.Error("the history contains the password")
	}
}

func TestOffboarding_EndsWithAuditRecord(t *testing.T) {
	f := setup(t, 1)
	hired := f.hired("Marco")
	started, err := f.service.StartOffboarding(f.ctx, f.as("anna.keller"),
		map[string]string{"login": "marco.brunner", "exitDate": "2027-01-31", "lastWorkDay": "2027-01-22"})
	if err != nil {
		t.Fatal(err)
	}
	number := started.CaseNumber
	if number != "AUS-2027-0001" {
		t.Errorf("case number is %s, want AUS-2027-0001", number)
	}
	f.wantOpen(number, "T2_Fin", "T2_Ablauf")
	f.do(number, "T2_Ablauf", "T2_Fin")
	f.now = time.Date(2027, 1, 22, 7, 0, 0, 0, calendar.Zone)
	f.run()
	f.wantOpen(number, "T2_Einzug")
	f.now = time.Date(2027, 1, 22, 17, 0, 0, 0, calendar.Zone)
	f.run()
	devices, err := f.service.Ticket(f.ctx, f.as("reto.frei"), f.ticket(number, "T2_Geraete").Number)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(devices.Details, func(d tickets.Detail) bool { return strings.Contains(d.Value, "LT-1001") }) {
		t.Errorf("details = %v, want the issued laptop", devices.Details)
	}
	if f.view(number).Audit != nil {
		t.Error("there is an audit record before the case is done")
	}
	f.do(number, "T2_Geraete", "T2_Einzug")
	view := f.view(number)
	if view.Status != model.CaseDone || view.Audit == nil {
		t.Fatalf("status %s, audit record %v", view.Status, view.Audit)
	}
	audit := view.Audit
	if audit.EmployeeName != "Marco Brunner" || audit.CaseNumber != number || audit.Enabled || !audit.Simulated ||
		!slices.Equal(audit.RemovedGroups, []string{"GG_Office", "GG_Printers"}) || !audit.DisabledAt.Equal(f.now) || audit.ReadBackAt.IsZero() {
		t.Errorf("audit record = %+v", audit)
	}
	if len(audit.Tickets) != 5 {
		t.Errorf("the audit record lists %d tickets, want 5", len(audit.Tickets))
	}
	for _, ticket := range audit.Tickets {
		if ticket.CompletedBy == "" || ticket.CompletedAt.IsZero() {
			t.Errorf("ticket %s has no name or time", ticket.Number)
		}
	}
	if state := f.state(hired); state.Enabled || len(state.Groups) != 0 {
		t.Errorf("account = %+v, want disabled without groups", state)
	}
	f.update(func(tx *store.Tx) error {
		stock, err := tx.Devices.Find(store.Eq{"status": model.DeviceInStock})
		if len(stock) != 2 {
			t.Errorf("%d devices are in stock, want both", len(stock))
		}
		return err
	})
	_, err = f.service.StartOffboarding(f.ctx, f.as("anna.keller"), map[string]string{"login": "marco.brunner"})
	wantCode(t, err, tickets.Conflict)
}

func TestOffboarding_ReadBackFailureBlocksCompletion(t *testing.T) {
	f := setup(t, 1)
	f.hired("Marco")
	started, err := f.service.StartOffboarding(f.ctx, f.script(),
		map[string]string{"personnelNumber": "10001", "exitDate": "2027-01-12", "lastWorkDay": "2027-01-11"})
	if err != nil {
		t.Fatal(err)
	}
	number := started.CaseNumber
	f.directory.staysEnabled = true
	f.run()
	f.do(number, "T2_Ablauf", "T2_Fin", "T2_Einzug")
	f.wantOpen(number, "T2_Sperren")
	if failed := f.ticket(number, "T2_Sperren"); failed.Status != model.TicketFailed || !strings.Contains(failed.Error, "does not confirm the lock") {
		t.Errorf("T2_Sperren is %s: %s", failed.Status, failed.Error)
	}
	f.directory.staysEnabled = false
	f.do(number, "T2_Sperren", "T2_Geraete")
	audit := f.view(number).Audit
	if audit == nil || !slices.Equal(audit.RemovedGroups, []string{"GG_Office", "GG_Printers"}) {
		t.Errorf("audit record = %+v, want the groups from before the first attempt", audit)
	}
}

func TestOffboarding_ChecksDatesAndPerson(t *testing.T) {
	f := setup(t, 1)
	f.hired("Marco")
	hr := f.as("anna.keller")
	_, err := f.service.StartOffboarding(f.ctx, hr, map[string]string{"login": "marco.brunner", "exitDate": "2027-01-30", "lastWorkDay": "2027-01-31"})
	if known := wantCode(t, err, tickets.Invalid); known.Field != "lastWorkDay" {
		t.Errorf("the error names field %q, want lastWorkDay", known.Field)
	}
	_, err = f.service.StartOffboarding(f.ctx, hr, map[string]string{"login": "marco.brunner", "exitDate": "2027-01-07", "lastWorkDay": "2027-01-07"})
	if known := wantCode(t, err, tickets.Invalid); known.Field != "lastWorkDay" {
		t.Errorf("leaving before the entry: the error names field %q, want lastWorkDay", known.Field)
	}
	_, err = f.service.StartOffboarding(f.ctx, hr, map[string]string{"login": "niemand"})
	wantCode(t, err, tickets.NotFound)
	_, err = f.service.StartOffboarding(f.ctx, hr, nil)
	wantCode(t, err, tickets.Invalid)
	started, err := f.service.StartOffboarding(f.ctx, hr, map[string]string{"login": "marco.brunner"})
	if err != nil {
		t.Fatal(err)
	}
	f.wantOpen(started.CaseNumber, "T2_Datum")
	_, err = f.service.StartOffboarding(f.ctx, hr, map[string]string{"login": "marco.brunner"})
	if known := wantCode(t, err, tickets.Conflict); known.CaseNumber != started.CaseNumber {
		t.Errorf("the conflict names %q, want %s", known.CaseNumber, started.CaseNumber)
	}
}

func TestStart_IncompleteData_GivesHRATicketWithTheInput(t *testing.T) {
	f := setup(t, 1)
	started, err := f.service.StartOnboarding(f.ctx, f.script(),
		map[string]string{"firstName": "Lea", "lastName": "Müller", "entryDate": entry, "supervisor": "unknown", "iban": demo.ValidIBAN})
	if err != nil {
		t.Fatal(err)
	}
	if started.PersonnelNo != "" || len(started.Warnings) != 1 {
		t.Errorf("started = %+v, want one warning and no personnel number yet", started)
	}
	view, err := f.service.Ticket(f.ctx, f.as("anna.keller"), started.CaseNumber+"-01")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, field := range view.Fields {
		values[field.Name] = field.Value
	}
	if view.Status != model.TicketOpen || values["entryDate"] != entry || values["supervisor"] != "unknown" || values["iban"] != demo.ValidIBAN {
		t.Errorf("ticket %s with values %v, want the supplied input", view.Status, values)
	}
	if err := f.complete("anna.keller", started.CaseNumber, "T_Stamm", demo.Person("Lea", "Müller", "Finance", entry)); err != nil {
		t.Fatal(err)
	}
	f.wantOpen(started.CaseNumber, "T_Rolle", "T_KST", "T_Aufsetzen")
	f.wantHistory(started.CaseNumber, "Alex Admin via API token “Script”")
}

func TestStart_RejectsMistakesAndDuplicates(t *testing.T) {
	f := setup(t, 1)
	api := f.script()
	bad := demo.Person("Lea", "Müller", "Finance", "1.2.2027")
	_, err := f.service.StartOnboarding(f.ctx, api, bad)
	wantCode(t, err, tickets.Invalid)
	_, err = f.service.StartOnboarding(f.ctx, api, map[string]string{"firstName": "Lea"})
	wantCode(t, err, tickets.Invalid)

	const callers = 5
	var group sync.WaitGroup
	numbers := make(chan string, callers)
	for range callers {
		group.Go(func() {
			started, err := f.service.StartOnboarding(f.ctx, api, demo.Person("Lea", "Müller", "Finance", entry))
			var known *tickets.Error
			if err == nil {
				numbers <- started.CaseNumber
			} else if !errors.As(err, &known) || known.CaseNumber != "EIN-2027-0001" {
				t.Errorf("got error %v, want a conflict with the existing case", err)
			}
		})
	}
	group.Wait()
	if len(numbers) != 1 {
		t.Errorf("%d equal requests started %d cases, want one", callers, len(numbers))
	}
}

func TestCancel_ReleasesDevicesAndListsCleanup(t *testing.T) {
	f := setup(t, 1)
	number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
	f.do(number, "T_Rolle", "T_Einf", "T_Badge")
	wantCode(t, f.service.Cancel(f.ctx, f.as(demo.Admin), number, " "), tickets.Invalid)
	if err := f.service.Cancel(f.ctx, f.as(demo.Admin), number, "Doppelt erfasst"); err != nil {
		t.Fatal(err)
	}
	view := f.view(number)
	if view.Status != model.CaseCancelled || view.CancelReason != "Doppelt erfasst" {
		t.Errorf("case is %s with reason %q", view.Status, view.CancelReason)
	}
	f.wantOpen(number)
	f.wantHistory(number, "Doppelt erfasst", "AD account lea.mueller", "Delete and collect the badge")
	if !f.state(number).Enabled {
		t.Error("cancelling changed the AD account")
	}
	if second := f.onboard(demo.Person("Noah", "Steiner", "Finance", entry)); !slices.Contains(f.open(second), "T_Aufsetzen") {
		t.Error("the reserved devices were not released")
	}
	f.now = f.now.AddDate(0, 3, 0)
	f.run()
	f.wantOpen(number)
}

func TestFireTimer_IsForAdministratorsAndRecorded(t *testing.T) {
	f := setup(t, 1)
	number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
	timers := f.view(number).Timers
	if len(timers) != 1 || timers[0].Element != "B_Frist" {
		t.Fatalf("waiting timers = %v, want B_Frist", timers)
	}
	wantCode(t, f.service.FireTimer(f.ctx, f.as("anna.keller"), number, timers[0].ID), tickets.Forbidden)
	if err := f.service.FireTimer(f.ctx, f.as(demo.Admin), number, timers[0].ID); err != nil {
		t.Fatal(err)
	}
	f.wantHistory(number, "triggered early", "Reminder to Hans Meier")
	wantCode(t, f.service.FireTimer(f.ctx, f.as(demo.Admin), number, timers[0].ID), tickets.Conflict)
}

func TestTickets_AreSortedByUrgencyAndMarkedOverdue(t *testing.T) {
	f := setup(t, 2)
	f.onboard(demo.Person("Lea", "Müller", "Finance", "2027-03-01"))
	urgent := f.onboard(demo.Person("Noah", "Steiner", "Finance", "2027-01-14"))
	rows, err := f.service.Tickets(f.ctx, f.as("monika.graf"), tickets.TicketFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].CaseNumber != urgent || !rows[0].Overdue || rows[1].Overdue {
		t.Errorf("rows = %+v, want the overdue ticket of %s first", rows, urgent)
	}
}

// Every step of the model must have a behaviour, otherwise a case gets stuck.
func TestEveryElementIsImplemented(t *testing.T) {
	f := setup(t, 0)
	visited := map[string]bool{}
	input := demo.Person("Noah", "Steiner", "Development", "2027-01-08")
	input["iban"] = ""
	number := f.onboard(input)
	f.do(number, "T_KST", "I_IBAN", "T_Konten", "T_Budget", "I_Lieferung", "T_Aufsetzen", "T_Rolle", "T_Einf", "T_NDA", "T_HV",
		"T_Badge", "T_Kaffee", "T_Personal", "T_Begr")
	started, err := f.service.StartOffboarding(f.ctx, f.script(), map[string]string{"personnelNumber": "10001"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.complete(demo.Admin, started.CaseNumber, "T2_Datum", map[string]string{"exitDate": "2027-01-11", "lastWorkDay": "2027-01-11"}); err != nil {
		t.Fatal(err)
	}
	f.run()
	f.do(started.CaseNumber, "T2_Fin", "T2_Ablauf", "T2_Einzug", "T2_Geraete")
	f.update(func(tx *store.Tx) error {
		tokens, err := tx.Tokens.Find(nil)
		for _, token := range tokens {
			visited[token.Element] = true
		}
		return err
	})
	for _, caseType := range []model.CaseType{model.Onboarding, model.Offboarding} {
		for _, element := range process.For(caseType).Elements {
			if !visited[element.ID] {
				t.Errorf("%s (%s) was never reached", element.ID, element.Name)
			}
		}
	}
}

func TestDemoData_LoadsCasesAtDifferentStages(t *testing.T) {
	f := setup(t, 0)
	fresh := *f.service
	fresh.Store = store.NewMemory()
	simulation := directory.Simulation{Store: fresh.Store}
	fresh.Directory = func(context.Context) (directory.Directory, error) { return simulation, nil }
	if err := demo.Load(f.ctx, &fresh); err != nil {
		t.Fatal(err)
	}
	rows, err := fresh.Tickets(f.ctx, f.script(), tickets.TicketFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var open []string
	for _, row := range rows {
		open = append(open, row.Element)
	}
	for _, want := range []string{"T_Stamm", "T_Rolle", "I_IBAN", "I_Lieferung"} {
		if !slices.Contains(open, want) {
			t.Errorf("no open ticket for %s in %v", want, open)
		}
	}
	finished, err := fresh.Cases(f.ctx, f.script(), "", string(model.Offboarding), string(model.CaseDone))
	if err != nil || len(finished) != 1 {
		t.Errorf("%d finished offboardings (error %v), want one", len(finished), err)
	}
}

// A repeated check would tell other teams that the first one has failed.
func TestIBAN_RepeatedCheckIsHiddenFromOtherTeams(t *testing.T) {
	inEveryLanguage(t, func(t *testing.T) {
		f := setup(t, 1)
		input := demo.Person("Elif", "Yilmaz", "Finance", entry)
		input["iban"] = "CH00"
		number := f.onboard(input)
		decision, _ := process.For(model.Onboarding).Element("G_Test")
		f.do(number, "T_KST")
		first := f.ticket(number, "I_IBAN").Number
		if err := f.complete("monika.graf", number, "I_IBAN", map[string]string{"iban": "CH00"}); err != nil {
			t.Fatal(err)
		}
		for username, want := range map[string]bool{"anna.keller": true, "monika.graf": true, demo.Admin: true, "reto.frei": false, "hans.meier": false} {
			view, err := f.service.Case(f.ctx, f.as(username), number)
			if err != nil {
				t.Fatal(err)
			}
			requests := 0
			for _, ticket := range view.Tickets {
				if ticket.Element == "I_IBAN" {
					requests++
				}
			}
			_, err = f.service.Ticket(f.ctx, f.as(username), first)
			got := map[string]bool{
				"answer of the decision": slices.ContainsFunc(view.History, func(e model.LogEntry) bool { return strings.Contains(e.Text, decision.Title().String()) }),
				"repeated request":       slices.ContainsFunc(view.History, func(e model.LogEntry) bool { return e.Element == "T_IBAN" }),
				"step that has run":      slices.ContainsFunc(view.Steps, func(s process.Step) bool { return s.ID == "T_Test" && s.State == process.StateDone }),
				"two tickets":            requests == 2,
				"first ticket":           err == nil,
			}
			for name, seen := range got {
				if seen != want {
					t.Errorf("%s sees the %s: %t, want %t", username, name, seen, want)
				}
			}
			if requests == 0 {
				t.Errorf("%s does not see that Finance has a ticket", username)
			}
		}
	})
}

// Everybody receives the message in the language of their own profile.
func TestNotifications_HaveTheLanguageOfTheRecipient(t *testing.T) {
	f := setup(t, 1)
	f.update(func(tx *store.Tx) error {
		users, err := tx.Users.Find(store.Eq{"username": "hans.meier"})
		if err != nil {
			return err
		}
		users[0].Language = "de"
		return tx.Users.Update(users[0])
	})
	number := f.onboard(demo.Person("Lea", "Müller", "Finance", entry))
	f.now = time.Date(2027, 1, 25, 8, 0, 0, 0, calendar.Zone) // after the deadline for the reminder
	if err := f.service.RunDue(f.ctx); err != nil {
		t.Fatal(err)
	}
	german := false
	f.update(func(tx *store.Tx) error {
		messages, err := tx.Messages.Find(nil)
		for _, message := range messages {
			for _, to := range message.To {
				if want := map[bool]string{true: "Guten Tag", false: "Hello"}[strings.HasPrefix(to, "hans.meier")]; !strings.Contains(message.Body, want) {
					t.Errorf("the message to %s does not contain %q: %s", to, want, message.Body)
				}
				german = german || strings.HasPrefix(to, "hans.meier")
			}
		}
		return err
	})
	if !german {
		t.Errorf("no message about %s went to the supervisor", number)
	}
}
