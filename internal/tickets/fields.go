package tickets

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

// FieldKind is the type of an input field.
type FieldKind string

// The kinds of input fields.
const (
	TextField    FieldKind = "text"
	DateField    FieldKind = "date"
	NumberField  FieldKind = "number"
	SelectField  FieldKind = "select"
	ConfirmField FieldKind = "checkbox" // must be ticked
)

// Option is one choice of a select field.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Field is one input of a ticket. Web forms and the REST API share it.
type Field struct {
	Name     string    `json:"name"`
	Label    string    `json:"label"`
	Kind     FieldKind `json:"type"`
	Required bool      `json:"required"`
	Options  []Option  `json:"options,omitempty"`
	Value    string    `json:"value,omitempty"`
	Help     string    `json:"help,omitempty"`
	Max      int       `json:"max,omitempty"` // numbers only
}

const maxText = 200

// problem says what is wrong with one value. An incomplete value is missing or
// names something unknown; any other problem is a mistake in the format.
type problem struct {
	field, message string
	incomplete     bool
}

func (p problem) err() error { return invalidField(p.field, "%s", p.message) }

// check cleans the values and returns the first problem of every field.
func check(fields []Field, input map[string]string) (values map[string]string, problems []problem) {
	values = map[string]string{}
	known := map[string]bool{}
	for _, field := range fields {
		known[field.Name] = true
		value := strings.TrimSpace(input[field.Name])
		message, incomplete := "", false
		switch {
		case value == "" || field.Kind == ConfirmField && value != "true":
			if field.Required {
				message, incomplete = field.Label+": Bitte ausfüllen", true
			}
			if field.Kind == ConfirmField {
				message = field.Label + ": Bitte bestätigen"
			}
		case utf8.RuneCountInString(value) > maxText:
			message = field.Label + ": Der Text ist zu lang"
		case field.Kind == DateField:
			if _, err := model.ParseDate(value); err != nil {
				message = field.Label + ": Bitte ein Datum im Format JJJJ-MM-TT eingeben"
			}
		case field.Kind == NumberField:
			if number, err := strconv.Atoi(value); err != nil || number < 1 || number > field.Max {
				message = field.Label + ": Bitte eine ganze Zahl von 1 bis " + strconv.Itoa(field.Max) + " eingeben"
			}
		case field.Kind == SelectField:
			message, incomplete = field.Label+": «"+value+"» ist nicht bekannt", true
			for _, option := range field.Options {
				if strings.EqualFold(option.Value, value) {
					value, message, incomplete = option.Value, "", false
					break
				}
			}
		}
		values[field.Name] = value
		if message != "" {
			problems = append(problems, problem{field.Name, message, incomplete})
		}
	}
	for name := range input {
		if !known[name] {
			problems = append(problems, problem{name, "Das Feld «" + name + "» ist nicht bekannt", false})
		}
	}
	return values, problems
}

func confirm(label string) Field {
	return Field{Name: "confirmed", Label: label, Kind: ConfirmField, Required: true}
}

func options[T any](rows []T, option func(T) (value, label string, ok bool)) (list []Option) {
	for _, row := range rows {
		if value, label, ok := option(row); ok {
			list = append(list, Option{value, label})
		}
	}
	return list
}

func userOptions(tx *store.Tx, role model.Role) ([]Option, error) {
	users, err := tx.Users.Find(store.Eq{"active": true})
	return options(users, func(u model.User) (string, string, bool) {
		return u.Username, u.Name, role == "" || u.Has(role)
	}), err
}

// masterFields are the fields of T_Stamm. Starting a case uses the same ones.
func masterFields(tx *store.Tx) ([]Field, error) {
	departments, err := tx.Departments.Find(store.Eq{"active": true})
	if err != nil {
		return nil, err
	}
	locations, err := tx.Locations.Find(store.Eq{"active": true})
	if err != nil {
		return nil, err
	}
	supervisors, err := userOptions(tx, model.RoleSupervisor)
	return []Field{
		{Name: "firstName", Label: "Vorname", Kind: TextField, Required: true},
		{Name: "lastName", Label: "Nachname", Kind: TextField, Required: true},
		{Name: "entryDate", Label: "Eintrittsdatum", Kind: DateField, Required: true},
		{Name: "function", Label: "Funktion", Kind: TextField, Required: true},
		{Name: "department", Label: "Abteilung", Kind: SelectField, Required: true,
			Options: options(departments, func(d model.Department) (string, string, bool) { return d.Name, d.Name, true })},
		{Name: "supervisor", Label: "Vorgesetzte/r", Kind: SelectField, Required: true, Options: supervisors},
		{Name: "workload", Label: "Pensum in Prozent", Kind: NumberField, Required: true, Max: 100},
		{Name: "location", Label: "Standort", Kind: SelectField, Required: true,
			Options: options(locations, func(l model.Location) (string, string, bool) { return l.Name, l.Name, true })},
		{Name: "iban", Label: "IBAN des Lohnkontos", Kind: TextField,
			Help: "Freiwillig. Fehlt sie, erhält Finanzen ein Ticket."},
	}, err
}

func dateFields() []Field {
	return []Field{
		{Name: "exitDate", Label: "Austrittsdatum", Kind: DateField, Required: true, Help: "Ende des Arbeitsvertrags"},
		{Name: "lastWorkDay", Label: "Letzter Arbeitstag", Kind: DateField, Required: true,
			Help: "Kann wegen Ferien oder Freistellung vor dem Austrittsdatum liegen"},
	}
}
