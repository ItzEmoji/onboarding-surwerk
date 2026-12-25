//go:build !windows

package main

import "context"

// runAsService does nothing: services exist only on Windows.
func runAsService(func(context.Context) error) (bool, error) { return false, nil }
