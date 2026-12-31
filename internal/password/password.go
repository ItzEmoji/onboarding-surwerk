// Package password contains the rules for the passwords of local accounts.
package password

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"sync/atomic"
	"unicode"

	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

const (
	lowestMinimum  = 8  // nobody can configure a shorter length
	highestMinimum = 64 // longer ones do not fit into maxBytes with accents
	maxBytes       = 72 // the limit of bcrypt
)

// Policy contains the rules of the table [password_policy] in config.toml.
type Policy struct {
	MinLength        int  `toml:"min_length"`
	RequireUppercase bool `toml:"require_uppercase"`
	RequireLowercase bool `toml:"require_lowercase"`
	RequireDigit     bool `toml:"require_digit"`
	RequireSymbol    bool `toml:"require_symbol"`
	BlockCommon      bool `toml:"block_common"`
	BlockUsername    bool `toml:"block_username"`
}

// Default prefers length to special characters, because it protects better.
func Default() Policy { return Policy{MinLength: 12, BlockCommon: true, BlockUsername: true} }

// Validate checks the rules themselves.
func (p Policy) Validate() error {
	if p.MinLength < lowestMinimum || p.MinLength > highestMinimum {
		return fmt.Errorf("password_policy.min_length must be between %d and %d", lowestMinimum, highestMinimum)
	}
	return nil
}

var current atomic.Value

// Use sets the rules of the installation. They apply to the next change of a
// password; existing passwords stay valid.
func Use(p Policy) { current.Store(p) }

// Current returns the rules of the installation.
func Current() Policy {
	if p, ok := current.Load().(Policy); ok {
		return p
	}
	return Default()
}

// Rule is one line of the list next to the input field.
type Rule struct {
	Name string // for the script that ticks the rules off while somebody types
	Text texts.Phrase
	met  func(username, password string) bool
}

// Rules lists what a new password must fulfil.
func (p Policy) Rules() []Rule {
	contains := func(class func(rune) bool) func(string, string) bool {
		return func(_, password string) bool { return strings.ContainsFunc(password, class) }
	}
	rules := []Rule{{"length", texts.RuleLength.With(p.MinLength), func(_, password string) bool {
		return len([]rune(password)) >= p.MinLength
	}}}
	for _, optional := range []struct {
		on   bool
		rule Rule
	}{
		{p.RequireUppercase, Rule{"upper", texts.RuleUppercase, contains(unicode.IsUpper)}},
		{p.RequireLowercase, Rule{"lower", texts.RuleLowercase, contains(unicode.IsLower)}},
		{p.RequireDigit, Rule{"digit", texts.RuleDigit, contains(unicode.IsDigit)}},
		{p.RequireSymbol, Rule{"symbol", texts.RuleSymbol, contains(isSymbol)}},
		{p.BlockUsername, Rule{"username", texts.RuleUsername, func(username, password string) bool { return !containsName(username, password) }}},
		{p.BlockCommon, Rule{"common", texts.RuleCommon, func(_, password string) bool { return !isCommon(password) }}},
	} {
		if optional.on {
			rules = append(rules, optional.rule)
		}
	}
	return rules
}

func isSymbol(char rune) bool { return !unicode.IsLetter(char) && !unicode.IsDigit(char) }

// Check returns the first rule that the password breaks.
func (p Policy) Check(username, password string) error {
	for _, rule := range p.Rules() {
		if !rule.met(username, password) {
			return Error{texts.RuleBroken.With(rule.Text)}
		}
	}
	if len(password) > maxBytes {
		return Error{texts.PasswordTooLong}
	}
	return nil
}

// Error says why a new password is not accepted.
type Error struct{ texts.Phrase }

// Error returns the message in English, for the server log.
func (e Error) Error() string { return e.In(texts.English) }

// containsName ignores very short names: they are part of many words.
func containsName(username, password string) bool {
	username = strings.ToLower(strings.TrimSpace(username))
	return len([]rune(username)) >= 3 && strings.Contains(strings.ToLower(password), username) ||
		onlyLetters(username) != "" && isOnly(password, onlyLetters(username))
}

// commonWords are what remains of the most popular passwords without digits
// and symbols. "Password2027!" is as easy to guess as "password".
var commonWords = []string{"", "password", "passwort", "passwd", "kennwort", "motdepasse", "contrasena", "geheim", "secret", "welcome",
	"willkommen", "bienvenue", "letmein", "iloveyou", "ichliebedich", "admin", "administrator", "root", "user", "guest", "login", "changeme",
	"default", "test", "testtest", "qwerty", "qwertz", "qwertyuiop", "qwertzuiop", "qwertyuiopasdfghjkl", "asdfgh", "asdfghjkl", "yxcvbnm",
	"zxcvbnm", "qazwsx", "qazwsxedc", "abc", "abcd", "abcdef", "abcdefgh", "abcdefghijkl", "monkey", "dragon", "football", "baseball",
	"superman", "batman", "sunshine", "princess", "master", "shadow", "michael", "trustno", "starwars", "whatever", "correcthorsebatterystaple",
	"sommer", "winter", "fruehling", "herbst", "summer", "spring", "autumn", "schweiz", "switzerland", "zuerich", "surrwerk", "surrwerkag",
	"surrwerktickets", "onboarding", "offboarding"}

func isCommon(password string) bool {
	different := map[rune]bool{}
	for _, char := range strings.ToLower(password) {
		different[char] = true
	}
	if len(different) < 5 {
		return true
	}
	for _, word := range commonWords {
		if isOnly(password, word) {
			return true
		}
	}
	return false
}

// asLetters undoes the usual replacements: "P4$$w0rd" is "password".
var asLetters = strings.NewReplacer("0", "o", "1", "i", "3", "e", "4", "a", "5", "s", "7", "t", "@", "a", "$", "s", "!", "i")

// isOnly reports whether the password consists of the word, perhaps repeated,
// and of digits and symbols.
func isOnly(password, word string) bool {
	lower := strings.ToLower(password)
	for _, letters := range []string{onlyLetters(lower), onlyLetters(asLetters.Replace(lower)), onlyLetters(asLetters.Replace(strings.TrimRight(lower, "0123456789!?.$*#-_ ")))} {
		if letters == word || word != "" && len(letters) > len(word) && strings.ReplaceAll(letters, word, "") == "" {
			return true
		}
	}
	return false
}

func onlyLetters(text string) string {
	return strings.Map(func(char rune) rune {
		if unicode.IsLetter(char) {
			return char
		}
		return -1
	}, text)
}

// sets leave out characters that are easy to confuse.
var sets = []string{"ABCDEFGHJKLMNPQRSTUVWXYZ", "abcdefghijkmnpqrstuvwxyz", "23456789", "!?+-=%"}

// Generate returns a random password that contains every character class, so
// that it fulfils any policy.
func (p Policy) Generate() string {
	all := strings.Join(sets, "")
	password := make([]byte, max(16, p.MinLength))
	for i := range password {
		set := all
		if i < len(sets) {
			set = sets[i]
		}
		password[i] = set[random(len(set))]
	}
	for i := len(password) - 1; i > 0; i-- { // shuffle, so that the classes have no fixed place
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
