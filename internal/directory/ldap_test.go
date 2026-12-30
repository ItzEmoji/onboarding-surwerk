package directory

import (
	"context"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	ber "github.com/go-asn1-ber/asn1-ber"
	"github.com/go-ldap/ldap/v3"
)

const (
	testBase = "DC=surrwerk,DC=local"
	testOU   = "OU=Surrwerk,DC=surrwerk,DC=local"
)

// fakeAD behaves like Active Directory where the code depends on it: unique
// names, no account without password, values that exist already.
type fakeAD struct {
	t         *testing.T
	entries   map[string]map[string][]string // DN to attributes
	passwords map[string]string              // as written to unicodePwd
	fail      map[string]error               // operation and attribute to error, used once
	user      string
}

func code(result uint16) error { return ldap.NewError(result, errors.New("fake")) }

func (f *fakeAD) once(operation string) error {
	err := f.fail[operation]
	delete(f.fail, operation)
	return err
}

func (f *fakeAD) Close() error { return nil }

func (f *fakeAD) Bind(user, password string) error {
	if password == "" {
		f.t.Error("bind with an empty password")
	}
	if stored, ok := f.passwords[user]; !ok || stored != encodePassword(password) {
		return code(ldap.LDAPResultInvalidCredentials)
	}
	f.user = user
	return nil
}

func (f *fakeAD) Add(request *ldap.AddRequest) error {
	if err := f.once("add"); err != nil {
		return err
	}
	attributes := map[string][]string{"objectGUID": {rand.Text()[:16]}, "pwdLastSet": {"0"}, "objectCategory": {"person"}}
	for _, attribute := range request.Attributes {
		if slices.Contains(attribute.Vals, "") {
			return code(ldap.LDAPResultInvalidAttributeSyntax)
		}
		attributes[attribute.Type] = attribute.Vals
	}
	for dn, other := range f.entries {
		if strings.EqualFold(dn, request.DN) || slices.Equal(other["sAMAccountName"], attributes["sAMAccountName"]) {
			return code(ldap.LDAPResultEntryAlreadyExists)
		}
	}
	f.entries[request.DN] = attributes
	return nil
}

func (f *fakeAD) Modify(request *ldap.ModifyRequest) error {
	entry, ok := f.entries[request.DN]
	if !ok {
		return code(ldap.LDAPResultNoSuchObject)
	}
	for _, change := range request.Changes {
		name, values := change.Modification.Type, change.Modification.Vals
		if err := f.once(name); err != nil {
			return err
		}
		switch change.Operation {
		case ldap.AddAttribute:
			if slices.Contains(entry[name], values[0]) {
				return code(ldap.LDAPResultEntryAlreadyExists)
			}
			entry[name] = append(entry[name], values...)
		case ldap.DeleteAttribute:
			if !slices.Contains(entry[name], values[0]) {
				return code(ldap.LDAPResultNoSuchAttribute)
			}
			entry[name] = slices.DeleteFunc(slices.Clone(entry[name]), func(v string) bool { return v == values[0] })
		default:
			switch name {
			case "unicodePwd":
				f.passwords[request.DN] = values[0]
				entry["pwdLastSet"] = []string{"133"}
			case "userAccountControl":
				if control, _ := strconv.Atoi(values[0]); control&disabled == 0 && f.passwords[request.DN] == "" {
					return code(ldap.LDAPResultUnwillingToPerform)
				}
				entry[name] = values
			default:
				entry[name] = values
			}
		}
	}
	return nil
}

func (f *fakeAD) Search(request *ldap.SearchRequest) (*ldap.SearchResult, error) {
	filter, err := ldap.CompileFilter(request.Filter)
	if err != nil {
		f.t.Errorf("invalid filter %s: %v", request.Filter, err)
		return nil, err
	}
	base, _ := ldap.ParseDN(request.BaseDN)
	result := &ldap.SearchResult{}
	for dn, stored := range f.entries {
		parsed, err := ldap.ParseDN(dn)
		if err != nil {
			f.t.Fatalf("invalid DN %s: %v", dn, err)
		}
		inside := base.EqualFold(parsed)
		if request.Scope != ldap.ScopeBaseObject {
			inside = base.AncestorOfFold(parsed) && (request.Scope != ldap.ScopeSingleLevel || len(parsed.RDNs) == len(base.RDNs)+1)
		}
		if !inside {
			continue
		}
		entry := map[string][]string{"cn": {commonName(dn)}}
		for name, values := range stored {
			entry[name] = values
		}
		for group, other := range f.entries {
			if slices.Contains(other["member"], dn) {
				entry["memberOf"] = append(entry["memberOf"], group)
			}
		}
		if matches(filter, entry) {
			result.Entries = append(result.Entries, ldap.NewEntry(dn, entry))
		}
	}
	if request.SizeLimit > 0 && len(result.Entries) > request.SizeLimit {
		result.Entries = result.Entries[:request.SizeLimit]
		return result, code(ldap.LDAPResultSizeLimitExceeded)
	}
	return result, nil
}

func matches(filter *ber.Packet, entry map[string][]string) bool {
	switch filter.Tag {
	case ldap.FilterAnd:
		return !slices.ContainsFunc(filter.Children, func(part *ber.Packet) bool { return !matches(part, entry) })
	case ldap.FilterOr:
		return slices.ContainsFunc(filter.Children, func(part *ber.Packet) bool { return matches(part, entry) })
	}
	text := func(packet *ber.Packet) string { return strings.ToLower(packet.Data.String()) }
	return slices.ContainsFunc(entry[filter.Children[0].Data.String()], func(value string) bool {
		value = strings.ToLower(value)
		if filter.Tag == ldap.FilterSubstrings {
			return strings.Contains(value, text(filter.Children[1].Children[0]))
		}
		return value == text(filter.Children[1])
	})
}

func group(name string) map[string][]string {
	return map[string][]string{"objectCategory": {"group"}, "sAMAccountName": {name}}
}

func startAD(t *testing.T) (*fakeAD, *LDAP) {
	t.Helper()
	fake := &fakeAD{t: t, fail: map[string]error{}, passwords: map[string]string{"svc@surrwerk.local": encodePassword("dienst")},
		entries: map[string]map[string][]string{
			testOU:                                  {"objectClass": {"organizationalUnit"}, "allowedChildClassesEffective": {"group", "user"}},
			"CN=GG_Office," + testOU:                group("GG_Office"),
			"CN=GG_Software," + testOU:              group("GG_Software"),
			"CN=Domain Admins,CN=Users," + testBase: group("Domain Admins"),
			"CN=Petra Boss,CN=Users," + testBase: {"objectCategory": {"person"}, "objectClass": {"user"}, "sAMAccountName": {"petra.boss"},
				"displayName": {"Petra Boss"}, "objectGUID": {"0123456789abcdef"}, "userAccountControl": {"512"}},
		}}
	d, err := NewLDAP(Config{Host: "dc01.surrwerk.local", Port: 636, BaseDN: testBase, TargetOU: testOU, BindUser: "svc@surrwerk.local", Password: "dienst"})
	if err != nil {
		t.Fatal(err)
	}
	d.dial = func() (connection, error) { return fake, nil }
	return fake, d
}

func lea(number string) Person {
	return Person{FirstName: "Lea", LastName: "Müller", EmployeeNo: number, Title: "Fitter", Department: "Workshop",
		ManagerLogin: "petra.boss", LoginPattern: "{firstname}.{lastname}", Domain: "surrwerk.local"}
}

// create runs CreateAccount and returns the stored entry.
func create(t *testing.T, fake *fakeAD, d *LDAP, person Person) (Account, string, map[string][]string) {
	t.Helper()
	account, err := d.CreateAccount(context.Background(), person)
	if err != nil {
		t.Fatal(err)
	}
	for dn, entry := range fake.entries {
		if slices.Equal(entry["sAMAccountName"], []string{account.Login}) {
			return account, dn, entry
		}
	}
	t.Fatalf("no entry for %s", account.Login)
	return account, "", nil
}

func TestLDAP_CreateAccount(t *testing.T) {
	fake, d := startAD(t)
	account, dn, entry := create(t, fake, d, lea("10001"))
	if dn != "CN=Lea Müller,"+testOU {
		t.Errorf("DN = %s", dn)
	}
	for name, want := range map[string]string{"sAMAccountName": "lea.mueller", "userPrincipalName": "lea.mueller@surrwerk.local",
		"mail": "lea.mueller@surrwerk.local", "displayName": "Lea Müller", "employeeID": "10001", "department": "Workshop",
		"title": "Fitter", "manager": "CN=Petra Boss,CN=Users," + testBase, "userAccountControl": "512", "pwdLastSet": "0"} {
		if got := strings.Join(entry[name], "|"); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if fake.passwords[dn] != encodePassword(account.InitialPassword) || account.InitialPassword == "" {
		t.Error("the returned password is not the one in the directory")
	}
	if len(account.Notes) != 0 {
		t.Errorf("unexpected notes %v", account.Notes)
	}
	if raw, err := guidBytes(account.GUID); err != nil || string(raw) != entry["objectGUID"][0] {
		t.Errorf("GUID %s does not match the entry (error %v)", account.GUID, err)
	}
}

func TestLDAP_CreateAccount_SameName(t *testing.T) {
	fake, d := startAD(t)
	create(t, fake, d, lea("10001"))
	account, dn, _ := create(t, fake, d, lea("10002"))
	if account.Login != "lea.mueller2" || dn != "CN=Lea Müller (lea.mueller2),"+testOU {
		t.Errorf("got %s at %s", account.Login, dn)
	}
}

// A comma or a bracket in a name must stay part of the name.
func TestLDAP_CreateAccount_SpecialCharacters(t *testing.T) {
	fake, d := startAD(t)
	person := lea("10001")
	person.LastName = "Meier, OU=Fremd (*)"
	_, dn, _ := create(t, fake, d, person)
	if parsed, err := ldap.ParseDN(dn); err != nil || len(parsed.RDNs) != 4 {
		t.Errorf("DN %s has the wrong structure (error %v)", dn, err)
	}
}

func TestLDAP_CreateAccount_UnknownManager(t *testing.T) {
	fake, d := startAD(t)
	person := lea("10001")
	person.ManagerLogin = "niemand"
	account, _, entry := create(t, fake, d, person)
	if entry["manager"] != nil || len(account.Notes) != 1 {
		t.Errorf("manager %v, notes %v; want no manager and one note", entry["manager"], account.Notes)
	}
}

func TestLDAP_CreateAccount_RetryCompletesTheSameAccount(t *testing.T) {
	for _, step := range []string{"add", "unicodePwd", "pwdLastSet", "userAccountControl"} {
		t.Run(step, func(t *testing.T) {
			fake, d := startAD(t)
			before := len(fake.entries)
			fake.fail[step] = code(ldap.ErrorNetwork)
			if _, err := d.CreateAccount(context.Background(), lea("10001")); err == nil {
				t.Fatal("the failure was not reported")
			}
			account, dn, entry := create(t, fake, d, lea("10001"))
			if len(fake.entries) != before+1 || account.Login != "lea.mueller" {
				t.Errorf("%d new entries, login %s; want one account", len(fake.entries)-before, account.Login)
			}
			if entry["userAccountControl"][0] != "512" || fake.passwords[dn] != encodePassword(account.InitialPassword) {
				t.Error("the account is not ready to use")
			}
		})
	}
}

func TestLDAP_CreateAccount_LeavesForeignAccountsAlone(t *testing.T) {
	cases := map[string]struct {
		change func(fake *fakeAD, entry map[string][]string)
		person func(*Person)
		want   string
	}{
		"in use":         {func(_ *fakeAD, entry map[string][]string) { entry["pwdLastSet"] = []string{"133"} }, nil, "already in use"},
		"another person": {nil, func(p *Person) { p.FirstName = "Jan" }, "different name"},
		"twice": {func(fake *fakeAD, entry map[string][]string) {
			fake.entries["CN=Copy,"+testOU] = entry
		}, nil, "Several accounts"},
		"no number": {nil, func(p *Person) { p.EmployeeNo = "" }, "personnel number"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			fake, d := startAD(t)
			person := lea("10001")
			_, dn, entry := create(t, fake, d, person)
			password := fake.passwords[dn]
			if test.change != nil {
				test.change(fake, entry)
			}
			if test.person != nil {
				test.person(&person)
			}
			if _, err := d.CreateAccount(context.Background(), person); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got error %v, want %q", err, test.want)
			}
			if fake.passwords[dn] != password {
				t.Error("the password of the existing account was changed")
			}
		})
	}
}

func TestLDAP_GroupsAndRevoke(t *testing.T) {
	ctx := context.Background()
	fake, d := startAD(t)
	account, dn, entry := create(t, fake, d, lea("10001"))
	if err := d.AddToGroups(ctx, account.GUID, []string{"GG_Office", "GG_Tippfehler"}); err == nil || !strings.Contains(err.Error(), "GG_Tippfehler") {
		t.Errorf("unknown group: got error %v", err)
	}
	if state, _ := d.State(ctx, account.GUID); len(state.Groups) != 0 {
		t.Errorf("an unknown group left the account half-way with %v", state.Groups)
	}
	if err := d.AddToGroups(ctx, account.GUID, []string{"Domain Admins"}); err == nil {
		t.Error("a group outside the OU was granted")
	}
	for range 2 {
		if err := d.AddToGroups(ctx, account.GUID, []string{"GG_Office", "GG_Software"}); err != nil {
			t.Fatal(err)
		}
	}
	state, err := d.State(ctx, account.GUID)
	slices.Sort(state.Groups)
	if err != nil || !state.Enabled || !slices.Equal(state.Groups, []string{"GG_Office", "GG_Software"}) {
		t.Fatalf("state = %+v (error %v)", state, err)
	}

	// Somebody added the account by hand to a group that the application must not touch.
	admins := fake.entries["CN=Domain Admins,CN=Users,"+testBase]
	admins["member"] = []string{dn}
	if err := d.Revoke(ctx, account.GUID); err == nil || !strings.Contains(err.Error(), "Domain Admins") {
		t.Errorf("got error %v, want the remaining group", err)
	}
	if len(admins["member"]) != 1 {
		t.Error("a group outside the OU was changed")
	}
	state, _ = d.State(ctx, account.GUID)
	if state.Enabled || !slices.Equal(state.Groups, []string{"Domain Admins"}) {
		t.Errorf("state = %+v, want disabled with the foreign group", state)
	}
	admins["member"] = nil
	for range 2 {
		if err := d.Revoke(ctx, account.GUID); err != nil {
			t.Fatal(err)
		}
	}
	if state, err = d.State(ctx, account.GUID); err != nil || state.Enabled || len(state.Groups) != 0 {
		t.Errorf("state = %+v (error %v), want disabled without groups", state, err)
	}
	if entry["userAccountControl"][0] != "514" {
		t.Errorf("userAccountControl = %v", entry["userAccountControl"])
	}
}

func TestLDAP_RefusesAccountsOutsideTheOU(t *testing.T) {
	ctx := context.Background()
	fake, d := startAD(t)
	petra := fake.entries["CN=Petra Boss,CN=Users,"+testBase]
	guid, err := guidText([]byte(petra["objectGUID"][0]))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Revoke(ctx, guid); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Errorf("Revoke: got error %v", err)
	}
	if err := d.AddToGroups(ctx, guid, []string{"GG_Office"}); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Errorf("AddToGroups: got error %v", err)
	}
	if petra["userAccountControl"][0] != "512" || fake.entries["CN=GG_Office,"+testOU]["member"] != nil {
		t.Error("the account was changed")
	}
	if _, err := d.State(ctx, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown account: got error %v", err)
	}
	if _, err := d.State(ctx, "sim-abc"); err == nil || !strings.Contains(err.Error(), "simulation mode") {
		t.Errorf("simulated account: got error %v", err)
	}
}

func TestLDAP_Find(t *testing.T) {
	ctx := context.Background()
	_, d := startAD(t)
	if found, err := d.FindUsers(ctx, "boss"); err != nil || !slices.Equal(found, []Entry{{"Petra Boss", "petra.boss"}}) {
		t.Errorf("users = %v (error %v)", found, err)
	}
	if found, err := d.FindGroups(ctx, "gg_"); err != nil || len(found) != 2 {
		t.Errorf("groups = %v (error %v), want two", found, err)
	}
	for _, text := range []string{"Domain", "*", ")(cn=*", ""} {
		if found, err := d.FindGroups(ctx, text); err != nil || len(found) != 0 {
			t.Errorf("search for %q = %v (error %v), want nothing", text, found, err)
		}
	}
}

func TestLDAP_Login(t *testing.T) {
	ctx := context.Background()
	fake, d := startAD(t)
	account, _, _ := create(t, fake, d, lea("10001"))
	if err := d.AddToGroups(ctx, account.GUID, []string{"GG_Office"}); err != nil {
		t.Fatal(err)
	}
	identity, err := d.Login(ctx, strings.ToUpper(account.Login), account.InitialPassword)
	if err != nil {
		t.Fatal(err)
	}
	want := Identity{GUID: account.GUID, Login: account.Login, Name: "Lea Müller", Email: account.Mail, Department: "Workshop", Groups: []string{"GG_Office"}, Enabled: true}
	if !reflect.DeepEqual(identity, want) {
		t.Errorf("identity = %+v, want %+v", identity, want)
	}
	for _, attempt := range [][2]string{{account.Login, "falsch"}, {account.Login, ""}, {"niemand", "x"}, {"*", account.InitialPassword}} {
		if _, err := d.Login(ctx, attempt[0], attempt[1]); !errors.Is(err, ErrWrongPassword) {
			t.Errorf("login %q: got error %v, want ErrWrongPassword", attempt[0], err)
		}
	}
	if again, err := d.Identity(ctx, account.GUID); err != nil || !reflect.DeepEqual(again, want) {
		t.Errorf("Identity = %+v (error %v), want the same as at login", again, err)
	}
	if err := d.Revoke(ctx, account.GUID); err != nil {
		t.Fatal(err)
	}
	if locked, err := d.Identity(ctx, account.GUID); err != nil || locked.Enabled || len(locked.Groups) > 0 {
		t.Errorf("after the lock Identity = %+v (error %v)", locked, err)
	}
	// A wrong service password is a configuration problem, not a typing error of the user.
	d.config.Password = "alt"
	if _, err := d.Login(ctx, account.Login, account.InitialPassword); err == nil || errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong service password: got error %v", err)
	}
}

func TestLDAP_Check(t *testing.T) {
	ctx := context.Background()
	fake, d := startAD(t)
	if err := d.Check(ctx); err != nil {
		t.Error(err)
	}
	fake.entries[testOU]["allowedChildClassesEffective"] = nil
	if err := d.Check(ctx); err == nil || !strings.Contains(err.Error(), "delegate") {
		t.Errorf("missing right: got error %v", err)
	}
	delete(fake.entries, testOU)
	if err := d.Check(ctx); err == nil || !strings.Contains(err.Error(), "target OU does not exist") {
		t.Errorf("missing OU: got error %v", err)
	}
}

func TestNewLDAP_RejectsDangerousTargets(t *testing.T) {
	for _, target := range []string{"", "Surrwerk", testBase, "CN=Users," + testBase, "OU=Surrwerk,DC=andere,DC=local"} {
		if _, err := NewLDAP(Config{BaseDN: testBase, TargetOU: target}); err == nil {
			t.Errorf("target OU %q was accepted", target)
		}
	}
}

func TestDialTLS_VerifiesTheCertificate(t *testing.T) {
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	server.StartTLS()
	defer server.Close()
	host, portText, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(portText)
	d := &LDAP{config: Config{Host: host, Port: port}}
	if _, err := d.dialTLS(); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Errorf("unknown certificate: got error %v", err)
	}
	d.config.CAFile = filepath.Join(t.TempDir(), "ca.pem")
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(d.config.CAFile, certificate, 0o600); err != nil {
		t.Fatal(err)
	}
	conn, err := d.dialTLS()
	if err != nil {
		t.Fatalf("trusted certificate: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Error(err)
	}
	d.config.Host = "localhost" // reachable, but not named in the certificate
	if _, err := d.dialTLS(); err == nil {
		t.Error("a certificate for another name was accepted")
	}
}

func TestEncodePassword(t *testing.T) {
	if got := encodePassword("aé"); got != "\"\x00a\x00\xe9\x00\"\x00" {
		t.Errorf("got %q", got)
	}
}

func TestGUID_WrittenLikePowerShell(t *testing.T) {
	raw := []byte{0x33, 0x22, 0x11, 0x00, 0x55, 0x44, 0x77, 0x66, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}
	if got, err := guidText(raw); err != nil || got != "00112233-4455-6677-8899-aabbccddeeff" {
		t.Errorf("got %s (error %v)", got, err)
	}
}
