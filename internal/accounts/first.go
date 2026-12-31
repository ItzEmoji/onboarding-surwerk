package accounts

import (
	"context"
	"errors"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/password"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// EnsureAdmin creates a local administrator, or gives an existing local account
// the role and a new password. It returns the password. Only somebody with
// access to the server and its configuration file can run it.
func (s *Service) EnsureAdmin(ctx context.Context, username string) (string, error) {
	username = Name(username)
	if username == "" {
		return "", texts.NewError(texts.UserNameMissing)
	}
	generated := password.Current().Generate()
	hash, err := HashPassword(username, generated)
	if err != nil {
		return "", err
	}
	return generated, s.Store.Update(ctx, func(tx *store.Tx) error {
		user, err := store.One(tx.Users, store.Eq{"type": model.AccountLocal, "username": username})
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		user.Active, user.DirectoryDisabled = true, false
		SetPassword(&user, hash, true)
		if !user.Has(model.RoleAdmin) {
			user.Roles = append(user.Roles, model.RoleAdmin)
		}
		if user.ID != 0 {
			err = tx.Users.Update(user)
		} else {
			user.Type, user.Username, user.Name = model.AccountLocal, username, username
			err = Insert(tx, &user)
		}
		if err != nil {
			return err
		}
		return tx.Log.Insert(&model.LogEntry{At: s.Now(), Actor: texts.CommandLine.String(), Text: texts.AdminAccessCreated.With(username).String()})
	})
}
