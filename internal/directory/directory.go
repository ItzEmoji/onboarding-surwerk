// Package directory reads and writes user accounts. The process code uses the
// Directory interface and does not know whether a real Active Directory or the
// simulation is behind it.
package directory

import (
	"context"
	"crypto/rand"
	"math/big"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// Person is the data that a new account receives.
type Person struct {
	FirstName, LastName  string
	EmployeeNo           string // identifies the person when a step is repeated
	Title, Department    string
	Location             string
	ManagerLogin         string // empty if the supervisor has no domain account
	LoginPattern, Domain string
}

// Account is the result of CreateAccount.
type Account struct {
	GUID, Login, Mail string
	InitialPassword   string
	Notes             []texts.Message // remarks for the case history
}

// State is what the directory says about an account right now.
type State struct {
	Login   string
	Enabled bool
	Groups  []string // direct memberships without the primary group
}

// Identity is what the directory knows about a person who logs in.
type Identity struct {
	GUID, Login             string
	Name, Email, Department string
	Groups                  []string
	Enabled                 bool
}

// Entry is one result of a search.
type Entry struct{ Name, Login string }

// Errors that callers handle.
var (
	ErrNotFound      = texts.NewError(texts.AccountNotFound)
	ErrWrongPassword = texts.NewError(texts.DirectoryLoginWrong)
)

// Directory manages accounts. All changes are idempotent: repeating a step
// after a partial failure completes it without doing anything twice.
type Directory interface {
	// Simulated reports whether changes are only pretended.
	Simulated() bool
	// Check tests the connection.
	Check(ctx context.Context) error
	// CreateAccount creates and enables the account of a person.
	CreateAccount(ctx context.Context, person Person) (Account, error)
	// AddToGroups adds the account to the named groups.
	AddToGroups(ctx context.Context, guid string, groups []string) error
	// State reads the account.
	State(ctx context.Context, guid string) (State, error)
	// Revoke disables the account and removes it from all groups.
	Revoke(ctx context.Context, guid string) error
	FindUsers(ctx context.Context, text string) ([]Entry, error)
	FindGroups(ctx context.Context, text string) ([]Entry, error)
	// Login checks a password and returns the person with the names of the groups.
	Login(ctx context.Context, login, password string) (Identity, error)
	// Identity reads the same facts about a known account. The error is ErrNotFound
	// if the account does not exist any more.
	Identity(ctx context.Context, guid string) (Identity, error)
}

// MaxLogin is the longest sAMAccountName that Active Directory accepts for users.
const MaxLogin = 20

// LoginName builds a login name from the pattern. A number above 1 is appended
// to resolve a collision.
func LoginName(pattern, first, last string, number int) string {
	first, last = plain(first), plain(last)
	initial := first
	if len(initial) > 1 {
		initial = initial[:1]
	}
	name := strings.NewReplacer("{firstname}", first, "{lastname}", last, "{initial}", initial).Replace(strings.ToLower(pattern))
	suffix := ""
	if number > 1 {
		suffix = strconv.Itoa(number)
	}
	if limit := MaxLogin - len(suffix); len(name) > limit {
		name = name[:limit]
	}
	return strings.Trim(name, ".-") + suffix
}

var spelledOut = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "æ", "ae", "œ", "oe", "ø", "o", "ł", "l", "đ", "d")

// plain reduces a name to a-z, 0-9 and hyphens: Müller becomes mueller, Zoë
// becomes zoe.
func plain(name string) string {
	// Compose first, because "ü" can also arrive as "u" plus two dots.
	name = spelledOut.Replace(norm.NFC.String(strings.ToLower(name)))
	var result strings.Builder
	for _, char := range norm.NFD.String(name) { // NFD separates accents from letters
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9', char == '-':
			result.WriteRune(char)
		case unicode.IsSpace(char):
			result.WriteRune('-')
		}
	}
	return result.String()
}

// passwordSets are the character classes of an initial password. Characters
// that look alike are left out, because people type the password by hand.
var passwordSets = []string{"ABCDEFGHJKLMNPQRSTUVWXYZ", "abcdefghijkmnpqrstuvwxyz", "23456789", "!?+-=%"}

// NewPassword returns a random password that contains every character class.
func NewPassword() string {
	const length = 16
	all := strings.Join(passwordSets, "")
	password := make([]byte, length)
	for i := range password {
		set := all
		if i < len(passwordSets) {
			set = passwordSets[i]
		}
		password[i] = set[random(len(set))]
	}
	for i := length - 1; i > 0; i-- { // shuffle, so that the classes have no fixed place
		j := random(i + 1)
		password[i], password[j] = password[j], password[i]
	}
	return string(password)
}

func random(limit int) int {
	number, err := rand.Int(rand.Reader, big.NewInt(int64(limit)))
	if err != nil {
		panic(err) // crypto/rand does not fail on supported systems
	}
	return int(number.Int64())
}
