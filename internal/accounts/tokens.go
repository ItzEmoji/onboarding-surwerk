package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

const (
	// tokenPrefix lets people and secret scanners recognise a token.
	tokenPrefix = "swt_"
	// DefaultTokenDays is the suggested validity of a new token.
	DefaultTokenDays = 90
	maxTokenDays     = 365
	maxTokenName     = 60
)

// TokenError is a problem with the data of a new token.
type TokenError struct {
	Field   string
	Message texts.Phrase
}

// Error returns the message in English, for the server log.
func (e *TokenError) Error() string { return e.Message.In(texts.English) }

// In returns the message for the user.
func (e *TokenError) In(l texts.Language) string { return e.Message.In(l) }

// Errors of Authenticate.
var (
	ErrToken        = texts.NewError(texts.TokenInvalid)
	ErrTokenAddress = texts.NewError(texts.TokenAddressRefused)
)

// NewSecret returns a new token with 256 bits of randomness.
func NewSecret() string {
	random := make([]byte, 32)
	_, _ = rand.Read(random) // never fails, see its documentation
	return tokenPrefix + base64.RawURLEncoding.EncodeToString(random)
}

// hashSecret needs no salt and no slow function, unlike a password: nobody can
// guess 256 random bits.
func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// CreateToken checks and stores a new token. The secret is returned only here.
func (s *Service) CreateToken(ctx context.Context, owner model.User, token model.APIToken, days int) (secret string, err error) {
	token.Name = strings.TrimSpace(token.Name)
	switch {
	case token.Name == "" || utf8.RuneCountInString(token.Name) > maxTokenName || strings.ContainsFunc(token.Name, unicode.IsControl):
		return "", &TokenError{"name", texts.TokenNameRule}
	case len(token.Permissions) == 0:
		return "", &TokenError{"", texts.TokenNeedsPermission}
	case days < 1 || days > maxTokenDays:
		return "", &TokenError{"days", texts.TokenDaysRule.With(maxTokenDays)}
	case token.Kind == model.ServiceToken && !owner.Has(model.RoleAdmin):
		return "", &TokenError{"", texts.AdminOnly}
	case token.HRConfirmation && slices.Contains(token.Permissions, model.CompleteTickets):
		// Such a token could confirm its own cases.
		return "", &TokenError{"hrConfirmation", texts.TokenConfirmsItself}
	}
	for _, permission := range token.Permissions {
		if !permission.Known() {
			return "", &TokenError{"permissions", texts.UnknownValue.With("permissions", string(permission))}
		}
	}
	for _, network := range token.AllowedFrom {
		if _, err := settings.ParseNetwork(network); err != nil {
			return "", &TokenError{"allowedFrom", texts.NetworkInvalid.With(network)}
		}
	}
	token.ExpiresAt = s.Now().AddDate(0, 0, days)
	return s.saveToken(ctx, owner, &token, texts.LogTokenCreated.With(token.Name, token.Kind.Label(), joinPermissions(token.Permissions), days))
}

func (s *Service) saveToken(ctx context.Context, owner model.User, token *model.APIToken, log texts.Phrase) (secret string, err error) {
	secret = NewSecret()
	token.OwnerID, token.CreatedAt = owner.ID, s.Now()
	err = s.Store.Update(ctx, func(tx *store.Tx) error {
		token.ID = 0
		return errors.Join(StoreToken(tx, token, secret), tx.Log.Insert(&model.LogEntry{At: s.Now(), Actor: owner.Name, Text: log.In(texts.Current())}))
	})
	return secret, err
}

func joinPermissions(permissions []model.Permission) string {
	names := make([]string, len(permissions))
	for i, permission := range permissions {
		names[i] = string(permission)
	}
	return strings.Join(names, ", ")
}

// StoreToken saves a token under the hash of its secret.
func StoreToken(tx *store.Tx, token *model.APIToken, secret string) error {
	token.Hash, token.Scheme = hashSecret(secret), model.TokenScheme
	return tx.APITokens.Insert(token)
}

// Authenticate returns the token that belongs to a secret, and its owner. An
// unknown, expired or revoked token gives the same error, and so does a personal
// token whose owner has lost the access.
func (s *Service) Authenticate(ctx context.Context, secret string, from netip.Addr) (token model.APIToken, owner model.User, err error) {
	if !strings.HasPrefix(secret, tokenPrefix) {
		return token, owner, ErrToken
	}
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		// Finding the hash in an index reveals nothing useful about the secret.
		if token, err = store.One(tx.APITokens, store.Eq{"hash": hashSecret(secret)}); errors.Is(err, store.ErrNotFound) {
			return ErrToken
		} else if err != nil {
			return err
		}
		owner, err = tx.Users.Get(token.OwnerID)
		return err
	})
	if err != nil {
		return token, owner, err
	}
	if token.Revoked || token.Scheme != model.TokenScheme || !s.Now().Before(token.ExpiresAt) || token.Kind == model.PersonalToken && !owner.MayEnter() {
		return token, owner, ErrToken
	}
	if len(token.AllowedFrom) > 0 && !slices.ContainsFunc(token.AllowedFrom, func(text string) bool {
		network, err := settings.ParseNetwork(text)
		return err == nil && network.Contains(from)
	}) {
		return token, owner, ErrTokenAddress
	}
	// Once a minute is exact enough and saves a write per call.
	if s.Now().Sub(token.LastUsedAt) >= time.Minute {
		err = s.Store.Update(ctx, func(tx *store.Tx) error {
			row, err := tx.APITokens.Lock(token.ID)
			if err != nil {
				return err
			}
			row.LastUsedAt = s.Now()
			return tx.APITokens.Update(row)
		})
	}
	return token, owner, err
}

// OwnedToken is a token with the name of its owner.
type OwnedToken struct {
	model.APIToken
	Owner string
}

// Tokens lists the personal tokens of a user, or all tokens for ID 0, the
// newest first.
func (s *Service) Tokens(ctx context.Context, ownerID int64) (list []OwnedToken, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		list = nil
		where := store.Eq{}
		if ownerID != 0 {
			where = store.Eq{"owner_id": ownerID, "kind": model.PersonalToken}
		}
		tokens, err := tx.APITokens.Find(where)
		for _, token := range tokens {
			owner, err := tx.Users.Get(token.OwnerID)
			if err != nil {
				return err
			}
			list = append(list, OwnedToken{token, owner.Name})
		}
		slices.Reverse(list)
		return err
	})
	return list, err
}

// RevokeToken ends a token. People may end their own ones, administrators all.
func (s *Service) RevokeToken(ctx context.Context, actor model.User, id int64) error {
	return s.Store.Update(ctx, func(tx *store.Tx) error {
		token, err := tx.APITokens.Lock(id)
		if err != nil {
			return err
		}
		if !actor.Has(model.RoleAdmin) && (token.Kind != model.PersonalToken || token.OwnerID != actor.ID) {
			return store.ErrNotFound
		}
		if token.Revoked {
			return nil
		}
		token.Revoked = true
		return errors.Join(tx.APITokens.Update(token),
			tx.Log.Insert(&model.LogEntry{At: s.Now(), Actor: actor.Name, Text: texts.LogTokenRevoked.With(token.Name).String()}))
	})
}

func revokePersonalTokens(tx *store.Tx, ownerID int64) error {
	tokens, err := tx.APITokens.Find(store.Eq{"owner_id": ownerID, "kind": model.PersonalToken, "revoked": false})
	for _, token := range tokens {
		token.Revoked = true
		if err := tx.APITokens.Update(token); err != nil {
			return err
		}
	}
	return err
}

// CreateTokenWith creates a token on behalf of another one. The new token never
// has more permissions, more networks or a longer life than the one that asks.
func (s *Service) CreateTokenWith(ctx context.Context, parent model.APIToken, owner model.User, token model.APIToken, days int) (secret string, created model.APIToken, err error) {
	for _, permission := range token.Permissions {
		if !(model.Grant{Token: parent, Owner: owner}).Allows(permission) {
			return "", created, &TokenError{"permissions", texts.TokenMoreRights.With(string(permission))}
		}
	}
	if s.Now().AddDate(0, 0, days).After(parent.ExpiresAt) {
		return "", created, &TokenError{"days", texts.TokenLivesLonger}
	}
	if len(parent.AllowedFrom) > 0 {
		if len(token.AllowedFrom) > 0 && !slices.Equal(token.AllowedFrom, parent.AllowedFrom) {
			return "", created, &TokenError{"allowedFrom", texts.TokenSameNetworks}
		}
		token.AllowedFrom = parent.AllowedFrom
	}
	token.HRConfirmation = token.HRConfirmation || parent.HRConfirmation
	if secret, err = s.CreateToken(ctx, owner, token, days); err != nil {
		return "", created, err
	}
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		created, err = store.One(tx.APITokens, store.Eq{"hash": hashSecret(secret)})
		return err
	})
	return secret, created, err
}

// testTokenHours is the life of a token for trying out the API.
const testTokenHours = 1

// CreateTestToken creates a short-lived personal token with everything that the
// owner may do. Only the whole IBAN is left out: it needs a token made for it.
func (s *Service) CreateTestToken(ctx context.Context, owner model.User) (secret string, token model.APIToken, err error) {
	token = model.APIToken{Kind: model.PersonalToken, Name: texts.TestTokenName.String(), ExpiresAt: s.Now().Add(testTokenHours * time.Hour),
		Permissions: slices.DeleteFunc(model.PermissionsOf(owner), func(p model.Permission) bool { return p == model.ReadIBAN })}
	secret, err = s.saveToken(ctx, owner, &token, texts.LogTestToken)
	return secret, token, err
}

// ConvertTokens gives the tokens of earlier versions the present names of the
// permissions, with the same rights as before. It runs at every start, before the
// first request; a token that is converted already stays as it is.
func (s *Service) ConvertTokens(ctx context.Context) error {
	return s.Store.Update(ctx, func(tx *store.Tx) error {
		tokens, err := tx.APITokens.Find(store.Eq{"scheme": 0})
		if err != nil {
			return err
		}
		for _, token := range tokens {
			token.Scheme = model.TokenScheme
			if token.Kind != model.SCIMToken {
				before := joinPermissions(token.Permissions)
				token.Permissions = model.ConvertPermissions(token.Permissions)
				text := texts.LogTokenConverted.With(token.Name, before, joinPermissions(token.Permissions)).String()
				if err := tx.Log.Insert(&model.LogEntry{At: s.Now(), Actor: "System", Text: text}); err != nil {
					return err
				}
			}
			if err := tx.APITokens.Update(token); err != nil {
				return err
			}
		}
		return nil
	})
}
