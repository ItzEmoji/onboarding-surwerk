package accounts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

func (d *fakeDirectory) Simulated() bool { return false }

func (d *fakeDirectory) Identity(_ context.Context, guid string) (directory.Identity, error) {
	if d.offline {
		return directory.Identity{}, errors.New("not reachable")
	}
	for _, person := range d.people {
		if person.GUID == guid {
			return person, nil
		}
	}
	return directory.Identity{}, directory.ErrNotFound
}

func TestLogin_WrongPasswords_PauseBeforeADLocksTheAccount(t *testing.T) {
	ctx := context.Background()
	s, d := setup(t)
	clock := now
	s.Now = func() time.Time { return clock }
	d.people["andre"] = directory.Identity{GUID: "guid-1", Login: "andre", Name: "André", Groups: []string{"GG_IT"}}

	// Spellings that AD treats alike share the limit, also at the same moment.
	var group sync.WaitGroup
	for i := range 20 {
		group.Go(func() {
			name := []string{"andre", "André", " ANDRE", "andre\u0301"}[i%4]
			_, err := s.Login(ctx, model.AccountDomain, name, "wrong", fmt.Sprintf("192.0.2.%d", i))
			if !errors.Is(err, ErrLogin) && !errors.Is(err, ErrTooManyAttempts) {
				t.Errorf("got error %v", err)
			}
		})
	}
	group.Wait()
	if d.asked != 4 {
		t.Errorf("Active Directory saw %d wrong passwords, want 4", d.asked)
	}
	if _, err := s.Login(ctx, model.AccountDomain, "andre", domainPassword, "192.0.2.99"); !errors.Is(err, ErrTooManyAttempts) {
		t.Errorf("right password during the pause: got error %v", err)
	}
	clock = clock.Add(30 * time.Minute)
	if _, err := s.Login(ctx, model.AccountDomain, "andre", domainPassword, "192.0.2.99"); err != nil {
		t.Errorf("after the pause: %v", err)
	}
}

func TestLogin_OneAddressCannotTryManyAccounts(t *testing.T) {
	ctx := context.Background()
	s, _ := setup(t)
	s.addLocal(t, "admin", model.RoleAdmin)
	for i := range 20 {
		// The last part of an IPv6 address is free to choose.
		if _, err := s.Login(ctx, model.AccountLocal, fmt.Sprintf("user%d", i), "wrong", fmt.Sprintf("2001:db8::%x", i+1)); !errors.Is(err, ErrLogin) {
			t.Fatalf("attempt %d: got error %v", i, err)
		}
	}
	if _, err := s.Login(ctx, model.AccountLocal, "admin", localPassword, "2001:db8::ffff"); !errors.Is(err, ErrTooManyAttempts) {
		t.Errorf("same network: got error %v, want ErrTooManyAttempts", err)
	}
	if _, err := s.Login(ctx, model.AccountLocal, "admin", localPassword, "192.0.2.1"); err != nil {
		t.Errorf("another address: %v", err)
	}
}

func TestCheckPassword(t *testing.T) {
	for _, password := range []string{"too-short", "", strings.Repeat("ab", 40), "Password2027!", "P@ssw0rd12345", "passwordpassword", "123456789012",
		"aaaaaaaaaaaaaa", "abababababab", "qwertzuiop12", "Mia.New-2027!!", "Surrwerk-2027"} {
		if CheckPassword("mia.new", password) == nil {
			t.Errorf("%q is accepted", password)
		}
	}
	for _, password := range []string{"quiet-river-lantern", "vier alte Fahrräder", "x7Kp-29ab-QQ3z", "passwords are hard to choose"} {
		if err := CheckPassword("mia.new", password); err != nil {
			t.Errorf("%q: %v", password, err)
		}
	}
}

func TestChangePassword(t *testing.T) {
	ctx := context.Background()
	s, _ := setup(t)
	user := s.addLocal(t, "mia")
	user.MustChangePassword = true
	s.update(t, func(tx *store.Tx) error { return tx.Users.Update(user) })
	const next = "seven green bicycles"
	var rule PasswordError
	if _, err := s.ChangePassword(ctx, user.ID, "192.0.2.1", "wrong", next); !errors.Is(err, ErrCurrentPassword) {
		t.Errorf("wrong current password: got error %v", err)
	}
	for _, bad := range []string{"short", localPassword} {
		if _, err := s.ChangePassword(ctx, user.ID, "192.0.2.1", localPassword, bad); !errors.As(err, &rule) {
			t.Errorf("new password %q: got error %v", bad, err)
		}
	}
	changed, err := s.ChangePassword(ctx, user.ID, "192.0.2.1", localPassword, next)
	if err != nil || changed.MustChangePassword || changed.SessionEpoch != user.SessionEpoch+1 {
		t.Errorf("changed = %+v (error %v)", changed, err)
	}
	if _, err := s.Login(ctx, model.AccountLocal, "mia", next, "192.0.2.1"); err != nil {
		t.Errorf("login with the new password: %v", err)
	}
}

func TestSync(t *testing.T) {
	ctx := context.Background()
	s, d := setup(t)
	d.people["lea"] = directory.Identity{GUID: "guid-1", Login: "lea", Name: "Lea Müller", Groups: []string{"GG_IT"}, Enabled: true}
	lea, err := s.Login(ctx, model.AccountDomain, "lea", domainPassword, "192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}
	s.update(t, func(tx *store.Tx) error { // has never logged in, so AD is not asked about it
		return Insert(tx, &model.User{Type: model.AccountDomain, Username: "new", Active: true})
	})
	sync := func(change func(*directory.Identity)) model.User {
		t.Helper()
		person := d.people["lea"]
		change(&person)
		d.people["lea"] = person
		if err := s.Sync(ctx); err != nil && !d.offline {
			t.Fatal(err)
		}
		var user model.User
		s.update(t, func(tx *store.Tx) (err error) { user, err = tx.Users.Get(lea.ID); return err })
		return user
	}
	if user := sync(func(p *directory.Identity) { p.Name, p.Groups = "Lea Kunz", []string{"GG_HR"} }); user.Name != "Lea Kunz" || !user.Has(model.RoleHR) || user.Has(model.RoleIT) {
		t.Errorf("after a change in AD: %+v", user)
	}
	d.offline = true
	if user := sync(func(p *directory.Identity) { p.Enabled = false }); !user.MayEnter() {
		t.Error("an unreachable directory took away the access")
	}
	d.offline = false
	user := sync(func(*directory.Identity) {})
	if user.MayEnter() || !user.Active || user.SessionEpoch != lea.SessionEpoch+1 {
		t.Errorf("disabled in AD: %+v", user)
	}
	if user = sync(func(*directory.Identity) {}); user.SessionEpoch != lea.SessionEpoch+1 {
		t.Error("a second run ended the sessions again")
	}
	if user = sync(func(p *directory.Identity) { p.Enabled = true }); !user.MayEnter() {
		t.Error("the account stays blocked although AD enabled it again")
	}
}

func TestOffboard_ClosesOnlyTheAccountOfThePerson(t *testing.T) {
	s, _ := setup(t)
	s.addLocal(t, "lea")
	s.update(t, func(tx *store.Tx) error {
		return errors.Join(tx.Users.Insert(&model.User{Type: model.AccountDomain, Key: "domain:guid-1", Username: "lea", Active: true}),
			tx.Users.Insert(&model.User{Type: model.AccountDomain, Key: "domain:guid-2", Username: "tim", Active: true}))
	})
	s.update(t, func(tx *store.Tx) error {
		results, err := Offboard(tx, "guid-1", "Lea")
		if len(results) != 2 || !strings.Contains(results[0], "Domain account lea: deactivated") || !strings.Contains(results[1], "Local account lea has the same") {
			t.Errorf("results = %q", results)
		}
		return err
	})
	s.update(t, func(tx *store.Tx) error {
		active, err := tx.Users.Find(store.Eq{"active": true})
		if len(active) != 2 || active[0].Type != model.AccountLocal || active[1].Username != "tim" {
			t.Errorf("active accounts: %+v", active)
		}
		return err
	})
}
