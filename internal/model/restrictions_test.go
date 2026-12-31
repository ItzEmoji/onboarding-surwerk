package model

import (
	"net/netip"
	"testing"
	"time"
)

func TestWorksFrom_ExclusionWins(t *testing.T) {
	token := APIToken{AllowedFrom: []string{"192.0.2.0/24", "2001:db8::/32", "198.51.100.7"},
		Restrictions: Restrictions{DeniedFrom: []string{"192.0.2.99/32", "2001:db8:1::/48", "::ffff:192.0.2.98"}}}
	for address, want := range map[string]bool{
		"192.0.2.1": true, "192.0.2.99": false, "192.0.2.98": false, "192.0.3.1": false, "198.51.100.7": true, "198.51.100.8": false,
		"2001:db8::1": true, "2001:db8:1::1": false, "2001:db9::1": false,
	} {
		if got := token.WorksFrom(netip.MustParseAddr(address)); got != want {
			t.Errorf("%s: got %v, want %v", address, got, want)
		}
	}
	if !(APIToken{}).WorksFrom(netip.MustParseAddr("203.0.113.1")) {
		t.Error("a token without restrictions must work from everywhere")
	}
	token.AllowedFrom = nil
	if token.WorksFrom(netip.Addr{}) {
		t.Error("an unknown address passes although some are excluded")
	}
	if _, err := ParseNetwork("::ffff:192.0.2.0/120"); err == nil {
		t.Error("a network that never matches is accepted")
	}
}

func TestInherit_ANewTokenNeverHasWiderRestrictions(t *testing.T) {
	end := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	parent := APIToken{AllowedFrom: []string{"192.0.2.0/24"}, ExpiresAt: end, Restrictions: Restrictions{CaseType: Onboarding, Departments: []int64{1, 2},
		Lanes: []Role{RoleIT, RoleFinance}, OnlyAssigned: true, DeniedFrom: []string{"192.0.2.9"}, PerMinute: 60}}

	plain := APIToken{ExpiresAt: end}
	if wider := plain.Inherit(parent); wider != "" {
		t.Errorf("%s is wider", wider)
	}
	limits := plain.Restrictions
	if limits.CaseType != Onboarding || len(limits.Departments) != 2 || len(limits.Lanes) != 2 || !limits.OnlyAssigned || limits.PerMinute != 60 ||
		len(limits.DeniedFrom) != 1 || len(plain.AllowedFrom) != 1 {
		t.Errorf("not everything is inherited: %+v", plain)
	}
	for want, child := range map[string]APIToken{
		"":             {ExpiresAt: end, AllowedFrom: []string{"192.0.2.128/25"}, Restrictions: Restrictions{Departments: []int64{2}, Lanes: []Role{RoleIT}, PerMinute: 5}},
		LimitCaseType:  {ExpiresAt: end, Restrictions: Restrictions{CaseType: Offboarding}},
		LimitDepts:     {ExpiresAt: end, Restrictions: Restrictions{Departments: []int64{2, 3}}},
		LimitLanes:     {ExpiresAt: end, Restrictions: Restrictions{Lanes: []Role{RoleIT, RoleHR}}},
		LimitAddresses: {ExpiresAt: end, AllowedFrom: []string{"192.0.0.0/16"}},
		LimitRequests:  {ExpiresAt: end, Restrictions: Restrictions{PerMinute: 61}},
		LimitUntil:     {},
	} {
		if got := child.Inherit(parent); got != want {
			t.Errorf("got %q as wider, want %q", got, want)
		}
	}
}

func TestGrant_ALimitedTokenHasNoPermissionThatShowsAllCases(t *testing.T) {
	grant := Grant{Token: APIToken{Kind: ServiceToken, Permissions: Permissions, Restrictions: Restrictions{Lanes: []Role{RoleFinance}}}}
	for _, permission := range []Permission{ViewMetrics, ListLog, ListOutbox, SendMessages, LoadSamples} {
		if grant.Allows(permission) {
			t.Errorf("%s would show other tickets", permission)
		}
	}
	if !grant.Allows(ListTickets) {
		t.Error("the token must still list its tickets")
	}
}
