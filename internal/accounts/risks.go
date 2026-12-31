package accounts

import (
	"slices"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// Risks names combinations that somebody should think about before a token gets
// them. They are allowed.
func Risks(token model.APIToken) (risks []texts.Text) {
	has := func(permissions ...model.Permission) bool {
		return slices.ContainsFunc(permissions, func(p model.Permission) bool { return slices.Contains(token.Permissions, p) })
	}
	everywhere := len(token.AllowedFrom) == 0
	for _, risk := range []struct {
		applies bool
		text    texts.Text
	}{
		{has(model.ChangeRoles), texts.RiskAdministrator},
		{has(model.SetPasswords), texts.RiskPasswords},
		{has(model.ChangeSignInSettings, model.ChangeDatabase), texts.RiskSettings},
		{has(model.CreateTokens, model.RollTokens, model.ManageOtherTokens, model.CreateSCIMTokens), texts.RiskTokens},
		{has(model.CreateCases) && has(model.CompleteTickets), texts.RiskNobodyChecks},
		{has(model.ReadIBAN) && everywhere, texts.RiskIBAN},
		{slices.ContainsFunc(token.Permissions, model.Permission.Sensitive) && everywhere, texts.RiskEverywhere},
		{token.ExpiresAt.IsZero() && token.Kind != model.SCIMToken, texts.RiskNoEnd},
	} {
		if risk.applies {
			risks = append(risks, risk.text)
		}
	}
	return risks
}
