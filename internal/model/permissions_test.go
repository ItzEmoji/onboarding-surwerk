package model

import (
	"slices"
	"strings"
	"testing"
)

func TestPermissions_AreDefinedOnceAndBelongToTheirResource(t *testing.T) {
	seen := map[Permission]bool{}
	for _, resource := range Resources {
		for _, action := range resource.Actions {
			if seen[action.Permission] || !strings.HasPrefix(string(action.Permission), resource.Key+":") {
				t.Errorf("%s is defined twice or belongs to another resource than %s", action.Permission, resource.Key)
			}
			seen[action.Permission] = true
			if !slices.Contains([]Level{LevelRead, LevelWrite, LevelSensitive}, action.Level) {
				t.Errorf("%s has the level %q", action.Permission, action.Level)
			}
		}
	}
}

func TestLevels_WriteContainsReadButNeverSensitiveActions(t *testing.T) {
	for _, resource := range Resources {
		read, write := resource.Offers(LevelRead, Permissions), resource.Offers(LevelWrite, Permissions)
		for _, permission := range read {
			if !slices.Contains(write, permission) {
				t.Errorf("%s: write does not contain %s", resource.Key, permission)
			}
		}
		if slices.ContainsFunc(write, Permission.Sensitive) {
			t.Errorf("%s: write contains a sensitive action", resource.Key)
		}
	}
	for _, permission := range []Permission{CompleteTickets, CancelCases, FireTimers, RetrySteps, ReadIBAN, DeactivateUsers, SetPasswords, ChangeRoles, ChangeSignInSettings, ManageOtherTokens} {
		if !permission.Sensitive() {
			t.Errorf("%s must be sensitive", permission)
		}
	}
}

func TestLevelOf_ShowsAMixtureAsCustom(t *testing.T) {
	comments, _ := FindResource("comments")
	for want, chosen := range map[Level][]Permission{
		LevelNone:   {ListTickets},
		LevelRead:   {ListComments, ListCaseComments},
		LevelWrite:  comments.Offers(LevelWrite, Permissions),
		LevelCustom: {ListComments, CreateComments},
	} {
		if got := comments.LevelOf(chosen, Permissions); got != want {
			t.Errorf("%v is shown as %q, want %q", chosen, got, want)
		}
	}
	tickets, _ := FindResource("tickets")
	if got := tickets.LevelOf([]Permission{ListTickets, ViewTickets, CompleteTickets}, Permissions); got != LevelRead {
		t.Errorf("a sensitive action changes the level to %q", got)
	}
}

func TestGrant_PersonalTokenIsLimitedByItsOwner(t *testing.T) {
	hr, department := User{Roles: []Role{RoleHR}}, User{Roles: []Role{RoleSupervisor}}
	token := APIToken{Kind: PersonalToken, Permissions: []Permission{CreateCases, ListUsers, "nonsense:do"}}
	for _, test := range []struct {
		name       string
		grant      Grant
		permission Permission
		want       bool
	}{
		{"HR starts cases", Grant{token, hr}, CreateCases, true},
		{"a supervisor does not, although the token could", Grant{token, department}, CreateCases, false},
		{"only administrators list users", Grant{token, hr}, ListUsers, false},
		{"the token does not have it", Grant{token, hr}, ListCases, false},
		{"unknown", Grant{token, hr}, "nonsense:do", false},
		{"a service token stands for no person", Grant{APIToken{Kind: ServiceToken, Permissions: token.Permissions}, department}, ListUsers, true},
	} {
		if got := test.grant.Allows(test.permission); got != test.want {
			t.Errorf("%s: %t", test.name, got)
		}
	}
}

func TestConvertPermissions_CoversEveryOldOne(t *testing.T) {
	old := []Permission{"cases:create", "cases:read", "cases:manage", "tickets:read", "tickets:complete", "comments:write", "iban:read", "role-profiles:read",
		"profile:read", "profile:write", "tokens:write", "master-data:read", "master-data:write", "users:read", "users:write", "settings:read",
		"settings:write", "operations:read", "operations:write", "metrics:read"}
	if len(oldPermissions()) != len(old) {
		t.Errorf("%d old permissions are converted, there were %d", len(oldPermissions()), len(old))
	}
	for _, permission := range old {
		for _, converted := range oldPermissions()[permission] {
			if !converted.Known() {
				t.Errorf("%s becomes %s, which does not exist", permission, converted)
			}
		}
		if len(ConvertPermissions([]Permission{permission})) < 2 { // one of them is the status
			t.Errorf("%s is lost", permission)
		}
	}
	// What did not exist before must not appear by itself.
	added := []Permission{ViewTokens, UpdateTokens, RollTokens}
	for _, permission := range Permissions {
		if slices.Contains(ConvertPermissions(old), permission) == slices.Contains(added, permission) {
			t.Errorf("%s: converted %t", permission, !slices.Contains(added, permission))
		}
	}
	if slices.Contains(ConvertPermissions([]Permission{"tokens:write"}), CreateSCIMTokens) {
		t.Error("a SCIM token needed users:write as well")
	}
}
