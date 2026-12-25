// Package web serves the German user interface and the REST API.
package web

import (
	_ "embed"
	"encoding/json"
	"net/http"

	"github.com/ItzEmoji/onboarding-surwerk/internal/version"
)

// openAPI is the machine-readable description of the REST API.
//
//go:embed openapi.json
var openAPI []byte

// apiRoute is one endpoint of the REST API. Keeping the routes in a table lets
// a test compare them with the OpenAPI file.
type apiRoute struct {
	method, path string
	handler      http.HandlerFunc
}

func apiRoutes() []apiRoute {
	return []apiRoute{
		{"GET", "/api/v1/health", handleHealth},
	}
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version.Version})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// The status line is already sent, so an encoding error cannot be reported.
	_ = json.NewEncoder(w).Encode(value)
}
