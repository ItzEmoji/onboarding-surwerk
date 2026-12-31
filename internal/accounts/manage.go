package accounts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// Errors of changes to a token.
var (
	ErrTokenEnded   = texts.NewError(texts.TokenEnded)
	ErrTokenChanged = texts.NewError(texts.ChangedMeanwhile)
)

// MaxOverlap is the highest number of hours for which the old value of a token still works
// after it was replaced.
const MaxOverlap = 24

// Keeper is whoever looks after tokens: a person in the interface, or another
// token through the API.
type Keeper struct {
	User model.User      // stands in the audit log
	All  bool            // may see or change the tokens of others
	With *model.APIToken // the token that asks; it cannot give away more than it has
}

// keeps reports whether the token exists for the keeper.
func (k Keeper) keeps(token model.APIToken) bool {
	return k.All || token.Kind == model.PersonalToken && token.OwnerID == k.User.ID && (k.With == nil || k.With.Kind == model.PersonalToken)
}

// Owns reports whether the keeper may decide what the token can do. A personal
// token acts in the name of its owner, so an administrator can only stop it.
func (k Keeper) Owns(token model.APIToken) bool {
	return token.Kind == model.ServiceToken && k.All || token.Kind == model.PersonalToken && token.OwnerID == k.User.ID && (k.With == nil || k.With.Kind == model.PersonalToken)
}

// covers refuses a token with more rights than the one that asks. Where the token
// has no restriction of its own, it gets that of the other one.
func (k Keeper) covers(token *model.APIToken) error {
	if k.With == nil {
		return nil
	}
	for _, permission := range token.Permissions {
		if !(model.Grant{Token: *k.With, Owner: k.User}).Allows(permission) {
			return &TokenError{"permissions", texts.TokenMoreRights.With(string(permission))}
		}
	}
	if wider := token.Inherit(*k.With); wider == model.LimitUntil {
		return &TokenError{wider, texts.TokenLivesLonger}
	} else if wider != "" {
		return &TokenError{wider, texts.TokenWider.With(wider)}
	}
	token.HRConfirmation = token.HRConfirmation || k.With.HRConfirmation
	return nil
}

// coversAsIs is for what makes a token work again. The rights stay the same, so
// missing restrictions cannot be added.
func (k Keeper) coversAsIs(tx *store.Tx, token model.APIToken) error {
	limited := token
	if err := k.covers(&limited); err != nil {
		return err
	}
	before, err := describeToken(tx, token)
	if err != nil {
		return err
	}
	if after, err := describeToken(tx, limited); err != nil || after != before {
		return errors.Join(err, &TokenError{"restrictions", texts.TokenWider.With("restrictions")})
	}
	return nil
}

// Status is the state of a token right now.
type Status string

// The states of a token.
const (
	TokenActive  Status = "active"
	TokenEarly   Status = "not_yet_valid"
	TokenPaused  Status = "paused"
	TokenExpired Status = "expired"
	TokenRevoked Status = "revoked"
)

// Label returns the text for people.
func (s Status) Label() texts.Text { return texts.Text("token_status." + string(s)) }

// StatusOf returns the state of a token.
func (s *Service) StatusOf(token model.APIToken) Status {
	switch now := s.Now(); {
	case token.Revoked:
		return TokenRevoked
	case !token.ExpiresAt.IsZero() && !now.Before(token.ExpiresAt):
		return TokenExpired
	case token.Paused:
		return TokenPaused
	case now.Before(token.ValidFrom):
		return TokenEarly
	}
	return TokenActive
}

// EndsSoon reports whether a working token ends within the next days.
func (s *Service) EndsSoon(token model.APIToken) bool {
	return s.StatusOf(token) == TokenActive && !token.ExpiresAt.IsZero() && token.ExpiresAt.Sub(s.Now()) <= warnBefore
}

// Version changes with everything that people can change about a token.
func (t OwnedToken) Version() string {
	token := t.APIToken
	token.LastUsedAt, token.LastUsedFrom, token.WarnedAt = time.Time{}, "", time.Time{}
	text, _ := json.Marshal(token) // the type contains nothing that could fail
	sum := sha256.Sum256(text)
	return hex.EncodeToString(sum[:16])
}

func (s *Service) owned(tx *store.Tx, token model.APIToken) (OwnedToken, error) {
	owner, err := tx.Users.Get(token.OwnerID)
	if err != nil {
		return OwnedToken{}, err
	}
	names, err := departmentNames(tx, token.Restrictions.Departments)
	return OwnedToken{token, owner.Name, names, model.Grant{Token: token, Owner: owner}.Permissions(), s.StatusOf(token), s.EndsSoon(token)}, err
}

// Token returns one token with its history, the newest entry first.
func (s *Service) Token(ctx context.Context, keeper Keeper, id int64) (found OwnedToken, history []model.LogEntry, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		token, err := tx.APITokens.Get(id)
		if err != nil {
			return err
		}
		if !keeper.keeps(token) {
			return store.ErrNotFound
		}
		if history, err = tx.Log.Latest(store.Eq{"token_id": id}, 100); err != nil {
			return err
		}
		found, err = s.owned(tx, token)
		return err
	})
	return found, history, err
}

// ChangeToken changes a token without a new value. changed is the state that the
// caller wants, version the one of the state from which it was made.
func (s *Service) ChangeToken(ctx context.Context, keeper Keeper, id int64, version string, changed model.APIToken) (found OwnedToken, err error) {
	err = s.Store.Update(ctx, func(tx *store.Tx) error {
		before, err := tx.APITokens.Lock(id)
		if err != nil {
			return err
		}
		if !keeper.keeps(before) {
			return store.ErrNotFound
		}
		if version != (OwnedToken{APIToken: before}).Version() {
			return ErrTokenChanged
		}
		if status := s.StatusOf(before); status == TokenRevoked || status == TokenExpired {
			return ErrTokenEnded
		}
		after := before
		after.Name, after.Description = strings.TrimSpace(changed.Name), strings.TrimSpace(changed.Description)
		after.Permissions, after.HRConfirmation, after.Paused = changed.Permissions, changed.HRConfirmation, changed.Paused
		after.Restrictions, after.AllowedFrom = changed.Restrictions, changed.AllowedFrom
		after.ValidFrom, after.ExpiresAt = changed.ValidFrom, changed.ExpiresAt
		log, err := s.checkChange(tx, keeper, before, &after)
		if err != nil {
			return err
		}
		if log != nil {
			if err := errors.Join(tx.APITokens.Update(after), tx.Log.Insert(s.tokenLog(keeper.User.Name, id, log))); err != nil {
				return err
			}
		}
		// Read again, because the database rounds times and the version depends on them.
		stored, err := tx.APITokens.Get(id)
		if err != nil {
			return err
		}
		found, err = s.owned(tx, stored)
		return err
	})
	return found, err
}

// checkChange returns the line for the audit log, or nil if nothing changes.
func (s *Service) checkChange(tx *store.Tx, keeper Keeper, before model.APIToken, after *model.APIToken) (texts.Phrase, error) {
	was, err := describeToken(tx, before)
	if err != nil {
		return nil, err
	}
	now, err := describeToken(tx, *after)
	if err != nil {
		return nil, err
	}
	renamed := before.Name != after.Name || before.Description != after.Description
	switch {
	case was == now && !renamed && before.Paused == after.Paused:
		return nil, nil
	case was == now && !renamed && after.Paused:
		return texts.LogTokenPaused.With(after.Name), nil
	case was == now && !renamed:
		return texts.LogTokenResumed.With(after.Name), keeper.coversAsIs(tx, *after)
	case !keeper.Owns(before):
		return nil, &TokenError{"", texts.TokenOfOthers}
	}
	if was != now || before.Paused && !after.Paused {
		if err := keeper.covers(after); err != nil {
			return nil, err
		}
	}
	values, err := settings.Load(tx)
	if err != nil {
		return nil, err
	}
	if err := s.checkToken(keeper.User, *after, values); err != nil {
		return nil, err
	}
	if !after.ExpiresAt.Equal(before.ExpiresAt) || !after.ValidFrom.Equal(before.ValidFrom) {
		if err := s.checkTimes(*after, values); err != nil {
			return nil, err
		}
		after.WarnedAt = time.Time{}
	}
	if now, err = describeToken(tx, *after); err != nil {
		return nil, err
	}
	text := func(token model.APIToken, rights string) string {
		state := ""
		if token.Paused {
			state = "; paused: true"
		}
		return "name: " + token.Name + "; description: " + token.Description + "; " + rights + state
	}
	return texts.LogTokenChanged.With(before.Name, text(before, was), text(*after, now)), nil
}

// RollToken gives a token a new value with the same rights. The old one stops
// working at once, or after the overlap.
func (s *Service) RollToken(ctx context.Context, keeper Keeper, id int64, overlapHours int) (secret string, found OwnedToken, err error) {
	if overlapHours < 0 || overlapHours > MaxOverlap {
		return "", found, &TokenError{"overlapHours", texts.TokenOverlapRule.With(MaxOverlap)}
	}
	newSecret := NewSecret()
	err = s.Store.Update(ctx, func(tx *store.Tx) error {
		token, err := tx.APITokens.Lock(id)
		if err != nil {
			return err
		}
		if !keeper.keeps(token) {
			return store.ErrNotFound
		}
		if !keeper.Owns(token) {
			return &TokenError{"", texts.TokenOfOthers}
		}
		if status := s.StatusOf(token); status == TokenRevoked || status == TokenExpired {
			return ErrTokenEnded
		}
		if err := keeper.coversAsIs(tx, token); err != nil {
			return err
		}
		token.OldHash, token.OldHashUntil = "", time.Time{}
		log := texts.LogTokenRolled.With(token.Name)
		if overlapHours > 0 {
			token.OldHash, token.OldHashUntil = token.Hash, s.Now().Add(time.Duration(overlapHours)*time.Hour)
			log = texts.LogTokenRolledSlowly.With(token.Name, token.OldHashUntil.UTC().Format(time.RFC3339))
		}
		token.Hash = hashSecret(newSecret)
		if found, err = s.owned(tx, token); err != nil {
			return err
		}
		return errors.Join(tx.APITokens.Update(token), tx.Log.Insert(s.tokenLog(keeper.User.Name, id, log)))
	})
	if err != nil {
		return "", OwnedToken{}, err
	}
	return newSecret, found, nil
}

func (s *Service) tokenLog(actor string, id int64, text texts.Phrase) *model.LogEntry {
	return &model.LogEntry{At: s.Now(), TokenID: id, Actor: actor, Text: text.In(texts.Current())}
}

// warnBefore is how long before its end the owner of a token gets a message.
const warnBefore = 7 * 24 * time.Hour

// WarnBeforeExpiry tells the owners of tokens that end soon. Everybody gets one
// message for each token, and none for tokens that never lived longer than that.
func (s *Service) WarnBeforeExpiry(ctx context.Context) error {
	return s.Store.Update(ctx, func(tx *store.Tx) error {
		tokens, err := tx.APITokens.Find(store.Eq{"revoked": false})
		if err != nil {
			return err
		}
		values, err := settings.Load(tx)
		if err != nil {
			return err
		}
		status := model.MessageStored
		if values.Bool(settings.SMTPEnabled) {
			status = model.MessageQueued
		}
		for _, found := range tokens {
			if !s.mustWarn(found) {
				continue
			}
			// Somebody may have changed or revoked it since.
			token, err := tx.APITokens.Lock(found.ID)
			if err != nil {
				return err
			}
			if token.Revoked || !s.mustWarn(token) {
				continue
			}
			owner, err := tx.Users.Get(token.OwnerID)
			if err != nil {
				return err
			}
			if owner.Email != "" {
				l := texts.Choose(owner.Language, "")
				err = tx.Messages.Insert(&model.Message{To: []string{owner.Email}, Subject: texts.TokenEndsSubject.With(token.Name).In(l),
					Body: texts.TokenEndsBody.With(owner.Name, token.Name, model.DateOf(token.ExpiresAt).In(l)).In(l), Status: status, CreatedAt: s.Now()})
			}
			token.WarnedAt = s.Now()
			if err := errors.Join(err, tx.APITokens.Update(token)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) mustWarn(token model.APIToken) bool {
	return token.WarnedAt.IsZero() && s.EndsSoon(token) && token.ExpiresAt.Sub(token.CreatedAt) > warnBefore
}

// CheckToken says what is wrong with a new token, or with a change of an existing
// one, without saving anything.
func (s *Service) CheckToken(ctx context.Context, keeper Keeper, before, token model.APIToken) error {
	return s.Store.View(ctx, func(tx *store.Tx) error {
		if before.ID != 0 {
			_, err := s.checkChange(tx, keeper, before, &token)
			return err
		}
		values, err := settings.Load(tx)
		if err != nil {
			return err
		}
		token.Name = strings.TrimSpace(token.Name)
		if err := s.checkTimes(token, values); err != nil {
			return err
		}
		return s.checkToken(keeper.User, token, values)
	})
}

// TokenOptions is what the installation offers for restrictions.
type TokenOptions struct {
	Departments []string // the active ones
	PerMinute   int      // the highest number of requests
	Endless     bool     // tokens without an end are allowed
}

// TokenOptions reads what the form for a token offers.
func (s *Service) TokenOptions(ctx context.Context) (options TokenOptions, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		departments, err := tx.Departments.Find(store.Eq{"active": true})
		if err != nil {
			return err
		}
		options.Departments = nil
		for _, department := range departments {
			options.Departments = append(options.Departments, department.Name)
		}
		values, err := settings.Load(tx)
		options.PerMinute, options.Endless = values.Int(settings.APILimit), values.Bool(settings.APIEndless)
		return err
	})
	return options, err
}
