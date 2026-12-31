package model

import (
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// The database and the API use codes that do not depend on a language. The
// language files contain a text for each code, such as "ticket_status.open". A
// value without a text is shown as it is, so that nothing disappears from an
// old record.

func label(area, code string) texts.Text {
	key := texts.Text(area + "." + strings.NewReplacer(":", "_", "-", "_").Replace(strings.ToLower(code)))
	if !key.Exists() {
		return texts.Text(code)
	}
	return key
}

// Label returns the name of the role for people.
func (r Role) Label() texts.Text { return label("role", string(r)) }

// ParseRole finds an assignable role by its code or its label in any language, so
// that stored mappings survive a change of the language.
func ParseRole(text string) (Role, bool) {
	text = strings.TrimSpace(text)
	for _, role := range AssignableRoles {
		if strings.EqualFold(text, string(role)) || role.Label().Matches(text) {
			return role, true
		}
	}
	return "", false
}

// Label returns the name of the process for people.
func (t CaseType) Label() texts.Text { return label("case_type", string(t)) }

// Label returns the status for people.
func (s CaseStatus) Label() texts.Text { return label("case_status", string(s)) }

// Label returns the status for people.
func (s TicketStatus) Label() texts.Text { return label("ticket_status", string(s)) }

// Label returns the kind of device for people.
func (k DeviceKind) Label() texts.Text { return label("device_kind", string(k)) }

// Label returns the status for people.
func (s DeviceStatus) Label() texts.Text { return label("device_status", string(s)) }

// Label returns the status for people.
func (s MessageStatus) Label() texts.Text { return label("message_status", string(s)) }

// Label returns the name of the account type for people.
func (t AccountType) Label() texts.Text { return label("account_type", string(t)) }

// Label returns the kind of token for people.
func (k TokenKind) Label() texts.Text { return label("token_kind", string(k)) }

// Label explains the permission to people.
func (p Permission) Label() texts.Text { return label("permission", string(p)) }
