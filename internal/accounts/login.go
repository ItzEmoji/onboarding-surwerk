package accounts

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// ErrLogin is the same for an unknown name and a wrong password, so that
// nobody can find out which user names exist.
var ErrLogin = texts.NewError(texts.WrongLogin)

// unknownUser is compared when the user does not exist, so that the answer
// takes the same time.
var unknownUser, _ = bcrypt.GenerateFromPassword([]byte("nobody"), bcrypt.DefaultCost)

func (s *Service) settings(ctx context.Context) (values settings.Values, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		values, err = settings.Load(tx)
		return err
	})
	return values, err
}

// countSignIn tells the metrics about an attempt.
func (s *Service) countSignIn(accountType model.AccountType, err error) {
	if s.SignedIn != nil {
		s.SignedIn(accountType, err == nil)
	}
}

// Login checks a password. The person has chosen the account type, and only
// that system sees the password: a local password never reaches AD. The address
// is where the request comes from.
func (s *Service) Login(ctx context.Context, accountType model.AccountType, username, password, address string) (user model.User, err error) {
	defer func() { s.countSignIn(accountType, err) }()
	username = Name(username)
	var check func(values settings.Values) (model.User, error)
	switch accountType {
	case model.AccountLocal:
		check = func(settings.Values) (model.User, error) { return s.localLogin(ctx, username, password) }
	case model.AccountDomain:
		check = func(values settings.Values) (model.User, error) {
			return s.domainLogin(ctx, values, username, password)
		}
	}
	values, err := s.settings(ctx)
	if err != nil {
		return model.User{}, err
	}
	// LDAP accepts an empty password as an anonymous login.
	if username == "" || password == "" || check == nil || accountType == model.AccountDomain && !values.Bool(settings.ADLogin) {
		return model.User{}, ErrLogin
	}
	user, err = s.limited(values, accountType, username, address, func() (model.User, error) { return check(values) })
	if err != nil {
		slog.Warn("Sign-in failed", "type", accountType, "user", s.knownName(ctx, accountType, username), "address", address, "reason", err)
		return model.User{}, err
	}
	slog.Info("Signed in", "type", accountType, "user", user.Username, "address", address)
	return user, nil
}

// limited runs a password check unless there were too many wrong passwords.
func (s *Service) limited(values settings.Values, accountType model.AccountType, username, address string, check func() (model.User, error)) (model.User, error) {
	account := limiterKey(accountType, username)
	refund, err := s.failed.reserve(s.Now(), values.Int(settings.LoginAttempts),
		time.Duration(values.Int(settings.LoginPause))*time.Minute, account, addressKey(address))
	if err != nil {
		return model.User{}, err
	}
	user, err := check()
	if !errors.Is(err, ErrLogin) {
		refund()
	}
	if err == nil {
		s.failed.forget(account)
	}
	return user, err
}

// knownName keeps text out of the log that is no user name. Some people type
// their password into the wrong field.
func (s *Service) knownName(ctx context.Context, accountType model.AccountType, username string) string {
	name := "(unknown)"
	_ = s.Store.View(ctx, func(tx *store.Tx) error {
		if _, err := store.One(tx.Users, store.Eq{"type": accountType, "username": username}); err == nil {
			name = username
		}
		return nil
	})
	return name
}

// checkLocal returns the local account if the password is right.
func (s *Service) checkLocal(ctx context.Context, username, password string) (model.User, error) {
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
	return user, nil
}

func (s *Service) localLogin(ctx context.Context, username, password string) (model.User, error) {
	checked, err := s.checkLocal(ctx, username, password)
	if err != nil {
		return checked, err
	}
	var user model.User
	err = s.Store.Update(ctx, func(tx *store.Tx) (err error) {
		if user, err = tx.Users.Lock(checked.ID); err != nil {
			return err
		}
		if user.PasswordHash != checked.PasswordHash || !user.MayEnter() { // changed in the meantime
			return ErrLogin
		}
		user.LastLoginAt = s.Now()
		return tx.Users.Update(user)
	})
	return user, err
}

func (s *Service) domainLogin(ctx context.Context, values settings.Values, username, password string) (model.User, error) {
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
		return model.User{}, texts.NewError(texts.DirectoryOffline)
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
		} else if user, err = tx.Users.Lock(user.ID); err != nil { // an offboarding may run right now
			return err
		}
		if !user.Active {
			return ErrLogin
		}
		synchronise(&user, identity, mapped)
		if !user.MayEnter() {
			return texts.NewError(texts.NoAccess)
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
	user.MappedRoles, user.DirectoryDisabled = mapped, false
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
