package store

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

// schema describes how a struct maps to a table. Both stores read it from the
// db tags, so a column exists in exactly one place in the Go code.
type schema struct {
	table   string
	columns []column
}

type column struct {
	name               string
	field              int
	null, unique, json bool
}

func schemaOf[T any](table string) schema {
	result := schema{table: table}
	typ := reflect.TypeFor[T]()
	for i := range typ.NumField() {
		parts := strings.Split(typ.Field(i).Tag.Get("db"), ",")
		col := column{name: parts[0], field: i}
		for _, option := range parts[1:] {
			switch option {
			case "null":
				col.null = true
			case "unique":
				col.unique = true
			case "json":
				col.json = true
			default:
				panic("unknown db option " + option)
			}
		}
		result.columns = append(result.columns, col)
	}
	return result
}

// column finds a column by name. Names come only from this program, never from
// a user, so an unknown name is a programming error.
func (s schema) column(name string) column {
	for _, col := range s.columns {
		if col.name == name {
			return col
		}
	}
	panic(fmt.Sprintf("table %s has no column %s", s.table, name))
}

// encode turns a field into a value for the database driver.
func (c column) encode(field reflect.Value) (any, error) {
	if c.null && field.IsZero() {
		return nil, nil
	}
	if c.json {
		data, err := json.Marshal(field.Interface())
		return string(data), err
	}
	switch field.Kind() {
	case reflect.String:
		return field.String(), nil
	case reflect.Bool:
		return field.Bool(), nil
	case reflect.Int, reflect.Int64:
		return field.Int(), nil
	default:
		return field.Interface(), nil // time.Time
	}
}

// decoder writes a database value into a field. It implements sql.Scanner.
type decoder struct {
	col   column
	field reflect.Value
}

// Scan implements sql.Scanner.
func (d decoder) Scan(value any) error {
	if value == nil {
		d.field.SetZero()
		return nil
	}
	if stamp, ok := value.(time.Time); ok {
		if d.field.Type() == reflect.TypeFor[model.Date]() {
			d.field.SetString(string(model.DateOf(stamp)))
		} else {
			d.field.Set(reflect.ValueOf(stamp.UTC()))
		}
		return nil
	}
	text := fmt.Sprint(value)
	if data, ok := value.([]byte); ok {
		text = string(data)
	}
	if d.col.json {
		target := reflect.New(d.field.Type())
		if err := json.Unmarshal([]byte(text), target.Interface()); err != nil {
			return err
		}
		d.field.Set(target.Elem())
		return nil
	}
	switch d.field.Kind() {
	case reflect.String:
		d.field.SetString(text)
	case reflect.Int, reflect.Int64:
		number, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return err
		}
		d.field.SetInt(number)
	case reflect.Bool:
		d.field.SetBool(text == "1" || text == "true")
	default:
		return fmt.Errorf("column %s: cannot read %T", d.col.name, value)
	}
	return nil
}
