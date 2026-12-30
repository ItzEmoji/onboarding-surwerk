package accounts

import (
	"errors"
	"net/netip"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// ErrTooManyAttempts says nothing about whether the account exists.
var ErrTooManyAttempts = errors.New(texts.TooManyAttempts)

// addressFactor allows more attempts per address than per account, because
// several people can share an address.
const addressFactor = 5

// limiter counts failed logins in memory, by account and by address.
type limiter struct {
	mu     sync.Mutex
	failed map[string]failures
}

type failures struct {
	count int
	last  time.Time
}

// reserve counts an attempt before the password is checked. Many requests at
// the same moment can therefore not get past the limit together. The caller
// calls refund if the attempt was not a wrong password.
func (l *limiter) reserve(now time.Time, limit int, pause time.Duration, account, address string) (refund func(), err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key, entry := range l.failed {
		if now.Sub(entry.last) >= pause {
			delete(l.failed, key)
		}
	}
	if l.failed[account].count >= limit || l.failed[address].count >= limit*addressFactor {
		return nil, ErrTooManyAttempts
	}
	if l.failed == nil {
		l.failed = map[string]failures{}
	}
	before := l.failed[account].last
	for _, key := range []string{account, address} {
		l.failed[key] = failures{l.failed[key].count + 1, now}
	}
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		for _, key := range []string{account, address} {
			entry := l.failed[key]
			if entry.count--; entry.count <= 0 {
				delete(l.failed, key)
				continue
			}
			if key == account {
				entry.last = before
			}
			l.failed[key] = entry
		}
	}, nil
}

// forget clears the failures of an account after a successful login.
func (l *limiter) forget(account string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failed, account)
}

var sameInAD = strings.NewReplacer("ß", "ss", "æ", "ae", "œ", "oe", "ø", "o", "ł", "l", "đ", "d")

// limiterKey treats all spellings alike that Active Directory accepts for one
// account, such as "andré" and "andre". Otherwise each would get its own attempts.
func limiterKey(accountType model.AccountType, username string) string {
	var plain strings.Builder
	for _, char := range norm.NFKD.String(sameInAD.Replace(strings.ToLower(username))) {
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			plain.WriteRune(char)
		}
	}
	return string(accountType) + ":" + plain.String()
}

// addressKey combines the addresses that one IPv6 connection can choose from.
func addressKey(address string) string {
	if ip, err := netip.ParseAddr(address); err == nil && ip.Unmap().Is6() {
		if network, err := ip.WithZone("").Prefix(64); err == nil {
			return "address:" + network.String()
		}
	}
	return "address:" + address
}
