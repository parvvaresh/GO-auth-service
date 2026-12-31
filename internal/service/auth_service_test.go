package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"auth-service/internal/domain"
	"auth-service/pkg/password"
	"auth-service/pkg/token"
)

const (
	testPhone  = "+989121234567"
	testSecret = "test-secret"
)

var errDB = errors.New("connection refused")

type fakeUsers struct {
	user        *domain.User
	findErr     error
	registerErr error
	registered  *domain.User
	usedOTP     int
}

func (f *fakeUsers) Register(u *domain.User, otpID int) error {
	if f.registerErr != nil {
		return f.registerErr
	}
	u.ID = 42
	f.registered, f.usedOTP = u, otpID
	return nil
}

func (f *fakeUsers) FindByPhone(phone string) (*domain.User, error) {
	if f.findErr != nil {
		return nil, f.findErr
	}
	if f.user == nil || f.user.Phone != phone {
		return nil, domain.ErrNotFound
	}
	return f.user, nil
}

type fakeOTPs struct {
	row               *domain.OTPCode
	saveErr, err      error
	savedPhone, saved string
	savedExpiry       time.Time
	consumed          int
}

func (f *fakeOTPs) Save(phone, code string, expiresAt time.Time, _ domain.OTPLimits) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.savedPhone, f.saved, f.savedExpiry = phone, code, expiresAt
	return nil
}

func (f *fakeOTPs) ConsumeAttempt(phone string, _ int) (*domain.OTPCode, error) {
	f.consumed++
	if f.err != nil {
		return nil, f.err
	}
	if f.row == nil || f.row.Phone != phone {
		return nil, domain.ErrNotFound
	}
	return f.row, nil
}

type fakeSMS struct{ phone, message string }

func (f *fakeSMS) Send(phone, message string) error {
	f.phone, f.message = phone, message
	return nil
}

func activeOTP() *domain.OTPCode {
	return &domain.OTPCode{ID: 5, Phone: testPhone, Code: "123456", ExpiresAt: time.Now().Add(time.Minute)}
}

func TestSendOTP(t *testing.T) {
	otps, sms := &fakeOTPs{}, &fakeSMS{}
	s := NewAuthService(&fakeUsers{}, otps, sms, testSecret)

	if err := s.SendOTP("09121234567"); err != nil {
		t.Fatal(err)
	}
	if otps.savedPhone != testPhone || sms.phone != testPhone {
		t.Errorf("phone not normalized: saved %q, sent to %q", otps.savedPhone, sms.phone)
	}
	if len(otps.saved) != 6 || !strings.Contains(sms.message, otps.saved) {
		t.Errorf("message %q does not contain the saved code %q", sms.message, otps.saved)
	}
	if left := time.Until(otps.savedExpiry); left <= time.Minute || left > otpTTL {
		t.Errorf("code expires in %v, want about %v", left, otpTTL)
	}
}

func TestSendOTPLimitedSendsNoSMS(t *testing.T) {
	sms := &fakeSMS{}
	s := NewAuthService(&fakeUsers{}, &fakeOTPs{saveErr: domain.ErrTooManyRequests}, sms, testSecret)

	if err := s.SendOTP(testPhone); !errors.Is(err, domain.ErrTooManyRequests) {
		t.Fatalf("err = %v, want ErrTooManyRequests", err)
	}
	if sms.message != "" {
		t.Error("an SMS was sent despite the limit")
	}
}

func TestRegister(t *testing.T) {
	users := &fakeUsers{}
	s := NewAuthService(users, &fakeOTPs{row: activeOTP()}, &fakeSMS{}, testSecret)

	tok, user, err := s.Register("09121234567", "123456", "alice", "secret123")
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != 42 || user.Phone != testPhone || !user.IsPhoneVerified || users.usedOTP != 5 {
		t.Errorf("unexpected result: user %+v, otp %d", user, users.usedOTP)
	}
	if password.Check(users.registered.PasswordHash, "secret123") != nil {
		t.Error("stored hash does not match the password")
	}
	claims, err := token.ParseJWT(tok, testSecret)
	if err != nil || claims.UserID != 42 {
		t.Errorf("claims = %+v, err = %v", claims, err)
	}
}

func TestRegisterErrors(t *testing.T) {
	expired := activeOTP()
	expired.ExpiresAt = time.Now().Add(-time.Second)

	tests := []struct {
		name                  string
		phone, code, password string
		users                 *fakeUsers
		otps                  *fakeOTPs
		want                  error
	}{
		{"bad phone", "abcdefghij", "123456", "secret123", &fakeUsers{}, &fakeOTPs{}, domain.ErrInvalidPhone},
		{"long password", testPhone, "123456", strings.Repeat("a", 73), &fakeUsers{}, &fakeOTPs{row: activeOTP()}, domain.ErrPasswordTooLong},
		{"no active code", testPhone, "123456", "secret123", &fakeUsers{}, &fakeOTPs{}, domain.ErrInvalidOTP},
		{"wrong code", testPhone, "000000", "secret123", &fakeUsers{}, &fakeOTPs{row: activeOTP()}, domain.ErrInvalidOTP},
		{"expired code", testPhone, "123456", "secret123", &fakeUsers{}, &fakeOTPs{row: expired}, domain.ErrOTPExpired},
		{"otp db error", testPhone, "123456", "secret123", &fakeUsers{}, &fakeOTPs{err: errDB}, errDB},
		{"phone taken", testPhone, "123456", "secret123", &fakeUsers{registerErr: domain.ErrUserExists}, &fakeOTPs{row: activeOTP()}, domain.ErrUserExists},
		{"username taken", testPhone, "123456", "secret123", &fakeUsers{registerErr: domain.ErrUsernameTaken}, &fakeOTPs{row: activeOTP()}, domain.ErrUsernameTaken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewAuthService(tt.users, tt.otps, &fakeSMS{}, testSecret)
			tok, _, err := s.Register(tt.phone, tt.code, "alice", tt.password)
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			if tok != "" || tt.users.registered != nil {
				t.Error("a user or token was created")
			}
		})
	}
}

func TestLogin(t *testing.T) {
	hash, err := password.Hash("secret123")
	if err != nil {
		t.Fatal(err)
	}
	stored := &domain.User{ID: 9, Phone: testPhone, PasswordHash: hash}

	tests := []struct {
		name, phone, password string
		users                 *fakeUsers
		want                  error
	}{
		{"ok", testPhone, "secret123", &fakeUsers{user: stored}, nil},
		{"ok with local phone form", "09121234567", "secret123", &fakeUsers{user: stored}, nil},
		{"wrong password", testPhone, "nope-nope", &fakeUsers{user: stored}, domain.ErrInvalidCredentials},
		{"unknown user", testPhone, "secret123", &fakeUsers{}, domain.ErrInvalidCredentials},
		{"bad phone", "abcdefghij", "secret123", &fakeUsers{}, domain.ErrInvalidPhone},
		{"db error", testPhone, "secret123", &fakeUsers{findErr: errDB}, errDB},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewAuthService(tt.users, &fakeOTPs{}, &fakeSMS{}, testSecret)
			tok, _, err := s.Login(tt.phone, tt.password)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if tt.want != nil {
				if tok != "" {
					t.Error("a token was returned with an error")
				}
				return
			}
			if claims, err := token.ParseJWT(tok, testSecret); err != nil || claims.UserID != 9 {
				t.Errorf("claims = %+v, err = %v", claims, err)
			}
		})
	}
}
