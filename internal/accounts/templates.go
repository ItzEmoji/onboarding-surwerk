package accounts

import (
	"slices"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// TokenTemplate is a starting point for a new token. Everything can be changed
// before the token is created.
type TokenTemplate struct {
	Key            string
	Permissions    []model.Permission
	Lanes          []model.Role
	HRConfirmation bool
}

// Name returns the name of the template for people.
func (t TokenTemplate) Name() texts.Text { return texts.Text("token_template." + t.Key) }

// Help says what the template is for.
func (t TokenTemplate) Help() texts.Text { return texts.Text("token_template_help." + t.Key) }

// TokenTemplates returns the templates in display order.
func TokenTemplates() []TokenTemplate {
	reading := func(group string, keys ...string) (list []model.Permission) {
		for _, resource := range model.Resources {
			if resource.Group == group || slices.Contains(keys, resource.Key) {
				list = append(list, resource.Offers(model.LevelRead, model.Permissions)...)
			}
		}
		return list
	}
	return []TokenTemplate{
		{Key: "read_only", Permissions: reading("master_data", "cases", "case-history", "audit-records", "tickets", "comments")},
		{Key: "forms", Permissions: []model.Permission{model.CreateCases}, HRConfirmation: true},
		{Key: "powershell", Permissions: append([]model.Permission{model.CreateCases}, reading("", "cases", "case-history", "role-profiles", "departments")...)},
		{Key: "comment_bot", Permissions: append(reading("", "tickets"), model.CreateComments)},
		{Key: "monitoring", Permissions: []model.Permission{model.ViewMetrics, model.ViewStatus}},
		{Key: "finance", Permissions: append(reading("", "tickets"), model.CompleteTickets), Lanes: []model.Role{model.RoleFinance}},
	}
}
