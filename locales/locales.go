// Package locales contains the language files that are part of the program.
// docs/translations.md explains how to add a language.
package locales

import "embed"

// Files contains one TOML file per language. English is the reference.
//
//go:embed *.toml
var Files embed.FS
