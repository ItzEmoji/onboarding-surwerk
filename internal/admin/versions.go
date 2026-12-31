package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/config"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// Entry is one row of a section with its values.
type Entry struct {
	ID     int64
	Fields []tickets.Field
}

// AnyVersion allows a change whatever the present values are.
const AnyVersion = "*"

// OldVersion is the code of an error: somebody else was faster.
const OldVersion tickets.Code = "precondition_failed"

var errOnlyLooked = errors.New("nothing was meant to be saved")

// Version identifies the present values. It changes with every value, but not
// with the language of the labels. A secret does not change it.
func Version(fields []tickets.Field) string {
	hash := sha256.New()
	encoder := json.NewEncoder(hash)
	for _, field := range fields {
		_ = encoder.Encode([]string{field.Name, field.Value}) // a hash accepts everything
	}
	return hex.EncodeToString(hash.Sum(nil))[:32]
}

func matches(fields []tickets.Field, version string) error {
	if version != AnyVersion && version != Version(fields) {
		return &tickets.Error{Code: OldVersion, Message: texts.ChangedMeanwhile}
	}
	return nil
}

// onto returns a function that puts the changed values over the present ones,
// if these are still the ones that the caller has seen.
func onto(changed map[string]string, version string) func([]tickets.Field) (map[string]string, error) {
	return func(fields []tickets.Field) (map[string]string, error) {
		if err := matches(fields, version); err != nil {
			return nil, err
		}
		values := map[string]string{}
		for _, field := range fields {
			values[field.Name] = field.Value
		}
		for name, value := range changed {
			if _, known := values[name]; !known {
				return nil, invalid(name, texts.FieldUnknown.With(name))
			}
			values[name] = value
		}
		return values, nil
	}
}

// Entries returns all entries of a section with their values.
func (s *Service) Entries(ctx context.Context, section Section) (list []Entry, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		list, err = section.all(tx)
		return err
	})
	return list, err
}

// Create adds an entry and returns its ID.
func (s *Service) Create(ctx context.Context, actor model.User, section Section, values map[string]string) (int64, error) {
	return s.save(ctx, actor, section, 0, onto(values, AnyVersion))
}

// Change sets some values of an entry that still has the given version.
func (s *Service) Change(ctx context.Context, actor model.User, section Section, id int64, values map[string]string, version string) error {
	_, err := s.save(ctx, actor, section, id, onto(values, version))
	return err
}

// Users returns the accounts, or the one with the ID.
func (s *Service) Users(ctx context.Context, id int64) (users []model.User, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		if id == 0 {
			users, err = tx.Users.Find(nil)
			return err
		}
		user, err := tx.Users.Get(id)
		users = []model.User{user}
		return err
	})
	return users, err
}

// The groups of settings that are in config.toml instead of the database.
const (
	PasswordGroup settings.Group = "passwords"
	DatabaseGroup settings.Group = "database"
)

// ReadSettings returns the values of any group, also of those in config.toml.
func (s *Service) ReadSettings(ctx context.Context, group settings.Group, l texts.Language) ([]tickets.Field, error) {
	switch group {
	case PasswordGroup:
		return s.PasswordForm(l)
	case DatabaseGroup:
		return s.DatabaseForm(l)
	}
	return s.SettingsForm(ctx, group, l)
}

// SecretsSet tells which secrets of a group are set. Nobody can read them.
func (s *Service) SecretsSet(ctx context.Context, group settings.Group) (map[string]bool, error) {
	set := map[string]bool{}
	if group == DatabaseGroup {
		cfg, err := s.File.Load()
		set["password"] = cfg.Database.Password != ""
		return set, err
	}
	values, err := s.Settings(ctx)
	for _, d := range settings.Definitions() {
		if d.Group == group && d.Kind == settings.Secret {
			set[d.Key] = values[d.Key] != ""
		}
	}
	return set, err
}

// planGroup prepares a change of a group in config.toml.
func (s *Service) planGroup(ctx context.Context, actor model.User, group settings.Group, changed map[string]string, version string) (change ConfigChange, err error) {
	fields, err := s.ReadSettings(ctx, group, texts.Choose(actor.Language, ""))
	if err != nil {
		return change, err
	}
	values, err := onto(changed, version)(fields)
	if err != nil {
		return change, err
	}
	if group == DatabaseGroup {
		return s.PlanDatabase(ctx, actor, values)
	}
	return s.PlanPasswordRules(actor, values)
}

func inFile(group settings.Group) bool { return group == PasswordGroup || group == DatabaseGroup }

// ChangeSettings sets some values of a group that still has the given version.
func (s *Service) ChangeSettings(ctx context.Context, actor model.User, group settings.Group, changed map[string]string, version string) error {
	if !inFile(group) {
		return s.saveSettings(ctx, actor, group, onto(changed, version), nil)
	}
	change, err := s.planGroup(ctx, actor, group, changed, version)
	if err != nil || change.Plan.Diff == "" {
		return err
	}
	_, err = s.ApplyConfig(ctx, actor, change)
	return err
}

// PreviewSettings checks a change like ChangeSettings and returns the
// difference instead of saving it. Secrets are hidden.
func (s *Service) PreviewSettings(ctx context.Context, actor model.User, group settings.Group, changed map[string]string) (diff string, err error) {
	if inFile(group) {
		change, err := s.planGroup(ctx, actor, group, changed, AnyVersion)
		return change.Plan.Diff, err
	}
	set, err := s.SecretsSet(ctx, group)
	if err != nil {
		return "", err
	}
	err = s.saveSettings(ctx, actor, group, onto(changed, AnyVersion), func(fields []tickets.Field, entered map[string]string) {
		var before, after strings.Builder
		for _, field := range fields {
			old, next := field.Value, entered[field.Name]
			if field.Kind == tickets.PasswordField {
				// config.Diff would recognise most names, but not every one.
				old, next = "", ""
				if set[field.Name] {
					old, next = "******", "******"
				}
				if entered[field.Name] != "" {
					next = "****** (changed)"
				}
			}
			fmt.Fprintf(&before, "%s = %q\n", field.Name, old)
			fmt.Fprintf(&after, "%s = %q\n", field.Name, next)
		}
		diff = config.Diff(string(group), string(group)+" (new)", []byte(before.String()), []byte(after.String()))
	})
	return diff, err
}

// Groups lists every group of settings in alphabetical order.
func Groups() []settings.Group {
	found := map[settings.Group]bool{PasswordGroup: true, DatabaseGroup: true}
	for _, d := range settings.Definitions() {
		found[d.Group] = true
	}
	return slices.Sorted(maps.Keys(found))
}
