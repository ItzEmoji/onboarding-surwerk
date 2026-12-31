package web

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// reader takes the fields of a JSON object one by one and keeps the first error.
// Whatever is left at the end is unknown and refused, never ignored.
type reader struct {
	object map[string]any
	prefix string // of a nested object, such as "restrictions."
	err    error
}

func (r *reader) take(name string) (value any, given bool) {
	value, given = r.object[name]
	delete(r.object, name)
	return value, given && value != nil
}

func (r *reader) refuse(name string, message texts.Phrase) {
	if r.err == nil {
		r.err = &tickets.Error{Code: tickets.Invalid, Field: r.prefix + name, Message: message}
	}
}

func (r *reader) has(name string) bool {
	_, given := r.object[name]
	return given
}

// read returns the value of a field, or the zero value if it is missing.
func read[T any](r *reader, name string) (value T) {
	given, found := r.take(name)
	if !found {
		return value
	}
	value, fits := given.(T)
	if !fits {
		r.refuse(name, texts.APIValueKind.With(r.prefix+name))
	}
	return value
}

func (r *reader) number(name string) int {
	given := read[json.Number](r, name)
	if given == "" {
		return 0
	}
	number, err := given.Int64()
	if err != nil {
		r.refuse(name, texts.APIValueKind.With(r.prefix+name))
	}
	return int(number)
}

func (r *reader) list(name string) (values []string) {
	given, found := r.take(name)
	entries, isList := given.([]any)
	if !found {
		return nil
	}
	for _, entry := range entries {
		text, isText := entry.(string)
		isList = isList && isText
		values = append(values, text)
	}
	if !isList {
		r.refuse(name, texts.APIListOfTexts.With(r.prefix+name))
	}
	return values
}

func (r *reader) time(name string) time.Time {
	text := read[string](r, name)
	if text == "" {
		return time.Time{}
	}
	value, err := time.Parse(time.RFC3339, text)
	if err != nil {
		r.refuse(name, texts.APITimeFormat.With(r.prefix+name))
	}
	return value.UTC()
}

// nested reads an object inside of the object.
func (r *reader) nested(name string, fn func(*reader)) {
	inner := &reader{object: read[map[string]any](r, name), prefix: r.prefix + name + "."}
	fn(inner)
	if err := inner.finish(); err != nil && r.err == nil {
		r.err = err
	}
}

// finish returns the first problem.
func (r *reader) finish() error {
	var unknown []string
	for name := range r.object {
		unknown = append(unknown, name)
	}
	slices.Sort(unknown)
	for _, name := range unknown {
		r.refuse(name, texts.FieldUnknown.With(r.prefix+name))
	}
	return r.err
}
