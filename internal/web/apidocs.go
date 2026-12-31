package web

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// endpointDoc is one endpoint on the page /api/docs.
type endpointDoc struct{ Method, Path, Summary, Description, Permission, Example string }

// describeEndpoints reads the texts and examples from the OpenAPI file.
func describeEndpoints() ([]endpointDoc, error) {
	var file struct {
		Paths map[string]map[string]struct {
			Summary, Description string
			Example              string `json:"x-powershell"`
			Permission           string `json:"x-permission"`
		}
	}
	if err := json.Unmarshal(openAPI, &file); err != nil {
		return nil, err
	}
	var docs []endpointDoc
	for _, route := range apiRoutes() {
		operation := file.Paths[route.path][strings.ToLower(route.method)]
		docs = append(docs, endpointDoc{route.method, route.path, operation.Summary, operation.Description, operation.Permission, operation.Example})
	}
	return docs, nil
}

// apiDocs shows the description to everybody: it contains no data.
func (s *Server) apiDocs(w http.ResponseWriter, httpRequest *http.Request) {
	r := &request{Request: httpRequest, w: w, server: s}
	r.authenticate() // only for the navigation
	base := (&apiRequest{Request: httpRequest}).base()
	docs := make([]endpointDoc, len(s.endpoints))
	for i, doc := range s.endpoints {
		doc.Example = strings.ReplaceAll(doc.Example, "http://localhost:8080", base)
		if httpRequest.TLS != nil {
			doc.Example = strings.ReplaceAll(doc.Example, " -AllowUnencryptedAuthentication", "")
		}
		docs[i] = doc
	}
	r.render(http.StatusOK, "apidocs", texts.RESTAPI.In(r.lang()), docs)
}

func openAPIFile(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(openAPI) // the caller may have closed the connection
}
