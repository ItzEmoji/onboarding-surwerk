// Package onboarding only makes the licence in the root of the repository
// available to the program. A package cannot embed files from a parent folder.
package onboarding

import _ "embed"

// Licence is the text of the GNU General Public License, version 3.
//
//go:embed LICENSE.md
var Licence string
