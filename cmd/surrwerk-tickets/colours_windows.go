package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// colours reports whether the output is a console that shows colours. A file
// or another program gets plain text.
func colours(output *os.File) bool {
	var mode uint32
	console := windows.Handle(output.Fd())
	return os.Getenv("NO_COLOR") == "" && windows.GetConsoleMode(console, &mode) == nil &&
		windows.SetConsoleMode(console, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}
