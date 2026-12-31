// Command notices collects the software of others that is inside the program:
// name, version and licence as JSON, and all licence texts in one file.
//
//	go generate ./internal/about
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/about"
)

const program = "github.com/ItzEmoji/onboarding-surwerk/cmd/surrwerk-tickets"

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: notices <list.json> <texts.txt>")
	}
	list, texts, err := collect()
	if err == nil {
		err = errors.Join(os.WriteFile(os.Args[1], list, 0o644), os.WriteFile(os.Args[2], texts, 0o644))
	}
	if err != nil {
		log.Fatal(err)
	}
}

type part struct {
	about.Component
	file string // with the licence text
}

func collect() (list, texts []byte, err error) {
	parts, err := modules()
	if err != nil {
		return nil, nil, err
	}
	root, err := output("go", "list", "-m", "-f", "{{.Dir}}")
	if err != nil {
		return nil, nil, err
	}
	goRoot, err := output("go", "env", "GOROOT")
	if err != nil {
		return nil, nil, err
	}
	goVersion, err := output("go", "list", "-m", "-f", "{{.GoVersion}}") // the release uses the version from go.mod
	if err != nil {
		return nil, nil, err
	}
	parts = append(parts,
		part{about.Component{Name: "Go standard library", Version: goVersion, URL: "https://go.dev"}, filepath.Join(goRoot, "LICENSE")},
		// The version is in the name table of the font files.
		part{about.Component{Name: "Barlow (font)", Version: "1.408", URL: "https://github.com/jpt/barlow"},
			filepath.Join(root, "internal", "web", "static", "fonts", "OFL.txt")},
		part{about.Component{Name: "Swagger UI", Version: "5.36.0", URL: "https://github.com/swagger-api/swagger-ui"},
			filepath.Join(root, "internal", "web", "static", "swagger-ui-5.36.0", "LICENSE")})
	slices.SortFunc(parts, func(a, b part) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })

	var components []about.Component
	var all bytes.Buffer
	for _, p := range parts {
		text, err := os.ReadFile(p.file)
		if err != nil {
			return nil, nil, err
		}
		// The Apache licence requires the NOTICE file in every copy.
		if notice, err := os.ReadFile(filepath.Join(filepath.Dir(p.file), "NOTICE")); err == nil {
			text = append(append(text, "\n\nNOTICE\n\n"...), notice...)
		}
		text = bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n"))
		if p.Licence = identify(string(text)); p.Licence == "" {
			return nil, nil, fmt.Errorf("the licence of %s is unknown: check whether it fits GPLv3, then add it to identify", p.Name)
		}
		components = append(components, p.Component)
		fmt.Fprintf(&all, "%s\n%s %s\n%s\n%s\n\n%s\n\n", strings.Repeat("=", 78), p.Name, p.Version, p.URL, strings.Repeat("=", 78), bytes.TrimSpace(text))
	}
	list, err = json.MarshalIndent(components, "", "  ")
	return append(list, '\n'), all.Bytes(), err
}

// modules asks Go which modules the Windows program contains.
func modules() ([]part, error) {
	text, err := output("go", "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}", program)
	if err != nil {
		return nil, err
	}
	var parts []part
	lines := strings.Split(text, "\n")
	slices.Sort(lines)
	for _, line := range slices.Compact(lines) {
		fields := strings.Split(strings.TrimSpace(line), "\t")
		if len(fields) != 3 {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(fields[2], "LICEN[SC]E*")) // the pattern is valid
		copying, _ := filepath.Glob(filepath.Join(fields[2], "COPYING*"))
		if files = append(files, copying...); len(files) == 0 {
			return nil, fmt.Errorf("%s has no licence file", fields[0])
		}
		parts = append(parts, part{about.Component{Name: fields[0], Version: strings.TrimPrefix(fields[1], "v"),
			URL: "https://pkg.go.dev/" + fields[0]}, files[0]})
	}
	return parts, nil
}

func output(name string, arguments ...string) (string, error) {
	command := exec.Command(name, arguments...)
	command.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
	command.Stderr = os.Stderr
	text, err := command.Output()
	return strings.TrimSpace(string(text)), err
}

// identify recognises the licences that are in use. All of them fit GPLv3.
func identify(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	for _, known := range [][2]string{
		{"Mozilla Public License Version 2.0", "MPL-2.0"},
		{"Mozilla Public License, version 2.0", "MPL-2.0"},
		{"SIL OPEN FONT LICENSE Version 1.1", "OFL-1.1"},
		{"Apache License Version 2.0", "Apache-2.0"},
		{"Neither the name of", "BSD-3-Clause"},
		{"Permission is hereby granted, free of charge, to any person obtaining a copy", "MIT"},
	} {
		if strings.Contains(strings.ToLower(text), strings.ToLower(known[0])) {
			return known[1]
		}
	}
	return ""
}
