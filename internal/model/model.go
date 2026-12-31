// Package model contains the data types that all other packages share. The db
// tags name the MySQL columns: "null" stores the zero value as NULL, "unique"
// rejects duplicates and "json" stores the field as a JSON document.
package model

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// Date is a calendar day in the form 2027-02-01. Entry and exit dates have no
// time zone, so they must not be stored as points in time.
type Date string

// ParseDate checks the text and returns it as a Date.
func ParseDate(text string) (Date, error) {
	if _, err := time.Parse(time.DateOnly, text); err != nil {
		return "", err
	}
	return Date(text), nil
}

// DateOf returns the calendar day of t in the location of t.
func DateOf(t time.Time) Date { return Date(t.Format(time.DateOnly)) }

// At returns the given clock time on this day.
func (d Date) At(hour, minute int, loc *time.Location) time.Time {
	day, err := time.Parse(time.DateOnly, string(d))
	if err != nil {
		return time.Time{}
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, loc)
}

// In writes the day in the way of a language. It is empty if there is no day.
func (d Date) In(l texts.Language) string {
	day, err := time.Parse(time.DateOnly, string(d))
	if err != nil {
		return ""
	}
	return l.Day(day)
}

// Role is a team or function that receives tickets.
type Role string

// The roles of the process. The new employee and the supplier have none.
const (
	RoleHR          Role = "hr"
	RoleSupervisor  Role = "department"
	RoleIT          Role = "it"
	RoleFacility    Role = "facility"
	RoleFinance     Role = "finance"
	RoleDevelopment Role = "development"
	RoleAdmin       Role = "administrator"
	// RoleIntroducer is the onboarding buddy. It belongs to a single ticket, not
	// to a user account: any active user can be chosen.
	RoleIntroducer Role = "onboarding_buddy"
)

// AssignableRoles lists the roles a user account can have.
var AssignableRoles = []Role{RoleHR, RoleSupervisor, RoleIT, RoleFacility, RoleFinance, RoleDevelopment, RoleAdmin}

// AccountType says which system knows the person and checks the password.
type AccountType string

// The account types. Every account has exactly one.
const (
	AccountLocal  AccountType = "local"  // this application
	AccountDomain AccountType = "domain" // Active Directory
	AccountSSO    AccountType = "sso"    // an OpenID Connect provider
)

// User is an account of a person who can log in.
type User struct {
	ID                 int64          `db:"id"`
	Type               AccountType    `db:"type"`
	Key                string         `db:"account_key,null,unique"` // type and permanent identifier, see package accounts
	LinkedTo           int64          `db:"linked_to"`               // SSO accounts: ID of the domain account of the same person, or 0
	Username           string         `db:"username"`                // can repeat in another type
	Name               string         `db:"name"`
	Email              string         `db:"email"`
	Department         string         `db:"department"`
	Language           texts.Language `db:"language"`             // chosen in the profile, or empty
	PasswordHash       string         `db:"password_hash"`        // local accounts only
	MustChangePassword bool           `db:"must_change_password"` // somebody else knows the password
	SessionEpoch       int64          `db:"session_epoch"`        // a higher number ends all older sessions
	Roles              []Role         `db:"roles,json"`           // given by an administrator
	MappedRoles        []Role         `db:"mapped_roles,json"`
	GroupRoles         []Role         `db:"group_roles,json"` // from SCIM groups
	SCIM               SCIMProfile    `db:"scim,json"`
	AutoCreated        bool           `db:"auto_created"` // by the first login, not by an administrator
	LastLoginAt        time.Time      `db:"last_login_at,null"`
	Active             bool           `db:"active"`
	DirectoryDisabled  bool           `db:"directory_disabled"` // the AD account is disabled or gone, or SCIM has closed the SSO account
	PictureSource      PictureSource  `db:"picture_source"`
	Picture            string         `db:"picture"` // version of the picture; empty shows the initials
}

// SCIMMeta says when an entry was created and changed through SCIM.
type SCIMMeta struct {
	CreatedAt, ChangedAt time.Time
}

// SCIMProfile keeps the values exactly as the identity system has sent them.
type SCIMProfile struct {
	UserName, DisplayName, Formatted, GivenName, FamilyName string

	Deleted bool // the identity system has deleted the user; the account stays for the history
	Meta    SCIMMeta
}

// SCIMGroup is a group of SSO accounts.
type SCIMGroup struct {
	ID         int64     `db:"id"`
	Name       string    `db:"name,unique"`
	ExternalID string    `db:"external_id"`
	Members    []int64   `db:"members,json"` // IDs of users
	CreatedAt  time.Time `db:"created_at"`
	ChangedAt  time.Time `db:"changed_at"`
}

// Has reports whether the user has the role, whatever its source.
func (u User) Has(role Role) bool {
	return slices.Contains(u.Roles, role) || u.Mapped(role)
}

// Mapped reports whether the role comes from a group or an app role.
func (u User) Mapped(role Role) bool {
	return slices.Contains(u.MappedRoles, role) || slices.Contains(u.GroupRoles, role)
}

// AllRoles returns the roles from all sources in display order.
func (u User) AllRoles() (roles []Role) {
	for _, role := range AssignableRoles {
		if u.Has(role) {
			roles = append(roles, role)
		}
	}
	return roles
}

// MayEnter reports whether the account can be used. An account that a login has
// created depends on its mapping: without any role it is worth nothing.
func (u User) MayEnter() bool {
	return u.Active && !u.DirectoryDisabled && (!u.AutoCreated || len(u.AllRoles()) > 0)
}

// Department is a unit of the company. IsDevelopment decides gateway G_Entw.
type Department struct {
	ID            int64  `db:"id"`
	Name          string `db:"name,unique"`
	IsDevelopment bool   `db:"is_development"`
	Active        bool   `db:"active"`
}

// Location is a site of the company.
type Location struct {
	ID     int64  `db:"id"`
	Name   string `db:"name,unique"`
	Active bool   `db:"active"`
}

// CostCenter is assigned in T_KST.
type CostCenter struct {
	ID     int64  `db:"id"`
	Number string `db:"number,unique"`
	Name   string `db:"name"`
	Active bool   `db:"active"`
}

// Holiday is a day that does not count as a working day.
type Holiday struct {
	ID   int64  `db:"id"`
	Day  Date   `db:"day,unique"`
	Name string `db:"name"`
}

// RoleProfile defines rights, software and access for a function.
type RoleProfile struct {
	ID              int64    `db:"id"`
	Name            string   `db:"name,unique"`
	Groups          []string `db:"ad_groups,json"`
	Software        []string `db:"software,json"`
	Floors          []string `db:"floors,json"`
	Workshop        bool     `db:"workshop"`
	ChargingStation bool     `db:"charging_station"`
	HighVoltage     bool     `db:"high_voltage"`
	Active          bool     `db:"active"`
}

// NeedsTraining reports whether the profile contains access that requires the
// confirmed high-voltage training from T_HV.
func (p RoleProfile) NeedsTraining() bool { return p.HighVoltage || p.Workshop }

// Employee is the person a case is about.
type Employee struct {
	ID              int64  `db:"id"`
	PersonnelNo     string `db:"personnel_no,null,unique"`
	FirstName       string `db:"first_name"`
	LastName        string `db:"last_name"`
	Function        string `db:"job_function"`
	DepartmentID    int64  `db:"department_id,null"`
	SupervisorID    int64  `db:"supervisor_id,null"`
	LocationID      int64  `db:"location_id,null"`
	Workload        int    `db:"workload"`
	EntryDate       Date   `db:"entry_date,null"`
	IBAN            string `db:"iban"`
	IBANInvalid     bool   `db:"iban_invalid"`
	RoleProfileID   int64  `db:"role_profile_id,null"`
	IntroducerID    int64  `db:"introducer_id,null"`
	CostCenterID    int64  `db:"cost_center_id,null"`
	Workplace       string `db:"workplace"`
	NDADate         Date   `db:"nda_date,null"`
	TrainingDate    Date   `db:"training_date,null"`
	TrainingBy      string `db:"training_by"`
	Login           string `db:"login"`
	Mail            string `db:"mail"`
	ObjectGUID      string `db:"object_guid,null,unique"`
	InitialPassword string `db:"initial_password"` // encrypted, only until T_Personal
	Active          bool   `db:"active"`
}

// Name returns the full name.
func (e Employee) Name() string { return strings.TrimSpace(e.FirstName + " " + e.LastName) }

// Trained reports whether the high-voltage training is confirmed.
func (e Employee) Trained() bool { return e.TrainingDate != "" && e.TrainingBy != "" }

// CaseType distinguishes the two processes and is the prefix of the number.
type CaseType string

// The two processes.
const (
	Onboarding  CaseType = "EIN"
	Offboarding CaseType = "AUS"
)

// CaseStatus is the state of a whole case.
type CaseStatus string

// The states of a case.
const (
	CaseRunning   CaseStatus = "running"
	CaseDone      CaseStatus = "done"
	CaseCancelled CaseStatus = "cancelled"
)

// Case is one run of a process for one person.
type Case struct {
	ID           int64      `db:"id"`
	Number       string     `db:"number,unique"`
	Type         CaseType   `db:"type"`
	Status       CaseStatus `db:"status"`
	EmployeeID   int64      `db:"employee_id"`
	ExitDate     Date       `db:"exit_date,null"`
	LastWorkDay  Date       `db:"last_work_day,null"`
	TicketCount  int        `db:"ticket_count"`
	CreatedAt    time.Time  `db:"created_at"`
	ClosedAt     time.Time  `db:"closed_at,null"`
	CancelReason string     `db:"cancel_reason"`
}

// Token marks a visited element of the process. Ended tokens stay stored, so
// the tokens of a case are also the trace of its path through the model.
type Token struct {
	ID        int64     `db:"id"`
	CaseID    int64     `db:"case_id"`
	Element   string    `db:"element"`
	Via       string    `db:"via"` // the element it came from; a join needs it
	Active    bool      `db:"active"`
	StartedAt time.Time `db:"started_at"`
	EndedAt   time.Time `db:"ended_at,null"`
}

// TicketStatus is the state of a ticket.
type TicketStatus string

// The states of a ticket.
const (
	TicketOpen       TicketStatus = "open"
	TicketInProgress TicketStatus = "in_progress"
	TicketDone       TicketStatus = "done"
	TicketFailed     TicketStatus = "failed"
	TicketCancelled  TicketStatus = "cancelled"
)

// Closed reports whether nobody has to work on the ticket any more.
func (s TicketStatus) Closed() bool { return s == TicketDone || s == TicketCancelled }

// Ticket is one piece of work for one team or person.
type Ticket struct {
	ID          int64             `db:"id"`
	Number      string            `db:"number,unique"`
	CaseID      int64             `db:"case_id"`
	TokenID     int64             `db:"token_id"`
	Element     string            `db:"element"`
	Title       string            `db:"title"`
	Role        Role              `db:"role"`
	AssigneeID  int64             `db:"assignee_id,null"`
	Personal    bool              `db:"personal"` // addressed to one person, not to a team
	Status      TicketStatus      `db:"status"`
	Data        map[string]string `db:"data,json"`
	Error       string            `db:"error"`
	DueAt       time.Time         `db:"due_at,null"`
	CreatedAt   time.Time         `db:"created_at"`
	CompletedAt time.Time         `db:"completed_at,null"`
	CompletedBy string            `db:"completed_by"`
}

// Comment is a remark on a ticket or on a whole case.
type Comment struct {
	ID        int64     `db:"id"`
	TicketID  int64     `db:"ticket_id,null"`
	CaseID    int64     `db:"case_id,null"` // only for a comment on the case itself
	Author    string    `db:"author"`
	AuthorID  int64     `db:"author_id"` // 0 for service tokens and old comments
	Text      string    `db:"text"`
	CreatedAt time.Time `db:"created_at"`
	EditedAt  time.Time `db:"edited_at,null"`
}

// TimerStatus is the state of a timer.
type TimerStatus string

// The states of a timer.
const (
	TimerWaiting   TimerStatus = "waiting"
	TimerFired     TimerStatus = "fired"
	TimerCancelled TimerStatus = "cancelled"
)

// Timer lets a token wait until a point in time.
type Timer struct {
	ID      int64       `db:"id"`
	CaseID  int64       `db:"case_id"`
	TokenID int64       `db:"token_id"` // for a boundary event: the token of the task
	Element string      `db:"element"`
	DueAt   time.Time   `db:"due_at"`
	Status  TimerStatus `db:"status"`
}

// JobStatus is the state of a job.
type JobStatus string

// The states of a job.
const (
	JobPending   JobStatus = "pending"
	JobRunning   JobStatus = "running"
	JobDone      JobStatus = "done"
	JobFailed    JobStatus = "failed"
	JobCancelled JobStatus = "cancelled"
)

// Job is an automatic step that talks to Active Directory. It is stored first
// and executed by a worker outside the database transaction.
type Job struct {
	ID        int64     `db:"id"`
	CaseID    int64     `db:"case_id"`
	TokenID   int64     `db:"token_id"`
	Element   string    `db:"element"`
	Status    JobStatus `db:"status"`
	Attempts  int       `db:"attempts"`
	Error     string    `db:"error"`
	CreatedAt time.Time `db:"created_at"`
}

// DeviceKind is laptop or phone.
type DeviceKind string

// The device kinds every employee receives.
const (
	Laptop DeviceKind = "laptop"
	Phone  DeviceKind = "phone"
)

// DeviceKinds lists the kinds in display order.
var DeviceKinds = []DeviceKind{Laptop, Phone}

// DeviceStatus is the state of a device in the inventory.
type DeviceStatus string

// The states of a device.
const (
	DeviceInStock  DeviceStatus = "in_stock"
	DeviceReserved DeviceStatus = "reserved"
	DeviceIssued   DeviceStatus = "issued"
	DeviceRetired  DeviceStatus = "retired"
)

// Device is one laptop or phone in the inventory.
type Device struct {
	ID         int64        `db:"id"`
	Kind       DeviceKind   `db:"kind"`
	Model      string       `db:"model"`
	Serial     string       `db:"serial,unique"`
	Status     DeviceStatus `db:"status"`
	EmployeeID int64        `db:"employee_id,null"`
}

// MessageStatus is the state of an outbox message.
type MessageStatus string

// The states of a message.
const (
	MessageStored MessageStatus = "stored" // SMTP is off
	MessageQueued MessageStatus = "queued"
	MessageSent   MessageStatus = "sent"
	MessageFailed MessageStatus = "failed"
)

// Message is an internal notification in the outbox.
type Message struct {
	ID        int64         `db:"id"`
	CaseID    int64         `db:"case_id,null"`
	To        []string      `db:"recipients,json"`
	Cc        []string      `db:"cc,json"`
	Subject   string        `db:"subject"`
	Body      string        `db:"body"`
	Status    MessageStatus `db:"status"`
	Attempts  int           `db:"attempts"`
	Error     string        `db:"error"`
	CreatedAt time.Time     `db:"created_at"`
	SentAt    time.Time     `db:"sent_at,null"`
}

// Setting is one value the administrator can change.
type Setting struct {
	ID    int64  `db:"id"`
	Key   string `db:"name,unique"`
	Value string `db:"value"`
}

// LogEntry is one line of the audit log. Entries with a case ID are also the
// history of that case.
type LogEntry struct {
	ID      int64     `db:"id"`
	At      time.Time `db:"at"`
	CaseID  int64     `db:"case_id,null"`
	Element string    `db:"element"`
	Actor   string    `db:"actor"`
	Text    string    `db:"text"`
}

// AuditRecord is the proof from T2_Audit that all access was removed.
type AuditRecord struct {
	ID            int64         `db:"id"`
	CaseID        int64         `db:"case_id,unique"`
	CaseNumber    string        `db:"case_number"`
	EmployeeName  string        `db:"employee_name"`
	PersonnelNo   string        `db:"personnel_no"`
	Login         string        `db:"login"`
	ObjectGUID    string        `db:"object_guid"`
	RemovedGroups []string      `db:"removed_groups,json"`
	DisabledAt    time.Time     `db:"disabled_at,null"`
	ReadBackAt    time.Time     `db:"read_back_at,null"`
	Enabled       bool          `db:"enabled"`
	GroupsAfter   []string      `db:"groups_after,json"`
	Simulated     bool          `db:"simulated"`
	AppAccounts   []string      `db:"app_accounts,json"` // what happened to the accounts in this application
	Tickets       []AuditTicket `db:"tickets,json"`
	CompletedAt   time.Time     `db:"completed_at,null"`
}

// AuditTicket states who completed a ticket and when.
type AuditTicket struct {
	Number, Title, Role, CompletedBy string
	CompletedAt                      time.Time
}

// SimulatedAccount is an account of the simulated directory.
type SimulatedAccount struct {
	ID         int64    `db:"id"`
	GUID       string   `db:"guid,unique"`
	Login      string   `db:"login,unique"`
	Name       string   `db:"name"`
	EmployeeNo string   `db:"employee_no"`
	Enabled    bool     `db:"enabled"`
	Groups     []string `db:"ad_groups,json"`
}

// TokenKind says who created a token and what limits it.
type TokenKind string

// The kinds of tokens.
const (
	PersonalToken TokenKind = "personal" // never more rights than its owner has right now
	ServiceToken  TokenKind = "service"  // for scripts; an administrator chose the permissions
	SCIMToken     TokenKind = "scim"     // only for SCIM, not for the API
)

// Permission allows a token to use a part of the API.
type Permission string

// The permissions of tokens.
const (
	CreateCases      Permission = "cases:create"
	ReadCases        Permission = "cases:read"
	ManageCases      Permission = "cases:manage"
	ReadTickets      Permission = "tickets:read"
	CompleteTickets  Permission = "tickets:complete"
	WriteComments    Permission = "comments:write"
	ReadIBAN         Permission = "iban:read"
	ReadRoleProfiles Permission = "role-profiles:read"
	ReadProfile      Permission = "profile:read"
	WriteProfile     Permission = "profile:write"
	WriteTokens      Permission = "tokens:write"
	ReadMasterData   Permission = "master-data:read"
	WriteMasterData  Permission = "master-data:write"
	ReadUsers        Permission = "users:read"
	WriteUsers       Permission = "users:write"
	ReadSettings     Permission = "settings:read"
	WriteSettings    Permission = "settings:write"
	ReadOperations   Permission = "operations:read"
	WriteOperations  Permission = "operations:write"
	ReadMetrics      Permission = "metrics:read"
)

// Permissions lists all permissions in display order.
var Permissions = []Permission{CreateCases, ReadCases, ManageCases, ReadTickets, CompleteTickets, WriteComments, ReadIBAN, ReadRoleProfiles,
	ReadProfile, WriteProfile, WriteTokens, ReadMasterData, WriteMasterData, ReadUsers, WriteUsers, ReadSettings, WriteSettings,
	ReadOperations, WriteOperations, ReadMetrics}

// OnlyFor returns the roles that a person needs for the permission. An empty
// list means that everybody can use it.
func (p Permission) OnlyFor() []Role {
	switch p {
	case ManageCases, ReadMasterData, WriteMasterData, ReadUsers, WriteUsers, ReadSettings, WriteSettings, ReadOperations, WriteOperations, ReadMetrics:
		return []Role{RoleAdmin}
	case ReadIBAN:
		return []Role{RoleHR, RoleFinance, RoleAdmin}
	}
	return nil
}

// PermissionsFor returns the permissions that are of any use to a person.
func PermissionsFor(user User) (list []Permission) {
	for _, permission := range Permissions {
		if roles := permission.OnlyFor(); len(roles) == 0 || slices.ContainsFunc(roles, user.Has) {
			list = append(list, permission)
		}
	}
	return list
}

// StoredAnswer lets the API repeat an answer instead of an action.
type StoredAnswer struct {
	ID        int64     `db:"id"`
	Name      string    `db:"name,unique"` // hash of the token and the Idempotency-Key
	Request   string    `db:"request"`     // hash of the request
	Status    int       `db:"status"`      // 0 while the request is running
	Answer    string    `db:"answer"`      // encrypted, because it can contain a new token
	CreatedAt time.Time `db:"created_at"`
}

// APIToken gives access to the REST API.
type APIToken struct {
	ID             int64        `db:"id"`
	Kind           TokenKind    `db:"kind"`
	Name           string       `db:"name"`
	OwnerID        int64        `db:"owner_id"`
	Hash           string       `db:"hash,unique"` // SHA-256; the token itself is not stored
	Permissions    []Permission `db:"permissions,json"`
	AllowedFrom    []string     `db:"allowed_from,json"` // networks; empty means everywhere
	HRConfirmation bool         `db:"hr_confirmation"`   // a new case waits until HR has checked the data
	CreatedAt      time.Time    `db:"created_at"`
	ExpiresAt      time.Time    `db:"expires_at"`
	LastUsedAt     time.Time    `db:"last_used_at,null"`
	Revoked        bool         `db:"revoked"`
}

// Allows reports whether the token has the permission.
func (t APIToken) Allows(permission Permission) bool {
	return slices.Contains(t.Permissions, permission)
}

// PictureSource says where the profile picture of a user comes from.
type PictureSource string

// The sources of profile pictures.
const (
	Initials   PictureSource = ""
	OwnPicture PictureSource = "upload"
	Gravatar   PictureSource = "gravatar"
)

// Picture is the profile picture of a user. It is stored apart from the user,
// because users are read all the time.
type Picture struct {
	ID      int64     `db:"id"`
	UserID  int64     `db:"user_id,unique"`
	Data    string    `db:"data"`     // JPEG in Base64; empty if the service has no picture
	CheckAt time.Time `db:"check_at"` // when to ask the service again
}

// PictureURL is the address of the profile picture, or empty for the initials.
// It changes with the picture, so that browsers can keep the file.
func (u User) PictureURL() string {
	if u.Picture == "" {
		return ""
	}
	return fmt.Sprintf("/pictures/%d?v=%s", u.ID, u.Picture)
}
