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

// ErrToken is the only answer of Authenticate to a token that does not work. The
// reason is in the audit log.
var ErrToken = texts.NewError(texts.TokenInvalid)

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
func (s *Service) CreateToken(ctx context.Context, owner model.User, token model.APIToken) (secret string, err error) {
	token.Name = strings.TrimSpace(token.Name)
	return s.saveToken(ctx, owner, &token, func(tx *store.Tx) (texts.Phrase, error) {
		values, err := settings.Load(tx)
		if err != nil {
			return nil, err
		}
		if err := s.checkToken(owner, token, values); err != nil {
			return nil, err
		}
		rights, err := describeToken(tx, token)
		return texts.LogTokenCreated.With(token.Name, token.Kind.Label(), rights), err
	})
}

// saveToken stores a new token. check runs in the same transaction and returns the
// line for the audit log.
func (s *Service) saveToken(ctx context.Context, owner model.User, token *model.APIToken, check func(*store.Tx) (texts.Phrase, error)) (secret string, err error) {
	newSecret := NewSecret()
	token.OwnerID, token.CreatedAt = owner.ID, s.Now()
	err = s.Store.Update(ctx, func(tx *store.Tx) error {
		token.ID = 0
		log, err := check(tx)
		if err != nil {
			return err
		}
		return errors.Join(StoreToken(tx, token, newSecret), tx.Log.Insert(&model.LogEntry{At: s.Now(), Actor: owner.Name, Text: log.In(texts.Current())}))
	})
	if err != nil {
		return "", err
	}
	return newSecret, nil
}

func joinCodes[T ~string](codes []T) string {
	names := make([]string, len(codes))
	for i, code := range codes {
		names[i] = string(code)
	}
	return strings.Join(names, ", ")
}

// StoreToken saves a token under the hash of its secret.
func StoreToken(tx *store.Tx, token *model.APIToken, secret string) error {
	token.Hash, token.Scheme = hashSecret(secret), model.TokenScheme
	return tx.APITokens.Insert(token)
}

// Authenticate returns the token that belongs to a secret, and its owner. Every
// token that does not work gives the same error, so that nobody can find out more.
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
	if errors.Is(err, ErrToken) {
		s.logRefusal(ctx, token, texts.TokenInvalid, from)
	}
	if err != nil {
		return token, owner, err
	}
	if reason := s.whyRefused(token, owner, from); reason != nil {
		s.logRefusal(ctx, token, reason, from)
		return token, owner, ErrToken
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
	Owner       string
	Departments []string // the names of those in the restrictions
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
			departments, err := departmentNames(tx, token.Restrictions.Departments)
			if err != nil {
				return err
			}
			list = append(list, OwnedToken{token, owner.Name, departments})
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
// has more permissions, wider restrictions or a longer life than the one that asks.
func (s *Service) CreateTokenWith(ctx context.Context, parent model.APIToken, owner model.User, token model.APIToken) (secret string, created OwnedToken, err error) {
	for _, permission := range token.Permissions {
		if !(model.Grant{Token: parent, Owner: owner}).Allows(permission) {
			return "", created, &TokenError{"permissions", texts.TokenMoreRights.With(string(permission))}
		}
	}
	if wider := token.Inherit(parent); wider == model.LimitUntil {
		return "", created, &TokenError{wider, texts.TokenLivesLonger}
	} else if wider != "" {
		return "", created, &TokenError{wider, texts.TokenWider.With(wider)}
	}
	token.HRConfirmation = token.HRConfirmation || parent.HRConfirmation
	if secret, err = s.CreateToken(ctx, owner, token); err != nil {
		return "", created, err
	}
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		if created.APIToken, err = store.One(tx.APITokens, store.Eq{"hash": hashSecret(secret)}); err != nil {
			return err
		}
		created.Departments, err = departmentNames(tx, created.Restrictions.Departments)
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
	secret, err = s.saveToken(ctx, owner, &token, func(*store.Tx) (texts.Phrase, error) { return texts.LogTestToken, nil })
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
				before := joinCodes(token.Permissions)
				token.Permissions = model.ConvertPermissions(token.Permissions)
				text := texts.LogTokenConverted.With(token.Name, before, joinCodes(token.Permissions)).String()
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
