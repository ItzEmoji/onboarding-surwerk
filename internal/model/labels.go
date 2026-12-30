package model

import (
	"cmp"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// The database and the API use codes that do not depend on a language. This
// file contains the text for each code. A value without a text is shown
// as it is, so that nothing disappears from an old record.

var roleLabels = map[Role]texts.Text{
	RoleHR: "HR", RoleSupervisor: "Department (supervisor)", RoleIT: "IT", RoleFacility: "Facility services", RoleFinance: "Finance",
	RoleDevelopment: "Development", RoleAdmin: "Administrator", RoleIntroducer: "Onboarding buddy",
}

// Label returns the name of the role for people.
func (r Role) Label() string { return cmp.Or(roleLabels[r].String(), string(r)) }

// ParseRole finds an assignable role by its code or its label in any language, so
// that stored mappings survive a change of the language.
func ParseRole(text string) (Role, bool) {
	text = strings.TrimSpace(text)
	for _, role := range AssignableRoles {
		if strings.EqualFold(text, string(role)) || roleLabels[role].Matches(text) {
			return role, true
		}
	}
	return "", false
}

// Label returns the name of the process for people.
func (t CaseType) Label() string {
	return cmp.Or(map[CaseType]texts.Text{Onboarding: "Onboarding", Offboarding: "Offboarding"}[t].String(), string(t))
}

// Label returns the status for people.
func (s CaseStatus) Label() string {
	return cmp.Or(map[CaseStatus]texts.Text{CaseRunning: "Running", CaseDone: "Done", CaseCancelled: "Cancelled"}[s].String(), string(s))
}

// Label returns the status for people.
func (s TicketStatus) Label() string {
	return cmp.Or(map[TicketStatus]texts.Text{TicketOpen: "Open", TicketInProgress: "In progress", TicketDone: "Done",
		TicketFailed: "Failed", TicketCancelled: "Cancelled"}[s].String(), string(s))
}

// Label returns the kind of device for people.
func (k DeviceKind) Label() string {
	return cmp.Or(map[DeviceKind]texts.Text{Laptop: "Laptop", Phone: "Mobile phone"}[k].String(), string(k))
}

// Label returns the status for people.
func (s DeviceStatus) Label() string {
	return cmp.Or(map[DeviceStatus]texts.Text{DeviceInStock: "In stock", DeviceReserved: "Reserved", DeviceIssued: "Issued",
		DeviceRetired: "Retired"}[s].String(), string(s))
}

// Label returns the status for people.
func (s MessageStatus) Label() string {
	return cmp.Or(map[MessageStatus]texts.Text{MessageStored: "Stored", MessageQueued: "Waiting", MessageSent: "Sent",
		MessageFailed: "Failed"}[s].String(), string(s))
}

// Label returns the name of the account type for people.
func (t AccountType) Label() string {
	return cmp.Or(map[AccountType]texts.Text{AccountLocal: "Local account", AccountDomain: "Domain account", AccountSSO: "SSO account"}[t].String(), string(t))
}

// Label returns the kind of token for people.
func (k TokenKind) Label() string {
	return cmp.Or(map[TokenKind]texts.Text{PersonalToken: "Personal", ServiceToken: "Service", SCIMToken: "SCIM"}[k].String(), string(k))
}

// Label explains the permission to people.
func (p Permission) Label() string {
	return cmp.Or(map[Permission]texts.Text{CreateCases: "Start cases", ReadCases: "Read cases", ReadTickets: "Read tickets",
		CompleteTickets: "Complete and comment on tickets", ReadRoleProfiles: "Read role profiles"}[p].String(), string(p))
}
