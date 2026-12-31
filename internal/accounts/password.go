package accounts

import (
	"context"
	"errors"
	"slices"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/password"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// HashPassword checks a password and returns its bcrypt hash.
func HashPassword(username, next string) (string, error) {
	if err := password.Current().Check(username, next); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	return string(hash), err
}

// ErrCurrentPassword means that the person does not know the current password.
var ErrCurrentPassword = texts.NewError(texts.CurrentPasswordWrong)

// ChangePassword replaces the password of a local account and ends all its
// sessions. It returns the account, so that the caller can start a new session.
func (s *Service) ChangePassword(ctx context.Context, id int64, address, current, next string) (user model.User, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		user, err = tx.Users.Get(id)
		return err
	})
	if err != nil {
		return user, err
	}
	if user.Type != model.AccountLocal {
		return user, texts.NewError(texts.NoPasswordHere)
	}
	// Somebody at an unlocked computer must not be able to guess either.
	values, err := s.settings(ctx)
	if err != nil {
		return user, err
	}
	if _, err := s.limited(values, user.Type, user.Username, address, func() (model.User, error) {
		return s.checkLocal(ctx, user.Username, current)
	}); errors.Is(err, ErrLogin) {
		return user, ErrCurrentPassword
	} else if err != nil {
		return user, err
	}
	if current == next {
		return user, password.Error{Phrase: texts.PasswordUnchanged}
	}
	hash, err := HashPassword(user.Username, next)
	if err != nil {
		return user, err
	}
	checked := user.PasswordHash
	err = s.Store.Update(ctx, func(tx *store.Tx) (err error) {
		if user, err = tx.Users.Lock(id); err != nil {
			return err
		}
		if user.PasswordHash != checked || !user.MayEnter() { // changed in the meantime
			return ErrCurrentPassword
		}
		SetPassword(&user, hash, false)
		return errors.Join(tx.Users.Update(user),
			tx.Log.Insert(&model.LogEntry{At: s.Now(), Actor: user.Name, Text: texts.LogPasswordChanged.String()}))
	})
	return user, err
}

// SetPassword replaces the hash and ends all sessions. A password that somebody
// else knows works only until the first login.
func SetPassword(user *model.User, hash string, once bool) {
	user.PasswordHash, user.MustChangePassword = hash, once
	EndSessions(user)
}

// EndSessions ends all sessions of a person as soon as the user is saved.
func EndSessions(user *model.User) { user.SessionEpoch++ }

// Deactivate takes away the access of a person at once: sessions end as soon as
// the user is saved, and personal API tokens are revoked for good.
func Deactivate(tx *store.Tx, user *model.User) error {
	user.Active = false
	EndSessions(user)
	return revokePersonalTokens(tx, user.ID)
}

// Offboard deactivates the accounts of a person who leaves. A local account
// or an SSO account that nobody has linked is only reported if the login is the
// same: it may belong to somebody else.
func Offboard(tx *store.Tx, guid, login string) (results []string, err error) {
	login = Name(login)
	users, err := tx.Users.Find(nil)
	if err != nil {
		return nil, err
	}
	domain := func(user model.User) bool { return user.Key == domainKey(guid) || user.Key == expectedKey(login) }
	for _, user := range users {
		linked := user.LinkedTo != 0 && slices.ContainsFunc(users, func(other model.User) bool { return other.ID == user.LinkedTo && domain(other) })
		name, _, _ := strings.Cut(user.Username, "@")
		switch {
		case domain(user), linked:
			if user, err = tx.Users.Lock(user.ID); err != nil {
				return nil, err
			}
			err := Deactivate(tx, &user)
			if err := errors.Join(err, tx.Users.Update(user)); err != nil {
				return nil, err
			}
			results = append(results, texts.AppAccountClosed.With(user.Type.Label().String()+" "+user.Username).String())
		case user.Active && (user.Type == model.AccountLocal && user.Username == login || user.Type == model.AccountSSO && name == login):
			results = append(results, texts.AppAccountToCheck.With(user.Type.Label().String()+" "+user.Username).String())
		}
	}
	if results == nil {
		results = []string{texts.NoAppAccount.String()}
	}
	slices.Sort(results)
	return results, nil
}
