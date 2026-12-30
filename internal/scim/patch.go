package scim

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

type condition struct{ attribute, value string }

var comparison = regexp.MustCompile(`(?i)^\s*([a-z][a-z0-9.:_\-]*(?:\[[^\]]*\]\.value)?)\s+eq\s+("(?:[^"\\]|\\.)*"|true|false)\s*(?:and\s+(.+))?$`)

// parseFilter understands comparisons with eq, connected by and. Entra ID uses
// nothing else.
func parseFilter(filter string) (conditions []condition, err error) {
	for rest := strings.TrimSpace(filter); rest != ""; {
		parts := comparison.FindStringSubmatch(rest)
		if parts == nil {
			return nil, &problem{http.StatusBadRequest, "invalidFilter", "Only filters such as userName eq \"x\" are supported"}
		}
		value := parts[2]
		if strings.HasPrefix(value, `"`) {
			if err := json.Unmarshal([]byte(parts[2]), &value); err != nil {
				return nil, &problem{http.StatusBadRequest, "invalidFilter", "The value of the filter is not valid"}
			}
		}
		conditions = append(conditions, condition{strings.ToLower(parts[1]), value})
		rest = parts[3]
	}
	return conditions, nil
}

func unknownFilter(attribute string) error {
	return &problem{http.StatusBadRequest, "invalidFilter", fmt.Sprintf("The attribute %q cannot be used in a filter", attribute)}
}

type operation struct {
	kind  string // add, replace or remove
	path  string
	value any
}

// operations reads the list of a PATCH request. Entra ID writes "Add" and
// "Replace" with a capital letter.
func operations(body map[string]any) (list []operation, err error) {
	raw, _ := field(body, "Operations").([]any)
	if len(raw) == 0 {
		return nil, &problem{http.StatusBadRequest, "invalidSyntax", "Operations are missing"}
	}
	for _, entry := range raw {
		object, _ := entry.(map[string]any)
		kind, _ := field(object, "op").(string)
		path, _ := field(object, "path").(string)
		o := operation{strings.ToLower(kind), strings.TrimSpace(path), field(object, "value")}
		switch {
		case o.kind != "add" && o.kind != "replace" && o.kind != "remove":
			return nil, &problem{http.StatusBadRequest, "invalidSyntax", fmt.Sprintf("The operation %q is unknown", kind)}
		case o.kind == "remove" && o.path == "":
			return nil, &problem{http.StatusBadRequest, "noTarget", "A remove operation needs a path"}
		}
		list = append(list, o)
	}
	return list, nil
}

// field finds an attribute. Names of attributes ignore case.
func field(object map[string]any, name string) any {
	for key, value := range object {
		if strings.EqualFold(key, name) {
			return value
		}
	}
	return nil
}

// each calls set for one attribute, or for every attribute of an object if the
// operation has no path.
func each(o operation, set func(path string, value any) error) error {
	if o.path != "" {
		return set(o.path, o.value)
	}
	object, ok := o.value.(map[string]any)
	if !ok {
		return invalid("Without a path, the value must be an object")
	}
	for name, value := range object {
		if err := set(name, value); err != nil {
			return err
		}
	}
	return nil
}
