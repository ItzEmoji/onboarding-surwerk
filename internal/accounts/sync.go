package accounts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// Sync copies names, departments and roles of all domain accounts from Active
// Directory. An account that was disabled there loses its access here too. If
// AD cannot be reached, nothing changes.
func (s *Service) Sync(ctx context.Context) error {
	var known []model.User
	err := s.Store.View(ctx, func(tx *store.Tx) error {
		domain, err := tx.Users.Find(store.Eq{"type": model.AccountDomain})
		for _, user := range domain {
			if !strings.HasPrefix(user.Key, expectedKey("")) {
				known = append(known, user)
			}
		}
		return err
	})
	if err != nil || len(known) == 0 {
		return err
	}
	d, err := s.Directory(ctx)
	if err != nil {
		return err
	}
	if d.Simulated() { // knows nothing about the people who log in
		return nil
	}
	for _, user := range known {
		identity, err := d.Identity(ctx, strings.TrimPrefix(user.Key, domainKey("")))
		if err != nil && !errors.Is(err, directory.ErrNotFound) {
			return fmt.Errorf("synchronise domain accounts: %w", err)
		}
		if err := s.apply(ctx, user, identity, err == nil && identity.Enabled); err != nil {
			return err
		}
	}
	if s.Synced != nil {
		s.Synced()
	}
	return nil
}

func (s *Service) apply(ctx context.Context, known model.User, identity directory.Identity, enabled bool) error {
	return s.Store.Update(ctx, func(tx *store.Tx) error {
		values, err := settings.Load(tx)
		if err != nil {
			return err
		}
		user, err := tx.Users.Lock(known.ID)
		if err != nil {
			return err
		}
		before := user
		if enabled {
			synchronise(&user, identity, mappedRoles(values.RolesByGroup(), identity.Groups))
		} else if !user.DirectoryDisabled {
			user.DirectoryDisabled = true
			EndSessions(&user)
			slog.Info("Domain account lost its access", "user", user.Username)
			if err := tx.Log.Insert(&model.LogEntry{At: s.Now(), Actor: texts.System.String(), Text: texts.LogDirectoryDisabled.With(user.Username).String()}); err != nil {
				return err
			}
		}
		if reflect.DeepEqual(user, before) {
			return nil
		}
		return tx.Users.Update(user)
	})
}
