package phone

import (
	"errors"
	"regexp"
	"strings"
)

var ErrInvalid = errors.New("invalid phone number")

var (
	separators = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "")
	iranMobile = regexp.MustCompile(`^(?:\+98|0098|98|0)?(9[0-9]{9})$`)
	e164       = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
)

// Normalize converts a phone number to E.164 (+989121234567), so that one
// number always maps to one user. Iranian mobiles are accepted in their usual
// local forms; any other number must already start with "+".
func Normalize(raw string) (string, error) {
	p := separators.Replace(raw)

	if m := iranMobile.FindStringSubmatch(p); m != nil {
		return "+98" + m[1], nil
	}
	if e164.MatchString(p) && !strings.HasPrefix(p, "+98") {
		return p, nil
	}
	return "", ErrInvalid
}
