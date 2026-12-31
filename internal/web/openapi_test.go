package web

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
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
	for i, r := range apiRoutes() {
		if docs[i].Permission != string(r.permission) {
			t.Errorf("%s %s needs %s, described is %q", r.method, r.path, r.permission, docs[i].Permission)
		}
		registered = append(registered, r.method+" "+r.path)
	}
	slices.Sort(described)
	slices.Sort(registered)
	if !slices.Equal(described, registered) {
		t.Errorf("the API description does not match the code\ndescribed:  %v\nregistered: %v", described, registered)
	}
}
