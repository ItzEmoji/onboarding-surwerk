package model

import (
	"slices"
	"strings"
)

// Permission allows one kind of action on one resource, such as "cases:list".
// The permissions of the API and the rights of the roles in the web interface
// both come from the table in this file. There is no second list.
type Permission string

// Level is a short form for all actions of a resource up to a kind.
type Level string

// The levels of a resource. Custom is only for display: the permissions fit no
// level. Sensitive actions belong to no level and are chosen one by one.
const (
	LevelNone      Level = "none"
	LevelRead      Level = "read"
	LevelWrite     Level = "write"
	LevelCustom    Level = "custom"
	LevelSensitive Level = "sensitive"
)

// The permissions, in the order of the table below.
const (
	ListCases       Permission = "cases:list"
	ViewCases       Permission = "cases:view"
	CreateCases     Permission = "cases:create"
	CancelCases     Permission = "cases:cancel"
	ViewCaseHistory Permission = "case-history:view"
	ViewAudits      Permission = "audit-records:view"
	ListTimers      Permission = "timers:list"
	FireTimers      Permission = "timers:fire"

	ListTickets     Permission = "tickets:list"
	ViewTickets     Permission = "tickets:view"
	CompleteTickets Permission = "tickets:complete"
	RetrySteps      Permission = "tickets:retry"
	TakeTickets     Permission = "ticket-assignment:take"
	ReleaseTickets  Permission = "ticket-assignment:release"
	AssignTickets   Permission = "ticket-assignment:assign"
	// Comments on tickets and on cases are apart, because old tokens could have one without the other.
	ListComments       Permission = "comments:list"
	ListCaseComments   Permission = "comments:list-on-cases"
	CreateComments     Permission = "comments:create"
	CreateCaseComments Permission = "comments:create-on-cases"
	UpdateComments     Permission = "comments:update"
	DeleteComments     Permission = "comments:delete"
	ReadIBAN           Permission = "iban:view"

	ListUsers         Permission = "users:list"
	ViewUsers         Permission = "users:view"
	SearchDirectory   Permission = "users:search-directory"
	CreateUsers       Permission = "users:create"
	UpdateUsers       Permission = "users:update"
	RemovePictures    Permission = "users:remove-picture"
	DeactivateUsers   Permission = "users:deactivate"
	SetPasswords      Permission = "users:set-password"
	ChangeRoles       Permission = "users:change-roles"
	ListSessions      Permission = "sessions:list"
	EndOwnSessions    Permission = "sessions:end-own"
	EndSessions       Permission = "sessions:end"
	ViewProfile       Permission = "profile:view"
	ViewPictures      Permission = "profile:view-pictures"
	UpdateProfile     Permission = "profile:update"
	ChangeOwnPassword Permission = "profile:change-password"
	ListTokens        Permission = "tokens:list"
	ViewTokens        Permission = "tokens:view"
	ListAllTokens     Permission = "tokens:list-all"
	CreateTokens      Permission = "tokens:create"
	UpdateTokens      Permission = "tokens:update"
	RollTokens        Permission = "tokens:roll"
	RevokeTokens      Permission = "tokens:revoke"
	ManageOtherTokens Permission = "tokens:manage-others"
	CreateSCIMTokens  Permission = "tokens:create-scim"

	ListSettings          Permission = "settings:list"
	ViewSettings          Permission = "settings:view"
	UpdateSettings        Permission = "settings:update"
	PreviewSettings       Permission = "settings:preview"
	ChangeDatabase        Permission = "settings:change-database"
	LoadSamples           Permission = "settings:load-samples"
	ViewSignInSettings    Permission = "sign-in-settings:view"
	TestSignInSettings    Permission = "sign-in-settings:test"
	ChangeSignInSettings  Permission = "sign-in-settings:change"
	ViewProcessSettings   Permission = "process-settings:view"
	UpdateProcessSettings Permission = "process-settings:update"
	PreviewProcess        Permission = "process-settings:preview"
	ViewNotifications     Permission = "notifications:view-settings"
	ListOutbox            Permission = "notifications:list-outbox"
	UpdateNotifications   Permission = "notifications:update-settings"
	TestNotifications     Permission = "notifications:test"
	SendMessages          Permission = "notifications:send"
	ListLog               Permission = "audit-log:list"

	ViewMetrics Permission = "metrics:view"
	ViewStatus  Permission = "status:view"
)

// The resources of the master data have the same actions, so their names are built.
const (
	actionList   = "list"
	actionView   = "view"
	actionCreate = "create"
	actionUpdate = "update"
	actionDelete = "delete"
)

// On returns the permission for an action on a resource.
func On(resource, action string) Permission { return Permission(resource + ":" + action) }

// Resource is something that a token can get access to.
type Resource struct {
	Key     string
	Group   string
	Actions []Action
}

// Action is one permission with everything that has to be known about it.
type Action struct {
	Permission Permission
	Level      Level  // read, write or sensitive
	Roles      []Role // that a person needs, one of them; empty means everybody
}

func everybody(level Level, permissions ...Permission) []Action {
	return onlyFor(nil, level, permissions...)
}

func admins(level Level, permissions ...Permission) []Action {
	return onlyFor([]Role{RoleAdmin}, level, permissions...)
}

func onlyFor(roles []Role, level Level, permissions ...Permission) (actions []Action) {
	for _, permission := range permissions {
		actions = append(actions, Action{permission, level, roles})
	}
	return actions
}

// masterData is a section of the administration. Everybody may list what the
// forms offer anyway, which concerns only the role profiles.
func masterData(key string, listing func(Level, ...Permission) []Action, deletes bool) Resource {
	actions := slices.Concat(listing(LevelRead, On(key, actionList)), admins(LevelRead, On(key, actionView)),
		admins(LevelWrite, On(key, actionCreate), On(key, actionUpdate)))
	if deletes {
		actions = append(actions, admins(LevelWrite, On(key, actionDelete))...)
	}
	return Resource{key, "master_data", actions}
}

// Resources is the central definition of all permissions, in display order.
var Resources = []Resource{
	{"cases", "process", slices.Concat(everybody(LevelRead, ListCases, ViewCases), onlyFor([]Role{RoleHR, RoleAdmin}, LevelWrite, CreateCases), admins(LevelSensitive, CancelCases))},
	{"case-history", "process", everybody(LevelRead, ViewCaseHistory)},
	{"audit-records", "process", everybody(LevelRead, ViewAudits)},
	{"timers", "process", slices.Concat(admins(LevelRead, ListTimers), admins(LevelSensitive, FireTimers))},

	{"tickets", "tickets", slices.Concat(everybody(LevelRead, ListTickets, ViewTickets), everybody(LevelSensitive, CompleteTickets, RetrySteps))},
	{"ticket-assignment", "tickets", everybody(LevelWrite, TakeTickets, ReleaseTickets, AssignTickets)},
	{"comments", "tickets", slices.Concat(everybody(LevelRead, ListComments, ListCaseComments), everybody(LevelWrite, CreateComments, CreateCaseComments, UpdateComments, DeleteComments))},
	{"iban", "tickets", onlyFor([]Role{RoleHR, RoleFinance, RoleAdmin}, LevelSensitive, ReadIBAN)},

	masterData("departments", admins, false),
	masterData("locations", admins, false),
	masterData("cost-centres", admins, false),
	masterData("role-profiles", everybody, false),
	masterData("holidays", admins, true),
	masterData("devices", admins, false),

	{"users", "accounts", slices.Concat(admins(LevelRead, ListUsers, ViewUsers, SearchDirectory), admins(LevelWrite, CreateUsers, UpdateUsers, RemovePictures),
		admins(LevelSensitive, DeactivateUsers, SetPasswords, ChangeRoles))},
	{"sessions", "accounts", slices.Concat(everybody(LevelRead, ListSessions), everybody(LevelWrite, EndOwnSessions), admins(LevelWrite, EndSessions))},
	{"profile", "accounts", slices.Concat(everybody(LevelRead, ViewProfile, ViewPictures), everybody(LevelWrite, UpdateProfile, ChangeOwnPassword))},
	{"tokens", "accounts", slices.Concat(everybody(LevelRead, ListTokens, ViewTokens), admins(LevelRead, ListAllTokens),
		everybody(LevelWrite, CreateTokens, UpdateTokens, RollTokens, RevokeTokens), admins(LevelSensitive, ManageOtherTokens, CreateSCIMTokens))},

	{"settings", "administration", slices.Concat(admins(LevelRead, ListSettings, ViewSettings), admins(LevelWrite, UpdateSettings, PreviewSettings),
		admins(LevelSensitive, ChangeDatabase, LoadSamples))},
	{"sign-in-settings", "administration", slices.Concat(admins(LevelRead, ViewSignInSettings), admins(LevelWrite, TestSignInSettings), admins(LevelSensitive, ChangeSignInSettings))},
	{"process-settings", "administration", slices.Concat(admins(LevelRead, ViewProcessSettings), admins(LevelWrite, UpdateProcessSettings, PreviewProcess))},
	{"notifications", "administration", slices.Concat(admins(LevelRead, ViewNotifications, ListOutbox), admins(LevelWrite, UpdateNotifications, TestNotifications, SendMessages))},
	{"audit-log", "administration", admins(LevelRead, ListLog)},

	{"metrics", "monitoring", admins(LevelRead, ViewMetrics)},
	{"status", "monitoring", everybody(LevelRead, ViewStatus)},
}

// Permissions lists all permissions in display order.
var Permissions = func() (list []Permission) {
	for _, resource := range Resources {
		for _, action := range resource.Actions {
			list = append(list, action.Permission)
		}
	}
	return list
}()

var actions = func() map[Permission]Action {
	byName := map[Permission]Action{}
	for _, resource := range Resources {
		for _, action := range resource.Actions {
			byName[action.Permission] = action
		}
	}
	return byName
}()

// FindResource returns the resource with the key.
func FindResource(key string) (Resource, bool) {
	index := slices.IndexFunc(Resources, func(r Resource) bool { return r.Key == key })
	if index < 0 {
		return Resource{}, false
	}
	return Resources[index], true
}

// Known reports whether the permission is defined.
func (p Permission) Known() bool {
	_, known := actions[p]
	return known
}

// Resource returns the part before the colon.
func (p Permission) Resource() string {
	resource, _, _ := strings.Cut(string(p), ":")
	return resource
}

// Level says whether the permission reads, writes or is sensitive.
func (p Permission) Level() Level { return actions[p].Level }

// Sensitive reports whether the permission must be chosen on its own.
func (p Permission) Sensitive() bool { return p.Level() == LevelSensitive }

// Roles returns the roles of which a person needs one. An empty list means that
// everybody can use the permission.
func (p Permission) Roles() []Role { return actions[p].Roles }

// May reports whether the roles of a person include the permission.
func (u User) May(permission Permission) bool {
	action, known := actions[permission]
	return known && (len(action.Roles) == 0 || slices.ContainsFunc(action.Roles, u.Has))
}

// PermissionsOf returns the permissions that a person has.
func PermissionsOf(user User) []Permission {
	return slices.DeleteFunc(slices.Clone(Permissions), func(p Permission) bool { return !user.May(p) })
}

// Offers returns the permissions of a level, limited to those in available. The
// level "read" of the role profiles, for example, is shorter for a person who is
// no administrator.
func (r Resource) Offers(level Level, available []Permission) (list []Permission) {
	for _, action := range r.Actions {
		fits := action.Level == LevelRead && (level == LevelRead || level == LevelWrite) || action.Level == LevelWrite && level == LevelWrite
		if fits && slices.Contains(available, action.Permission) {
			list = append(list, action.Permission)
		}
	}
	return list
}

// Levels returns the levels that make sense for a resource and somebody with
// the available permissions.
func (r Resource) Levels(available []Permission) (levels []Level) {
	read, write := r.Offers(LevelRead, available), r.Offers(LevelWrite, available)
	if len(read) > 0 {
		levels = append(levels, LevelRead)
	}
	if len(write) > len(read) {
		levels = append(levels, LevelWrite)
	}
	return levels
}

// LevelOf describes chosen permissions as a level. Sensitive ones do not count.
func (r Resource) LevelOf(chosen, available []Permission) Level {
	var own []Permission
	for _, action := range r.Actions {
		if action.Level != LevelSensitive && slices.Contains(chosen, action.Permission) {
			own = append(own, action.Permission)
		}
	}
	if len(own) == 0 {
		return LevelNone
	}
	for _, level := range r.Levels(available) {
		if slices.Equal(own, r.Offers(level, available)) {
			return level
		}
	}
	return LevelCustom
}

// Grant is what a request may do: the permissions of a token, limited by the
// rights that its owner has right now.
type Grant struct {
	Token APIToken
	Owner User
}

// Allows is the only place that decides whether a request has a permission. A
// service token belongs to nobody, an administrator has chosen its permissions.
func (g Grant) Allows(permission Permission) bool {
	return slices.Contains(g.Token.Permissions, permission) && permission.Known() && !g.Token.Restrictions.Excludes(permission) && (g.Token.Kind == ServiceToken || g.Owner.May(permission))
}

// Permissions returns everything that the request may do.
func (g Grant) Permissions() []Permission {
	return slices.DeleteFunc(slices.Clone(Permissions), func(p Permission) bool { return !g.Allows(p) })
}

// allMasterData returns the permission for an action on every kind of master data.
func allMasterData(actions ...string) (list []Permission) {
	for _, resource := range Resources {
		for _, action := range actions {
			if permission := On(resource.Key, action); resource.Group == "master_data" && permission.Known() {
				list = append(list, permission)
			}
		}
	}
	return list
}

// oldPermissions translates the permissions of version 0.5 and earlier. Each
// one becomes exactly what it opened before.
func oldPermissions() map[Permission][]Permission {
	return map[Permission][]Permission{
		"cases:create":       {CreateCases},
		"cases:read":         {ListCases, ViewCases, ViewCaseHistory, ViewAudits, ListCaseComments},
		"cases:manage":       {CancelCases, ListTimers, FireTimers},
		"tickets:read":       {ListTickets, ViewTickets, ListComments},
		"tickets:complete":   {CompleteTickets, RetrySteps, TakeTickets, ReleaseTickets, AssignTickets, CreateComments},
		"comments:write":     {CreateComments, CreateCaseComments, UpdateComments, DeleteComments},
		"iban:read":          {ReadIBAN},
		"role-profiles:read": {On("role-profiles", actionList)},
		"profile:read":       {ViewProfile, ViewPictures, ListSessions, ListTokens},
		"profile:write":      {UpdateProfile, ChangeOwnPassword, EndOwnSessions},
		"tokens:write":       {CreateTokens, RevokeTokens, ManageOtherTokens},
		"master-data:read":   allMasterData(actionList, actionView),
		"master-data:write":  allMasterData(actionCreate, actionUpdate, actionDelete),
		"users:read":         {ListUsers, ViewUsers, SearchDirectory, ListAllTokens},
		"users:write":        {CreateUsers, UpdateUsers, RemovePictures, DeactivateUsers, SetPasswords, ChangeRoles, EndSessions},
		"settings:read":      {ListSettings, ViewSettings, ViewSignInSettings, ViewProcessSettings, ViewNotifications},
		"settings:write": {UpdateSettings, PreviewSettings, ChangeDatabase, TestSignInSettings, ChangeSignInSettings, UpdateProcessSettings, PreviewProcess,
			UpdateNotifications, TestNotifications},
		"operations:read":  {ListLog, ListOutbox},
		"operations:write": {SendMessages, LoadSamples},
		"metrics:read":     {ViewMetrics},
	}
}

// ConvertPermissions returns the permissions of an old token in the new form.
// Every old token could show the status.
func ConvertPermissions(old []Permission) []Permission {
	found := []Permission{ViewStatus}
	table := oldPermissions()
	for _, permission := range old {
		found = append(found, table[permission]...)
	}
	if slices.Contains(old, "tokens:write") && slices.Contains(old, "users:write") {
		found = append(found, CreateSCIMTokens)
	}
	return Sorted(found)
}

// Sorted returns the permissions once each and in display order.
func Sorted(chosen []Permission) []Permission {
	return slices.DeleteFunc(slices.Clone(Permissions), func(p Permission) bool { return !slices.Contains(chosen, p) })
}

// TokenScheme is the number of the names in this file. A token with another
// number has to be converted before it may be used.
const TokenScheme = 1

// Unique removes repetitions and keeps unknown names, which are refused later.
func Unique(chosen []Permission) (list []Permission) {
	for _, permission := range chosen {
		if !slices.Contains(list, permission) {
			list = append(list, permission)
		}
	}
	return list
}
