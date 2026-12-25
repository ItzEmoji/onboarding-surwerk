package admin

import (
	"context"
	"errors"
	"net/mail"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/config"
	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// settingFields turns the settings of a group into form fields. A stored
// secret is never sent to the browser.
func settingFields(group settings.Group, values settings.Values) (fields []tickets.Field) {
	for _, d := range settings.Definitions {
		if d.Group != group {
			continue
		}
		field := tickets.Field{Name: d.Key, Label: d.Label, Help: d.Help, Kind: tickets.FieldKind(d.Kind), Value: values[d.Key],
			Required: d.Kind == settings.Number || d.Kind == settings.Time}
		switch d.Kind {
		case settings.Bool:
			field.Kind = tickets.SwitchField
		case settings.Secret:
			field.Value, field.Help = "", "Noch nicht gesetzt"
			if values[d.Key] != "" {
				field.Help = "Ein Passwort ist gesetzt. Leer lassen, um es zu behalten"
			}
		}
		fields = append(fields, field)
	}
	return fields
}

// Settings returns the current settings.
func (s *Service) Settings(ctx context.Context) (values settings.Values, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		values, err = settings.Load(tx)
		return err
	})
	return values, err
}

// SettingsForm returns the form of a group.
func (s *Service) SettingsForm(ctx context.Context, group settings.Group) ([]tickets.Field, error) {
	values, err := s.Settings(ctx)
	return settingFields(group, values), err
}

// SaveSettings checks and stores the settings of a group.
func (s *Service) SaveSettings(ctx context.Context, actor model.User, group settings.Group, input map[string]string) error {
	return s.change(ctx, actor, func(tx *store.Tx) (string, error) {
		values, err := settings.Load(tx)
		if err != nil {
			return "", err
		}
		fields := settingFields(group, values)
		entered := map[string]string{}
		for _, field := range fields {
			value := strings.TrimSpace(strings.ReplaceAll(input[field.Name], "\r\n", "\n"))
			switch field.Kind {
			case tickets.SwitchField:
				value = "false"
				if input[field.Name] == "true" {
					value = "true"
				}
			case tickets.PasswordField:
				value = input[field.Name] // spaces may belong to it
			}
			entered[field.Name] = value
			switch {
			case field.Kind != tickets.PasswordField:
				values[field.Name] = value
			case value != "":
				values[field.Name] = s.Secrets.Encrypt(value)
			}
		}
		if err := settings.Validate(values); err != nil {
			return "", invalid("", err.Error())
		}
		for _, field := range fields {
			if err := storeSetting(tx, field.Name, values[field.Name]); err != nil {
				return "", err
			}
		}
		return changes("Einstellungen", false, fields, entered), nil
	})
}

func storeSetting(tx *store.Tx, key, value string) error {
	stored, err := store.One(tx.Settings, store.Eq{"name": key})
	if errors.Is(err, store.ErrNotFound) {
		return tx.Settings.Insert(&model.Setting{Key: key, Value: value})
	}
	if err != nil {
		return err
	}
	stored.Value = value
	return tx.Settings.Update(stored)
}

// TestDirectory checks the connection to the directory. The text says what was
// tested, because the simulation always succeeds.
func (s *Service) TestDirectory(ctx context.Context) (string, error) {
	d, err := s.Directory(ctx)
	if err != nil {
		return "", err
	}
	if d.Simulated() {
		return "Der Simulationsmodus ist aktiv. Es wurde keine Verbindung zu einem Server aufgebaut.", nil
	}
	return "Verbindung, Anmeldung und Ziel-OU sind in Ordnung.", d.Check(ctx)
}

// SearchDirectory looks up people or groups and reports whether the results
// come from the simulation.
func (s *Service) SearchDirectory(ctx context.Context, text string, groups bool) (found []directory.Entry, simulated bool, err error) {
	d, err := s.Directory(ctx)
	if err != nil || text == "" {
		return nil, err == nil && d.Simulated(), err
	}
	if groups {
		found, err = d.FindGroups(ctx, text)
	} else {
		found, err = d.FindUsers(ctx, text)
	}
	return found, d.Simulated(), err
}

// TestMail sends a message with the stored settings.
func (s *Service) TestMail(ctx context.Context, actor model.User, to string) error {
	if address, err := mail.ParseAddress(to); err != nil || address.Address != to {
		return invalid("to", "Das ist keine gültige E-Mail-Adresse")
	}
	values, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	if values[settings.SMTPHost] == "" {
		return invalid("", "Bitte zuerst einen SMTP-Server eintragen und speichern")
	}
	if err := s.Mail.Send(ctx, values, model.Message{To: []string{to}, Subject: "Testnachricht der Onboarding-Plattform",
		Body: "Diese Nachricht bestätigt, dass der Versand funktioniert."}); err != nil {
		return invalid("", "Der Versand ist fehlgeschlagen: "+err.Error())
	}
	return s.change(ctx, actor, func(*store.Tx) (string, error) { return "Testnachricht gesendet an " + to, nil })
}

// Outbox returns the newest messages.
func (s *Service) Outbox(ctx context.Context) (messages []model.Message, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		messages, err = tx.Messages.Latest(nil, 200)
		return err
	})
	return messages, err
}

// Resend queues a stored or failed message again.
func (s *Service) Resend(ctx context.Context, actor model.User, id int64) error {
	return s.change(ctx, actor, func(tx *store.Tx) (string, error) {
		values, err := settings.Load(tx)
		if err != nil {
			return "", err
		}
		if !values.Bool(settings.SMTPEnabled) {
			return "", &tickets.Error{Code: tickets.Conflict, Message: "Bitte zuerst den Versand von E-Mails einschalten"}
		}
		message, err := tx.Messages.Lock(id)
		if err != nil {
			return "", err
		}
		if message.Status != model.MessageStored && message.Status != model.MessageFailed {
			return "", &tickets.Error{Code: tickets.Conflict, Message: "Diese Nachricht ist bereits gesendet oder wartet auf den Versand"}
		}
		message.Status, message.Attempts, message.Error = model.MessageQueued, 0, ""
		return "Nachricht erneut zum Versand vorgemerkt: " + message.Subject, tx.Messages.Update(message)
	})
}

// LogRow is a line of the audit log.
type LogRow struct {
	model.LogEntry
	CaseNumber string
}

const (
	logSearched = 5000
	logShown    = 300
)

// Log returns the newest entries that contain the text in any column.
func (s *Service) Log(ctx context.Context, text string) (rows []LogRow, err error) {
	text = strings.ToLower(strings.TrimSpace(text))
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		cases, err := tx.Cases.Find(nil)
		if err != nil {
			return err
		}
		numbers := map[int64]string{}
		for _, c := range cases {
			numbers[c.ID] = c.Number
		}
		entries, err := tx.Log.Latest(nil, logSearched)
		for _, entry := range entries {
			row := LogRow{entry, numbers[entry.CaseID]}
			if strings.Contains(strings.ToLower(row.Text+"\n"+row.Actor+"\n"+row.CaseNumber), text) && len(rows) < logShown {
				rows = append(rows, row)
			}
		}
		return err
	})
	return rows, err
}

// Database gives access to the connection in the bootstrap file.
type Database struct {
	Path    string // of the bootstrap file
	Version func(ctx context.Context) (string, error)
}

// Form returns the connection as it is in the file.
func (d *Database) Form() ([]tickets.Field, error) {
	cfg, err := config.Load(d.Path)
	if err != nil {
		return nil, err
	}
	return databaseFields(cfg.Database), nil
}

func databaseFields(db config.Database) []tickets.Field {
	text := func(name, label, value string) tickets.Field {
		return tickets.Field{Name: name, Label: label, Kind: tickets.TextField, Required: true, MaxLength: 200, Value: value}
	}
	return []tickets.Field{text("host", "Server", db.Host),
		{Name: "port", Label: "Port", Kind: tickets.NumberField, Required: true, Max: 65535, Value: itoa(db.Port)},
		text("name", "Datenbank", db.Name), text("user", "Benutzer", db.User),
		{Name: "password", Label: "Passwort", Kind: tickets.PasswordField, Help: "Leer lassen, um das gespeicherte Passwort zu behalten"}}
}

// TestDatabase tries the entered connection and, if save is set, writes it
// into the bootstrap file. It never saves a connection that does not work.
func (s *Service) TestDatabase(ctx context.Context, actor model.User, d *Database, input map[string]string, save bool) error {
	if !actor.Has(model.RoleAdmin) {
		return &tickets.Error{Code: tickets.Forbidden, Message: "Nur Administratoren können Einstellungen ändern"}
	}
	cfg, err := config.Load(d.Path)
	if err != nil {
		return err
	}
	fields := databaseFields(cfg.Database)
	values, err := tickets.Check(fields, input)
	if err != nil {
		return err
	}
	cfg.Database.Host, cfg.Database.Port = values["host"], atoi(values["port"])
	cfg.Database.Name, cfg.Database.User = values["name"], values["user"]
	if password := input["password"]; password != "" {
		cfg.Database.Password = password
	}
	db, err := store.OpenMySQL(ctx, cfg.Database.MySQL())
	if err == nil {
		err = errors.Join(db.Ping(ctx), db.Close())
	}
	if err != nil {
		return invalid("", "Die Verbindung ist fehlgeschlagen: "+err.Error())
	}
	if !save {
		return nil
	}
	if err := config.Save(d.Path, cfg); err != nil {
		return err
	}
	return s.change(ctx, actor, func(*store.Tx) (string, error) { return changes("Datenbankverbindung", false, fields, values), nil })
}
