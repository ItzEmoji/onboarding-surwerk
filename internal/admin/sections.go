package admin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// Row is one line of a list in the administration.
type Row struct {
	ID      int64
	Cells   []string
	Filter  string // value of the filter that shows this row
	Picture string
}

// Section is a list that administrators can edit, such as departments.
type Section struct {
	Key, Title, Singular, Help string
	Columns                    []string
	CanDelete                  bool
	Filters                    []tickets.Option // optional, narrow the list

	rows   func(tx *store.Tx) ([]Row, error)
	form   func(tx *store.Tx, id int64) ([]tickets.Field, error) // id 0 is a new entry
	save   func(tx *store.Tx, id int64, values map[string]string) error
	delete func(tx *store.Tx, id int64) error
	// details is optional: what the page shows but does not let people change.
	details func(tx *store.Tx, id int64) ([]tickets.Detail, error)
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
		return texts.Yes.String()
	}
	return texts.No.String()
}

func with(field tickets.Field, value string) tickets.Field {
	field.Value = value
	return field
}

// toggle is a check box. A new entry starts as active.
func toggle(name, label string, value bool) tickets.Field {
	return tickets.Field{Name: name, Label: label, Kind: tickets.SwitchField, Value: strconv.FormatBool(value)}
}

func active(id int64, value bool) tickets.Field {
	return toggle("active", texts.Active.String(), value || id == 0)
}

func listField(name, label string, values []string) tickets.Field {
	return tickets.Field{Name: name, Label: label, Kind: tickets.LongField, MaxLength: 4000, Help: texts.OnePerLine.String(),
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
func Sections() []Section {
	return []Section{userSection(), profiles(), departments(), locations(), costCenters(), devices(), holidays()}
}

func profiles() Section {
	return describe(
		Section{Key: "role-profiles", Title: texts.RoleProfiles.String(), Singular: texts.RoleProfile.String(), Columns: []string{"Name", texts.ADGroups.String(), texts.TrainingNeeded.String(), texts.Active.String()},
			Help: texts.RoleProfilesHelp.String()},
		func(tx *store.Tx) store.Table[model.RoleProfile] { return tx.RoleProfiles },
		func(p model.RoleProfile) Row {
			return Row{ID: p.ID, Cells: []string{p.Name, strings.Join(p.Groups, ", "), yesNo(p.NeedsTraining()), yesNo(p.Active)}}
		},
		func(_ *store.Tx, p model.RoleProfile) ([]tickets.Field, error) {
			return []tickets.Field{with(tickets.ShortField("name", "Name", ""), p.Name), listField("groups", texts.ADGroups.String(), p.Groups),
				listField("software", "Software", p.Software), listField("floors", texts.Floors.String(), p.Floors),
				toggle("workshop", texts.WorkshopAccess.String(), p.Workshop), toggle("charging", texts.ChargingAccess.String(), p.ChargingStation),
				toggle("highVoltage", texts.HighVoltageWork.String(), p.HighVoltage), active(p.ID, p.Active)}, nil
		},
		func(_ *store.Tx, p *model.RoleProfile, values map[string]string) error {
			p.Name, p.Groups, p.Software, p.Floors = values["name"], lines(values["groups"]), lines(values["software"]), lines(values["floors"])
			p.Workshop, p.ChargingStation = values["workshop"] == "true", values["charging"] == "true"
			p.HighVoltage, p.Active = values["highVoltage"] == "true", values["active"] == "true"
			return nil
		})
}

func departments() Section {
	return describe(
		Section{Key: "departments", Title: texts.Departments.String(), Singular: texts.Department.String(), Columns: []string{"Name", texts.IsDevelopment.String(), texts.Active.String()},
			Help: texts.DepartmentsHelp.String()},
		func(tx *store.Tx) store.Table[model.Department] { return tx.Departments },
		func(d model.Department) Row {
			return Row{ID: d.ID, Cells: []string{d.Name, yesNo(d.IsDevelopment), yesNo(d.Active)}}
		},
		func(_ *store.Tx, d model.Department) ([]tickets.Field, error) {
			return []tickets.Field{with(tickets.ShortField("name", "Name", ""), d.Name),
				toggle("development", texts.IsDevelopment.String(), d.IsDevelopment), active(d.ID, d.Active)}, nil
		},
		func(_ *store.Tx, d *model.Department, values map[string]string) error {
			d.Name, d.IsDevelopment, d.Active = values["name"], values["development"] == "true", values["active"] == "true"
			return nil
		})
}

func locations() Section {
	return describe(
		Section{Key: "locations", Title: texts.Locations.String(), Singular: texts.Location.String(), Columns: []string{"Name", texts.Active.String()}},
		func(tx *store.Tx) store.Table[model.Location] { return tx.Locations },
		func(l model.Location) Row { return Row{ID: l.ID, Cells: []string{l.Name, yesNo(l.Active)}} },
		func(_ *store.Tx, l model.Location) ([]tickets.Field, error) {
			return []tickets.Field{with(tickets.ShortField("name", "Name", ""), l.Name), active(l.ID, l.Active)}, nil
		},
		func(_ *store.Tx, l *model.Location, values map[string]string) error {
			l.Name, l.Active = values["name"], values["active"] == "true"
			return nil
		})
}

func costCenters() Section {
	return describe(
		Section{Key: "cost-centres", Title: texts.CostCentres.String(), Singular: texts.CostCentre.String(), Columns: []string{texts.Number.String(), "Name", texts.Active.String()}},
		func(tx *store.Tx) store.Table[model.CostCenter] { return tx.CostCenters },
		func(c model.CostCenter) Row { return Row{ID: c.ID, Cells: []string{c.Number, c.Name, yesNo(c.Active)}} },
		func(_ *store.Tx, c model.CostCenter) ([]tickets.Field, error) {
			return []tickets.Field{{Name: "number", Label: texts.Number.String(), Kind: tickets.TextField, Required: true, Value: c.Number,
				Pattern: `[0-9]{3,10}`, MaxLength: 10, Rule: texts.NumberRule.String()},
				with(tickets.ShortField("name", "Name", ""), c.Name), active(c.ID, c.Active)}, nil
		},
		func(_ *store.Tx, c *model.CostCenter, values map[string]string) error {
			c.Number, c.Name, c.Active = values["number"], values["name"], values["active"] == "true"
			return nil
		})
}

func inUse(d model.Device) bool {
	return d.Status == model.DeviceReserved || d.Status == model.DeviceIssued
}

func devices() Section {
	return describe(
		Section{Key: "devices", Title: texts.Devices.String(), Singular: texts.Device.String(), Columns: []string{texts.Kind.String(), texts.DeviceModel.String(), texts.SerialNumber.String(), "Status"},
			Help: texts.DevicesHelp.String()},
		func(tx *store.Tx) store.Table[model.Device] { return tx.Devices },
		func(d model.Device) Row {
			return Row{ID: d.ID, Cells: []string{d.Kind.Label(), d.Model, d.Serial, d.Status.Label()}}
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
			return []tickets.Field{{Name: "kind", Label: texts.Kind.String(), Kind: tickets.SelectField, Required: true, Value: string(d.Kind), Options: kinds},
				with(tickets.ShortField("model", texts.DeviceModel.String(), texts.DeviceModelHelp.String()), d.Model),
				with(tickets.SerialField("serial", texts.SerialNumber.String()), d.Serial),
				{Name: "status", Label: "Status", Kind: tickets.SelectField, Required: true, Value: string(d.Status), Options: states}}, nil
		},
		func(tx *store.Tx, d *model.Device, values map[string]string) error {
			if inUse(*d) && values["kind"] != string(d.Kind) {
				return invalid("kind", texts.DeviceInUse.String())
			}
			d.Kind, d.Model, d.Serial = model.DeviceKind(values["kind"]), values["model"], values["serial"]
			d.Status = model.DeviceStatus(values["status"])
			return nil
		})
}

func holidays() Section {
	return describe(
		Section{Key: "holidays", Title: texts.Holidays.String(), Singular: texts.Holiday.String(), Columns: []string{texts.Date.String(), "Name"}, CanDelete: true,
			Help: texts.HolidaysHelp.String()},
		func(tx *store.Tx) store.Table[model.Holiday] { return tx.Holidays },
		func(h model.Holiday) Row { return Row{ID: h.ID, Cells: []string{h.Day.Long(), h.Name}} },
		func(_ *store.Tx, h model.Holiday) ([]tickets.Field, error) {
			return []tickets.Field{{Name: "day", Label: texts.Date.String(), Kind: tickets.DateField, Required: true, Value: string(h.Day)},
				with(tickets.ShortField("name", "Name", ""), h.Name)}, nil
		},
		func(_ *store.Tx, h *model.Holiday, values map[string]string) error {
			h.Day, h.Name = model.Date(values["day"]), values["name"]
			return nil
		})
}

// FindSection returns the section with the key.
func FindSection(key string) (Section, bool) {
	for _, section := range Sections() {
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

// Details returns what an entry shows but does not let people change.
func (s *Service) Details(ctx context.Context, section Section, id int64) (details []tickets.Detail, err error) {
	if section.details == nil || id == 0 {
		return nil, nil
	}
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		details, err = section.details(tx, id)
		return err
	})
	return details, err
}

// Save checks and stores an entry and writes the change into the audit log.
func (s *Service) Save(ctx context.Context, actor model.User, section Section, id int64, input map[string]string) error {
	err := s.change(ctx, actor, func(tx *store.Tx) (string, error) {
		// The process reserves devices under the same lock.
		if section.Key == "devices" {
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
		name, err := section.nameOf(tx, id, fields, values)
		return changes(section.Singular+" "+fmt.Sprintf(texts.Quoted.String(), name), id == 0, fields, values), err
	})
	if errors.Is(err, store.ErrConflict) {
		return invalid("", section.Singular+texts.EntryExists.String())
	}
	return err
}

// Delete removes an entry of a section that allows it.
func (s *Service) Delete(ctx context.Context, actor model.User, section Section, id int64) error {
	if !section.CanDelete {
		return &tickets.Error{Code: tickets.Forbidden, Message: texts.OnlyDeactivate.String()}
	}
	return s.change(ctx, actor, func(tx *store.Tx) (string, error) {
		fields, err := section.form(tx, id)
		if err != nil {
			return "", err
		}
		var values []string
		for _, field := range fields {
			values = append(values, field.Value)
		}
		return section.Singular + texts.DeletedList.String() + strings.Join(values, ", "), section.delete(tx, id)
	})
}

// change runs one administrative change and logs it. An empty text means that
// nothing has changed.
func (s *Service) change(ctx context.Context, actor model.User, fn func(*store.Tx) (string, error)) error {
	if !actor.Has(model.RoleAdmin) {
		return &tickets.Error{Code: tickets.Forbidden, Message: texts.OnlyAdministratorsChange.String()}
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

// nameOf returns the text that identifies an entry in the audit log.
func (s Section) nameOf(tx *store.Tx, id int64, fields []tickets.Field, values map[string]string) (string, error) {
	for _, name := range []string{"username", "serial", "number", "name"} {
		for _, field := range fields {
			if field.Name == name {
				return values[name], nil
			}
		}
	}
	if s.details == nil || id == 0 {
		return "", nil
	}
	details, err := s.details(tx, id)
	if err != nil {
		return "", err
	}
	return details[0].Value, nil
}

// changes describes the old and the new values. Passwords stay secret.
func changes(subject string, created bool, fields []tickets.Field, values map[string]string) string {
	var list []string
	for _, field := range fields {
		before, after := show(field, field.Value), show(field, values[field.Name])
		switch {
		case field.Kind == tickets.PasswordField:
			if values[field.Name] != "" {
				list = append(list, field.Label+texts.ChangedHidden.String())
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
	verb := texts.ChangedList.String()
	if created {
		verb = texts.CreatedList.String()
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
		return texts.EmptyValue.String()
	case "true":
		return texts.Yes.String()
	case "false":
		return texts.No.String()
	}
	return strings.Join(lines(value), ", ")
}
