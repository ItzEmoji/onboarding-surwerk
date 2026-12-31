package admin

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/ItzEmoji/onboarding-surwerk/internal/config"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/password"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// ConfigChange is a change of config.toml that somebody has to confirm after
// seeing the difference.
type ConfigChange struct {
	Plan    config.Plan
	What    texts.Text // what is changed, for messages
	Restart bool       // the program reads this part only when it starts
	log     string
}

func onlyAdministrators(actor model.User) error {
	if !actor.Has(model.RoleAdmin) {
		return &tickets.Error{Code: tickets.Forbidden, Message: texts.OnlyAdministratorsChange}
	}
	return nil
}

// ApplyConfig writes a confirmed change and returns the message about it.
func (s *Service) ApplyConfig(ctx context.Context, actor model.User, change ConfigChange) (texts.Phrase, error) {
	if err := onlyAdministrators(actor); err != nil {
		return nil, err
	}
	backup, err := s.File.Apply(change.Plan)
	if errors.Is(err, config.ErrChanged) {
		return nil, &tickets.Error{Code: tickets.Conflict, Message: texts.ConfigChanged}
	}
	if err != nil {
		return nil, err
	}
	password.Use(change.Plan.Config.Passwords)
	if err := s.change(ctx, actor, func(*store.Tx) (string, error) { return change.log, nil }); err != nil {
		return nil, err
	}
	if backup == "" {
		return texts.ConfigSavedDemo.With(change.What), nil
	}
	return texts.ConfigSaved.With(change.What, filepath.Base(backup)), nil
}

// PasswordForm returns the rules for the passwords of local accounts.
func (s *Service) PasswordForm(l texts.Language) ([]tickets.Field, error) {
	cfg, err := s.File.Load()
	return passwordFields(cfg.Passwords, l), err
}

func passwordFields(p password.Policy, l texts.Language) []tickets.Field {
	return []tickets.Field{
		{Name: "min_length", Label: texts.MinLength.In(l), Kind: tickets.NumberField, Required: true, Max: 64, Value: itoa(p.MinLength), Help: texts.MinLengthHelp.In(l)},
		toggle("require_uppercase", texts.RequireUppercase.In(l), p.RequireUppercase),
		toggle("require_lowercase", texts.RequireLowercase.In(l), p.RequireLowercase),
		toggle("require_digit", texts.RequireDigit.In(l), p.RequireDigit),
		toggle("require_symbol", texts.RequireSymbol.In(l), p.RequireSymbol),
		toggle("block_common", texts.BlockCommon.In(l), p.BlockCommon),
		toggle("block_username", texts.BlockUsername.In(l), p.BlockUsername),
	}
}

// PlanPasswordRules checks new rules. Nothing changes before ApplyConfig.
func (s *Service) PlanPasswordRules(actor model.User, input map[string]string) (change ConfigChange, err error) {
	if err := onlyAdministrators(actor); err != nil {
		return change, err
	}
	cfg, err := s.File.Load()
	if err != nil {
		return change, err
	}
	values, entries, err := passwordChanges(cfg, texts.Choose(actor.Language, ""), input)
	if err != nil {
		return change, err
	}
	return s.plan(texts.PasswordRules, false, passwordFields(cfg.Passwords, texts.Current()), values, entries)
}

// passwordChanges checks rules for passwords and returns the entries for config.toml.
func passwordChanges(cfg config.Config, l texts.Language, input map[string]string) (values map[string]string, entries []config.Change, err error) {
	if values, err = tickets.Check(passwordFields(cfg.Passwords, l), input); err != nil {
		return nil, nil, err
	}
	rules := password.Policy{MinLength: atoi(values["min_length"])}
	if rules.Validate() != nil {
		return nil, nil, invalid("min_length", texts.MinLengthRange)
	}
	entries = []config.Change{{Key: "password_policy.min_length", Value: rules.MinLength}}
	for _, name := range []string{"require_uppercase", "require_lowercase", "require_digit", "require_symbol", "block_common", "block_username"} {
		entries = append(entries, config.Change{Key: "password_policy." + name, Value: values[name] == "true"})
	}
	return values, entries, nil
}

func (s *Service) plan(what texts.Text, restart bool, before []tickets.Field, values map[string]string, entries []config.Change) (ConfigChange, error) {
	plan, err := s.File.Plan(entries...)
	if err != nil {
		return ConfigChange{}, invalid("", texts.Quote(err))
	}
	return ConfigChange{Plan: plan, What: what, Restart: restart, log: changes(what.String(), false, before, values)}, nil
}
