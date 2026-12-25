// Command surrwerk-tickets is the onboarding and offboarding ticket system of
// the fictional company Surrwerk AG.
package main

import (
	"flag"
	"fmt"

	"github.com/ItzEmoji/onboarding-surwerk/internal/version"
)

func main() {
	showVersion := flag.Bool("version", false, "Version anzeigen und beenden")
	flag.Parse()
	if *showVersion {
		fmt.Println(version.Version)
		return
	}
	flag.Usage()
}
