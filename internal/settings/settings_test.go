package settings

import (
	"context"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

func defaults(t *testing.T) Values {
	t.Helper()
	var values Values
	err := store.NewMemory().View(context.Background(), func(tx *store.Tx) (err error) {
		values, err = Load(tx)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return values
}

func TestDefaults_AreValidAndSafe(t *testing.T) {
	values := defaults(t)
	if err := Validate(values); err != nil {
		t.Fatal(err)
	}
	if !values.Bool(LDAPSimulation) {
		t.Error("simulation must be on after installation")
	}
	if len(values.AllowedNetworks()) != 0 {
		t.Error("no foreign address may use the API after installation")
	}
}

func TestValidate_RejectsBadValues(t *testing.T) {
	cases := map[string]struct{ key, value, want string }{
		"text as number":            {ReminderDays, "ten", "whole number"},
		"negative reminder":         {ReminderDays, "-1", "outside"},
		"port":                      {LDAPPort, "70000", "65535"},
		"time":                      {BadgeFrom, "25:00", "time such as"},
		"window ends before start":  {BadgeTo, "06:00", "after the start"},
		"network":                   {APIAllowed, "10.0.0.0/99", "nor a network"},
		"host with port":            {APIHosts, "server:8080", "without a port"},
		"unknown role":              {GroupRoles, "GG_IT=Boss", "existing role"},
		"SMTP without server":       {SMTPEnabled, "true", "SMTP server"},
		"real AD without server":    {LDAPSimulation, "false", "required"},
		"login pattern, no name":    {LoginPattern, "user", "{firstname}"},
		"mail domain with a space":  {MailDomain, "a b", "domain"},
		"sender is not an address":  {SMTPSender, "nobody", "email"},
		"due date is far too large": {DueKey("T_Rolle"), "9999", "outside"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			values := defaults(t)
			values[test.key] = test.value
			if err := Validate(values); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got error %v, want one that contains %q", err, test.want)
			}
		})
	}
}

func TestLists_AreParsed(t *testing.T) {
	values := Values{APIAllowed: "192.168.1.5\r\n\r\n10.0.0.0/8\n", GroupRoles: "GG_IT = it\nGG_HD=Facility services"}
	if networks := values.AllowedNetworks(); len(networks) != 2 || networks[0].Bits() != 32 {
		t.Errorf("networks = %v, want one address and one network", networks)
	}
	if role := values.RolesByGroup()["gg_it"]; role != model.RoleIT {
		t.Errorf("GG_IT gives role %q, want it", role)
	}
	if role := values.RolesByGroup()["gg_hd"]; role != model.RoleFacility {
		t.Errorf("GG_HD gives role %q, want the role behind the label", role)
	}
}
