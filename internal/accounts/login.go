package accounts

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// ErrLogin is the same for an unknown name and a wrong password, so that
// nobody can find out which user names exist.
var ErrLogin = errors.New(texts.WrongLogin)

// maxPassword is the limit of bcrypt in bytes.
const maxPassword = 72

// unknownUser is compared when the user does not exist, so that the answer
// takes the same time.
var unknownUser, _ = bcrypt.GenerateFromPassword([]byte("nobody"), bcrypt.DefaultCost)

// HashPassword returns the bcrypt hash of a password.
func HashPassword(password string) (string, error) {
	if len([]rune(password)) < 8 || len(password) > maxPassword {
		return "", errors.New(texts.PasswordLength)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// DomainLogin reports whether people can log in with their AD password.
func (s *Service) DomainLogin(ctx context.Context) (bool, error) {
	values, err := s.settings(ctx)
	return values.Bool(settings.ADLogin), err
}

func (s *Service) settings(ctx context.Context) (values settings.Values, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		values, err = settings.Load(tx)
		return err
	})
	return values, err
}

// Login checks a password. The person has chosen the account type, and only
// that system sees the password: a local password never reaches AD.
func (s *Service) Login(ctx context.Context, accountType model.AccountType, username, password string) (model.User, error) {
	username = Name(username)
	// LDAP accepts an empty password as an anonymous login.
	if username == "" || password == "" {
		return model.User{}, ErrLogin
	}
	switch accountType {
	case model.AccountLocal:
		return s.localLogin(ctx, username, password)
	case model.AccountDomain:
		return s.domainLogin(ctx, username, password)
	}
	return model.User{}, ErrLogin
}

func (s *Service) localLogin(ctx context.Context, username, password string) (model.User, error) {
	var user model.User
	err := s.Store.View(ctx, func(tx *store.Tx) (err error) {
		user, err = store.One(tx.Users, store.Eq{"type": model.AccountLocal, "username": username})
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
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || user.PasswordHash == "" || !user.MayEnter() {
		return model.User{}, ErrLogin
	}
	err = s.Store.Update(ctx, func(tx *store.Tx) (err error) {
		if user, err = tx.Users.Lock(user.ID); err != nil {
			return err
		}
		user.LastLoginAt = s.Now()
		return tx.Users.Update(user)
	})
	return user, err
}

func (s *Service) domainLogin(ctx context.Context, username, password string) (model.User, error) {
	values, err := s.settings(ctx)
	if err != nil {
		return model.User{}, err
	}
	if !values.Bool(settings.ADLogin) {
		return model.User{}, ErrLogin
	}
	d, err := s.Directory(ctx)
	if err != nil {
		return model.User{}, err
	}
	identity, err := d.Login(ctx, username, password)
	if errors.Is(err, directory.ErrWrongPassword) {
		return model.User{}, ErrLogin
	}
	if err != nil {
		slog.Error("Sign-in through AD failed", "error", err)
		return model.User{}, errors.New(texts.DirectoryOffline)
	}
	mapped := mappedRoles(values.RolesByGroup(), identity.Groups)
	var user model.User
	err = s.Store.Update(ctx, func(tx *store.Tx) error {
		// Two first logins of the same person at the same time must not
		// create two accounts.
		if _, err := tx.Next("lock:admin"); err != nil {
			return err
		}
		var err error
		if user, err = findDomainUser(tx, identity); err != nil {
			return err
		}
		if user.ID == 0 {
			user.Type, user.Active, user.AutoCreated = model.AccountDomain, true, true
		}
		if !user.Active {
			return ErrLogin
		}
		synchronise(&user, identity, mapped)
		if !user.MayEnter() {
			return errors.New(texts.NoAccess)
		}
		user.LastLoginAt = s.Now()
		if user.ID == 0 {
			return tx.Users.Insert(&user)
		}
		return tx.Users.Update(user)
	})
	if err != nil {
		return model.User{}, err
	}
	return user, nil
}

// findDomainUser finds the account by its objectGUID, or the one that waits for
// the first login under this name. An empty user means that there is none.
func findDomainUser(tx *store.Tx, identity directory.Identity) (model.User, error) {
	user, err := store.One(tx.Users, store.Eq{"account_key": domainKey(identity.GUID)})
	if errors.Is(err, store.ErrNotFound) {
		user, err = store.One(tx.Users, store.Eq{"account_key": expectedKey(Name(identity.Login))})
	}
	if errors.Is(err, store.ErrNotFound) {
		return model.User{}, nil
	}
	return user, err
}

// synchronise copies what AD says about a person. Roles that an administrator
// gave by hand are in another field and stay.
func synchronise(user *model.User, identity directory.Identity, mapped []model.Role) {
	user.Key = domainKey(identity.GUID)
	user.Username, user.Name = Name(identity.Login), identity.Name
	user.Email, user.Department = identity.Email, identity.Department
	user.MappedRoles = mapped
}

func mappedRoles(mapping map[string]model.Role, groups []string) (roles []model.Role) {
	given := map[model.Role]bool{}
	for _, group := range groups {
		if role, ok := mapping[strings.ToLower(group)]; ok {
			given[role] = true
		}
	}
	for _, role := range model.AssignableRoles {
		if given[role] {
			roles = append(roles, role)
		}
	}
	return roles
}
