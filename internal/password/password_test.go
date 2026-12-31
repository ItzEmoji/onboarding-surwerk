package password

import (
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

func TestCheck_DefaultRules(t *testing.T) {
	for _, bad := range []string{"", "short", "elevenchars", "Password2027!", "P4$$w0rd-1234", "aaaaaaaaaaaaaaa", "mia.new-2027-x", "mianewmianew12",
		"QWERTZ123456789", "too-short", strings.Repeat("ab", 40), "P@ssw0rd12345", "passwordpassword", "123456789012", "abababababab", "qwertzuiop12",
		"Mia.New-2027!!", "Surrwerk-2027", strings.Repeat("ä", 40)} {
		if Default().Check("mia.new", bad) == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	for _, good := range []string{"green kettle rides north", "vier grosse Igel", "x7#kP2!mQ9z&", "quiet-river-lantern", "vier alte Fahrräder", "x7Kp-29ab-QQ3z", "passwords are hard to choose"} {
		if err := Default().Check("mia.new", good); err != nil {
			t.Errorf("%q was refused: %v", good, err)
		}
	}
}

func TestCheck_EveryRuleCanBeSwitched(t *testing.T) {
	for name, test := range map[string]struct {
		policy    Policy
		bad, good string
	}{
		"length":    {Policy{MinLength: 20}, "nineteen characters", "twenty characters ok"},
		"uppercase": {Policy{MinLength: 8, RequireUppercase: true}, "all lower", "Not all lower"},
		"lowercase": {Policy{MinLength: 8, RequireLowercase: true}, "ALL UPPER", "ALL UPPEr"},
		"digit":     {Policy{MinLength: 8, RequireDigit: true}, "no number", "1 number"},
		"symbol":    {Policy{MinLength: 8, RequireSymbol: true}, "nosymbol", "a-symbol"},
		"username":  {Policy{MinLength: 8, BlockUsername: true}, "xx-MIA.new-xx", "mia is not new"},
		"common":    {Policy{MinLength: 8, BlockCommon: true}, "password1", "password of a goat"},
	} {
		if test.policy.Check("mia.new", test.bad) == nil {
			t.Errorf("%s: %q was accepted", name, test.bad)
		}
		if err := test.policy.Check("mia.new", test.good); err != nil {
			t.Errorf("%s: %q was refused: %v", name, test.good, err)
		}
		if err := (Policy{MinLength: 8}).Check("mia.new", test.bad); err != nil {
			t.Errorf("%s: %q was refused although the rule is off: %v", name, test.bad, err)
		}
	}
}

func TestCheck_NamesTheBrokenRuleInTheLanguageOfThePerson(t *testing.T) {
	err := Default().Check("mia.new", "short")
	if err == nil || !strings.Contains(err.Error(), "12 characters") || !strings.Contains(texts.Say("de", err), "12 Zeichen") {
		t.Errorf("got %v and %q", err, texts.Say("de", err))
	}
}

func TestValidate_RefusesAWeakPolicy(t *testing.T) {
	for length, ok := range map[int]bool{0: false, 7: false, 8: true, 64: true, 65: false} {
		if err := (Policy{MinLength: length}).Validate(); (err == nil) != ok {
			t.Errorf("min_length = %d: %v", length, err)
		}
	}
}

func TestGenerate_FulfilsTheStrictestPolicy(t *testing.T) {
	strict := Policy{30, true, true, true, true, true, true}
	seen := map[string]bool{}
	for range 200 {
		password := strict.Generate()
		if err := strict.Check("mia.new", password); err != nil || seen[password] {
			t.Fatalf("%q: %v", password, err)
		}
		seen[password] = true
	}
}
