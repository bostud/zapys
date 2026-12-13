// Package phone normalizes international phone numbers to E.164 with
// libphonenumber (github.com/nyaruka/phonenumbers).
package phone

import (
	"strings"

	"github.com/nyaruka/phonenumbers"
)

// Normalize accepts a number with "+" and country code, optionally with
// spaces, dots, dashes or parentheses, and returns it in E.164 if it is a
// valid number.
func Normalize(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "+") || strings.Trim(raw, "+0123456789 ().-") != "" {
		return "", false
	}
	num, err := phonenumbers.Parse(raw, "")
	if err != nil || !phonenumbers.IsValidNumber(num) {
		return "", false
	}
	return phonenumbers.Format(num, phonenumbers.E164), true
}
