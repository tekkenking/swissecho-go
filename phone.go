package swissecho

import (
	"strconv"
	"strings"

	"github.com/nyaruka/phonenumbers"
)

// Normalize formats number as digits only, country code first, using
// callingCode (with or without +) for a number written without one:
//
//	swissecho.Normalize("0803 123 4567", "234")   // "2348031234567"
//	swissecho.Normalize("+44 7911 123456", "234") // "447911123456"
//
// libphonenumber's rules do the work when they recognise the number, because
// countries differ in ways plain string handling gets wrong: Italy keeps its
// leading 0, and the United States has no trunk prefix. It is never a gate:
// a number the rules don't recognise, such as one in a newly issued range, is
// formatted the simple way and sent, and the provider decides.
func Normalize(number, callingCode string) string {
	number = strings.TrimSpace(number)
	callingCode = strings.TrimPrefix(strings.TrimSpace(callingCode), "+")
	if number == "" {
		return ""
	}
	if formatted, ok := viaLibrary(number, callingCode); ok {
		return formatted
	}

	return bySimpleRules(number, callingCode)
}

func viaLibrary(number, callingCode string) (string, bool) {
	region := "ZZ"
	if code, err := strconv.Atoi(callingCode); err == nil {
		region = phonenumbers.GetRegionCodeForCountryCode(code)
	}
	parsed, err := phonenumbers.Parse(number, region)
	if err != nil || !phonenumbers.IsValidNumber(parsed) {
		return "", false
	}

	return strings.TrimPrefix(phonenumbers.Format(parsed, phonenumbers.E164), "+"), true
}

// bySimpleRules is the PHP package's original formatting, kept as the
// fallback. A leading + means the caller gave a country code already.
func bySimpleRules(number, callingCode string) string {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}

		return -1
	}, number)
	if strings.HasPrefix(number, "+") {
		return digits
	}

	digits = strings.TrimPrefix(digits, "0")
	if callingCode != "" && strings.HasPrefix(digits, callingCode) {
		return digits
	}

	return callingCode + digits
}
