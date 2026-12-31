package web

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestEveryActionOfTheInterfaceIsInTheAPI compares docs/api-coverage.md with
// the routes. A new page or a new form needs an endpoint, or a reason in the
// table why it has none.
func TestEveryActionOfTheInterfaceIsInTheAPI(t *testing.T) {
	text, err := os.ReadFile("../../docs/api-coverage.md")
	if err != nil {
		t.Fatal(err)
	}
	endpoints := map[string]string{}
	for _, route := range apiRoutes() {
		endpoints[route.method+" "+strings.TrimPrefix(route.path, "/api/v1/")] = string(route.permission)
		if route.byGroup != nil {
			endpoints[route.method+" "+strings.TrimPrefix(route.path, "/api/v1/")] = "by group"
		}
	}
	quoted := regexp.MustCompile("`([^`]+)`")
	listed := map[string]bool{}
	for line := range strings.Lines(string(text)) {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if len(cells) < 3 || !strings.HasPrefix(cells[0], " `") {
			continue
		}
		page := quoted.FindStringSubmatch(cells[0])[1]
		listed[page] = true
		endpoint, permission := quoted.FindStringSubmatch(cells[len(cells)-2]), quoted.FindStringSubmatch(cells[len(cells)-1])
		if endpoint == nil { // the last cell says why
			if len(cells) != 4 || len(strings.TrimSpace(cells[3])) < 20 {
				t.Errorf("%s has neither an endpoint nor a reason", page)
			}
			continue
		}
		needs, exists := endpoints[endpoint[1]]
		if !exists {
			t.Errorf("%s: there is no endpoint %s", page, endpoint[1])
		} else if permission == nil && needs != "" || permission != nil && permission[1] != needs {
			t.Errorf("%s: %s needs %q, the table says %q", page, endpoint[1], needs, strings.TrimSpace(cells[len(cells)-1]))
		}
	}
	routes := map[string]bool{}
	for _, route := range slices.Concat((&Server{}).pageRoutes(), profileRoutes(), adminRoutes(), setupRoutes()) {
		routes[route.pattern] = true
		if !listed[route.pattern] && !slices.Contains([]string{"GET /{$}", "GET /admin", "GET /profile", "GET /admin/setup", "GET /setup"}, route.pattern) { // these only redirect
			t.Errorf("%s is missing in docs/api-coverage.md", route.pattern)
		}
	}
	for page := range listed {
		if !routes[page] {
			t.Errorf("docs/api-coverage.md lists %s, which does not exist", page)
		}
	}
}
