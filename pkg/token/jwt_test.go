package token

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const secret = "test-secret"

func TestRoundTrip(t *testing.T) {
	tok, err := GenerateJWT(7, "+989121234567", secret)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ParseJWT(tok, secret)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != 7 || claims.Phone != "+989121234567" {
		t.Errorf("unexpected claims: %+v", claims)
	}
}

func TestParseRejects(t *testing.T) {
	sign := func(method jwt.SigningMethod, key any, expires *jwt.NumericDate) string {
		t.Helper()
		s, err := jwt.NewWithClaims(method, Claims{
			UserID:           7,
			RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: expires},
		}).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	future := jwt.NewNumericDate(time.Now().Add(time.Hour))
	past := jwt.NewNumericDate(time.Now().Add(-time.Hour))

	for name, tok := range map[string]string{
		"garbage":         "not-a-token",
		"wrong secret":    sign(jwt.SigningMethodHS256, []byte("other"), future),
		"expired":         sign(jwt.SigningMethodHS256, []byte(secret), past),
		"no expiry":       sign(jwt.SigningMethodHS256, []byte(secret), nil),
		"alg none":        sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, future),
		"other algorithm": sign(jwt.SigningMethodHS512, []byte(secret), future),
	} {
		if _, err := ParseJWT(tok, secret); err == nil {
			t.Errorf("%s: token accepted", name)
		}
	}
}
