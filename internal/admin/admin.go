// Package admin contains the administration: users, master data and settings.
package admin

import (
	"context"
	"strconv"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/config"
	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/notify"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// Service manages users, master data and settings.
type Service struct {
	Store     store.Store
	Secrets   *secret.Box
	Directory func(ctx context.Context) (directory.Directory, error)
	// Connect opens the directory with settings that are not stored yet.
	Connect  func(values settings.Values) (directory.Directory, error)
	Mail     *notify.Service
	Now      func() time.Time
	File     *config.File
	Language texts.Language // from config.toml, applies until an administrator chooses one
}

func itoa(number int) string { return strconv.Itoa(number) }

func atoi(text string) int {
	number, _ := strconv.Atoi(text) // the form check has accepted the text
	return number
}
