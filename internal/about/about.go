// Package about knows who made the program, under which licence, and which
// software of others it contains.
package about

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// The product, its author and its address. Everything else refers to these.
const (
	Product     = "Surrwerk Tickets"
	Description = "Ticket system for the onboarding and offboarding process of Surrwerk AG"
	Author      = "itzemoji"
	AuthorURL   = "https://github.com/itzemoji"
	Repository  = "https://github.com/itzemoji/onboarding-surwerk" // "surwerk" with one r is correct
	Year        = "2026"
	License     = "GNU General Public License v3.0"
	LicenseID   = "GPL-3.0"
	Notice      = "School project for module M431. Surrwerk AG is a fictional company. Not intended for production use."
)

// Copyright is the line for the About page and the file properties.
const Copyright = "Copyright © " + Year + " " + Author

// Component is software of others inside the program.
type Component struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Licence string `json:"licence"`
	URL     string `json:"url"`
}

// The tool collects both files from the modules that are really in the program.
//
//go:generate go run ../../tools/notices components.json licences.txt
var (
	//go:embed components.json
	components []byte
	// Licences contains the complete licence texts of all components.
	//
	//go:embed licences.txt
	Licences string
)

// Components lists the software of others in the program.
func Components() ([]Component, error) {
	var list []Component
	if err := json.Unmarshal(components, &list); err != nil {
		return nil, fmt.Errorf("components.json: %w", err)
	}
	return list, nil
}
