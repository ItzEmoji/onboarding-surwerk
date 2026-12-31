package web

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

// TestOpenAPI_IsValidAndMatchesRoutes is what "make check-api" runs.
func TestOpenAPI_IsValidAndMatchesRoutes(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromData(openAPI)
	if err != nil {
		t.Fatalf("openapi.json cannot be read: %v", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("openapi.json is not valid: %v", err)
	}
	var described, registered []string
	for path, item := range doc.Paths.Map() {
		for method, operation := range item.Operations() {
			for _, status := range []int{401, 403, 429, 503} { // from the checks that every request passes
				if operation.Responses.Status(status) == nil {
					t.Errorf("%s %s does not describe the status %d", method, path, status)
				}
			}
			if body := operation.RequestBody; body != nil && body.Value.Content["application/json"].Example == nil {
				t.Errorf("%s %s has no example for its body", method, path)
			}
			described = append(described, method+" "+path)
		}
	}
	docs, err := describeEndpoints()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range docs {
		if d.Summary == "" || d.Description == "" || !strings.Contains(d.Example, "-Token $token") || !strings.Contains(d.Curl, "Bearer <TOKEN>") {
			t.Errorf("%s %s has no summary, no description or no example", d.Method, d.Path)
		}
	}
	for _, r := range apiRoutes() {
		registered = append(registered, r.method+" "+r.path)
	}
	slices.Sort(described)
	slices.Sort(registered)
	if !slices.Equal(described, registered) {
		t.Errorf("the API description does not match the code\ndescribed:  %v\nregistered: %v", described, registered)
	}
}

var update = flag.Bool("update", false, "write the permissions of the endpoints into openapi.json")

// permissionLines returns what stands in the description of an endpoint. Everything
// comes from the central table.
func permissionLines(route apiRoute) string {
	describe := func(permission model.Permission) map[string]any {
		return map[string]any{"name": permission, "level": permission.Level(), "resource": permission.Resource()}
	}
	content := map[string]any{"x-permission": nil}
	if !route.open {
		content["x-permission"] = describe(route.permission)
	}
	if route.byGroup != nil {
		groups := map[string]any{}
		for _, group := range admin.Groups() {
			groups[string(group)] = describe(route.needs(string(group)))
		}
		content = map[string]any{"x-permission-by-group": groups}
	}
	text, _ := json.MarshalIndent(content, "      ", "  ")
	return strings.TrimSuffix(strings.TrimPrefix(string(text), "{\n"), "\n      }")
}

// TestOpenAPI_PermissionsComeFromTheCentralTable keeps the file equal to the code.
// "go test ./internal/web -run TestOpenAPI_Permissions -update" writes it.
func TestOpenAPI_PermissionsComeFromTheCentralTable(t *testing.T) {
	routes := map[string]apiRoute{}
	for _, route := range apiRoutes() {
		routes[route.path+" "+strings.ToLower(route.method)] = route
	}
	var result []string
	path, method, skip := "", "", ""
	for _, line := range strings.Split(strings.ReplaceAll(string(openAPI), "\r\n", "\n"), "\n") {
		if skip != "" { // inside an old description, until its end
			if strings.HasPrefix(line, skip) {
				skip = ""
			}
			continue
		}
		if name, found := strings.CutPrefix(line, `    "/api/`); found {
			path, method = "/api/"+strings.TrimSuffix(name, `": {`), ""
		} else if name, found := strings.CutPrefix(line, `      "`); found && strings.HasSuffix(name, `": {`) && path != "" {
			method = strings.TrimSuffix(name, `": {`)
			result = append(result, line)
			if route, known := routes[path+" "+method]; known {
				result = append(result, permissionLines(route)+",")
			}
			continue
		} else if strings.HasPrefix(line, `        "x-permission`) {
			if strings.HasSuffix(line, "{") {
				skip = "        }"
			}
			continue
		}
		result = append(result, line)
	}
	want := strings.Join(result, "\n")
	if *update {
		if err := os.WriteFile("openapi.json", []byte(want), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	if want != strings.ReplaceAll(string(openAPI), "\r\n", "\n") {
		t.Error("the permissions in openapi.json are old, run: go test ./internal/web -run TestOpenAPI_Permissions -update")
	}
}

func TestRoutes_AnEndpointWithoutPermissionStopsTheProgram(t *testing.T) {
	if err := checkRoutes(append(apiRoutes(), (&Server{}).metricsRoute())); err != nil {
		t.Error(err)
	}
	for name, route := range map[string]apiRoute{
		"none":    {method: "GET", path: "/api/v1/new"},
		"unknown": {method: "GET", path: "/api/v1/new", permission: "new:list"},
		"a group": {method: "GET", path: "/api/v1/new/{group}", byGroup: func(settingsPermissions) model.Permission { return "" }},
	} {
		if err := checkRoutes([]apiRoute{route}); err == nil {
			t.Errorf("%s: the endpoint is accepted without a permission", name)
		}
	}
	for _, route := range apiRoutes() {
		if route.open {
			t.Errorf("%s %s needs no permission", route.method, route.path)
		}
	}
}

// Every permission has to open something, otherwise it only confuses people.
func TestRoutes_EveryPermissionIsUsed(t *testing.T) {
	used := map[model.Permission]bool{}
	for _, route := range append(apiRoutes(), (&Server{}).metricsRoute()) {
		used[route.permission] = true
		if route.byGroup != nil {
			for _, group := range admin.Groups() {
				used[route.needs(string(group))] = true
			}
		}
	}
	// These are checked inside of an endpoint.
	for _, permission := range []model.Permission{model.ViewCaseHistory, model.ReadIBAN, model.DeactivateUsers, model.SetPasswords, model.ChangeRoles,
		model.ViewTokens, model.UpdateTokens, model.RollTokens} { // the last three belong to the next step
		used[permission] = true
	}
	for _, permission := range model.Permissions {
		if !used[permission] {
			t.Errorf("no endpoint needs %s", permission)
		}
	}
}
