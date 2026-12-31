// Package accounts knows who may use the application: the three account types,
// their login, and where the roles of a person come from.
package accounts

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// Service manages the accounts of the application.
type Service struct {
	Store     store.Store
	Directory func(ctx context.Context) (directory.Directory, error)
	Now       func() time.Time
	// SignedIn and Synced count for the metrics. Both can be nil.
	SignedIn func(accountType model.AccountType, success bool)
	Synced   func()
	failed   limiter
	refused  refusals
}

// ErrLastAdministrator protects the emergency access: a local administrator can
// log in even if Active Directory and the SSO provider fail.
var ErrLastAdministrator = texts.NewError(texts.LastAdministrator)

// The key of an account consists of its type and its permanent identifier, so
// accounts of different types never meet, even if they have the same name.
func localKey(id int64) string     { return "local:" + strconv.FormatInt(id, 10) }
func domainKey(guid string) string { return "domain:" + guid }

// expectedKey belongs to a domain account whose objectGUID is not known yet:
// an administrator created it before the first login, or an older version did.
func expectedKey(username string) string { return "domain:name=" + username }

// Name brings a user name to the form in which it is stored.
func Name(username string) string { return strings.ToLower(strings.TrimSpace(username)) }

// Insert saves a new local account, or a domain account for somebody who has
// not logged in yet. A name can exist only once per type.
func Insert(tx *store.Tx, user *model.User) error {
	if err := CheckName(tx, *user); err != nil {
		return err
	}
	if user.Type == model.AccountDomain {
		user.Key = expectedKey(user.Username)
		return tx.Users.Insert(user)
	}
	if err := tx.Users.Insert(user); err != nil {
		return err
	}
	user.Key = localKey(user.ID)
	return tx.Users.Update(*user)
}

// CheckName returns store.ErrConflict if another account of the same type has
// the name.
func CheckName(tx *store.Tx, user model.User) error {
	same, err := tx.Users.Find(store.Eq{"type": user.Type, "username": user.Username})
	for _, other := range same {
		if other.ID != user.ID {
			return store.ErrConflict
		}
	}
	return err
}

func isEmergencyAdmin(user model.User) bool {
	return user.Type == model.AccountLocal && user.Active && user.PasswordHash != "" && slices.Contains(user.Roles, model.RoleAdmin)
}

// KeepsAdministrator refuses a change that would take away the last active
// local administrator. Call it before the change is saved.
func KeepsAdministrator(tx *store.Tx, changed model.User) error {
	before, err := tx.Users.Get(changed.ID)
	if err != nil {
		return err
	}
	if !isEmergencyAdmin(before) || isEmergencyAdmin(changed) {
		return nil
	}
	exists, err := hasAdministrator(tx, changed.ID)
	if err == nil && !exists {
		err = ErrLastAdministrator
	}
	return err
}

func hasAdministrator(tx *store.Tx, except int64) (bool, error) {
	users, err := tx.Users.Find(store.Eq{"type": model.AccountLocal, "active": true})
	return slices.ContainsFunc(users, func(user model.User) bool { return user.ID != except && isEmergencyAdmin(user) }), err
}

// HasAdministrator reports whether an active local administrator exists.
func (s *Service) HasAdministrator(ctx context.Context) (exists bool, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		exists, err = hasAdministrator(tx, 0)
		return err
	})
	return exists, err
}

// SessionLimits say when a login ends.
type SessionLimits struct{ Idle, Lifetime time.Duration }

// User returns an account by ID if it may still use the application, and how
// long its sessions last.
func (s *Service) User(ctx context.Context, id int64) (user model.User, limits SessionLimits, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		values, err := settings.Load(tx)
		if err != nil {
			return err
		}
		limits = SessionLimits{time.Duration(values.Int(settings.SessionIdle)) * time.Minute, time.Duration(values.Int(settings.SessionHours)) * time.Hour}
		user, err = tx.Users.Get(id)
		if err == nil && !user.MayEnter() {
			err = store.ErrNotFound
		}
		return err
	})
	return user, limits, err
}
