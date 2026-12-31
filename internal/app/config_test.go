package app

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/password"
)

func TestPasswordRules_ChangeAfterTheReviewAndApplyToTheNextPassword(t *testing.T) {
	t.Cleanup(func() { password.Use(password.Default()) })
	server := startDemo(t)
	admin := open(t, server, "admin")
	admin.get("/admin/passwords", http.StatusOK, "the rules of Active Directory apply")
	rules := url.Values{"min_length": {"16"}, "require_digit": {"true"}, "block_common": {"true"}, "block_username": {"true"}}

	page := admin.post("/admin/passwords", rules, http.StatusOK, "Review the change")
	for _, want := range []string{"-min_length = 12", "&#43;min_length = 16", "&#43;require_digit = true"} {
		if !strings.Contains(page, want) {
			t.Errorf("the review does not show %q", want)
		}
	}
	if password.Current() != password.Default() {
		t.Error("the rules changed before somebody confirmed")
	}
	admin.post("/admin/config/apply", nil, http.StatusOK, "Password rules saved")
	admin.post("/admin/config/apply", nil, http.StatusOK, "There is no change to save")
	admin.post("/admin/passwords", rules, http.StatusOK, "Nothing has changed")
	admin.get("/admin/log", http.StatusOK, "Shortest length")

	user := url.Values{"type": {"local"}, "name": {"Mia New"}, "username": {"mia.new"}, "password": {"quiet river"}, "active": {"true"}}
	admin.post("/admin/users/new", user, http.StatusUnprocessableEntity, "at least 16 characters")
	user.Set("password", "quiet-river-lantern")
	admin.post("/admin/users/new", user, http.StatusUnprocessableEntity, "a digit")
	user.Set("password", "quiet-river-lantern-7")
	admin.post("/admin/users/new", user, http.StatusOK, "User saved")

	rules.Set("min_length", "7")
	admin.post("/admin/passwords", rules, http.StatusUnprocessableEntity, "between 8 and 64")
	open(t, server, "reto.frei").post("/admin/config/apply", nil, http.StatusForbidden, "")
}
