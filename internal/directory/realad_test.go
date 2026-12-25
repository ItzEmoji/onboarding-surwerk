package directory

import (
	"context"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

// TestRealAD runs against a lab domain. It changes that domain and is therefore
// off unless SURRWERK_TEST_AD is "yes". It leaves one disabled test account
// behind, because the program never deletes AD objects.
func TestRealAD(t *testing.T) {
	if os.Getenv("SURRWERK_TEST_AD") != "yes" {
		t.Skip("set SURRWERK_TEST_AD=yes and SURRWERK_TEST_AD_HOST, _CA, _BASE, _OU, _USER, _PASSWORD and _GROUP to test a lab domain")
	}
	value := func(name string) string { return os.Getenv("SURRWERK_TEST_AD_" + name) }
	d, err := NewLDAP(Config{Host: value("HOST"), Port: 636, CAFile: value("CA"), BaseDN: value("BASE"),
		TargetOU: value("OU"), BindUser: value("USER"), Password: value("PASSWORD")})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := d.Check(ctx); err != nil {
		t.Fatal(err)
	}
	person := lea("T" + strconv.FormatInt(time.Now().Unix(), 10))
	account, err := d.CreateAccount(ctx, person)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := d.Revoke(ctx, account.GUID); err != nil {
			t.Error(err)
		}
	}()
	if again, err := d.CreateAccount(ctx, person); err != nil || again.GUID != account.GUID {
		t.Errorf("repeating the step returned %s (error %v), want %s", again.GUID, err, account.GUID)
	}
	groups := []string{value("GROUP")}
	for range 2 {
		if err := d.AddToGroups(ctx, account.GUID, groups); err != nil {
			t.Fatal(err)
		}
	}
	if state, err := d.State(ctx, account.GUID); err != nil || !state.Enabled || !slices.Equal(state.Groups, groups) {
		t.Errorf("state = %+v (error %v), want enabled with %v", state, err, groups)
	}
	if err := d.Revoke(ctx, account.GUID); err != nil {
		t.Fatal(err)
	}
	if state, err := d.State(ctx, account.GUID); err != nil || state.Enabled || len(state.Groups) != 0 {
		t.Errorf("state = %+v (error %v), want disabled without groups", state, err)
	}
}
