package accounts

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// External is a person whom the SSO provider has identified.
type External struct {
	Key           string // from SSOKey or EntraKey
	Username      string
	Name          string
	Email         string
	Department    string
	Groups        []string // app roles and groups
	GroupsMissing bool     // the person has too many groups for a token
}

// ErrNoAccess means that the provider knows the person, but this application
// gives no role to them.
var ErrNoAccess = texts.NewError(texts.NoAccess)

// ErrTooManyGroups explains why a mapping by groups did not work.
var ErrTooManyGroups = texts.NewError(texts.TooManyGroups)

// SSOKey identifies an account by issuer and subject. An issuer never contains
// the character #, so two different accounts cannot get the same key.
func SSOKey(issuer, subject string) string { return "sso:" + issuer + "#" + subject }

// EntraKey identifies an account of Entra ID by tenant ID and object ID.
func EntraKey(tenant, object string) string {
	return "sso:" + strings.ToLower(tenant) + "/" + strings.ToLower(object)
}

// SSOLogin signs in a person whom the provider has identified. Accounts are
// found only by their permanent identifier, never by name or email.
func (s *Service) SSOLogin(ctx context.Context, person External, address string) (user model.User, err error) {
	defer func() { s.countSignIn(model.AccountSSO, err) }()
	err = s.Store.Update(ctx, func(tx *store.Tx) error {
		// Two first logins of the same person must not create two accounts.
		if _, err := tx.Next("lock:admin"); err != nil {
			return err
		}
		values, err := settings.Load(tx)
		if err != nil {
			return err
		}
		user, err = store.One(tx.Users, store.Eq{"account_key": person.Key})
		if errors.Is(err, store.ErrNotFound) {
			user = model.User{Type: model.AccountSSO, Key: person.Key, Active: true, AutoCreated: true}
		} else if err != nil {
			return err
		} else if user, err = tx.Users.Lock(user.ID); err != nil { // an offboarding may run right now
			return err
		}
		user.Username, user.Name = clean(Name(person.Username), 100), clean(person.Name, 200)
		user.Email, user.Department = checkedEmail(person.Email), clean(person.Department, 200)
		user.MappedRoles = mappedRoles(values.RoleMapping(settings.SSORoles), person.Groups)
		if !user.MayEnter() {
			if user.Active && person.GroupsMissing {
				return ErrTooManyGroups
			}
			return ErrNoAccess
		}
		user.LastLoginAt = s.Now()
		if user.ID == 0 {
			return tx.Users.Insert(&user)
		}
		return tx.Users.Update(user)
	})
	if err != nil {
		slog.Warn("Sign-in failed", "type", model.AccountSSO, "user", person.Username, "address", address, "reason", err)
		return model.User{}, err
	}
	slog.Info("Signed in", "type", model.AccountSSO, "user", user.Username, "address", address)
	return user, nil
}

// clean keeps text of another system printable and short enough for its column.
func clean(text string, length int) string {
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text))
	if runes := []rune(text); len(runes) > length {
		text = string(runes[:length])
	}
	return text
}

// checkedEmail drops an address to which no message could be sent.
func checkedEmail(email string) string {
	if address, err := mail.ParseAddress(email); err != nil || address.Address != email || len(email) > 200 {
		return ""
	}
	return email
}

// Links returns the domain accounts that an administrator can link with an SSO account.
func Links(tx *store.Tx) ([]model.User, error) {
	return tx.Users.Find(store.Eq{"type": model.AccountDomain})
}

// ExternalKey returns the key of the account that SCIM calls externalID. The
// same person gets the same key at a sign-in.
func ExternalKey(issuer, externalID string) (string, error) {
	tenant, entra := settings.EntraTenant(issuer)
	switch {
	case issuer == "":
		return "", texts.NewError(texts.SSONeedsIssuer)
	case entra && !settings.IsGUID(externalID):
		return "", texts.NewError(texts.SCIMNeedsObjectID)
	case entra:
		return EntraKey(tenant, externalID), nil
	case externalID == "":
		return "", texts.NewError(texts.SCIMNeedsExternalID)
	}
	return SSOKey(issuer, externalID), nil
}

// ExternalID is the opposite of ExternalKey. It returns false for an account of
// another provider.
func ExternalID(issuer, key string) (string, bool) {
	prefix := SSOKey(issuer, "")
	if tenant, entra := settings.EntraTenant(issuer); entra {
		prefix = EntraKey(tenant, "")
	}
	return strings.CutPrefix(key, prefix)
}

// DisableAtSource closes an account because the identity system says so. Only
// the identity system can open it again.
func DisableAtSource(tx *store.Tx, user *model.User) error {
	user.DirectoryDisabled = true
	EndSessions(user)
	return revokePersonalTokens(tx, user.ID)
}

// ApplyGroups gives all SSO accounts the roles of their SCIM groups. The roles
// end when SCIM is switched off, because nobody updates the groups any more.
func ApplyGroups(tx *store.Tx, values settings.Values, now time.Time) error {
	groups, err := tx.SCIMGroups.Find(nil)
	if err != nil {
		return err
	}
	users, err := tx.Users.Find(store.Eq{"type": model.AccountSSO})
	if err != nil {
		return err
	}
	mapping := values.RoleMapping(settings.SSORoles)
	for _, user := range users {
		var names []string
		for _, group := range groups {
			if values.Bool(settings.SCIMEnabled) && slices.Contains(group.Members, user.ID) {
				names = append(names, group.Name, group.ExternalID)
			}
		}
		roles := mappedRoles(mapping, names)
		if slices.Equal(roles, user.GroupRoles) {
			continue
		}
		if user, err = tx.Users.Lock(user.ID); err != nil {
			return err
		}
		user.GroupRoles = roles
		var labels []string
		for _, role := range roles {
			labels = append(labels, role.Label().String())
		}
		if err := errors.Join(tx.Users.Update(user), tx.Log.Insert(&model.LogEntry{At: now, Actor: texts.System.String(),
			Text: texts.LogGroupRoles.With(user.Username, cmp.Or(strings.Join(labels, ", "), texts.EmptyValue.String())).String()})); err != nil {
			return err
		}
	}
	return nil
}

// CreateSCIMToken returns a token that is valid only for SCIM. If another token
// asks for it, the new one works neither longer nor from more addresses.
func (s *Service) CreateSCIMToken(ctx context.Context, owner model.User, parent *model.APIToken) (secret string, err error) {
	token := model.APIToken{Kind: model.SCIMToken, Name: "SCIM", ExpiresAt: s.Now().AddDate(0, 0, maxTokenDays)}
	if parent != nil {
		if !parent.ExpiresAt.IsZero() && parent.ExpiresAt.Before(token.ExpiresAt) {
			token.ExpiresAt = parent.ExpiresAt
		}
		token.AllowedFrom, token.Restrictions.DeniedFrom = parent.AllowedFrom, parent.Restrictions.DeniedFrom
	}
	return s.saveToken(ctx, owner, &token, func(*store.Tx) (texts.Phrase, error) { return texts.LogSCIMToken, nil })
}
