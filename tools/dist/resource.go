package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/about"
)

// goversioninfo writes the file properties that the Explorer shows. It runs only
// here and is no part of the program, so it is not in go.mod either.
const goversioninfo = "github.com/josephspurrier/goversioninfo/cmd/goversioninfo@v1.7.0"

// resource is picked up by "go build" because of its name and place.
const resource = "cmd/surrwerk-tickets/resource_windows_amd64.syso"

func writeResource(version string) error {
	properties, err := properties(version)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp("", "versioninfo-*.json")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, err = file.Write(properties)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	tool := exec.Command("go", "run", goversioninfo, "-64", "-o", resource, file.Name())
	tool.Stdout, tool.Stderr = os.Stdout, os.Stderr
	return tool.Run()
}

func properties(version string) ([]byte, error) {
	version = strings.TrimPrefix(version, "v")
	var number struct{ Major, Minor, Patch, Build int }
	// "dev" has no number and stays 0.0.0.0.
	_, _ = fmt.Sscanf(version, "%d.%d.%d", &number.Major, &number.Minor, &number.Patch)
	return json.Marshal(map[string]any{
		"FixedFileInfo": map[string]any{"FileVersion": number, "ProductVersion": number,
			"FileFlagsMask": "3f", "FileFlags": "00", "FileOS": "040004", "FileType": "01", "FileSubType": "00"},
		"StringFileInfo": map[string]string{"ProductName": about.Product, "FileDescription": about.Product, "CompanyName": about.Author,
			"LegalCopyright": about.Copyright + ", " + about.License, "Comments": about.Repository, "ProductVersion": version, "FileVersion": version,
			"InternalName": "surrwerk-tickets", "OriginalFilename": "surrwerk-tickets.exe"},
		"VarFileInfo": map[string]any{"Translation": map[string]string{"LangID": "0409", "CharsetID": "04B0"}},
	})
}
