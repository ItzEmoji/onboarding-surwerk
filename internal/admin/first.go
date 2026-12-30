package admin

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

func itoa(number int) string { return strconv.Itoa(number) }

func atoi(text string) int {
	number, _ := strconv.Atoi(text) // the form check has accepted the text
	return number
}

// EnsureAdmin creates an administrator, or gives an existing user the role and
// a new password. It returns the password. Only somebody with access to the
// server and its configuration file can run it.
func (s *Service) EnsureAdmin(ctx context.Context, username string) (string, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" {
		return "", errors.New(texts.UserNameMissing)
	}
	password := directory.NewPassword()
	hash, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	return password, s.Store.Update(ctx, func(tx *store.Tx) error {
		user, err := store.One(tx.Users, store.Eq{"username": username})
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		user.PasswordHash, user.Active = hash, true
		if !user.Has(model.RoleAdmin) {
			user.Roles = append(user.Roles, model.RoleAdmin)
		}
		if user.ID != 0 {
			err = tx.Users.Update(user)
		} else {
			user.Username, user.Name = username, username
			err = tx.Users.Insert(&user)
		}
		if err != nil {
			return err
		}
		return tx.Log.Insert(&model.LogEntry{At: s.Now(), Actor: texts.CommandLine, Text: texts.AdminAccessCreated + username})
	})
}
