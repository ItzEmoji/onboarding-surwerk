package model

import (
	"cmp"
	"strings"
)

// The database and the API use codes that do not depend on a language. This
// file contains the English text for each code. A value without a text is shown
// as it is, so that nothing disappears from an old record.

var roleLabels = map[Role]string{
	RoleHR: "HR", RoleSupervisor: "Department (supervisor)", RoleIT: "IT", RoleFacility: "Facility services", RoleFinance: "Finance",
	RoleDevelopment: "Development", RoleAdmin: "Administrator", RoleIntroducer: "Onboarding buddy",
}

// Label returns the name of the role for people.
func (r Role) Label() string { return cmp.Or(roleLabels[r], string(r)) }

// ParseRole finds an assignable role by its code or its label.
func ParseRole(text string) (Role, bool) {
	text = strings.TrimSpace(text)
	for _, role := range AssignableRoles {
		if strings.EqualFold(text, string(role)) || strings.EqualFold(text, role.Label()) {
			return role, true
		}
	}
	return "", false
}

// Label returns the name of the process for people.
func (t CaseType) Label() string {
	return cmp.Or(map[CaseType]string{Onboarding: "Onboarding", Offboarding: "Offboarding"}[t], string(t))
}

// Label returns the status for people.
func (s CaseStatus) Label() string {
	return cmp.Or(map[CaseStatus]string{CaseRunning: "Running", CaseDone: "Done", CaseCancelled: "Cancelled"}[s], string(s))
}

// Label returns the status for people.
func (s TicketStatus) Label() string {
	return cmp.Or(map[TicketStatus]string{TicketOpen: "Open", TicketInProgress: "In progress", TicketDone: "Done",
		TicketFailed: "Failed", TicketCancelled: "Cancelled"}[s], string(s))
}

// Label returns the kind of device for people.
func (k DeviceKind) Label() string {
	return cmp.Or(map[DeviceKind]string{Laptop: "Laptop", Phone: "Mobile phone"}[k], string(k))
}

// Label returns the status for people.
func (s DeviceStatus) Label() string {
	return cmp.Or(map[DeviceStatus]string{DeviceInStock: "In stock", DeviceReserved: "Reserved", DeviceIssued: "Issued",
		DeviceRetired: "Retired"}[s], string(s))
}

// Label returns the status for people.
func (s MessageStatus) Label() string {
	return cmp.Or(map[MessageStatus]string{MessageStored: "Stored", MessageQueued: "Waiting", MessageSent: "Sent",
		MessageFailed: "Failed"}[s], string(s))
}

// Label returns the name of the account type for people.
func (t AccountType) Label() string {
	return cmp.Or(map[AccountType]string{AccountLocal: "Local account", AccountDomain: "Domain account", AccountSSO: "SSO account"}[t], string(t))
}

// Label returns the kind of token for people.
func (k TokenKind) Label() string {
	return cmp.Or(map[TokenKind]string{PersonalToken: "Personal", ServiceToken: "Service", SCIMToken: "SCIM"}[k], string(k))
}

// Label explains the permission to people.
func (p Permission) Label() string {
	return cmp.Or(map[Permission]string{CreateCases: "Start cases", ReadCases: "Read cases", ReadTickets: "Read tickets",
		CompleteTickets: "Complete and comment on tickets", ReadRoleProfiles: "Read role profiles"}[p], string(p))
}
