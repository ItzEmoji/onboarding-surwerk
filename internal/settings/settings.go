// Package settings defines everything the administrator can change at run time.
// The values are stored in the database; a missing value means the default.
package settings

import (
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/netip"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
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
)

// Group is a section of the administration.
type Group string

// The groups that consist of settings.
const (
	LDAP   Group = "ldap"
	Rules  Group = "prozess"
	Mail   Group = "mail"
	API    Group = "api"
	Access Group = "zugang"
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

	APIEnabled = "api.enabled"
	APIAllowed = "api.allowed"
	APIHosts   = "api.hosts"

	ADLogin    = "auth.ad_login"
	GroupRoles = "auth.group_roles"
)

// Definition describes one setting.
type Definition struct {
	Key     string
	Group   Group
	Kind    Kind
	Label   string
	Help    string
	Default string
}

// Definitions lists all settings in display order.
var Definitions = append([]Definition{
	{LDAPSimulation, LDAP, Bool, "Simulationsmodus", "Änderungen am Active Directory werden nur protokolliert, nicht ausgeführt.", "true"},
	{LDAPHost, LDAP, Text, "Server", "Vollständiger Name, wie er im Zertifikat steht, z. B. dc01.surrwerk.local", ""},
	{LDAPPort, LDAP, Number, "Port", "LDAPS verwendet 636. Unverschlüsselte Verbindungen werden nicht unterstützt.", "636"},
	{LDAPCAFile, LDAP, Text, "CA-Datei", "Pfad zum Zertifikat der ausstellenden Stelle (PEM). Leer: Zertifikatsspeicher von Windows", ""},
	{LDAPBaseDN, LDAP, Text, "Basis-DN", "Domäne, in der Vorgesetzte und Gruppen gesucht werden, z. B. DC=surrwerk,DC=local", ""},
	{LDAPTargetOU, LDAP, Text, "Ziel-OU", "Nur Objekte in dieser OU werden geändert, z. B. OU=Surrwerk,DC=surrwerk,DC=local", ""},
	{LDAPBindUser, LDAP, Text, "Dienstkonto", "Anmeldename (UPN) oder DN des delegierten Kontos", ""},
	{LDAPPassword, LDAP, Secret, "Passwort des Dienstkontos", "", ""},
	{LoginPattern, LDAP, Text, "Muster für Anmeldenamen", "Platzhalter: {vorname}, {nachname}, {v} für den ersten Buchstaben", "{vorname}.{nachname}"},
	{MailDomain, LDAP, Text, "Domäne für Anmeldename und E-Mail", "Teil nach dem @, z. B. surrwerk.local", "surrwerk.local"},

	{ReminderDays, Rules, Number, "Erinnerung an Vorgesetzte", "Arbeitstage vor dem Eintritt", "10"},
	{BadgeFrom, Rules, Time, "Badge-Zeitfenster von", "", "07:00"},
	{BadgeTo, Rules, Time, "Badge-Zeitfenster bis", "", "09:30"},
	{FacilityTime, Rules, Time, "Austritt: Badge einziehen ab", "Uhrzeit am letzten Arbeitstag", "07:00"},
	{ITTime, Rules, Time, "Austritt: Konto sperren ab", "Uhrzeit am letzten Arbeitstag", "17:00"},

	{SMTPEnabled, Mail, Bool, "E-Mails versenden", "Ausgeschaltet: Nachrichten bleiben im Postausgang gespeichert.", "false"},
	{SMTPHost, Mail, Text, "SMTP-Server", "", ""},
	{SMTPPort, Mail, Number, "Port", "", "25"},
	{SMTPUser, Mail, Text, "Benutzername", "Leer: ohne Anmeldung", ""},
	{SMTPPassword, Mail, Secret, "Passwort", "", ""},
	{SMTPSender, Mail, Text, "Absender", "", "tickets@surrwerk.local"},
	{ReminderText, Mail, Long, "Vorlage: Erinnerung an Vorgesetzte", "Platzhalter: {name}, {eintritt}, {vorgang}, {vorgesetzte}",
		"Guten Tag {vorgesetzte}\n\nFür {name} (Eintritt am {eintritt}) ist noch kein Rollenprofil gewählt.\nBitte erledigen Sie das Ticket im Vorgang {vorgang}.\n\nOnboarding-Plattform"},
	{StatusText, Mail, Long, "Vorlage: Status an alle Beteiligten", "Platzhalter: {name}, {eintritt}, {vorgang}, {vorgesetzte}",
		"Guten Tag\n\n{name} startet am {eintritt}. Konto, Badge und Geräte sind bereit.\nVorgang: {vorgang}\n\nOnboarding-Plattform"},

	{APIEnabled, API, Bool, "REST-API eingeschaltet", "", "true"},
	{APIAllowed, API, Long, "Weitere erlaubte Adressen", "Eine IP-Adresse oder ein Netz pro Zeile, z. B. 192.168.1.0/24. Der Server selbst ist immer erlaubt.", ""},
	{APIHosts, API, Long, "Weitere Hostnamen des Servers", "Ein Name pro Zeile, unter dem Aufrufer den Server ansprechen. localhost und der Rechnername sind immer erlaubt.", ""},

	{ADLogin, Access, Bool, "Anmeldung mit AD-Passwort", "Zusätzlich zum lokalen Passwort. Benötigt eine LDAPS-Verbindung.", "false"},
	{GroupRoles, Access, Long, "AD-Gruppen zu Rollen", "Eine Zuordnung pro Zeile: Gruppenname=Rolle, z. B. GG_IT=IT", ""},
}, dueDefinitions()...)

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
		help := "Arbeitstage relativ zum Eintritt"
		if offset.caseType == model.Offboarding {
			help = "Arbeitstage relativ zum letzten Arbeitstag"
		}
		definitions = append(definitions, Definition{DueKey(offset.element), Rules, Number,
			"Fällig: " + element.Name, help, offset.days})
	}
	return definitions
}

// Values contains the current value of every setting.
type Values map[string]string

// Load reads all settings.
func Load(tx *store.Tx) (Values, error) {
	values := Values{}
	for _, definition := range Definitions {
		values[definition.Key] = definition.Default
	}
	stored, err := tx.Settings.Find(nil)
	for _, setting := range stored {
		values[setting.Key] = setting.Value
	}
	return values, err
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
		if network, err := parseNetwork(line); err == nil {
			networks = append(networks, network)
		}
	}
	return networks
}

func parseNetwork(text string) (netip.Prefix, error) {
	if address, err := netip.ParseAddr(text); err == nil {
		return netip.PrefixFrom(address, address.BitLen()), nil
	}
	return netip.ParsePrefix(text)
}

// RolesByGroup returns the mapping from AD groups to roles.
func (v Values) RolesByGroup() map[string]model.Role {
	mapping := map[string]model.Role{}
	for _, line := range v.Lines(GroupRoles) {
		if group, role, ok := strings.Cut(line, "="); ok {
			mapping[strings.ToLower(strings.TrimSpace(group))] = model.Role(strings.TrimSpace(role))
		}
	}
	return mapping
}

// Find returns the definition of a key.
func Find(key string) (Definition, bool) {
	for _, definition := range Definitions {
		if definition.Key == key {
			return definition, true
		}
	}
	return Definition{}, false
}

// Validate checks all values together, because some depend on each other.
func Validate(values Values) error {
	for _, definition := range Definitions {
		if err := definition.check(values[definition.Key]); err != nil {
			return fmt.Errorf("%s: %w", definition.Label, err)
		}
	}
	from, to := values.Clock(BadgeFrom), values.Clock(BadgeTo)
	if from.Hour*60+from.Minute >= to.Hour*60+to.Minute {
		return errors.New("Badge-Zeitfenster: Das Ende muss nach dem Beginn liegen")
	}
	if values.Bool(SMTPEnabled) && values[SMTPHost] == "" {
		return errors.New("SMTP-Server: Ohne Server können keine E-Mails versendet werden")
	}
	if !values.Bool(LDAPSimulation) {
		for _, key := range []string{LDAPHost, LDAPBaseDN, LDAPTargetOU, LDAPBindUser, LDAPPassword} {
			if definition, _ := Find(key); values[key] == "" {
				return fmt.Errorf("%s: Pflicht, sobald der Simulationsmodus ausgeschaltet ist", definition.Label)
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
			return errors.New("Bitte eine ganze Zahl eingeben")
		}
		isPort := d.Key == LDAPPort || d.Key == SMTPPort
		if isPort && (number < 1 || number > 65535) {
			return errors.New("Der Port muss zwischen 1 und 65535 liegen")
		}
		if d.Key == ReminderDays && number < 0 || number < -250 || !isPort && number > 250 {
			return errors.New("Die Anzahl Tage liegt ausserhalb des erlaubten Bereichs")
		}
	case Time:
		if _, err := calendar.ParseClock(value); err != nil {
			return errors.New("Bitte eine Uhrzeit wie 07:00 eingeben")
		}
	}
	lines := Values{d.Key: value}.Lines(d.Key)
	switch d.Key {
	case LoginPattern:
		if !strings.Contains(value, "{nachname}") && !strings.Contains(value, "{vorname}") {
			return errors.New("Das Muster braucht {vorname} oder {nachname}")
		}
	case MailDomain:
		if _, err := mail.ParseAddress("test@" + value); err != nil {
			return errors.New("Das ist keine gültige Domäne")
		}
	case SMTPSender:
		if _, err := mail.ParseAddress(value); err != nil {
			return errors.New("Das ist keine gültige E-Mail-Adresse")
		}
	case APIAllowed:
		for _, line := range lines {
			if _, err := parseNetwork(line); err != nil {
				return fmt.Errorf("%q ist keine IP-Adresse und kein Netz", line)
			}
		}
	case APIHosts:
		for _, line := range lines {
			if _, _, err := net.SplitHostPort(line); err == nil || strings.ContainsAny(line, "/ ") {
				return fmt.Errorf("%q: Bitte nur den Namen ohne Port und ohne http:// eingeben", line)
			}
		}
	case GroupRoles:
		for _, line := range lines {
			group, role, _ := strings.Cut(line, "=")
			if strings.TrimSpace(group) == "" || !assignable(model.Role(strings.TrimSpace(role))) {
				return fmt.Errorf("%q: Bitte Gruppenname=Rolle mit einer bestehenden Rolle eingeben", line)
			}
		}
	}
	return nil
}

func assignable(role model.Role) bool {
	for _, known := range model.AssignableRoles {
		if role == known {
			return true
		}
	}
	return false
}
