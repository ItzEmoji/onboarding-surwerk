package tickets

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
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
	// These kinds appear in the administration only.
	SwitchField   FieldKind = "switch" // may be ticked
	LongField     FieldKind = "textarea"
	PasswordField FieldKind = "password"
	TimeField     FieldKind = "time"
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

	// Limits of text fields. The browser checks them while typing, the server
	// checks them again.
	Pattern   string `json:"pattern,omitempty"`
	Rule      string `json:"rule,omitempty"` // the pattern in words, for the error message
	MinLength int    `json:"minLength,omitempty"`
	MaxLength int    `json:"maxLength,omitempty"`
	// Limits of date fields.
	Earliest model.Date `json:"earliest,omitempty"`
	Latest   model.Date `json:"latest,omitempty"`

	upper bool // store in capitals
}

const maxText = 200

// The patterns work in Go and in the pattern attribute of HTML.
const (
	namePattern   = `\p{L}[\p{L}\p{M} .'’\-]*`
	textPattern   = `.*[\p{L}\p{N}].*[\p{L}\p{N}].*`
	serialPattern = `[A-Za-z0-9\-]*[0-9][A-Za-z0-9\-]*`
)

// PersonField accepts the name of a person.
func PersonField(name, label string) Field {
	return Field{Name: name, Label: label, Kind: TextField, Required: true, Pattern: namePattern, MaxLength: 100,
		Rule: "Bitte nur Buchstaben, Leerzeichen, Bindestrich, Apostroph und Punkt eingeben"}
}

// ShortField accepts a short text with at least two letters or digits.
func ShortField(name, label, help string) Field {
	return Field{Name: name, Label: label, Kind: TextField, Required: true, Pattern: textPattern, MinLength: 2, MaxLength: 100, Help: help,
		Rule: "Bitte einen aussagekräftigen Text eingeben"}
}

// SerialField accepts the serial number of a device.
func SerialField(name, label string) Field {
	return Field{Name: name, Label: label, Kind: TextField, Required: true, Pattern: serialPattern, MinLength: 5, MaxLength: 30,
		Rule: "Bitte nur Buchstaben, Ziffern und Bindestrich eingeben, mit mindestens einer Ziffer",
		Help: "Steht auf dem Gerät, z. B. PF-4K7X21", upper: true}
}

// around limits a contract date to one year back and two years ahead, which
// catches typing mistakes such as 2207 instead of 2027.
func around(field Field, today model.Date) Field {
	field.Earliest, field.Latest = addYears(today, -1), addYears(today, 2)
	return field
}

// pastField accepts a day within the last year.
func pastField(name, label string, today model.Date) Field {
	return Field{Name: name, Label: label, Kind: DateField, Required: true, Earliest: addYears(today, -1), Latest: today}
}

func addYears(day model.Date, years int) model.Date {
	return model.DateOf(day.At(12, 0, time.UTC).AddDate(years, 0, 0))
}

// checkText returns what is wrong with the content of a text field.
func (f Field) checkText(value string) string {
	length := utf8.RuneCountInString(value)
	switch {
	case length < f.MinLength:
		return fmt.Sprintf("%s: Bitte mindestens %d Zeichen eingeben", f.Label, f.MinLength)
	case f.MaxLength > 0 && length > f.MaxLength:
		return fmt.Sprintf("%s: Bitte höchstens %d Zeichen eingeben", f.Label, f.MaxLength)
	case f.Pattern != "" && !regexp.MustCompile("^(?:"+f.Pattern+")$").MatchString(value):
		return f.Label + ": " + f.Rule
	}
	return ""
}

func (f Field) checkDate(value string) string {
	day, err := model.ParseDate(value)
	switch {
	case err != nil:
		return f.Label + ": Bitte ein Datum im Format JJJJ-MM-TT eingeben"
	case f.Earliest != "" && day < f.Earliest:
		return f.Label + ": Das Datum darf nicht vor dem " + f.Earliest.Swiss() + " liegen"
	case f.Latest != "" && day > f.Latest:
		return f.Label + ": Das Datum darf nicht nach dem " + f.Latest.Swiss() + " liegen"
	}
	return ""
}

// problem says what is wrong with one value. An incomplete value is missing or
// names something unknown; any other problem is a mistake in the format.
type problem struct {
	field, message string
	incomplete     bool
}

func (p problem) err() error { return invalidField(p.field, "%s", p.message) }

// Check cleans the values of a form and returns the first problem.
func Check(fields []Field, input map[string]string) (map[string]string, error) {
	values, problems := check(fields, input)
	if len(problems) > 0 {
		return values, problems[0].err()
	}
	return values, nil
}

// check cleans the values and returns the first problem of every field.
func check(fields []Field, input map[string]string) (values map[string]string, problems []problem) {
	values = map[string]string{}
	known := map[string]bool{}
	for _, field := range fields {
		known[field.Name] = true
		value := strings.TrimSpace(input[field.Name])
		message, incomplete := "", false
		switch {
		case field.Kind == SwitchField:
			value = strconv.FormatBool(value == "true")
		case value == "" || field.Kind == ConfirmField && value != "true":
			if field.Required {
				message, incomplete = field.Label+": Bitte ausfüllen", true
			}
			if field.Kind == ConfirmField {
				message = field.Label + ": Bitte bestätigen"
			}
		case utf8.RuneCountInString(value) > max(maxText, field.MaxLength):
			message = field.Label + ": Der Text ist zu lang"
		case field.Kind == DateField:
			message = field.checkDate(value)
		case field.Kind == TextField:
			if field.upper {
				value = strings.ToUpper(value)
			}
			message = field.checkText(value)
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
func masterFields(tx *store.Tx, today model.Date) ([]Field, error) {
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
		PersonField("firstName", "Vorname"),
		PersonField("lastName", "Nachname"),
		around(Field{Name: "entryDate", Label: "Eintrittsdatum", Kind: DateField, Required: true}, today),
		ShortField("function", "Funktion", ""),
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

func dateFields(today model.Date) []Field {
	return []Field{
		around(Field{Name: "exitDate", Label: "Austrittsdatum", Kind: DateField, Required: true, Help: "Ende des Arbeitsvertrags"}, today),
		around(Field{Name: "lastWorkDay", Label: "Letzter Arbeitstag", Kind: DateField, Required: true,
			Help: "Kann wegen Ferien oder Freistellung vor dem Austrittsdatum liegen"}, today),
	}
}
