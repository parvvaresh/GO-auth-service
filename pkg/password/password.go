package password

import (
	"errors"

	"golang.org/x/crypto/bcrypt"
)

// MaxBytes is the longest input bcrypt accepts. It counts bytes, not
// characters: a Persian letter takes two.
const MaxBytes = 72

var ErrTooLong = errors.New("password is too long")

func Hash(raw string) (string, error) {
	if len(raw) > MaxBytes {
		return "", ErrTooLong
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(raw), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashed), nil
}

func Check(hash string, raw string) error {
	if len(raw) > MaxBytes {
		return ErrTooLong
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(raw))
}
