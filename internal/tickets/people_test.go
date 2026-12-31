package tickets_test

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/demo"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

func TestSupervisor_TwoAccountsWithOneName_NeedTheType(t *testing.T) {
	f := setup(t, 0)
	f.update(func(tx *store.Tx) error {
		return tx.Users.Insert(&model.User{Type: model.AccountDomain, Key: "domain:guid-1", Username: "hans.meier", Name: "Hans Meier-Kunz",
			MappedRoles: []model.Role{model.RoleSupervisor}, Active: true})
	})
	input := demo.Person("Lea", "Müller", "Administration", "2027-02-15")
	// The bare name could be either person, so it must not start the case silently.
	if started, err := f.service.StartOnboarding(f.ctx, f.as("anna.keller"), input); err == nil && f.ticket(started.CaseNumber, "T_Stamm").Status.Closed() {
		t.Error("the case started although the supervisor was not clear")
	} else if err != nil && !isInvalid(err) {
		t.Fatal(err)
	}
	input = demo.Person("Tim", "Weber", "Administration", "2027-02-15")
	input["supervisor"] = "domain:hans.meier"
	if got := f.ticket(f.onboard(input), "T_Rolle").Assignee; got != "Hans Meier-Kunz" {
		t.Errorf("the ticket belongs to %q, want the domain account", got)
	}
}

func isInvalid(err error) bool {
	problem, ok := err.(*tickets.Error)
	return ok && problem.Code == tickets.Invalid
}

func TestOffboarding_ClosesTheAccountHere_EvenIfADFails(t *testing.T) {
	f := setup(t, 1)
	f.hired("Marco")
	user := model.User{Type: model.AccountDomain, Key: "domain:name=marco.brunner", Username: "marco.brunner", Name: "Marco Brunner",
		Roles: []model.Role{model.RoleIT}, Active: true}
	f.update(func(tx *store.Tx) error { return tx.Users.Insert(&user) })
	access := accounts.Service{Store: f.service.Store, Now: f.service.Now}
	secret, err := access.CreateToken(f.ctx, user, model.APIToken{Kind: model.PersonalToken, Name: "Script", Permissions: model.Permissions, ExpiresAt: f.now.AddDate(0, 0, 90)})
	if err != nil {
		t.Fatal(err)
	}
	started, err := f.service.StartOffboarding(f.ctx, f.as("anna.keller"),
		map[string]string{"login": "marco.brunner", "exitDate": "2027-01-12", "lastWorkDay": "2027-01-11"})
	if err != nil {
		t.Fatal(err)
	}
	number := started.CaseNumber
	f.directory.staysEnabled = true
	f.run()
	f.do(number, "T2_Ablauf", "T2_Fin", "T2_Einzug")
	f.wantOpen(number, "T2_Sperren")
	f.update(func(tx *store.Tx) error {
		now, err := tx.Users.Get(user.ID)
		if now.MayEnter() || now.SessionEpoch == user.SessionEpoch {
			t.Errorf("the person can still sign in: %+v", now)
		}
		return err
	})
	if _, _, err := access.Authenticate(f.ctx, secret, netip.Addr{}); !errors.Is(err, accounts.ErrToken) {
		t.Errorf("the personal token still works: %v", err)
	}
	f.directory.staysEnabled = false
	f.do(number, "T2_Sperren", "T2_Geraete")
	if audit := f.view(number).Audit; audit == nil || len(audit.AppAccounts) != 1 || audit.AppAccounts[0] != "Domain account marco.brunner: deactivated, sessions ended, personal API tokens revoked" {
		t.Errorf("audit record = %+v", audit)
	}
	f.wantHistory(number, "Access to this application: Domain account marco.brunner")
}
