package admin

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// Row is one line of a list in the administration.
type Row struct {
	ID    int64
	Cells []string
}

// Section is a list that administrators can edit, such as departments.
type Section struct {
	Key, Title, Singular, Help string
	Columns                    []string
	CanDelete                  bool

	rows   func(tx *store.Tx) ([]Row, error)
	form   func(tx *store.Tx, id int64) ([]tickets.Field, error) // id 0 is a new entry
	save   func(tx *store.Tx, id int64, values map[string]string) error
	delete func(tx *store.Tx, id int64) error
}

// describe connects a table with its list and its form.
func describe[T any](s Section, table func(*store.Tx) store.Table[T], row func(T) Row,
	form func(*store.Tx, T) ([]tickets.Field, error), apply func(*store.Tx, *T, map[string]string) error) Section {
	s.rows = func(tx *store.Tx) (rows []Row, err error) {
		entries, err := table(tx).Find(nil)
		for _, entry := range entries {
			rows = append(rows, row(entry))
		}
		return rows, err
	}
	s.form = func(tx *store.Tx, id int64) (fields []tickets.Field, err error) {
		var entry T
		if id != 0 {
			// Get, not Lock: showing a form is a transaction that only reads.
			if entry, err = table(tx).Get(id); err != nil {
				return nil, err
			}
		}
		return form(tx, entry)
	}
	s.save = func(tx *store.Tx, id int64, values map[string]string) (err error) {
		var entry T
		if id != 0 {
			if entry, err = table(tx).Lock(id); err != nil {
				return err
			}
		}
		if err := apply(tx, &entry, values); err != nil {
			return err
		}
		if id == 0 {
			return table(tx).Insert(&entry)
		}
		return table(tx).Update(entry)
	}
	s.delete = func(tx *store.Tx, id int64) error { return table(tx).Delete(id) }
	return s
}

func yesNo(value bool) string {
	if value {
		return "Ja"
	}
	return "Nein"
}

func with(field tickets.Field, value string) tickets.Field {
	field.Value = value
	return field
}

// toggle is a check box. A new entry starts as active.
func toggle(name, label string, value bool) tickets.Field {
	return tickets.Field{Name: name, Label: label, Kind: tickets.SwitchField, Value: strconv.FormatBool(value)}
}

func active(id int64, value bool) tickets.Field { return toggle("active", "Aktiv", value || id == 0) }

func listField(name, label string, values []string) tickets.Field {
	return tickets.Field{Name: name, Label: label, Kind: tickets.LongField, MaxLength: 4000, Help: "Ein Eintrag pro Zeile",
		Value: strings.Join(values, "\n")}
}

func lines(text string) (list []string) {
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line != "" && !slices.Contains(list, line) {
			list = append(list, line)
		}
	}
	return list
}

func invalid(field, message string) error {
	return &tickets.Error{Code: tickets.Invalid, Message: message, Field: field}
}

// Sections lists everything that is edited as a list.
var Sections = []Section{users, profiles, departments, locations, costCenters, devices, holidays}

var users = describe(
	Section{Key: "benutzer", Title: "Benutzer und Rollen", Singular: "Benutzer", Columns: []string{"Name", "Benutzername", "Rollen", "Aktiv"},
		Help: "Rollen bestimmen, welche Tickets eine Person erhält. Wer keine Rolle hat, kann trotzdem Einführungsperson sein."},
	func(tx *store.Tx) store.Table[model.User] { return tx.Users },
	func(u model.User) Row {
		var roles []string
		for _, role := range u.Roles {
			roles = append(roles, role.Label())
		}
		return Row{u.ID, []string{u.Name, u.Username, strings.Join(roles, ", "), yesNo(u.Active)}}
	},
	func(_ *store.Tx, u model.User) ([]tickets.Field, error) {
		help := "8 bis 72 Zeichen. Leer: Anmeldung nur mit AD-Passwort möglich"
		if u.PasswordHash != "" {
			help = "Ein Passwort ist gesetzt. Leer lassen, um es zu behalten"
		}
		fields := []tickets.Field{
			with(tickets.PersonField("name", "Name"), u.Name),
			{Name: "username", Label: "Benutzername", Kind: tickets.TextField, Required: true, MaxLength: 64, Value: u.Username,
				Pattern: `[a-z0-9][a-z0-9._\-]*`, Rule: "Bitte nur Kleinbuchstaben, Ziffern, Punkt, Bindestrich und Unterstrich eingeben"},
			{Name: "email", Label: "E-Mail", Kind: tickets.TextField, Value: u.Email, MaxLength: 200, Help: "Für interne Benachrichtigungen"},
			{Name: "password", Label: "Neues Passwort", Kind: tickets.PasswordField, Help: help},
		}
		for _, role := range model.AssignableRoles {
			fields = append(fields, toggle("role_"+string(role), "Role: "+role.Label(), u.Has(role)))
		}
		return append(fields, active(u.ID, u.Active)), nil
	},
	func(tx *store.Tx, u *model.User, values map[string]string) error {
		if email := values["email"]; email != "" {
			if address, err := mail.ParseAddress(email); err != nil || address.Address != email {
				return invalid("email", "E-Mail: Das ist keine gültige Adresse")
			}
		}
		if password := values["password"]; password != "" {
			hash, err := HashPassword(password)
			if err != nil {
				return invalid("password", err.Error())
			}
			u.PasswordHash = hash
		}
		u.Name, u.Username, u.Email, u.Active, u.Roles = values["name"], values["username"], values["email"], values["active"] == "true", nil
		for _, role := range model.AssignableRoles {
			if values["role_"+string(role)] == "true" {
				u.Roles = append(u.Roles, role)
			}
		}
		if u.Active && u.Has(model.RoleAdmin) {
			return nil
		}
		others, err := tx.Users.Find(store.Eq{"active": true})
		for _, other := range others {
			if other.ID != u.ID && other.Has(model.RoleAdmin) {
				return err
			}
		}
		return errors.Join(err, invalid("active", "Es muss mindestens eine aktive Person mit der Rolle Administrator bleiben"))
	})

var profiles = describe(
	Section{Key: "rollenprofile", Title: "Rollenprofile", Singular: "Rollenprofil", Columns: []string{"Name", "AD-Gruppen", "Unterweisung nötig", "Aktiv"},
		Help: "Ein Rollenprofil bündelt Rechte, Software und Zutritte. Werkstatt und Hochvolt verlangen immer die bestätigte Sicherheitsunterweisung."},
	func(tx *store.Tx) store.Table[model.RoleProfile] { return tx.RoleProfiles },
	func(p model.RoleProfile) Row {
		return Row{p.ID, []string{p.Name, strings.Join(p.Groups, ", "), yesNo(p.NeedsTraining()), yesNo(p.Active)}}
	},
	func(_ *store.Tx, p model.RoleProfile) ([]tickets.Field, error) {
		return []tickets.Field{with(tickets.ShortField("name", "Name", ""), p.Name), listField("groups", "AD-Gruppen", p.Groups),
			listField("software", "Software", p.Software), listField("floors", "Stockwerke", p.Floors),
			toggle("workshop", "Zutritt zur Werkstatt", p.Workshop), toggle("charging", "Zutritt zur Ladestation", p.ChargingStation),
			toggle("highVoltage", "Arbeit an Hochvolt-Systemen", p.HighVoltage), active(p.ID, p.Active)}, nil
	},
	func(_ *store.Tx, p *model.RoleProfile, values map[string]string) error {
		p.Name, p.Groups, p.Software, p.Floors = values["name"], lines(values["groups"]), lines(values["software"]), lines(values["floors"])
		p.Workshop, p.ChargingStation = values["workshop"] == "true", values["charging"] == "true"
		p.HighVoltage, p.Active = values["highVoltage"] == "true", values["active"] == "true"
		return nil
	})

var departments = describe(
	Section{Key: "abteilungen", Title: "Abteilungen", Singular: "Abteilung", Columns: []string{"Name", "Gehört zur Entwicklung", "Aktiv"},
		Help: "Bei Abteilungen der Entwicklung verlangt der Prozess die Geheimhaltungsvereinbarung."},
	func(tx *store.Tx) store.Table[model.Department] { return tx.Departments },
	func(d model.Department) Row {
		return Row{d.ID, []string{d.Name, yesNo(d.IsDevelopment), yesNo(d.Active)}}
	},
	func(_ *store.Tx, d model.Department) ([]tickets.Field, error) {
		return []tickets.Field{with(tickets.ShortField("name", "Name", ""), d.Name),
			toggle("development", "Gehört zur Entwicklung", d.IsDevelopment), active(d.ID, d.Active)}, nil
	},
	func(_ *store.Tx, d *model.Department, values map[string]string) error {
		d.Name, d.IsDevelopment, d.Active = values["name"], values["development"] == "true", values["active"] == "true"
		return nil
	})

var locations = describe(
	Section{Key: "standorte", Title: "Standorte", Singular: "Standort", Columns: []string{"Name", "Aktiv"}},
	func(tx *store.Tx) store.Table[model.Location] { return tx.Locations },
	func(l model.Location) Row { return Row{l.ID, []string{l.Name, yesNo(l.Active)}} },
	func(_ *store.Tx, l model.Location) ([]tickets.Field, error) {
		return []tickets.Field{with(tickets.ShortField("name", "Name", ""), l.Name), active(l.ID, l.Active)}, nil
	},
	func(_ *store.Tx, l *model.Location, values map[string]string) error {
		l.Name, l.Active = values["name"], values["active"] == "true"
		return nil
	})

var costCenters = describe(
	Section{Key: "kostenstellen", Title: "Kostenstellen", Singular: "Kostenstelle", Columns: []string{"Nummer", "Name", "Aktiv"}},
	func(tx *store.Tx) store.Table[model.CostCenter] { return tx.CostCenters },
	func(c model.CostCenter) Row { return Row{c.ID, []string{c.Number, c.Name, yesNo(c.Active)}} },
	func(_ *store.Tx, c model.CostCenter) ([]tickets.Field, error) {
		return []tickets.Field{{Name: "number", Label: "Nummer", Kind: tickets.TextField, Required: true, Value: c.Number,
			Pattern: `[0-9]{3,10}`, MaxLength: 10, Rule: "Bitte 3 bis 10 Ziffern eingeben"},
			with(tickets.ShortField("name", "Name", ""), c.Name), active(c.ID, c.Active)}, nil
	},
	func(_ *store.Tx, c *model.CostCenter, values map[string]string) error {
		c.Number, c.Name, c.Active = values["number"], values["name"], values["active"] == "true"
		return nil
	})

func inUse(d model.Device) bool {
	return d.Status == model.DeviceReserved || d.Status == model.DeviceIssued
}

var devices = describe(
	Section{Key: "geraete", Title: "Geräte", Singular: "Gerät", Columns: []string{"Art", "Modell", "Seriennummer", "Status"},
		Help: "Reservierte und ausgegebene Geräte ändern ihren Status nur über die Tickets."},
	func(tx *store.Tx) store.Table[model.Device] { return tx.Devices },
	func(d model.Device) Row {
		return Row{d.ID, []string{d.Kind.Label(), d.Model, d.Serial, d.Status.Label()}}
	},
	func(_ *store.Tx, d model.Device) ([]tickets.Field, error) {
		if d.ID == 0 {
			d.Status = model.DeviceInStock
		}
		kinds, states := []tickets.Option{}, []tickets.Option{}
		for _, kind := range model.DeviceKinds {
			kinds = append(kinds, tickets.Option{Value: string(kind), Label: kind.Label()})
		}
		possible := []model.DeviceStatus{model.DeviceInStock, model.DeviceRetired}
		if inUse(d) {
			possible = []model.DeviceStatus{d.Status}
		}
		for _, status := range possible {
			states = append(states, tickets.Option{Value: string(status), Label: status.Label()})
		}
		return []tickets.Field{{Name: "kind", Label: "Art", Kind: tickets.SelectField, Required: true, Value: string(d.Kind), Options: kinds},
			with(tickets.ShortField("model", "Modell", "Hersteller und Typ"), d.Model),
			with(tickets.SerialField("serial", "Seriennummer"), d.Serial),
			{Name: "status", Label: "Status", Kind: tickets.SelectField, Required: true, Value: string(d.Status), Options: states}}, nil
	},
	func(tx *store.Tx, d *model.Device, values map[string]string) error {
		if inUse(*d) && values["kind"] != string(d.Kind) {
			return invalid("kind", "Art: Das Gerät ist einer Person zugeteilt")
		}
		d.Kind, d.Model, d.Serial = model.DeviceKind(values["kind"]), values["model"], values["serial"]
		d.Status = model.DeviceStatus(values["status"])
		return nil
	})

var holidays = describe(
	Section{Key: "feiertage", Title: "Feiertage", Singular: "Feiertag", Columns: []string{"Datum", "Name"}, CanDelete: true,
		Help: "Feiertage zählen nicht als Arbeitstage. Bereits laufende Zeitereignisse ändern sich nicht."},
	func(tx *store.Tx) store.Table[model.Holiday] { return tx.Holidays },
	func(h model.Holiday) Row { return Row{h.ID, []string{h.Day.Swiss(), h.Name}} },
	func(_ *store.Tx, h model.Holiday) ([]tickets.Field, error) {
		return []tickets.Field{{Name: "day", Label: "Datum", Kind: tickets.DateField, Required: true, Value: string(h.Day)},
			with(tickets.ShortField("name", "Name", ""), h.Name)}, nil
	},
	func(_ *store.Tx, h *model.Holiday, values map[string]string) error {
		h.Day, h.Name = model.Date(values["day"]), values["name"]
		return nil
	})

// FindSection returns the section with the key.
func FindSection(key string) (Section, bool) {
	for _, section := range Sections {
		if section.Key == key {
			return section, true
		}
	}
	return Section{}, false
}

// Rows lists the entries of a section.
func (s *Service) Rows(ctx context.Context, section Section) (rows []Row, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		rows, err = section.rows(tx)
		return err
	})
	return rows, err
}

// Form returns the fields of an entry. ID 0 is a new entry.
func (s *Service) Form(ctx context.Context, section Section, id int64) (fields []tickets.Field, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		fields, err = section.form(tx, id)
		return err
	})
	return fields, err
}

// Save checks and stores an entry and writes the change into the audit log.
func (s *Service) Save(ctx context.Context, actor model.User, section Section, id int64, input map[string]string) error {
	err := s.change(ctx, actor, func(tx *store.Tx) (string, error) {
		// The process reserves devices under the same lock.
		if section.Key == devices.Key {
			if _, err := tx.Next("lock:inventory"); err != nil {
				return "", err
			}
		}
		fields, err := section.form(tx, id)
		if err != nil {
			return "", err
		}
		values, err := tickets.Check(fields, input)
		if err != nil {
			return "", err
		}
		if err := section.save(tx, id, values); err != nil {
			return "", err
		}
		return changes(section.Singular+" «"+title(fields, values)+"»", id == 0, fields, values), nil
	})
	if errors.Is(err, store.ErrConflict) {
		return invalid("", section.Singular+": Diesen Eintrag gibt es bereits")
	}
	return err
}

// Delete removes an entry of a section that allows it.
func (s *Service) Delete(ctx context.Context, actor model.User, section Section, id int64) error {
	if !section.CanDelete {
		return &tickets.Error{Code: tickets.Forbidden, Message: "Dieser Eintrag kann nur deaktiviert werden"}
	}
	return s.change(ctx, actor, func(tx *store.Tx) (string, error) {
		fields, err := section.form(tx, id)
		if err != nil {
			return "", err
		}
		var texts []string
		for _, field := range fields {
			texts = append(texts, field.Value)
		}
		return section.Singular + " gelöscht: " + strings.Join(texts, ", "), section.delete(tx, id)
	})
}

// change runs one administrative change and logs it. An empty text means that
// nothing has changed.
func (s *Service) change(ctx context.Context, actor model.User, fn func(*store.Tx) (string, error)) error {
	if !actor.Has(model.RoleAdmin) {
		return &tickets.Error{Code: tickets.Forbidden, Message: "Nur Administratoren können Einstellungen ändern"}
	}
	return s.Store.Update(ctx, func(tx *store.Tx) error {
		// Changes run one after the other. Otherwise two administrators could
		// remove each other's role at the same time.
		if _, err := tx.Next("lock:admin"); err != nil {
			return err
		}
		text, err := fn(tx)
		if err != nil || text == "" {
			return err
		}
		return tx.Log.Insert(&model.LogEntry{At: s.Now(), Actor: actor.Name, Text: text})
	})
}

func title(fields []tickets.Field, values map[string]string) string {
	for _, name := range []string{"username", "serial", "number", "name"} {
		for _, field := range fields {
			if field.Name == name {
				return values[name]
			}
		}
	}
	return ""
}

// changes describes the old and the new values. Passwords stay secret.
func changes(subject string, created bool, fields []tickets.Field, values map[string]string) string {
	var list []string
	for _, field := range fields {
		before, after := show(field, field.Value), show(field, values[field.Name])
		switch {
		case field.Kind == tickets.PasswordField:
			if values[field.Name] != "" {
				list = append(list, field.Label+": geändert (Wert verborgen)")
			}
		case before != after || created && values[field.Name] != "":
			if created {
				list = append(list, field.Label+": "+after)
			} else {
				list = append(list, fmt.Sprintf("%s: %s → %s", field.Label, before, after))
			}
		}
	}
	if len(list) == 0 {
		return ""
	}
	verb := " geändert: "
	if created {
		verb = " angelegt: "
	}
	return subject + verb + strings.Join(list, "; ")
}

func show(field tickets.Field, value string) string {
	for _, option := range field.Options {
		if option.Value == value {
			return option.Label
		}
	}
	switch value {
	case "":
		return "(leer)"
	case "true":
		return "Ja"
	case "false":
		return "Nein"
	}
	return strings.Join(lines(value), ", ")
}
