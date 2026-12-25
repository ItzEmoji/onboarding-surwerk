// Package admin contains everything around the process: login, users, master
// data and settings.
package admin

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/notify"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

// Service manages users, master data and settings.
type Service struct {
	Store     store.Store
	Secrets   *secret.Box
	Directory func(ctx context.Context) (directory.Directory, error)
	Mail      *notify.Service
	Now       func() time.Time
}

// ErrLogin is the same for an unknown name and a wrong password, so that
// nobody can find out which user names exist.
var ErrLogin = errors.New("Benutzername oder Passwort ist falsch")

// maxPassword is the limit of bcrypt in bytes.
const maxPassword = 72

// unknownUser is compared when the user does not exist, so that the answer
// takes the same time.
var unknownUser, _ = bcrypt.GenerateFromPassword([]byte("nobody"), bcrypt.DefaultCost)

// HashPassword returns the bcrypt hash of a password.
func HashPassword(password string) (string, error) {
	if len([]rune(password)) < 8 || len(password) > maxPassword {
		return "", errors.New("Das Passwort muss mindestens 8 und höchstens 72 Zeichen lang sein")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// Login checks the local password and, if it is switched on, the AD password.
func (s *Service) Login(ctx context.Context, username, password string) (model.User, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	// LDAP accepts an empty password as an anonymous login.
	if username == "" || password == "" {
		return model.User{}, ErrLogin
	}
	var user model.User
	var values settings.Values
	err := s.Store.View(ctx, func(tx *store.Tx) error {
		var err error
		if values, err = settings.Load(tx); err != nil {
			return err
		}
		user, err = store.One(tx.Users, store.Eq{"username": username})
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		return err
	})
	if err != nil {
		return user, err
	}
	hash := unknownUser
	if user.PasswordHash != "" {
		hash = []byte(user.PasswordHash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) == nil && user.Active && user.PasswordHash != "" {
		return user, nil
	}
	if !values.Bool(settings.ADLogin) || user.ID != 0 && !user.Active {
		return model.User{}, ErrLogin
	}
	return s.directoryLogin(ctx, values, user, username, password)
}

// directoryLogin checks the password against AD. The mapping from groups to
// roles can create a user and add roles; it never removes a role that an
// administrator gave.
func (s *Service) directoryLogin(ctx context.Context, values settings.Values, user model.User, username, password string) (model.User, error) {
	d, err := s.Directory(ctx)
	if err != nil {
		return model.User{}, err
	}
	groups, err := d.Login(ctx, username, password)
	if errors.Is(err, directory.ErrWrongPassword) {
		return model.User{}, ErrLogin
	}
	if err != nil {
		slog.Error("Anmeldung über AD fehlgeschlagen", "fehler", err)
		return model.User{}, errors.New("Active Directory ist nicht erreichbar. Lokale Benutzer können sich weiterhin anmelden.")
	}
	mapping := values.RolesByGroup()
	roles := slices.Clone(user.Roles)
	for _, group := range groups {
		if role, ok := mapping[strings.ToLower(group)]; ok && !slices.Contains(roles, role) {
			roles = append(roles, role)
		}
	}
	if user.ID == 0 && len(roles) == 0 {
		return model.User{}, errors.New("Ihr Konto hat noch keinen Zugang. Bitte wenden Sie sich an die Administration.")
	}
	if user.ID != 0 && len(roles) == len(user.Roles) {
		return user, nil
	}
	user.Roles = roles
	err = s.Store.Update(ctx, func(tx *store.Tx) error {
		if user.ID != 0 {
			return tx.Users.Update(user)
		}
		user.Username, user.Name, user.Active = username, username, true
		return tx.Users.Insert(&user)
	})
	return user, err
}

// User returns an active user by ID.
func (s *Service) User(ctx context.Context, id int64) (user model.User, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		user, err = tx.Users.Get(id)
		if err == nil && !user.Active {
			err = store.ErrNotFound
		}
		return err
	})
	return user, err
}
