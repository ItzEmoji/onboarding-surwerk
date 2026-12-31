package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/BurntSushi/toml"

	onboarding "github.com/ItzEmoji/onboarding-surwerk"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// File is the configuration file. The command line, the setup and the
// administration change it only through this type, so all of them show the same
// differences and keep comments and order.
type File struct {
	Path string
	Now  func() time.Time // for the name of the backup

	mu     sync.Mutex
	memory []byte // content in demo mode, where no file exists
}

// NewDemoFile returns a file that only exists in memory.
func NewDemoFile() *File {
	content, err := edit([]byte(onboarding.ConfigExample), []Change{{"security.secret_key", secret.NewKey()}})
	if err != nil {
		panic(err) // the template is part of the program and tested
	}
	return &File{Path: "config.toml", memory: content}
}

// Change is a new value for one entry, such as "server.listen".
type Change struct {
	Key   string
	Value any // string, int or bool
}

// Plan is a checked change that is not written yet.
type Plan struct {
	Diff          string // unified, with hidden secrets; empty if nothing changes
	Config        Config
	before, after []byte
}

// ErrChanged means that somebody else changed the file after the plan was made.
var ErrChanged = texts.NewError(texts.ConfigChanged)

// read returns the content. A missing file is no error: exists is false then.
func (f *File) read() (content []byte, exists bool, err error) {
	if f.memory != nil {
		return f.memory, true, nil
	}
	content, err = os.ReadFile(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	return content, err == nil, err
}

// Load reads and checks the file.
func (f *File) Load() (Config, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.memory != nil {
		return parse(f.memory)
	}
	return Load(f.Path)
}

// Plan shows what the changes would do. If there is no file yet, the plan
// creates it from the template, with a new key for the stored secrets.
func (f *File) Plan(changes ...Change) (Plan, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	before, exists, err := f.read()
	if err != nil {
		return Plan{}, err
	}
	base := before
	if !exists {
		base = []byte(onboarding.ConfigExample)
		if !slices.ContainsFunc(changes, func(c Change) bool { return c.Key == "security.secret_key" }) {
			changes = append(slices.Clone(changes), Change{"security.secret_key", secret.NewKey()})
		}
	}
	after, err := edit(base, changes)
	if err != nil {
		return Plan{}, err
	}
	cfg, err := parse(after)
	if err != nil {
		return Plan{}, err
	}
	return Plan{Diff: Diff(f.Path, f.Path+" (new)", before, after), Config: cfg, before: before, after: after}, nil
}

// Apply writes a plan and returns the path of the backup, which is empty if
// there was no file before or nothing changes.
func (f *File) Apply(plan Plan) (backup string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now, exists, err := f.read()
	if err != nil {
		return "", err
	}
	if !bytes.Equal(now, plan.before) {
		return "", ErrChanged
	}
	if bytes.Equal(plan.before, plan.after) {
		return "", nil
	}
	if f.memory != nil {
		f.memory = plan.after
		return "", nil
	}
	if exists {
		if backup, err = f.backup(plan.before); err != nil {
			return "", err
		}
	}
	// A new file first, so that a failure never leaves half a configuration
	// behind. It inherits the permissions of the protected folder.
	temporary := f.Path + ".new"
	if err := os.WriteFile(temporary, plan.after, 0o600); err != nil {
		return backup, err
	}
	return backup, os.Rename(temporary, f.Path)
}

func (f *File) backup(content []byte) (string, error) {
	clock := f.Now
	if clock == nil {
		clock = time.Now
	}
	name := f.Path + "." + clock().Format("20060102-150405")
	for suffix := ""; ; suffix += "x" { // two changes in one second
		path := name + suffix + ".bak"
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = file.Write(content)
		return path, errors.Join(err, file.Close())
	}
}

// ParseChange converts a text from the command line to the type of the entry.
func ParseChange(key, text string) (Change, error) {
	field, ok := entryType(key)
	if !ok {
		return Change{}, fmt.Errorf("unknown entry %q", key)
	}
	var value any = text
	var err error
	switch field.Kind() {
	case reflect.Int:
		value, err = strconv.Atoi(text)
	case reflect.Bool:
		value, err = strconv.ParseBool(text)
	}
	if err != nil {
		return Change{}, fmt.Errorf("%s: %q is not a valid value", key, text)
	}
	return Change{key, value}, nil
}

// Get returns the value of an entry, such as "server.listen", as a text.
func (c Config) Get(key string) (string, bool) {
	table, name, _ := strings.Cut(key, ".")
	value := reflect.ValueOf(c)
	for _, part := range []string{table, name} {
		at := slices.IndexFunc(reflect.VisibleFields(value.Type()), func(field reflect.StructField) bool { return field.Tag.Get("toml") == part })
		if at < 0 {
			return "", false
		}
		value = value.Field(at)
	}
	return fmt.Sprint(value.Interface()), true
}

// entryType finds the type of an entry by the names in the struct tags.
func entryType(key string) (reflect.Type, bool) {
	table, name, _ := strings.Cut(key, ".")
	find := func(in reflect.Type, name string) (reflect.Type, bool) {
		for i := range in.NumField() {
			if in.Field(i).Tag.Get("toml") == name {
				return in.Field(i).Type, true
			}
		}
		return nil, false
	}
	section, ok := find(reflect.TypeFor[Config](), table)
	if !ok {
		return nil, false
	}
	return find(section, name)
}

var (
	tableLine = regexp.MustCompile(`^\s*\[\s*([A-Za-z0-9_-]+)\s*\]\s*(#.*)?$`)
	entryLine = regexp.MustCompile(`^(\s*([A-Za-z0-9_-]+)\s*=\s*)(.*)$`)
	// valueText is a text in one of the two kinds of quotation marks, or a number
	// or true or false, followed by the rest of the line.
	valueText = regexp.MustCompile(`^("(?:[^"\\]|\\.)*"|'[^']*'|[^\s#"'\[{]+)(\s*(?:#.*)?)$`)
)

// edit changes single lines and leaves the rest as it is.
func edit(content []byte, changes []Change) ([]byte, error) {
	newline := "\n"
	if bytes.Contains(content, []byte("\r\n")) {
		newline = "\r\n"
	}
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n"), "\n")
	for _, change := range changes {
		if _, known := entryType(change.Key); !known {
			return nil, fmt.Errorf("unknown entry %q", change.Key)
		}
		value, err := encode(change.Value)
		if err != nil {
			return nil, err
		}
		table, name, _ := strings.Cut(change.Key, ".")
		if lines, err = setLine(lines, table, name, value); err != nil {
			return nil, err
		}
	}
	result := []byte(strings.Join(lines, newline) + newline)
	return result, verify(content, result, changes)
}

func setLine(lines []string, table, name, value string) ([]string, error) {
	start := slices.IndexFunc(lines, func(line string) bool {
		match := tableLine.FindStringSubmatch(line)
		return match != nil && match[1] == table
	})
	if start < 0 {
		if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
			lines = append(lines, "")
		}
		return append(lines, "["+table+"]", name+" = "+value), nil
	}
	last := start // the last line of the table that is not empty
	for i := start + 1; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "["); i++ {
		if strings.TrimSpace(lines[i]) != "" && !strings.HasPrefix(strings.TrimSpace(lines[i]), "#") {
			last = i
		}
		match := entryLine.FindStringSubmatch(lines[i])
		if match == nil || match[2] != name {
			continue
		}
		old := valueText.FindStringSubmatch(match[3])
		if old == nil {
			return nil, fmt.Errorf("%s.%s has a value of several lines or an unusual form, please change it by hand", table, name)
		}
		if old[1] != value && !equal(old[1], value) {
			lines[i] = match[1] + value + old[2]
		}
		return lines, nil
	}
	return slices.Insert(lines, last+1, name+" = "+value), nil
}

// equal reports whether two texts mean the same value, so that 'C:\x' is not
// replaced by "C:\\x".
func equal(a, b string) bool {
	var first, second map[string]any
	_, err1 := toml.Decode("v = "+a, &first)
	_, err2 := toml.Decode("v = "+b, &second)
	return err1 == nil && err2 == nil && first["v"] == second["v"]
}

func encode(value any) (string, error) {
	if text, ok := value.(string); ok && strings.Contains(text, `\`) && !strings.ContainsFunc(text, func(c rune) bool { return c == '\'' || c < ' ' || c == 0x7f }) {
		return "'" + text + "'", nil // Windows paths stay readable
	}
	var buffer bytes.Buffer
	if err := toml.NewEncoder(&buffer).Encode(map[string]any{"v": value}); err != nil {
		return "", err
	}
	return strings.TrimSuffix(strings.TrimPrefix(buffer.String(), "v = "), "\n"), nil
}

// verify makes sure that a surprising file, such as one with a table inside a
// text, is not damaged: only the wanted entries may differ.
func verify(before, after []byte, changes []Change) error {
	read := func(content []byte) (map[string]any, error) {
		var tables map[string]any
		_, err := toml.Decode(strings.TrimPrefix(string(content), "\ufeff"), &tables)
		flat := map[string]any{}
		for table, entries := range tables {
			entries, ok := entries.(map[string]any)
			if !ok {
				flat[table] = tables[table]
				continue
			}
			for name, value := range entries {
				flat[table+"."+name] = value
			}
		}
		return flat, err
	}
	want, err := read(before)
	if err != nil {
		return err
	}
	got, err := read(after)
	if err != nil {
		return err
	}
	for _, change := range changes {
		want[change.Key] = change.Value
		if number, ok := change.Value.(int); ok {
			want[change.Key] = int64(number)
		}
	}
	if !reflect.DeepEqual(want, got) {
		return errors.New("the file has an unusual form, please change it by hand")
	}
	return nil
}
