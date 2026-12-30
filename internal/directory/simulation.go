package directory

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

// Simulation pretends to be a directory. It logs every change it would make and
// keeps the accounts in the application's own storage, so that a simulated case
// survives a restart. It cannot open a network connection.
type Simulation struct{ Store store.Store }

const simulatedPrefix = "sim-"

// Simulated implements Directory.
func (Simulation) Simulated() bool { return true }

// Check implements Directory.
func (Simulation) Check(context.Context) error { return nil }

// CreateAccount implements Directory.
func (s Simulation) CreateAccount(ctx context.Context, person Person) (Account, error) {
	var account model.SimulatedAccount
	err := s.Store.Update(ctx, func(tx *store.Tx) error {
		var err error
		account, err = store.One(tx.Simulated, store.Eq{"employee_no": person.EmployeeNo})
		if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		account = model.SimulatedAccount{GUID: simulatedPrefix + strings.ToLower(rand.Text()), EmployeeNo: person.EmployeeNo,
			Name: person.FirstName + " " + person.LastName, Enabled: true}
		for number := 1; ; number++ {
			account.Login = LoginName(person.LoginPattern, person.FirstName, person.LastName, number)
			if err := tx.Simulated.Insert(&account); !errors.Is(err, store.ErrConflict) {
				return err
			}
		}
	})
	if err != nil {
		return Account{}, err
	}
	slog.Info("Simulation: create and enable AD account", "login", account.Login, "personnelNumber", person.EmployeeNo,
		"department", person.Department, "manager", person.ManagerLogin)
	return Account{GUID: account.GUID, Login: account.Login, Mail: account.Login + "@" + person.Domain,
		InitialPassword: NewPassword()}, nil
}

func (s Simulation) change(ctx context.Context, guid string, fn func(*model.SimulatedAccount)) error {
	return s.Store.Update(ctx, func(tx *store.Tx) error {
		account, err := findSimulated(tx, guid)
		if err != nil {
			return err
		}
		fn(&account)
		return tx.Simulated.Update(account)
	})
}

func findSimulated(tx *store.Tx, guid string) (model.SimulatedAccount, error) {
	account, err := store.One(tx.Simulated, store.Eq{"guid": guid})
	if errors.Is(err, store.ErrNotFound) {
		err = ErrNotFound
	}
	return account, err
}

// AddToGroups implements Directory.
func (s Simulation) AddToGroups(ctx context.Context, guid string, groups []string) error {
	return s.change(ctx, guid, func(account *model.SimulatedAccount) {
		for _, group := range groups {
			if !slices.Contains(account.Groups, group) {
				account.Groups = append(account.Groups, group)
				slog.Info("Simulation: add group", "login", account.Login, "group", group)
			}
		}
	})
}

// State implements Directory.
func (s Simulation) State(ctx context.Context, guid string) (state State, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		account, err := findSimulated(tx, guid)
		state = State{account.Login, account.Enabled, account.Groups}
		return err
	})
	return state, err
}

// Revoke implements Directory.
func (s Simulation) Revoke(ctx context.Context, guid string) error {
	return s.change(ctx, guid, func(account *model.SimulatedAccount) {
		slog.Info("Simulation: disable account and remove groups", "login", account.Login, "groups", account.Groups)
		account.Enabled, account.Groups = false, nil
	})
}

// FindUsers implements Directory. It searches the users of the application.
func (s Simulation) FindUsers(ctx context.Context, text string) (found []Entry, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		users, err := tx.Users.Find(store.Eq{"active": true})
		for _, user := range users {
			if contains(user.Name+" "+user.Username, text) {
				found = append(found, Entry{user.Name, user.Username})
			}
		}
		return err
	})
	return found, err
}

// FindGroups implements Directory. It searches the groups of the role profiles.
func (s Simulation) FindGroups(ctx context.Context, text string) (found []Entry, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		profiles, err := tx.RoleProfiles.Find(nil)
		for _, profile := range profiles {
			for _, group := range profile.Groups {
				entry := Entry{group, group}
				if contains(group, text) && !slices.Contains(found, entry) {
					found = append(found, entry)
				}
			}
		}
		return err
	})
	return found, err
}

func contains(text, part string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(part))
}

// Login implements Directory. Simulated accounts have no password.
func (Simulation) Login(context.Context, string, string) (Identity, error) {
	return Identity{}, ErrWrongPassword
}

// Identity implements Directory. Nobody logs in with a simulated account.
func (Simulation) Identity(context.Context, string) (Identity, error) {
	return Identity{}, ErrNotFound
}
