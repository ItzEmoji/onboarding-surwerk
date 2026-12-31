package accounts

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// EndAfter returns the end of a token that starts now and is valid for some days.
func (s *Service) EndAfter(days int) (time.Time, error) {
	if days < 1 || days > maxTokenDays {
		return time.Time{}, &TokenError{"days", texts.TokenDaysRule.With(maxTokenDays)}
	}
	return s.Now().AddDate(0, 0, days), nil
}

// checkToken checks what people choose for a token, except for the times.
func (s *Service) checkToken(owner model.User, token model.APIToken, values settings.Values) error {
	switch {
	case token.Name == "" || utf8.RuneCountInString(token.Name) > maxTokenName || strings.ContainsFunc(token.Name, unicode.IsControl):
		return &TokenError{"name", texts.TokenNameRule}
	case utf8.RuneCountInString(token.Description) > maxTokenDescription:
		return &TokenError{"description", texts.TokenDescriptionRule.With(maxTokenDescription)}
	case len(token.Permissions) == 0:
		return &TokenError{"", texts.TokenNeedsPermission}
	case token.Kind == model.ServiceToken && !owner.Has(model.RoleAdmin):
		return &TokenError{"", texts.AdminOnly}
	case token.HRConfirmation && slices.Contains(token.Permissions, model.CompleteTickets):
		// Such a token could confirm its own cases.
		return &TokenError{"hrConfirmation", texts.TokenConfirmsItself}
	}
	for _, permission := range token.Permissions {
		if !permission.Known() {
			return &TokenError{"permissions", texts.UnknownValue.With("permissions", string(permission))}
		}
		if token.Restrictions.Excludes(permission) {
			return &TokenError{"permissions", texts.TokenAboutEverything.With(string(permission))}
		}
	}
	return checkRestrictions(token, values)
}

func (s *Service) checkTimes(token model.APIToken, values settings.Values) error {
	start := s.Now()
	if token.ValidFrom.After(start) {
		start = token.ValidFrom
	}
	switch {
	case token.ExpiresAt.IsZero() && !values.Bool(settings.APIEndless):
		return &TokenError{model.LimitUntil, texts.TokenNeedsEnd}
	case token.ExpiresAt.IsZero():
		return nil
	case !token.ExpiresAt.After(start):
		return &TokenError{model.LimitUntil, texts.TokenEndsTooEarly}
	case token.ExpiresAt.After(start.AddDate(0, 0, maxTokenDays)):
		return &TokenError{model.LimitUntil, texts.TokenDaysRule.With(maxTokenDays)}
	}
	return nil
}

func checkRestrictions(token model.APIToken, values settings.Values) error {
	limits, most := token.Restrictions, values.Int(settings.APILimit)
	for _, network := range slices.Concat(token.AllowedFrom, limits.DeniedFrom) {
		if _, err := model.ParseNetwork(network); err != nil {
			return &TokenError{model.LimitAddresses, texts.NetworkInvalid.With(network)}
		}
	}
	for _, lane := range limits.Lanes {
		if !slices.Contains(model.LimitedLanes, lane) {
			return &TokenError{model.LimitLanes, texts.UnknownValue.With(model.LimitLanes, string(lane))}
		}
	}
	switch {
	case limits.CaseType != "" && limits.CaseType != model.Onboarding && limits.CaseType != model.Offboarding:
		return &TokenError{model.LimitCaseType, texts.UnknownValue.With(model.LimitCaseType, string(limits.CaseType))}
	case limits.OnlyAssigned && token.Kind == model.ServiceToken:
		return &TokenError{model.LimitAssigned, texts.ServiceTokenNobody}
	case limits.PerMinute < 0 || limits.PerMinute > most:
		return &TokenError{model.LimitRequests, texts.NumberRange.With(model.LimitRequests, most)}
	}
	return nil
}

// describeToken says for the audit log what a token may do and where. It uses the
// names of the API, so that a line can be compared with another one.
func describeToken(tx *store.Tx, token model.APIToken) (string, error) {
	limits := token.Restrictions
	parts := []string{joinCodes(token.Permissions)}
	add := func(name, value string) {
		if value != "" {
			parts = append(parts, name+": "+value)
		}
	}
	add(model.LimitCaseType, string(limits.CaseType))
	names, err := departmentNames(tx, limits.Departments)
	if err != nil {
		return "", err
	}
	add(model.LimitDepts, strings.Join(names, ", "))
	add(model.LimitLanes, joinCodes(limits.Lanes))
	if limits.OnlyAssigned {
		add(model.LimitAssigned, "true")
	}
	add("allow", strings.Join(token.AllowedFrom, ", "))
	add("deny", strings.Join(limits.DeniedFrom, ", "))
	if limits.PerMinute > 0 {
		add(model.LimitRequests, strconv.Itoa(limits.PerMinute))
	}
	if token.HRConfirmation {
		add("hrConfirmation", "true")
	}
	if !token.ValidFrom.IsZero() {
		add("validFrom", token.ValidFrom.UTC().Format(time.RFC3339))
	}
	end := "never"
	if !token.ExpiresAt.IsZero() {
		end = token.ExpiresAt.UTC().Format(time.RFC3339)
	}
	add(model.LimitUntil, end)
	return strings.Join(parts, "; "), nil
}

func departmentNames(tx *store.Tx, ids []int64) (names []string, err error) {
	for _, id := range ids {
		department, err := tx.Departments.Get(id)
		if err != nil {
			return nil, err
		}
		names = append(names, department.Name)
	}
	return names, nil
}

// DepartmentIDs finds the departments for a restriction by their names.
func (s *Service) DepartmentIDs(ctx context.Context, names []string) (ids []int64, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		ids = nil
		all, err := tx.Departments.Find(nil)
		if err != nil {
			return err
		}
		for _, name := range names {
			i := slices.IndexFunc(all, func(d model.Department) bool { return strings.EqualFold(d.Name, strings.TrimSpace(name)) })
			if i < 0 {
				return &TokenError{model.LimitDepts, texts.UnknownValue.With(model.LimitDepts, name)}
			}
			ids = append(ids, all[i].ID)
		}
		return nil
	})
	return ids, err
}

// refusals remembers what the audit log says already. Whoever tries a wrong
// token all the time would otherwise fill the database.
type refusals struct {
	mu   sync.Mutex
	last map[string]time.Time
}

const sameRefusal = 10 * time.Minute

func (r *refusals) isNew(key string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last == nil {
		r.last = map[string]time.Time{}
	}
	if last, found := r.last[key]; found && now.Sub(last) < sameRefusal && !now.Before(last) {
		return false
	}
	r.last[key] = now
	return true
}

// whyRefused returns why a token does not work right now, or nil.
func (s *Service) whyRefused(token model.APIToken, owner model.User, oldValue bool, from netip.Addr) texts.Phrase {
	switch now := s.Now(); {
	case token.Revoked:
		return texts.RefusedRevoked
	case token.Scheme != model.TokenScheme:
		return texts.RefusedScheme
	case token.Paused:
		return texts.RefusedPaused
	case oldValue && !now.Before(token.OldHashUntil):
		return texts.RefusedOldValue
	case now.Before(token.ValidFrom):
		return texts.RefusedEarly
	case !token.ExpiresAt.IsZero() && !now.Before(token.ExpiresAt):
		return texts.RefusedExpired
	case token.Kind == model.PersonalToken && !owner.MayEnter():
		return texts.RefusedOwner
	case !token.WorksFrom(from):
		return texts.RefusedAddress
	}
	return nil
}

// LogRefusal writes the exact reason into the audit log, where only administrators
// can read it. The caller learns nothing.
func (s *Service) LogRefusal(ctx context.Context, token model.APIToken, reason texts.Phrase, from netip.Addr) {
	if !s.refused.isNew(fmt.Sprint(token.ID, " ", reason.In(texts.English)), s.Now()) {
		return
	}
	text := texts.LogTokenUnknown.With(from.String())
	if token.ID != 0 {
		text = texts.LogTokenRefused.With(token.Name, reason, from.String())
	}
	err := s.Store.Update(ctx, func(tx *store.Tx) error {
		return tx.Log.Insert(s.tokenLog(texts.System.String(), token.ID, text))
	})
	if err != nil {
		slog.Error("Refused token not logged", "error", err)
	}
}
