package accounts

import (
	"context"

	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// ChooseLanguage stores the language that a person wants to read. An empty or
// unknown language gives the choice back to the browser.
func (s *Service) ChooseLanguage(ctx context.Context, id int64, language texts.Language) error {
	if !language.Known() {
		language = ""
	}
	return s.Store.Update(ctx, func(tx *store.Tx) error {
		user, err := tx.Users.Lock(id)
		if err != nil {
			return err
		}
		user.Language = language
		return tx.Users.Update(user)
	})
}
