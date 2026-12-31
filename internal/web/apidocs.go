package web

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// endpointDoc is one endpoint on the page /api/docs.
type endpointDoc struct {
	Method, Path, Summary, Description, Example, Curl string
	Permissions                                       []model.Permission // one, or one for each group of settings
}

// describeEndpoints reads the texts and examples from the OpenAPI file.
func describeEndpoints() ([]endpointDoc, error) {
	var file struct {
		Paths map[string]map[string]struct {
			Summary, Description string
			Example              string `json:"x-powershell"`
			Parameters           []struct{ Name, In string }
			RequestBody          struct {
				Content map[string]struct{ Example json.RawMessage }
			}
		}
	}
	if err := json.Unmarshal(openAPI, &file); err != nil {
		return nil, err
	}
	var docs []endpointDoc
	for _, route := range apiRoutes() {
		operation := file.Paths[route.path][strings.ToLower(route.method)]
		var body map[string]any
		if example := operation.RequestBody.Content["application/json"].Example; example != nil {
			if err := json.Unmarshal(example, &body); err != nil {
				return nil, err
			}
		}
		needsVersion := slices.Contains(operation.Parameters, struct{ Name, In string }{"If-Match", "header"})
		docs = append(docs, endpointDoc{route.method, route.path, operation.Summary, operation.Description, operation.Example,
			curlExample(route, body, needsVersion), route.permissions()})
	}
	return docs, nil
}

// curlExample is for a shell with single quotes, as on Linux and macOS or in Git Bash.
func curlExample(route apiRoute, body map[string]any, needsVersion bool) string {
	address := "http://localhost:8080" + strings.NewReplacer("{id}", "7", "{group}", "process", "{caseNumber}", "CASENUMBER", "{ticketNumber}", "TICKETNUMBER").Replace(route.path)
	lines := []string{"curl --header 'Authorization: Bearer <TOKEN>'"}
	if route.method != http.MethodGet {
		lines[0] = "curl --request " + route.method + " --header 'Authorization: Bearer <TOKEN>'"
	}
	if needsVersion {
		lines = append(lines, `--header 'If-Match: "ETAG"'`)
	}
	switch {
	case body != nil:
		var text strings.Builder
		encoder := json.NewEncoder(&text)
		encoder.SetEscapeHTML(false)
		_ = encoder.Encode(body) // it was JSON before
		lines = append(lines, "--header 'Content-Type: application/json; charset=utf-8'", "--data '"+strings.TrimSpace(text.String())+"'")
	case route.method != http.MethodGet && route.method != http.MethodDelete:
		lines = append(lines, "--header 'Content-Type: application/json'")
	}
	return strings.Join(append(lines, "'"+address+"'"), " \\\n  ")
}

type apiDocsData struct {
	Endpoints []endpointDoc
	SignedIn  bool
	Sensitive []permissionChoice
}

// apiDocs shows the description to everybody: it contains no data. Only people
// who are signed in can create a token there and send requests.
func (s *Server) apiDocs(w http.ResponseWriter, httpRequest *http.Request) {
	r := &request{Request: httpRequest, w: w, server: s}
	r.authenticate()
	data := apiDocsData{Endpoints: s.docsFor(httpRequest), SignedIn: r.user.ID != 0}
	if data.SignedIn {
		_, data.Sensitive = r.permissionTable(ownTokens, nil)
	}
	r.render(http.StatusOK, "apidocs", texts.RESTAPI.In(r.lang()), data)
}

// createTestToken answers the script of the page. The answer is the only place
// where the token appears. As with every form, the browser says where the
// request comes from, so another website cannot create a token.
func (r *request) createTestToken() error {
	permissions, err := r.testPermissions()
	if err != nil {
		return err
	}
	secret, token, err := r.server.Accounts.CreateTestToken(r.Context(), r.user, permissions)
	if err != nil {
		return tokenProblem(err)
	}
	writeJSON(r.w, http.StatusCreated, map[string]any{"id": token.ID, "token": secret, "expiresAt": moment(token.ExpiresAt)})
	return nil
}

// testPermissions follows the choice on the page: one endpoint, reading, or
// everything that the person may do. Except for the one endpoint, sensitive
// permissions must be ticked one by one.
func (r *request) testPermissions() (permissions []model.Permission, err error) {
	scope := r.PostFormValue("scope")
	if scope == "endpoint" {
		for _, doc := range r.server.endpoints {
			if doc.Method+" "+doc.Path == r.PostFormValue("endpoint") {
				if len(doc.Permissions) == 0 { // every token may call it, but each one needs a permission
					return []model.Permission{model.ViewProfile}, nil
				}
				return doc.Permissions, nil
			}
		}
		return nil, &tickets.Error{Code: tickets.NotFound, Message: texts.EntryUnknown}
	}
	for _, resource := range model.Resources {
		for _, action := range resource.Actions {
			ticked := slices.Contains(r.PostForm["sensitive"], string(action.Permission))
			if ticked || action.Level == model.LevelRead || action.Level == model.LevelWrite && scope != "read" {
				permissions = append(permissions, action.Permission)
			}
		}
	}
	return permissions, nil
}

func (r *request) revokeTestToken() error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return &tickets.Error{Code: tickets.NotFound, Message: texts.EntryUnknown}
	}
	owner := r.user
	owner.Roles, owner.MappedRoles, owner.GroupRoles = nil, nil, nil // only own tokens, also for administrators
	if err := r.server.Accounts.RevokeToken(r.Context(), owner, id); err != nil {
		return err
	}
	r.w.WriteHeader(http.StatusNoContent)
	return nil
}

func openAPIFile(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(openAPI) // the caller may have closed the connection
}
