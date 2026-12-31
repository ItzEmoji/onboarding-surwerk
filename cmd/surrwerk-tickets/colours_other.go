//go:build !windows

package main

import "os"

// colours is only implemented for the target system, Windows.
func colours(*os.File) bool { return false }
