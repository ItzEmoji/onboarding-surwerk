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
	form   func(tx *store.Tx, id int64) ([]tickets.Field, error)                 // id 0 is a new entry
	save   func(tx *store.Tx, id int64, values map[string]string) (int64, error) // returns the ID
	all    func(tx *store.Tx) ([]Entry, error)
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
	s.save = func(tx *store.Tx, id int64, values map[string]string) (_ int64, err error) {
		var entry T
		if id != 0 {
			if entry, err = table(tx).Lock(id); err != nil {
				return id, err
			}
		}
		if err := apply(tx, &entry, values); err != nil {
			return id, err
		}
		if id != 0 {
			return id, table(tx).Update(entry)
		}
		err = table(tx).Insert(&entry)
		return row(entry).ID, err
	}
	s.all = func(tx *store.Tx) (list []Entry, err error) {
		entries, err := table(tx).Find(nil)
		for _, entry := range entries {
			fields, err := form(tx, entry)
			if err != nil {
				return nil, err
			}
			list = append(list, Entry{row(entry).ID, fields})
		}
		return list, err
	}
	s.delete = func(tx *store.Tx, id int64) error { return table(tx).Delete(id) }
	return s
}

func yesNo(value bool, l texts.Language) string {
	if value {
		return texts.Yes.In(l)
	}
	return texts.No.In(l)
}

func with(field tickets.Field, value string) tickets.Field {
	field.Value = value
	return field
}

// toggle is a check box. A new entry starts as active.
func toggle(name, label string, value bool) tickets.Field {
	return tickets.Field{Name: name, Label: label, Kind: tickets.SwitchField, Value: strconv.FormatBool(value)}
}

func active(id int64, value bool, l texts.Language) tickets.Field {
	return toggle("active", texts.Active.In(l), value || id == 0)
}

func listField(name string, label texts.Text, values []string, l texts.Language) tickets.Field {
	return tickets.Field{Name: name, Label: label.In(l), Kind: tickets.LongField, MaxLength: 4000, Help: texts.OnePerLine.In(l),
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

func invalid(field string, message texts.Phrase) error {
	return &tickets.Error{Code: tickets.Invalid, Message: message, Field: field}
}

// Sections lists everything that is edited as a list, with texts in one language.
func Sections(l texts.Language) []Section {
	return []Section{userSection(l), profiles(l), departments(l), locations(l), costCenters(l), devices(l), holidays(l)}
}

func profiles(l texts.Language) Section {
	return describe(
		Section{Key: "role-profiles", Title: texts.RoleProfiles.In(l), Singular: texts.RoleProfile.In(l), Columns: []string{texts.Name.In(l), texts.ADGroups.In(l), texts.TrainingNeeded.In(l), texts.Active.In(l)},
			Help: texts.RoleProfilesHelp.In(l)},
		func(tx *store.Tx) store.Table[model.RoleProfile] { return tx.RoleProfiles },
		func(p model.RoleProfile) Row {
			return Row{ID: p.ID, Cells: []string{p.Name, strings.Join(p.Groups, ", "), yesNo(p.NeedsTraining(), l), yesNo(p.Active, l)}}
		},
		func(_ *store.Tx, p model.RoleProfile) ([]tickets.Field, error) {
			return []tickets.Field{with(tickets.ShortField("name", texts.Name, nil, l), p.Name), listField("groups", texts.ADGroups, p.Groups, l),
				listField("software", texts.Software, p.Software, l), listField("floors", texts.Floors, p.Floors, l),
				toggle("workshop", texts.WorkshopAccess.In(l), p.Workshop), toggle("chargingStation", texts.ChargingAccess.In(l), p.ChargingStation),
				toggle("highVoltage", texts.HighVoltageWork.In(l), p.HighVoltage), active(p.ID, p.Active, l)}, nil
		},
		func(_ *store.Tx, p *model.RoleProfile, values map[string]string) error {
			p.Name, p.Groups, p.Software, p.Floors = values["name"], lines(values["groups"]), lines(values["software"]), lines(values["floors"])
			p.Workshop, p.ChargingStation = values["workshop"] == "true", values["chargingStation"] == "true"
			p.HighVoltage, p.Active = values["highVoltage"] == "true", values["active"] == "true"
			return nil
		})
}

func departments(l texts.Language) Section {
	return describe(
		Section{Key: "departments", Title: texts.Departments.In(l), Singular: texts.Department.In(l), Columns: []string{texts.Name.In(l), texts.IsDevelopment.In(l), texts.Active.In(l)},
			Help: texts.DepartmentsHelp.In(l)},
		func(tx *store.Tx) store.Table[model.Department] { return tx.Departments },
		func(d model.Department) Row {
			return Row{ID: d.ID, Cells: []string{d.Name, yesNo(d.IsDevelopment, l), yesNo(d.Active, l)}}
		},
		func(_ *store.Tx, d model.Department) ([]tickets.Field, error) {
			return []tickets.Field{with(tickets.ShortField("name", texts.Name, nil, l), d.Name),
				toggle("development", texts.IsDevelopment.In(l), d.IsDevelopment), active(d.ID, d.Active, l)}, nil
		},
		func(_ *store.Tx, d *model.Department, values map[string]string) error {
			d.Name, d.IsDevelopment, d.Active = values["name"], values["development"] == "true", values["active"] == "true"
			return nil
		})
}

func locations(l texts.Language) Section {
	return describe(
		Section{Key: "locations", Title: texts.Locations.In(l), Singular: texts.Location.In(l), Columns: []string{texts.Name.In(l), texts.Active.In(l)}},
		func(tx *store.Tx) store.Table[model.Location] { return tx.Locations },
		func(place model.Location) Row {
			return Row{ID: place.ID, Cells: []string{place.Name, yesNo(place.Active, l)}}
		},
		func(_ *store.Tx, place model.Location) ([]tickets.Field, error) {
			return []tickets.Field{with(tickets.ShortField("name", texts.Name, nil, l), place.Name), active(place.ID, place.Active, l)}, nil
		},
		func(_ *store.Tx, place *model.Location, values map[string]string) error {
			place.Name, place.Active = values["name"], values["active"] == "true"
			return nil
		})
}

func costCenters(l texts.Language) Section {
	return describe(
		Section{Key: "cost-centres", Title: texts.CostCentres.In(l), Singular: texts.CostCentre.In(l), Columns: []string{texts.Number.In(l), texts.Name.In(l), texts.Active.In(l)}},
		func(tx *store.Tx) store.Table[model.CostCenter] { return tx.CostCenters },
		func(c model.CostCenter) Row {
			return Row{ID: c.ID, Cells: []string{c.Number, c.Name, yesNo(c.Active, l)}}
		},
		func(_ *store.Tx, c model.CostCenter) ([]tickets.Field, error) {
			return []tickets.Field{{Name: "number", Label: texts.Number.In(l), Kind: tickets.TextField, Required: true, Value: c.Number,
				Pattern: `[0-9]{3,10}`, MaxLength: 10, Rule: texts.NumberRule.In(l)},
				with(tickets.ShortField("name", texts.Name, nil, l), c.Name), active(c.ID, c.Active, l)}, nil
		},
		func(_ *store.Tx, c *model.CostCenter, values map[string]string) error {
			c.Number, c.Name, c.Active = values["number"], values["name"], values["active"] == "true"
			return nil
		})
}

func inUse(d model.Device) bool {
	return d.Status == model.DeviceReserved || d.Status == model.DeviceIssued
}

func devices(l texts.Language) Section {
	return describe(
		Section{Key: "devices", Title: texts.Devices.In(l), Singular: texts.Device.In(l), Columns: []string{texts.Kind.In(l), texts.DeviceModel.In(l), texts.SerialNumber.In(l), texts.Status.In(l)},
			Help: texts.DevicesHelp.In(l)},
		func(tx *store.Tx) store.Table[model.Device] { return tx.Devices },
		func(d model.Device) Row {
			return Row{ID: d.ID, Cells: []string{d.Kind.Label().In(l), d.Model, d.Serial, d.Status.Label().In(l)}}
		},
		func(_ *store.Tx, d model.Device) ([]tickets.Field, error) {
			if d.ID == 0 {
				d.Status = model.DeviceInStock
			}
			kinds, states := []tickets.Option{}, []tickets.Option{}
			for _, kind := range model.DeviceKinds {
				kinds = append(kinds, tickets.Option{Value: string(kind), Label: kind.Label().In(l)})
			}
			possible := []model.DeviceStatus{model.DeviceInStock, model.DeviceRetired}
			if inUse(d) {
				possible = []model.DeviceStatus{d.Status}
			}
			for _, status := range possible {
				states = append(states, tickets.Option{Value: string(status), Label: status.Label().In(l)})
			}
			return []tickets.Field{{Name: "kind", Label: texts.Kind.In(l), Kind: tickets.SelectField, Required: true, Value: string(d.Kind), Options: kinds},
				with(tickets.ShortField("model", texts.DeviceModel, texts.DeviceModelHelp, l), d.Model),
				with(tickets.SerialField("serial", texts.SerialNumber, l), d.Serial),
				{Name: "status", Label: texts.Status.In(l), Kind: tickets.SelectField, Required: true, Value: string(d.Status), Options: states}}, nil
		},
		func(tx *store.Tx, d *model.Device, values map[string]string) error {
			if inUse(*d) && values["kind"] != string(d.Kind) {
				return invalid("kind", texts.DeviceInUse)
			}
			d.Kind, d.Model, d.Serial = model.DeviceKind(values["kind"]), values["model"], values["serial"]
			d.Status = model.DeviceStatus(values["status"])
			return nil
		})
}

func holidays(l texts.Language) Section {
	return describe(
		Section{Key: "holidays", Title: texts.Holidays.In(l), Singular: texts.Holiday.In(l), Columns: []string{texts.Date.In(l), texts.Name.In(l)}, CanDelete: true,
			Help: texts.HolidaysHelp.In(l)},
		func(tx *store.Tx) store.Table[model.Holiday] { return tx.Holidays },
		func(h model.Holiday) Row { return Row{ID: h.ID, Cells: []string{h.Day.In(l), h.Name}} },
		func(_ *store.Tx, h model.Holiday) ([]tickets.Field, error) {
			return []tickets.Field{{Name: "day", Label: texts.Date.In(l), Kind: tickets.DateField, Required: true, Value: string(h.Day)},
				with(tickets.ShortField("name", texts.Name, nil, l), h.Name)}, nil
		},
		func(_ *store.Tx, h *model.Holiday, values map[string]string) error {
			h.Day, h.Name = model.Date(values["day"]), values["name"]
			return nil
		})
}

// FindSection returns the section with the key.
func FindSection(l texts.Language, key string) (Section, bool) {
	for _, section := range Sections(l) {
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
	_, err := s.save(ctx, actor, section, id, func([]tickets.Field) (map[string]string, error) { return input, nil })
	return err
}

func (s *Service) save(ctx context.Context, actor model.User, section Section, id int64, input func([]tickets.Field) (map[string]string, error)) (saved int64, err error) {
	err = s.change(ctx, actor, func(tx *store.Tx) (string, error) {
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
		entered, err := input(fields)
		if err != nil {
			return "", err
		}
		values, err := tickets.Check(fields, entered)
		if err != nil {
			return "", err
		}
		// The log has the language of the installation, whoever makes the change.
		own, _ := FindSection(texts.Current(), section.Key)
		logged, err := own.form(tx, id)
		if err != nil {
			return "", err
		}
		if saved, err = section.save(tx, id, values); err != nil {
			return "", err
		}
		name, err := section.nameOf(tx, id, fields, values)
		return changes(own.Singular+" "+texts.Quoted.With(name).String(), id == 0, logged, values), err
	})
	if errors.Is(err, store.ErrConflict) {
		return 0, invalid("", texts.EntryExists.With(section.Singular))
	}
	return saved, err
}

// Delete removes an entry of a section that allows it.
func (s *Service) Delete(ctx context.Context, actor model.User, section Section, id int64, match string) error {
	if !section.CanDelete {
		return &tickets.Error{Code: tickets.Forbidden, Message: texts.OnlyDeactivate}
	}
	return s.change(ctx, actor, func(tx *store.Tx) (string, error) {
		own, _ := FindSection(texts.Current(), section.Key)
		fields, err := own.form(tx, id)
		if err != nil {
			return "", err
		}
		if err := matches(fields, match); err != nil {
			return "", err
		}
		var values []string
		for _, field := range fields {
			values = append(values, field.Value)
		}
		return texts.DeletedList.With(own.Singular, strings.Join(values, ", ")).String(), section.delete(tx, id)
	})
}

// change runs one administrative change and logs it. An empty text means that
// nothing has changed.
func (s *Service) change(ctx context.Context, actor model.User, fn func(*store.Tx) (string, error)) error {
	if !actor.Has(model.RoleAdmin) {
		return &tickets.Error{Code: tickets.Forbidden, Message: texts.OnlyAdministratorsChange}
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
		case field.Kind == tickets.PasswordField, field.Kind == tickets.NewPasswordField:
			if values[field.Name] != "" {
				list = append(list, texts.ChangedHidden.With(field.Label).String())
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
	text := texts.ChangedList
	if created {
		text = texts.CreatedList
	}
	return text.With(subject, strings.Join(list, "; ")).String()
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
