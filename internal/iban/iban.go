// Package iban checks international bank account numbers with mathematics only.
// A passed check means that the number is well formed, not that the account
// exists. powershell/Test-Iban.ps1 contains the same check; a shared list of
// numbers in testdata/ibans.json keeps both in step.
package iban

import (
	"errors"
	"fmt"
	"strings"
)

// lengths is the total length per country from the IBAN registry.
var lengths = map[string]int{
	"AD": 24, "AE": 23, "AL": 28, "AT": 20, "AZ": 28, "BA": 20, "BE": 16, "BG": 22, "BH": 22, "BI": 27,
	"BR": 29, "BY": 28, "CH": 21, "CR": 22, "CY": 28, "CZ": 24, "DE": 22, "DJ": 27, "DK": 18, "DO": 28,
	"EE": 20, "EG": 29, "ES": 24, "FI": 18, "FK": 18, "FO": 18, "FR": 27, "GB": 22, "GE": 22, "GI": 23,
	"GL": 18, "GR": 27, "GT": 28, "HN": 28, "HR": 21, "HU": 28, "IE": 22, "IL": 23, "IQ": 23, "IS": 26,
	"IT": 27, "JO": 30, "KW": 30, "KZ": 20, "LB": 28, "LC": 32, "LI": 21, "LT": 20, "LU": 20, "LV": 21,
	"LY": 25, "MC": 27, "MD": 24, "ME": 22, "MK": 19, "MN": 20, "MR": 27, "MT": 31, "MU": 30, "NI": 28,
	"NL": 18, "NO": 15, "OM": 23, "PK": 24, "PL": 28, "PS": 29, "PT": 25, "QA": 29, "RO": 24, "RS": 22,
	"RU": 33, "SA": 24, "SC": 31, "SD": 18, "SE": 24, "SI": 19, "SK": 24, "SM": 27, "SO": 23, "ST": 25,
	"SV": 28, "TL": 23, "TN": 24, "TR": 26, "UA": 29, "VA": 22, "VG": 24, "XK": 20, "YE": 30,
}

// Normalize removes spaces and converts to upper case.
func Normalize(text string) string {
	return strings.ToUpper(strings.Join(strings.Fields(text), ""))
}

// Check returns nil if the number is well formed, otherwise the reason in
// German. The reason never repeats the number.
func Check(text string) error {
	number := Normalize(text)
	if number == "" {
		return errors.New("IBAN fehlt")
	}
	for _, char := range number {
		if (char < 'A' || char > 'Z') && (char < '0' || char > '9') {
			return errors.New("IBAN enthält ungültige Zeichen")
		}
	}
	if len(number) < 4 || !isDigit(number[2]) || !isDigit(number[3]) {
		return errors.New("IBAN muss mit Ländercode und zwei Prüfziffern beginnen")
	}
	want, known := lengths[number[:2]]
	if !known {
		return errors.New("Ländercode der IBAN ist unbekannt")
	}
	if len(number) != want {
		return fmt.Errorf("IBAN muss für %s genau %d Zeichen haben, hat aber %d", number[:2], want, len(number))
	}
	if remainder(number[4:]+number[:4]) != 1 {
		return errors.New("Prüfsumme der IBAN stimmt nicht")
	}
	return nil
}

func isDigit(char byte) bool { return char >= '0' && char <= '9' }

// remainder reads letters as two-digit numbers (A = 10, Z = 35) and returns the
// whole number modulo 97, one character at a time.
func remainder(text string) int {
	rest := 0
	for i := range len(text) {
		if isDigit(text[i]) {
			rest = (rest*10 + int(text[i]-'0')) % 97
		} else {
			rest = (rest*100 + int(text[i]-'A') + 10) % 97
		}
	}
	return rest
}

// Mask hides everything except the country code and the last four characters.
func Mask(text string) string {
	number := []rune(Normalize(text))
	if len(number) == 0 {
		return ""
	}
	if len(number) < 10 {
		return "****"
	}
	return string(number[:2]) + "** **** " + string(number[len(number)-4:])
}
