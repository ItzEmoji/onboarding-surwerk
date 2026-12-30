package tickets_test

import (
	"testing"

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
