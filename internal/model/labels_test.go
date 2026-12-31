package model

import "testing"

func TestLabels_EveryRoleHasOneAndCanBeEnteredBothWays(t *testing.T) {
	for _, role := range append(AssignableRoles, RoleIntroducer) {
		if !role.Label().Exists() {
			t.Errorf("the role %s has no label", role)
		}
	}
	for text, want := range map[string]Role{"facility": RoleFacility, " Facility Services ": RoleFacility, "HR": RoleHR, "onboarding_buddy": "", "Chef": ""} {
		if role, known := ParseRole(text); role != want || known != (want != "") {
			t.Errorf("ParseRole(%q) = %q, %t", text, role, known)
		}
	}
	if label := Role("Hausdienst").Label().String(); label != "Hausdienst" {
		t.Errorf("a text from an old audit record became %q", label)
	}
}

func TestLabels_EveryPermissionAndResourceHasOne(t *testing.T) {
	for _, resource := range Resources {
		if !resource.Label().Exists() || !resource.GroupLabel().Exists() {
			t.Errorf("the resource %s or its group %s has no label", resource.Key, resource.Group)
		}
	}
	for _, permission := range Permissions {
		if !permission.Label().Exists() {
			t.Errorf("the permission %s has no label", permission)
		}
	}
}
