package directory

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/go-ldap/ldap/v3"

	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// Config describes the connection to Active Directory.
type Config struct {
	Host               string
	Port               int
	CAFile             string // empty: certificate store of the operating system
	BaseDN             string // searched for supervisors and existing names
	TargetOU           string // the only place where objects are changed
	BindUser, Password string
}

// LDAP is a real Active Directory, reached over LDAPS. It opens one connection
// per operation, because operations are rare.
type LDAP struct {
	config Config
	base   *ldap.DN
	target *ldap.DN
	dial   func() (connection, error)
}

// connection is the part of the LDAP library in use. It contains no way to
// delete an object.
type connection interface {
	Bind(username, password string) error
	Search(*ldap.SearchRequest) (*ldap.SearchResult, error)
	Add(*ldap.AddRequest) error
	Modify(*ldap.ModifyRequest) error
	Close() error
}

const (
	dialTimeout    = 10 * time.Second
	requestTimeout = 20 * time.Second

	maxFound         = 50 // results shown by the lookups
	maxLoginAttempts = 99
	maxCommonName    = 64
	maxText          = 64 // shortest limit of the text attributes in use
)

// Bits of userAccountControl.
const (
	disabled         = 0x2
	noPasswordNeeded = 0x20
	normalAccount    = 0x200
)

var accountAttributes = []string{"objectGUID", "sAMAccountName", "givenName", "sn", "displayName", "cn", "mail", "department",
	"userAccountControl", "pwdLastSet", "memberOf"}

// NewLDAP checks the configuration. It does not connect.
func NewLDAP(config Config) (*LDAP, error) {
	d := &LDAP{config: config}
	var err error
	if d.base, err = ldap.ParseDN(config.BaseDN); err != nil || len(d.base.RDNs) == 0 {
		return nil, fmt.Errorf(texts.BaseDNInvalid.String(), config.BaseDN)
	}
	if d.target, err = ldap.ParseDN(config.TargetOU); err != nil || len(d.target.RDNs) == 0 {
		return nil, fmt.Errorf(texts.TargetOUInvalid.String(), config.TargetOU)
	}
	// An OU below the base keeps the application away from the whole domain.
	if !strings.EqualFold(d.target.RDNs[0].Attributes[0].Type, "OU") || !d.base.AncestorOfFold(d.target) {
		return nil, errors.New(texts.TargetOUOutside.String())
	}
	d.dial = d.dialTLS
	return d, nil
}

func (d *LDAP) dialTLS() (connection, error) {
	settings := &tls.Config{ServerName: d.config.Host, MinVersion: tls.VersionTLS12}
	if d.config.CAFile != "" {
		pem, err := os.ReadFile(d.config.CAFile)
		if err != nil {
			return nil, fmt.Errorf(texts.CAFileUnreadable.String(), err)
		}
		settings.RootCAs = x509.NewCertPool()
		if !settings.RootCAs.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf(texts.CAFileInvalid.String(), d.config.CAFile)
		}
	}
	address := "ldaps://" + net.JoinHostPort(d.config.Host, strconv.Itoa(d.config.Port))
	conn, err := ldap.DialURL(address, ldap.DialWithTLSConfig(settings), ldap.DialWithDialer(&net.Dialer{Timeout: dialTimeout}))
	if err != nil {
		return nil, fmt.Errorf(texts.NoSecureConnection.String(), address, err)
	}
	conn.SetTimeout(requestTimeout)
	return conn, nil
}

// session runs fn on a connection that is signed in as the service account.
func (d *LDAP) session(ctx context.Context, fn func(connection) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := d.dial()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }() // nothing is lost: every operation was already answered
	if err := conn.Bind(d.config.BindUser, d.config.Password); err != nil {
		return fmt.Errorf(texts.ServiceLoginFailed.String(), err)
	}
	return fn(conn)
}

// failed adds the action to an error and explains missing rights.
func failed(action string, err error) error {
	if ldap.IsErrorWithCode(err, ldap.LDAPResultInsufficientAccessRights) {
		return fmt.Errorf(texts.ServiceRightMissing.String(), action, err)
	}
	return fmt.Errorf("%s: %w", action, err)
}

func search(conn connection, base string, scope, limit int, filter string, attributes ...string) ([]*ldap.Entry, error) {
	result, err := conn.Search(ldap.NewSearchRequest(base, scope, ldap.NeverDerefAliases, limit,
		int(requestTimeout.Seconds()), false, filter, attributes, nil))
	// With a limit, the first results are enough.
	if err != nil && (limit == 0 || result == nil || !ldap.IsErrorWithCode(err, ldap.LDAPResultSizeLimitExceeded)) {
		return nil, failed(texts.ActionSearch.String(), err)
	}
	return result.Entries, nil
}

// mayChange is the guard in front of every write access.
func (d *LDAP) mayChange(dn string) error {
	parsed, err := ldap.ParseDN(dn)
	if err != nil || !d.target.AncestorOfFold(parsed) {
		return fmt.Errorf(texts.OutsideTargetOU.String(), dn)
	}
	return nil
}

func (d *LDAP) modify(conn connection, request *ldap.ModifyRequest) error {
	if err := d.mayChange(request.DN); err != nil {
		return err
	}
	return conn.Modify(request)
}

// Simulated implements Directory.
func (*LDAP) Simulated() bool { return false }

// Check implements Directory. It also checks the right to create users,
// because that is the first thing the process needs.
func (d *LDAP) Check(ctx context.Context) error {
	return d.session(ctx, func(conn connection) error {
		const allowed = "allowedChildClassesEffective"
		found, err := search(conn, d.config.TargetOU, ldap.ScopeBaseObject, 0, "(objectClass=organizationalUnit)", allowed)
		if err != nil && !ldap.IsErrorWithCode(err, ldap.LDAPResultNoSuchObject) {
			return err
		}
		if len(found) != 1 {
			return errors.New(texts.TargetOUMissing.String())
		}
		for _, class := range found[0].GetAttributeValues(allowed) {
			if strings.EqualFold(class, "user") {
				return nil
			}
		}
		return errors.New(texts.TargetOURight.String())
	})
}

// CreateAccount implements Directory. The personnel number finds the account
// again when an earlier attempt stopped half-way.
func (d *LDAP) CreateAccount(ctx context.Context, person Person) (account Account, err error) {
	err = d.session(ctx, func(conn connection) error {
		entry, err := d.findEmployee(conn, person)
		if err != nil {
			return err
		}
		manager, err := d.findManager(conn, person.ManagerLogin)
		if err != nil {
			return err
		}
		if person.ManagerLogin == "" {
			account.Notes = append(account.Notes, texts.ManagerNotInDomain.String())
		} else if manager == "" {
			account.Notes = append(account.Notes, fmt.Sprintf(texts.ManagerNotFound.String(), person.ManagerLogin))
		}
		if entry == nil {
			if entry, err = d.addUser(conn, person, manager); err != nil {
				return err
			}
		} else {
			account.Notes = append(account.Notes, texts.AccountResumed.String())
			if err := d.updateUser(conn, entry.DN, person, manager); err != nil {
				return err
			}
		}
		account.Login = entry.GetAttributeValue("sAMAccountName")
		account.Mail = account.Login + "@" + person.Domain
		if account.GUID, err = guidText(entry.GetRawAttributeValue("objectGUID")); err != nil {
			return err
		}
		account.InitialPassword = NewPassword()
		return d.enable(conn, entry, account.InitialPassword)
	})
	if err != nil {
		return Account{}, err
	}
	slog.Info("AD account created and enabled", "login", account.Login, "personnelNumber", person.EmployeeNo)
	return account, nil
}

// findEmployee returns nil if the person has no account yet. It never hands
// out an account that somebody already uses, because the caller resets the password.
func (d *LDAP) findEmployee(conn connection, person Person) (*ldap.Entry, error) {
	if person.EmployeeNo == "" {
		return nil, errors.New(texts.PersonnelNumberNeeded.String())
	}
	found, err := search(conn, d.config.BaseDN, ldap.ScopeWholeSubtree, 0,
		"(&(objectCategory=person)(objectClass=user)(employeeID="+ldap.EscapeFilter(person.EmployeeNo)+"))", accountAttributes...)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	entry := found[0]
	login := entry.GetAttributeValue("sAMAccountName")
	if len(found) > 1 {
		return nil, fmt.Errorf(texts.PersonnelNumberTwice.String(), person.EmployeeNo)
	}
	if !strings.EqualFold(entry.GetAttributeValue("givenName"), shorten(person.FirstName, maxText)) ||
		!strings.EqualFold(entry.GetAttributeValue("sn"), shorten(person.LastName, maxText)) {
		return nil, fmt.Errorf(texts.PersonnelNumberOther.String(), person.EmployeeNo, login)
	}
	control, err := accountControl(entry)
	if err != nil {
		return nil, err
	}
	// "0" means: the password must be changed at the next login.
	if changed := entry.GetAttributeValue("pwdLastSet"); control&disabled == 0 && changed != "0" {
		return nil, fmt.Errorf(texts.AccountInUse.String(), login, person.EmployeeNo)
	}
	return entry, d.mayChange(entry.DN)
}

func (d *LDAP) findManager(conn connection, login string) (dn string, err error) {
	if login == "" {
		return "", nil
	}
	user, err := d.findLogin(conn, login)
	if err != nil || user == nil {
		return "", err
	}
	return user.DN, nil
}

func (d *LDAP) findLogin(conn connection, login string) (*ldap.Entry, error) {
	found, err := search(conn, d.config.BaseDN, ldap.ScopeWholeSubtree, 0,
		"(&(objectCategory=person)(objectClass=user)(sAMAccountName="+ldap.EscapeFilter(login)+"))", accountAttributes...)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return found[0], nil
}

// freeLogin finds a login name that no object in the domain uses yet.
func (d *LDAP) freeLogin(conn connection, person Person) (string, error) {
	for number := 1; number <= maxLoginAttempts; number++ {
		login := LoginName(person.LoginPattern, person.FirstName, person.LastName, number)
		name, address := ldap.EscapeFilter(login), ldap.EscapeFilter(login+"@"+person.Domain)
		found, err := search(conn, d.config.BaseDN, ldap.ScopeWholeSubtree, 1,
			"(|(sAMAccountName="+name+")(userPrincipalName="+address+")(mail="+address+"))", "sAMAccountName")
		if err != nil {
			return "", err
		}
		if len(found) == 0 {
			return login, nil
		}
	}
	return "", errors.New(texts.NoFreeLogin.String())
}

// attribute is one value of an account. AD refuses empty values.
type attribute struct{ name, value string }

func personAttributes(person Person, manager string) []attribute {
	return []attribute{
		{"givenName", person.FirstName}, {"sn", person.LastName}, {"displayName", person.FirstName + " " + person.LastName},
		{"title", person.Title}, {"department", person.Department}, {"physicalDeliveryOfficeName", person.Location},
		{"manager", manager},
	}
}

func (a attribute) values() []string {
	value := a.value
	if a.name != "manager" { // a DN must not be cut
		value = shorten(value, maxText)
	}
	if value == "" {
		return nil
	}
	return []string{value}
}

func (d *LDAP) addUser(conn connection, person Person, manager string) (*ldap.Entry, error) {
	login, err := d.freeLogin(conn, person)
	if err != nil {
		return nil, err
	}
	// The common name must be unique in the OU, unlike the names of people.
	name := shorten(person.FirstName+" "+person.LastName, maxCommonName)
	taken, err := search(conn, d.config.TargetOU, ldap.ScopeSingleLevel, 1, "(cn="+ldap.EscapeFilter(name)+")", "cn")
	if err != nil {
		return nil, err
	}
	if len(taken) > 0 {
		suffix := " (" + login + ")"
		name = shorten(name, maxCommonName-len(suffix)) + suffix
	}
	dn := "CN=" + ldap.EscapeDN(name) + "," + d.config.TargetOU
	if err := d.mayChange(dn); err != nil {
		return nil, err
	}
	request := ldap.NewAddRequest(dn, nil)
	request.Attribute("objectClass", []string{"top", "person", "organizationalPerson", "user"})
	request.Attribute("sAMAccountName", []string{login})
	request.Attribute("userPrincipalName", []string{login + "@" + person.Domain})
	request.Attribute("mail", []string{login + "@" + person.Domain})
	request.Attribute("employeeID", []string{person.EmployeeNo})
	request.Attribute("userAccountControl", []string{strconv.Itoa(normalAccount | disabled)})
	for _, attribute := range personAttributes(person, manager) {
		if values := attribute.values(); values != nil {
			request.Attribute(attribute.name, values)
		}
	}
	if err := conn.Add(request); err != nil {
		return nil, failed(texts.ActionCreate.String(), err)
	}
	created, err := search(conn, dn, ldap.ScopeBaseObject, 0, "(objectClass=user)", accountAttributes...)
	if err != nil {
		return nil, err
	}
	if len(created) != 1 {
		return nil, errors.New(texts.AccountUnreadable.String())
	}
	return created[0], nil
}

func (d *LDAP) updateUser(conn connection, dn string, person Person, manager string) error {
	request := ldap.NewModifyRequest(dn, nil)
	for _, attribute := range personAttributes(person, manager) {
		request.Replace(attribute.name, attribute.values())
	}
	if err := d.modify(conn, request); err != nil {
		return failed(texts.ActionUpdate.String(), err)
	}
	return nil
}

// enable sets the password first: AD does not enable an account without one.
func (d *LDAP) enable(conn connection, entry *ldap.Entry, password string) error {
	control, err := accountControl(entry)
	if err != nil {
		return err
	}
	request := ldap.NewModifyRequest(entry.DN, nil)
	request.Replace("unicodePwd", []string{encodePassword(password)})
	if err := d.modify(conn, request); err != nil {
		return failed(texts.ActionPassword.String(), err)
	}
	request = ldap.NewModifyRequest(entry.DN, nil)
	request.Replace("pwdLastSet", []string{"0"})
	request.Replace("userAccountControl", []string{strconv.Itoa(control &^ (disabled | noPasswordNeeded))})
	if err := d.modify(conn, request); err != nil {
		return failed(texts.ActionEnable.String(), err)
	}
	return nil
}

// AddToGroups implements Directory. It looks up all groups before it changes
// anything, so that a typing error in a role profile has no effect in AD.
func (d *LDAP) AddToGroups(ctx context.Context, guid string, groups []string) error {
	return d.session(ctx, func(conn connection) error {
		user, err := d.findAccount(conn, guid)
		if err != nil {
			return err
		}
		if err := d.mayChange(user.DN); err != nil {
			return err
		}
		var missing []string
		for _, group := range groups {
			name := ldap.EscapeFilter(group)
			found, err := search(conn, d.config.TargetOU, ldap.ScopeWholeSubtree, 0,
				"(&(objectCategory=group)(|(cn="+name+")(sAMAccountName="+name+")))", "cn")
			if err != nil {
				return err
			}
			if len(found) != 1 {
				return fmt.Errorf(texts.GroupUnknown.String(), group)
			}
			if !containsDN(user.GetAttributeValues("memberOf"), found[0].DN) {
				missing = append(missing, found[0].DN)
			}
		}
		for _, group := range missing {
			request := ldap.NewModifyRequest(group, nil)
			request.Add("member", []string{user.DN})
			err := d.modify(conn, request)
			if err != nil && !ldap.IsErrorAnyOf(err, ldap.LDAPResultEntryAlreadyExists, ldap.LDAPResultAttributeOrValueExists) {
				return failed(texts.ActionAddToGroup.String()+commonName(group)+texts.QuoteEnd.String(), err)
			}
			slog.Info("AD group added", "login", user.GetAttributeValue("sAMAccountName"), "group", commonName(group))
		}
		return nil
	})
}

// State implements Directory.
func (d *LDAP) State(ctx context.Context, guid string) (state State, err error) {
	err = d.session(ctx, func(conn connection) error {
		user, err := d.findAccount(conn, guid)
		if err != nil {
			return err
		}
		control, err := accountControl(user)
		state = State{Login: user.GetAttributeValue("sAMAccountName"), Enabled: control&disabled == 0}
		for _, group := range user.GetAttributeValues("memberOf") {
			state.Groups = append(state.Groups, commonName(group))
		}
		return err
	})
	return state, err
}

// Revoke implements Directory. A group outside the target OU does not stop the
// rest: the account loses everything the application may remove, then the
// error names what is left.
func (d *LDAP) Revoke(ctx context.Context, guid string) error {
	return d.session(ctx, func(conn connection) error {
		user, err := d.findAccount(conn, guid)
		if err != nil {
			return err
		}
		control, err := accountControl(user)
		if err != nil {
			return err
		}
		request := ldap.NewModifyRequest(user.DN, nil)
		request.Replace("userAccountControl", []string{strconv.Itoa(control | disabled)})
		if err := d.modify(conn, request); err != nil {
			return failed(texts.ActionDisable.String(), err)
		}
		login := user.GetAttributeValue("sAMAccountName")
		slog.Info("AD account disabled", "login", login)
		var outside []string
		for _, group := range user.GetAttributeValues("memberOf") {
			if d.mayChange(group) != nil {
				outside = append(outside, commonName(group))
				continue
			}
			request := ldap.NewModifyRequest(group, nil)
			request.Delete("member", []string{user.DN})
			if err := d.modify(conn, request); err != nil && !ldap.IsErrorWithCode(err, ldap.LDAPResultNoSuchAttribute) {
				return failed(texts.ActionRemoveFromGroup.String()+commonName(group)+texts.QuoteEnd.String(), err)
			}
			slog.Info("AD group removed", "login", login, "group", commonName(group))
		}
		if len(outside) > 0 {
			return fmt.Errorf(texts.GroupsLeft.String(), strings.Join(outside, ", "))
		}
		return nil
	})
}

// FindUsers implements Directory.
func (d *LDAP) FindUsers(ctx context.Context, text string) ([]Entry, error) {
	return d.find(ctx, d.config.BaseDN, "(objectCategory=person)(objectClass=user)", "displayName", text)
}

// FindGroups implements Directory. Only groups in the target OU can be granted.
func (d *LDAP) FindGroups(ctx context.Context, text string) ([]Entry, error) {
	return d.find(ctx, d.config.TargetOU, "(objectCategory=group)", "cn", text)
}

func (d *LDAP) find(ctx context.Context, base, kind, nameAttribute, text string) (entries []Entry, err error) {
	if text == "" {
		return nil, nil
	}
	part := "=*" + ldap.EscapeFilter(text) + "*)"
	err = d.session(ctx, func(conn connection) error {
		found, err := search(conn, base, ldap.ScopeWholeSubtree, maxFound,
			"(&"+kind+"(|("+nameAttribute+part+"(sAMAccountName"+part+"))", "displayName", "cn", "sAMAccountName")
		for _, entry := range found {
			name := cmp.Or(entry.GetAttributeValue("displayName"), entry.GetAttributeValue("cn"))
			entries = append(entries, Entry{name, entry.GetAttributeValue("sAMAccountName")})
		}
		return err
	})
	return entries, err
}

// Login implements Directory. The groups come from a search and not from
// memberOf, because only sAMAccountName is unique in the whole domain.
func (d *LDAP) Login(ctx context.Context, login, password string) (identity Identity, err error) {
	if login == "" || password == "" { // AD treats this as an anonymous login
		return Identity{}, ErrWrongPassword
	}
	err = d.session(ctx, func(conn connection) error {
		user, err := d.findLogin(conn, login)
		if err != nil {
			return err
		}
		if user == nil {
			return ErrWrongPassword
		}
		if identity, err = d.identify(conn, user); err != nil {
			return err
		}
		if err := conn.Bind(user.DN, password); ldap.IsErrorWithCode(err, ldap.LDAPResultInvalidCredentials) {
			return ErrWrongPassword
		} else if err != nil {
			return failed(texts.ActionLogin.String(), err)
		}
		return nil
	})
	if err != nil {
		return Identity{}, err
	}
	return identity, nil
}

// Identity implements Directory.
func (d *LDAP) Identity(ctx context.Context, guid string) (identity Identity, err error) {
	err = d.session(ctx, func(conn connection) error {
		user, err := d.findAccount(conn, guid)
		if err == nil {
			identity, err = d.identify(conn, user)
		}
		return err
	})
	return identity, err
}

func (d *LDAP) identify(conn connection, user *ldap.Entry) (identity Identity, err error) {
	groups, err := search(conn, d.config.BaseDN, ldap.ScopeWholeSubtree, 0,
		"(&(objectCategory=group)(member="+ldap.EscapeFilter(user.DN)+"))", "sAMAccountName")
	if err != nil {
		return identity, err
	}
	control, err := accountControl(user)
	if err != nil {
		return identity, err
	}
	identity = Identity{Login: user.GetAttributeValue("sAMAccountName"), Email: user.GetAttributeValue("mail"),
		Name:       cmp.Or(user.GetAttributeValue("displayName"), user.GetAttributeValue("cn"), user.GetAttributeValue("sAMAccountName")),
		Department: user.GetAttributeValue("department"), Enabled: control&disabled == 0}
	for _, group := range groups {
		identity.Groups = append(identity.Groups, group.GetAttributeValue("sAMAccountName"))
	}
	identity.GUID, err = guidText(user.GetRawAttributeValue("objectGUID"))
	return identity, err
}

func (d *LDAP) findAccount(conn connection, guid string) (*ldap.Entry, error) {
	if strings.HasPrefix(guid, simulatedPrefix) {
		return nil, errors.New(texts.AccountOnlySimulated.String())
	}
	raw, err := guidBytes(guid)
	if err != nil {
		return nil, err
	}
	found, err := search(conn, d.config.BaseDN, ldap.ScopeWholeSubtree, 0,
		"(&(objectClass=user)(objectGUID="+escapeBytes(raw)+"))", accountAttributes...)
	if err != nil {
		return nil, err
	}
	if len(found) != 1 {
		return nil, ErrNotFound
	}
	return found[0], nil
}

func accountControl(entry *ldap.Entry) (int, error) {
	control, err := strconv.Atoi(entry.GetAttributeValue("userAccountControl"))
	if err != nil {
		return 0, errors.New(texts.AccountStateUnreadable.String())
	}
	return control, nil
}

func containsDN(list []string, dn string) bool {
	wanted, err := ldap.ParseDN(dn)
	if err != nil {
		return false
	}
	for _, entry := range list {
		if parsed, err := ldap.ParseDN(entry); err == nil && parsed.EqualFold(wanted) {
			return true
		}
	}
	return false
}

// commonName returns the first part of a DN without "CN=".
func commonName(dn string) string {
	parsed, err := ldap.ParseDN(dn)
	if err != nil || len(parsed.RDNs) == 0 {
		return dn
	}
	return parsed.RDNs[0].Attributes[0].Value
}

func shorten(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return strings.TrimSpace(string(runes[:limit]))
	}
	return text
}

// encodePassword returns the only form that AD accepts in unicodePwd: in
// quotes and as UTF-16LE.
func encodePassword(password string) string {
	var encoded []byte
	for _, unit := range utf16.Encode([]rune(`"` + password + `"`)) {
		encoded = binary.LittleEndian.AppendUint16(encoded, unit)
	}
	return string(encoded)
}

func escapeBytes(raw []byte) string {
	var escaped strings.Builder
	for _, b := range raw {
		fmt.Fprintf(&escaped, `\%02x`, b)
	}
	return escaped.String()
}

// swapGUID converts between the byte order of AD and the written form. The
// first three groups are little-endian.
func swapGUID(raw []byte) []byte {
	return []byte{raw[3], raw[2], raw[1], raw[0], raw[5], raw[4], raw[7], raw[6],
		raw[8], raw[9], raw[10], raw[11], raw[12], raw[13], raw[14], raw[15]}
}

// guidText writes an objectGUID the way PowerShell shows it.
func guidText(raw []byte) (string, error) {
	if len(raw) != 16 {
		return "", errors.New(texts.GUIDUnreadable.String())
	}
	b := swapGUID(raw)
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func guidBytes(text string) ([]byte, error) {
	raw, err := hex.DecodeString(strings.ReplaceAll(text, "-", ""))
	if err != nil || len(raw) != 16 {
		return nil, fmt.Errorf(texts.GUIDInvalid.String(), text)
	}
	return swapGUID(raw), nil
}
