package accounts

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

func TestOffboard_ClosesTheLinkedSSOAccount(t *testing.T) {
	s, _ := setup(t)
	s.update(t, func(tx *store.Tx) error {
		domain := model.User{Type: model.AccountDomain, Key: "domain:guid-1", Username: "lea", Active: true}
		err := tx.Users.Insert(&domain)
		return errors.Join(err,
			tx.Users.Insert(&model.User{Type: model.AccountSSO, Key: "sso:a#1", LinkedTo: domain.ID, Username: "l.meier@example.com", Roles: []model.Role{model.RoleHR}, Active: true}),
			tx.Users.Insert(&model.User{Type: model.AccountSSO, Key: "sso:a#2", Username: "lea@example.com", Active: true}),
			tx.Users.Insert(&model.User{Type: model.AccountSSO, Key: "sso:a#3", Username: "tim@example.com", Active: true}))
	})
	s.update(t, func(tx *store.Tx) error {
		results, err := Offboard(tx, "guid-1", "lea")
		all := strings.Join(results, "\n")
		if len(results) != 3 || !strings.Contains(all, "SSO account l.meier@example.com: deactivated") || !strings.Contains(all, "SSO account lea@example.com has the same") {
			t.Errorf("results = %q", results)
		}
		return err
	})
	if _, err := s.SSOLogin(context.Background(), External{Key: "sso:a#1", Username: "l.meier@example.com"}, "test"); !errors.Is(err, ErrNoAccess) {
		t.Errorf("sign-in after the offboarding: %v", err)
	}
}

func TestSSOLogin_CleansTextOfTheProvider(t *testing.T) {
	s, _ := setup(t)
	s.update(t, func(tx *store.Tx) error {
		return tx.Users.Insert(&model.User{Type: model.AccountSSO, Key: "sso:a#1", Username: "x", Roles: []model.Role{model.RoleHR}, Active: true})
	})
	user, err := s.SSOLogin(context.Background(), External{Key: "sso:a#1", Username: " Nora ", Name: "Nora\r\nFrey" + strings.Repeat("ü", 300), Email: "a@b.ch\r\nBcc: x@y.z"}, "test")
	if err != nil || user.Username != "nora" || !strings.HasPrefix(user.Name, "NoraFrey") || len([]rune(user.Name)) != 200 || user.Email != "" {
		t.Errorf("user = %+v, %v", user, err)
	}
}
