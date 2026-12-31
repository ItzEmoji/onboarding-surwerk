// Package settings defines everything the administrator can change at run time.
// The values are stored in the database; a missing value means the default.
package settings

import (
	"net/mail"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// Kind decides how a value is checked and which form field shows it.
type Kind string

// The kinds of settings.
const (
	Text   Kind = "text"
	Long   Kind = "textarea"
	Number Kind = "number"
	Bool   Kind = "checkbox"
	Time   Kind = "time"
	Secret Kind = "password"
	Choice Kind = "select"
)

// Group is a section of the administration.
type Group string

// The groups that consist of settings.
const (
	LDAP      Group = "ldap"
	Rules     Group = "process"
	Mail      Group = "mail"
	API       Group = "api"
	Access    Group = "access"
	Pictures  Group = "pictures"
	SSO       Group = "sso"
	SCIM      Group = "scim"
	Interface Group = "language"
)

// The keys of the settings.
const (
	LDAPSimulation = "ldap.simulation"
	LDAPHost       = "ldap.host"
	LDAPPort       = "ldap.port"
	LDAPCAFile     = "ldap.ca_file"
	LDAPBaseDN     = "ldap.base_dn"
	LDAPTargetOU   = "ldap.target_ou"
	LDAPBindUser   = "ldap.bind_user"
	LDAPPassword   = "ldap.bind_password"
	LoginPattern   = "ldap.login_pattern"
	MailDomain     = "ldap.mail_domain"

	ReminderDays = "process.reminder_days"
	BadgeFrom    = "process.badge_from"
	BadgeTo      = "process.badge_to"
	FacilityTime = "process.offboarding_facility"
	ITTime       = "process.offboarding_it"

	SMTPEnabled  = "smtp.enabled"
	SMTPHost     = "smtp.host"
	SMTPPort     = "smtp.port"
	SMTPUser     = "smtp.user"
	SMTPPassword = "smtp.password"
	SMTPSender   = "smtp.sender"
	ReminderText = "mail.reminder"
	StatusText   = "mail.status"

	APIEnabled    = "api.enabled"
	APIAllowed    = "api.allowed"
	APIRestricted = "api.restricted"
	APILimit      = "api.limit"

	ADLogin    = "auth.ad_login"
	GroupRoles = "auth.group_roles"

	SSOEnabled  = "sso.enabled"
	SSOName     = "sso.name"
	SSOIssuer   = "sso.issuer"
	SSOClientID = "sso.client_id"
	SSOSecret   = "sso.client_secret"
	SSOScopes   = "sso.scopes"
	SSORoles    = "sso.roles"
	SSOLogout   = "sso.provider_logout"

	SCIMEnabled = "scim.enabled"

	Language = "interface.language"

	LoginAttempts = "auth.max_attempts"
	LoginPause    = "auth.pause_minutes"
	SessionIdle   = "auth.idle_minutes"
	SessionHours  = "auth.session_hours"

	Gravatar    = "pictures.gravatar"
	GravatarURL = "pictures.gravatar_url"
)

// Definition describes one setting.
type Definition struct {
	Key     string
	Group   Group
	Kind    Kind
	Label   texts.Phrase
	Help    texts.Phrase
	Default string
}

// Definitions lists all settings in display order.
func Definitions() []Definition {
	return append([]Definition{
		{LDAPSimulation, LDAP, Bool, texts.SimulationMode, texts.SimulationModeHelp, "true"},
		{LDAPHost, LDAP, Text, texts.Server, texts.LDAPServerHelp, ""},
		{LDAPPort, LDAP, Number, texts.Port, texts.LDAPPortHelp, "636"},
		{LDAPCAFile, LDAP, Text, texts.CAFile, texts.CAFileHelp, ""},
		{LDAPBaseDN, LDAP, Text, texts.BaseDN, texts.BaseDNHelp, ""},
		{LDAPTargetOU, LDAP, Text, texts.TargetOU, texts.TargetOUHelp, ""},
		{LDAPBindUser, LDAP, Text, texts.ServiceAccount, texts.ServiceAccountHelp, ""},
		{LDAPPassword, LDAP, Secret, texts.ServicePassword, nil, ""},
		{LoginPattern, LDAP, Text, texts.LoginPattern, texts.LoginPatternHelp, "{firstname}.{lastname}"},
		{MailDomain, LDAP, Text, texts.MailDomain, texts.MailDomainHelp, "surrwerk.local"},

		{ReminderDays, Rules, Number, texts.ReminderDays, texts.ReminderDaysHelp, "10"},
		{BadgeFrom, Rules, Time, texts.BadgeFrom, nil, "07:00"},
		{BadgeTo, Rules, Time, texts.BadgeTo, nil, "09:30"},
		{FacilityTime, Rules, Time, texts.CollectFrom, texts.LastDayTimeHelp, "07:00"},
		{ITTime, Rules, Time, texts.LockFrom, texts.LastDayTimeHelp, "17:00"},

		{SMTPEnabled, Mail, Bool, texts.SMTPOn, texts.SMTPOnHelp, "false"},
		{SMTPHost, Mail, Text, texts.SMTPServer, nil, ""},
		{SMTPPort, Mail, Number, texts.Port, nil, "25"},
		{SMTPUser, Mail, Text, texts.UserName, texts.SMTPUserHelp, ""},
		{SMTPPassword, Mail, Secret, texts.Password, nil, ""},
		{SMTPSender, Mail, Text, texts.Sender, nil, "tickets@surrwerk.local"},
		{ReminderText, Mail, Long, texts.ReminderTemplate, texts.TemplateHelp,
			texts.ReminderDefault.String()},
		{StatusText, Mail, Long, texts.StatusTemplate, texts.TemplateHelp,
			texts.StatusDefault.String()},

		{APIEnabled, API, Bool, texts.APIOn, nil, "true"},
		{APIRestricted, API, Bool, texts.APIRestricted, texts.APIRestrictedHelp, "false"},
		{APIAllowed, API, Long, texts.APIAllowed, texts.APIAllowedHelp, ""},
		{APILimit, API, Number, texts.APILimit, texts.APILimitHelp, "600"},

		{ADLogin, Access, Bool, texts.ADLoginOn, texts.ADLoginOnHelp, "false"},
		{GroupRoles, Access, Long, texts.GroupRoles, texts.GroupRolesHelp, ""},
		{LoginAttempts, Access, Number, texts.LoginAttempts, texts.LoginAttemptsHelp, "4"},
		{LoginPause, Access, Number, texts.LoginPause, texts.LoginPauseHelp, "30"},
		{SessionIdle, Access, Number, texts.SessionIdle, nil, "60"},
		{SessionHours, Access, Number, texts.SessionHours, texts.SessionHoursHelp, "12"},

		{SSOEnabled, SSO, Bool, texts.SSOOn, texts.SSOOnHelp, "false"},
		{SSOName, SSO, Text, texts.SSOName, texts.SSONameHelp, "Microsoft"},
		{SSOIssuer, SSO, Text, texts.SSOIssuer, texts.SSOIssuerHelp, ""},
		{SSOClientID, SSO, Text, texts.SSOClientID, nil, ""},
		{SSOSecret, SSO, Secret, texts.SSOSecret, nil, ""},
		{SSOScopes, SSO, Text, texts.SSOScopes, texts.SSOScopesHelp, "openid profile email"},
		{SSORoles, SSO, Long, texts.SSORoles, texts.SSORolesHelp, ""},
		{SSOLogout, SSO, Bool, texts.SSOLogout, texts.SSOLogoutHelp, "false"},

		{SCIMEnabled, SCIM, Bool, texts.SCIMOn, texts.SCIMOnHelp, "false"},

		{Language, Interface, Choice, texts.LanguageTitle, texts.LanguageHelp, LanguageFromConfig},

		{Gravatar, Pictures, Bool, texts.GravatarOn, texts.GravatarOnHelp, "false"},
		{GravatarURL, Pictures, Text, texts.GravatarURL, texts.GravatarURLHelp, "https://gravatar.com/avatar/"},
	}, dueDefinitions()...)
}

// LanguageFromConfig is the value of Language that leaves the decision to
// config.toml.
const LanguageFromConfig = "config"

// Language returns the chosen language, or the given one of config.toml.
func (v Values) Language(configured texts.Language) texts.Language {
	if language := texts.Language(v[Language]); language.Known() {
		return language
	}
	return configured
}

// templates are the defaults that exist in every language.
var templates = map[string]texts.Text{ReminderText: texts.ReminderDefault, StatusText: texts.StatusDefault}

// MaxSessionHours is the highest value of SessionHours.
const MaxSessionHours = 168

// numberLimits are the smallest and largest value of numbers that are not days.
var numberLimits = map[string][2]int{LoginAttempts: {1, 20}, LoginPause: {1, 1440}, SessionIdle: {5, 1440}, SessionHours: {1, MaxSessionHours},
	APILimit: {10, 100000}}

// dueOffsets are the default due dates in working days, relative to the entry
// date or the last working day.
var dueOffsets = []struct {
	caseType model.CaseType
	element  string
	days     string
}{
	{model.Onboarding, "T_Stamm", "-15"}, {model.Onboarding, "T_Rolle", "-10"}, {model.Onboarding, "T_Einf", "-8"},
	{model.Onboarding, "T_NDA", "-6"}, {model.Onboarding, "T_HV", "-5"}, {model.Onboarding, "T_AD", "-4"},
	{model.Onboarding, "T_Rechte", "-4"}, {model.Onboarding, "T_Badge", "-3"}, {model.Onboarding, "T_Kaffee", "-3"},
	{model.Onboarding, "T_Budget", "-10"}, {model.Onboarding, "I_Lieferung", "-5"}, {model.Onboarding, "T_Aufsetzen", "-3"},
	{model.Onboarding, "T_KST", "-10"}, {model.Onboarding, "I_IBAN", "-8"}, {model.Onboarding, "T_Konten", "-5"},
	{model.Onboarding, "T_Personal", "-1"}, {model.Onboarding, "T_Begr", "0"},
	{model.Offboarding, "T2_Fin", "5"}, {model.Offboarding, "T2_Ablauf", "-1"}, {model.Offboarding, "T2_Einzug", "0"},
	{model.Offboarding, "T2_Sperren", "0"}, {model.Offboarding, "T2_Geraete", "0"},
}

// DueKey is the key of the due-date offset of an element.
func DueKey(element string) string { return "due." + element }

func dueDefinitions() (definitions []Definition) {
	for _, offset := range dueOffsets {
		element, _ := process.For(offset.caseType).Element(offset.element)
		help := texts.DueOnboardingHelp
		if offset.caseType == model.Offboarding {
			help = texts.DueOffboardingHelp
		}
		definitions = append(definitions, Definition{DueKey(offset.element), Rules, Number,
			texts.DuePrefix.With(element.Title()), help, offset.days})
	}
	return definitions
}

// Values contains the current value of every setting.
type Values map[string]string

// Load reads all settings.
func Load(tx *store.Tx) (Values, error) {
	values := Values{}
	for _, definition := range Definitions() {
		values[definition.Key] = definition.Default
	}
	stored, err := tx.Settings.Find(nil)
	for _, setting := range stored {
		values[setting.Key] = setting.Value
	}
	return values, err
}

// Template returns the text of a notification. Whoever has not changed it gets
// it in the language of the reader.
func (v Values) Template(key string, l texts.Language) string {
	if standard, ok := templates[key]; ok && standard.Matches(v[key]) {
		return standard.In(l)
	}
	return v[key]
}

// Int returns a number. Only checked values are stored, so it cannot fail.
func (v Values) Int(key string) int {
	number, _ := strconv.Atoi(v[key])
	return number
}

// Bool returns a yes/no value.
func (v Values) Bool(key string) bool { return v[key] == "true" }

// Clock returns a time of day.
func (v Values) Clock(key string) calendar.Clock {
	clock, _ := calendar.ParseClock(v[key])
	return clock
}

// Lines returns the non-empty lines of a long text.
func (v Values) Lines(key string) (lines []string) {
	for line := range strings.Lines(v[key]) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// AllowedNetworks returns the networks that may use the API.
func (v Values) AllowedNetworks() (networks []netip.Prefix) {
	for _, line := range v.Lines(APIAllowed) {
		if network, err := ParseNetwork(line); err == nil {
			networks = append(networks, network)
		}
	}
	return networks
}

// ParseNetwork reads a single address or a network such as 192.168.1.0/24.
func ParseNetwork(text string) (netip.Prefix, error) {
	if address, err := netip.ParseAddr(text); err == nil {
		return netip.PrefixFrom(address, address.BitLen()), nil
	}
	return netip.ParsePrefix(text)
}

// RolesByGroup returns the mapping from AD groups to roles.
func (v Values) RolesByGroup() map[string]model.Role { return v.RoleMapping(GroupRoles) }

// RoleMapping reads a setting with lines such as GG_IT=it.
func (v Values) RoleMapping(key string) map[string]model.Role {
	mapping := map[string]model.Role{}
	for _, line := range v.Lines(key) {
		group, name, _ := strings.Cut(line, "=")
		if role, known := model.ParseRole(name); known {
			mapping[strings.ToLower(strings.TrimSpace(group))] = role
		}
	}
	return mapping
}

// Find returns the definition of a key.
func Find(key string) (Definition, bool) {
	for _, definition := range Definitions() {
		if definition.Key == key {
			return definition, true
		}
	}
	return Definition{}, false
}

// Validate checks all values together, because some depend on each other.
func Validate(values Values) error {
	for _, definition := range Definitions() {
		if err := definition.check(values[definition.Key]); err != nil {
			return texts.Errorf(texts.DetailedProblem, definition.Label, err)
		}
	}
	from, to := values.Clock(BadgeFrom), values.Clock(BadgeTo)
	if from.Hour*60+from.Minute >= to.Hour*60+to.Minute {
		return texts.NewError(texts.WindowOrder)
	}
	if values.Bool(SMTPEnabled) && values[SMTPHost] == "" {
		return texts.NewError(texts.SMTPNeedsServer)
	}
	if values.Bool(SSOEnabled) && (values[SSOIssuer] == "" || values[SSOClientID] == "" || values[SSOName] == "") {
		return texts.NewError(texts.SSOIncomplete)
	}
	if values.Bool(SCIMEnabled) && values[SSOIssuer] == "" {
		return texts.NewError(texts.SCIMNeedsIssuer)
	}
	if !values.Bool(LDAPSimulation) {
		for _, key := range []string{LDAPHost, LDAPBaseDN, LDAPTargetOU, LDAPBindUser, LDAPPassword} {
			if definition, _ := Find(key); values[key] == "" {
				return texts.Errorf(texts.RequiredWithoutSimulation, definition.Label)
			}
		}
	}
	return nil
}

func (d Definition) check(value string) error {
	switch d.Kind {
	case Number:
		number, err := strconv.Atoi(value)
		if err != nil {
			return texts.NewError(texts.WholeNumber)
		}
		if limits, ok := numberLimits[d.Key]; ok {
			if number < limits[0] || number > limits[1] {
				return texts.Errorf(texts.NumberLimits, limits[0], limits[1])
			}
			return nil
		}
		isPort := d.Key == LDAPPort || d.Key == SMTPPort
		if isPort && (number < 1 || number > 65535) {
			return texts.NewError(texts.PortRange)
		}
		if d.Key == ReminderDays && number < 0 || number < -250 || !isPort && number > 250 {
			return texts.NewError(texts.DaysRange)
		}
	case Time:
		if _, err := calendar.ParseClock(value); err != nil {
			return texts.NewError(texts.TimeFormat)
		}
	}
	lines := Values{d.Key: value}.Lines(d.Key)
	switch d.Key {
	case Language:
		if value != LanguageFromConfig && !texts.Language(value).Known() {
			return texts.NewError(texts.LanguageUnknown)
		}
	case LoginPattern:
		if !strings.Contains(value, "{lastname}") && !strings.Contains(value, "{firstname}") {
			return texts.NewError(texts.PatternNeedsName)
		}
	case MailDomain:
		if _, err := mail.ParseAddress("test@" + value); err != nil {
			return texts.NewError(texts.DomainInvalid)
		}
	case SMTPSender:
		if _, err := mail.ParseAddress(value); err != nil {
			return texts.NewError(texts.AddressInvalid)
		}
	case GravatarURL:
		if address, err := url.Parse(value); err != nil || address.Scheme != "https" || address.Host == "" || address.User != nil || address.RawQuery != "" || address.Fragment != "" {
			return texts.NewError(texts.HTTPSAddress)
		}
	case APIAllowed:
		for _, line := range lines {
			if _, err := ParseNetwork(line); err != nil {
				return texts.Errorf(texts.NetworkInvalid, line)
			}
		}
	case SSOIssuer:
		return checkIssuer(value)
	case SSOScopes:
		if !slices.Contains(strings.Fields(value), "openid") {
			return texts.NewError(texts.SSOScopeMissing)
		}
	case GroupRoles, SSORoles:
		for _, line := range lines {
			group, role, _ := strings.Cut(line, "=")
			if _, known := model.ParseRole(role); !known || strings.TrimSpace(group) == "" {
				return texts.Errorf(texts.GroupRoleInvalid, line)
			}
		}
	}
	return nil
}

// entraHosts are the sign-in servers of Microsoft Entra ID.
var entraHosts = []string{"login.microsoftonline.com", "login.microsoftonline.us", "login.partner.microsoftonline.cn"}

// EntraTenant reports whether an issuer belongs to Entra ID, and to which tenant.
func EntraTenant(issuer string) (tenant string, entra bool) {
	address, err := url.Parse(issuer)
	if err != nil || !slices.Contains(entraHosts, strings.ToLower(address.Host)) {
		return "", false
	}
	tenant, _, _ = strings.Cut(strings.TrimPrefix(address.Path, "/"), "/")
	return strings.ToLower(tenant), true
}

var guid = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// IsGUID recognises IDs such as those of tenants and objects.
func IsGUID(text string) bool { return guid.MatchString(strings.ToLower(text)) }

// checkIssuer accepts HTTP only on this computer, where nobody can listen. For
// Entra ID it accepts only one tenant: "common" would let in everybody.
func checkIssuer(issuer string) error {
	if issuer == "" {
		return nil
	}
	address, err := url.Parse(issuer)
	if err != nil || address.Host == "" || address.User != nil || address.RawQuery != "" || address.Fragment != "" {
		return texts.NewError(texts.SSOIssuerInvalid)
	}
	ip, err := netip.ParseAddr(address.Hostname())
	local := address.Hostname() == "localhost" || err == nil && ip.IsLoopback()
	if address.Scheme != "https" && (address.Scheme != "http" || !local) {
		return texts.NewError(texts.SSOIssuerInvalid)
	}
	if tenant, entra := EntraTenant(issuer); entra && !IsGUID(tenant) {
		return texts.NewError(texts.SSOTenant)
	}
	return nil
}
