package iban

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestCheck_SharedList(t *testing.T) {
	content, err := os.ReadFile("../../testdata/ibans.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		IBAN, Why string
		Valid     bool
	}
	if err := json.Unmarshal(content, &cases); err != nil {
		t.Fatal(err)
	}
	for _, test := range cases {
		t.Run(test.Why, func(t *testing.T) {
			if err := Check(test.IBAN); (err == nil) != test.Valid {
				t.Errorf("Check(%q) = %v, want valid = %v", test.IBAN, err, test.Valid)
			}
		})
	}
}

func TestMask_HidesTheAccount(t *testing.T) {
	for input, want := range map[string]string{
		"CH93 0076 2011 6238 5295 7": "CH** **** 2957", "CH93": "****", "": "",
	} {
		if got := Mask(input); got != want {
			t.Errorf("Mask(%q) = %q, want %q", input, got, want)
		}
	}
}

func FuzzCheck(f *testing.F) {
	for _, seed := range []string{"CH9300762011623852957", "", "CH", "ÄÖ12", "\x00\xff", "GB82WEST12345698765432"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		err := Check(input)
		number := Normalize(input)
		if err == nil && len(number) != lengths[number[:2]] {
			t.Errorf("%q passed with a wrong length", input)
		}
		if len(number) > 10 && strings.Contains(Mask(input), number) {
			t.Errorf("Mask(%q) shows the whole number", input)
		}
	})
}
