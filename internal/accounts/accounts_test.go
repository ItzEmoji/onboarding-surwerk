package accounts

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

var now = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

// fakeDirectory knows people by login name and counts the passwords it sees.
type fakeDirectory struct {
	directory.Directory
	people  map[string]directory.Identity
	asked   int
	offline bool
	mu      sync.Mutex
}

const domainPassword = "domain-password"

func (d *fakeDirectory) Login(_ context.Context, login, password string) (directory.Identity, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked++
	identity, ok := d.people[login]
	if !ok || password != domainPassword {
		return directory.Identity{}, directory.ErrWrongPassword
	}
	return identity, nil
}

// setup returns a service with login through AD switched on, where GG_IT gives
// the role IT and GG_HR the role HR.
func setup(t *testing.T) (*Service, *fakeDirectory) {
	t.Helper()
	d := &fakeDirectory{people: map[string]directory.Identity{}}
	s := &Service{Store: store.NewMemory(), Now: func() time.Time { return now },
		Directory: func(context.Context) (directory.Directory, error) { return d, nil }}
	s.update(t, func(tx *store.Tx) error {
		return errors.Join(tx.Settings.Insert(&model.Setting{Key: settings.ADLogin, Value: "true"}),
			tx.Settings.Insert(&model.Setting{Key: settings.GroupRoles, Value: "GG_IT=it\nGG_HR=hr"}))
	})
	return s, d
}

func (s *Service) update(t *testing.T, fn func(*store.Tx) error) {
	t.Helper()
	if err := s.Store.Update(context.Background(), fn); err != nil {
		t.Fatal(err)
	}
}

const localPassword = "quiet-river-lantern"

func (s *Service) addLocal(t *testing.T, username string, roles ...model.Role) model.User {
	t.Helper()
	hash, err := HashPassword(username, localPassword)
	if err != nil {
		t.Fatal(err)
	}
	user := model.User{Type: model.AccountLocal, Username: username, Name: username, PasswordHash: hash, Roles: roles, Active: true}
	s.update(t, func(tx *store.Tx) error { return Insert(tx, &user) })
	return user
}

func TestLogin_SameNameInBothTypes_StaysSeparate(t *testing.T) {
	ctx := context.Background()
	s, d := setup(t)
	d.people["reto.frei"] = directory.Identity{GUID: "guid-1", Login: "Reto.Frei", Name: "Reto Frei", Groups: []string{"GG_IT"}}
	local := s.addLocal(t, "reto.frei", model.RoleAdmin)

	domain, err := s.Login(ctx, model.AccountDomain, "reto.frei", domainPassword, "192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}
	if domain.ID == local.ID || domain.Has(model.RoleAdmin) || !domain.Has(model.RoleIT) || domain.Username != "reto.frei" {
		t.Errorf("the domain login returned %+v", domain)
	}
	if _, err := s.Login(ctx, model.AccountDomain, "reto.frei", localPassword, "192.0.2.1"); !errors.Is(err, ErrLogin) {
		t.Errorf("the local password works for the domain account: %v", err)
	}
	asked := d.asked
	if user, err := s.Login(ctx, model.AccountLocal, " Reto.Frei ", localPassword, "192.0.2.1"); err != nil || user.ID != local.ID || user.LastLoginAt != now {
		t.Errorf("local login = %+v (error %v)", user, err)
	}
	if _, err := s.Login(ctx, model.AccountLocal, "reto.frei", domainPassword, "192.0.2.1"); !errors.Is(err, ErrLogin) {
		t.Errorf("the domain password works for the local account: %v", err)
	}
	if d.asked != asked {
		t.Error("a local login sent the password to Active Directory")
	}
}

func TestDomainLogin_FollowsTheObjectGUIDAndTheMapping(t *testing.T) {
	ctx := context.Background()
	s, d := setup(t)
	d.people["lea"] = directory.Identity{GUID: "guid-1", Login: "lea", Name: "Lea Müller", Groups: []string{"gg_it"}}
	first, err := s.Login(ctx, model.AccountDomain, "lea", domainPassword, "192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}
	// An administrator adds a role; then Lea marries and changes the team.
	first.Roles = []model.Role{model.RoleFinance}
	s.update(t, func(tx *store.Tx) error { return tx.Users.Update(first) })
	d.people["lea.kunz"] = directory.Identity{GUID: "guid-1", Login: "lea.kunz", Name: "Lea Kunz", Department: "HR", Groups: []string{"GG_HR"}}
	renamed, err := s.Login(ctx, model.AccountDomain, "lea.kunz", domainPassword, "192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}
	if renamed.ID != first.ID || renamed.Name != "Lea Kunz" || renamed.Department != "HR" ||
		!slices.Equal(renamed.AllRoles(), []model.Role{model.RoleHR, model.RoleFinance}) {
		t.Errorf("after the change the account is %+v", renamed)
	}
	// Somebody else gets the old name. That is another person.
	d.people["lea"] = directory.Identity{GUID: "guid-2", Login: "lea", Name: "Lea Rossi", Groups: []string{"GG_IT"}}
	if other, err := s.Login(ctx, model.AccountDomain, "lea", domainPassword, "192.0.2.1"); err != nil || other.ID == first.ID || other.Has(model.RoleFinance) {
		t.Errorf("the new person got %+v (error %v)", other, err)
	}
}

func TestDomainLogin_NeedsAMappedGroupOrAnAdministrator(t *testing.T) {
	ctx := context.Background()
	s, d := setup(t)
	d.people["lina"] = directory.Identity{GUID: "guid-1", Login: "lina", Name: "Lina Vogt", Groups: []string{"GG_Other"}}
	refused := func(when string) {
		t.Helper()
		if _, err := s.Login(ctx, model.AccountDomain, "lina", domainPassword, "192.0.2.1"); err == nil || err.Error() != texts.NoAccess.String() {
			t.Errorf("%s: got error %v, want %q", when, err, texts.NoAccess.String())
		}
	}
	refused("without a mapped group")
	d.people["lina"] = directory.Identity{GUID: "guid-1", Login: "lina", Groups: []string{"GG_IT"}}
	user, err := s.Login(ctx, model.AccountDomain, "lina", domainPassword, "192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}
	d.people["lina"] = directory.Identity{GUID: "guid-1", Login: "lina"}
	refused("after leaving the group")

	// An account that an administrator created needs no role: such a person can
	// be an onboarding buddy.
	expected := model.User{Type: model.AccountDomain, Username: "beat", Name: "Beat", Active: true}
	s.update(t, func(tx *store.Tx) error { return Insert(tx, &expected) })
	d.people["beat"] = directory.Identity{GUID: "guid-3", Login: "Beat", Name: "Beat Huber"}
	if user, err = s.Login(ctx, model.AccountDomain, "beat", domainPassword, "192.0.2.1"); err != nil || user.ID != expected.ID || user.Key != "domain:guid-3" {
		t.Errorf("the prepared account became %+v (error %v)", user, err)
	}
	user.Active = false
	s.update(t, func(tx *store.Tx) error { return tx.Users.Update(user) })
	if _, err := s.Login(ctx, model.AccountDomain, "beat", domainPassword, "192.0.2.1"); !errors.Is(err, ErrLogin) {
		t.Errorf("a deactivated account: got error %v", err)
	}
}

func TestLogin_RefusesBeforeAskingAnybody(t *testing.T) {
	ctx := context.Background()
	s, d := setup(t)
	s.addLocal(t, "admin", model.RoleAdmin)
	for _, attempt := range []struct {
		accountType        model.AccountType
		username, password string
	}{{model.AccountDomain, "admin", ""}, {model.AccountDomain, "", "x"}, {model.AccountLocal, "admin", ""}, {"", "admin", localPassword}, {model.AccountSSO, "admin", localPassword}} {
		if _, err := s.Login(ctx, attempt.accountType, attempt.username, attempt.password, "192.0.2.1"); !errors.Is(err, ErrLogin) {
			t.Errorf("%+v: got error %v, want ErrLogin", attempt, err)
		}
	}
	s.update(t, func(tx *store.Tx) error {
		setting, err := store.One(tx.Settings, store.Eq{"name": settings.ADLogin})
		setting.Value = "false"
		return errors.Join(err, tx.Settings.Update(setting))
	})
	if _, err := s.Login(ctx, model.AccountDomain, "admin", localPassword, "192.0.2.1"); !errors.Is(err, ErrLogin) {
		t.Errorf("domain login is off: got error %v", err)
	}
	if d.asked != 0 {
		t.Errorf("Active Directory was asked %d times", d.asked)
	}
}

func TestInsert_ANameExistsOncePerType(t *testing.T) {
	s, _ := setup(t)
	s.addLocal(t, "admin")
	s.update(t, func(tx *store.Tx) error {
		if err := Insert(tx, &model.User{Type: model.AccountLocal, Username: "admin"}); !errors.Is(err, store.ErrConflict) {
			t.Errorf("second local account: got error %v, want ErrConflict", err)
		}
		if err := Insert(tx, &model.User{Type: model.AccountDomain, Username: "admin"}); err != nil {
			t.Errorf("domain account with the same name: %v", err)
		}
		return nil
	})
}

func TestKeepsAdministrator_OnlyALocalAccountCounts(t *testing.T) {
	s, _ := setup(t)
	admin := s.addLocal(t, "admin", model.RoleAdmin)
	s.update(t, func(tx *store.Tx) error {
		domain := model.User{Type: model.AccountDomain, Username: "boss", Roles: []model.Role{model.RoleAdmin}, Active: true}
		if err := Insert(tx, &domain); err != nil {
			return err
		}
		for name, change := range map[string]func(*model.User){
			"deactivated": func(u *model.User) { u.Active = false },
			"demoted":     func(u *model.User) { u.Roles = nil },
			"only mapped": func(u *model.User) { u.Roles, u.MappedRoles = nil, []model.Role{model.RoleAdmin} },
		} {
			changed := admin
			change(&changed)
			if err := KeepsAdministrator(tx, changed); !errors.Is(err, ErrLastAdministrator) {
				t.Errorf("%s: got error %v, want ErrLastAdministrator", name, err)
			}
		}
		domain.Active = false
		return KeepsAdministrator(tx, domain) // never the emergency access
	})
	second := s.addLocal(t, "second", model.RoleAdmin)
	second.Active = false
	s.update(t, func(tx *store.Tx) error { return KeepsAdministrator(tx, second) })
}
