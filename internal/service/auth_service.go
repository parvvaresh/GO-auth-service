package service

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"time"

	"auth-service/internal/domain"
	"auth-service/pkg/otp"
	"auth-service/pkg/password"
	"auth-service/pkg/phone"
	"auth-service/pkg/token"
)

const (
	otpTTL         = 2 * time.Minute
	otpMaxAttempts = 5
)

var otpLimits = domain.OTPLimits{
	Cooldown:     time.Minute,
	Window:       time.Hour,
	MaxPerWindow: 5,
}

type UserRepository interface {
	Register(user *domain.User, otpID int) error
	FindByPhone(phone string) (*domain.User, error)
}

type OTPRepository interface {
	Save(phone, code string, expiresAt time.Time, limits domain.OTPLimits) error
	ConsumeAttempt(phone string, maxAttempts int) (*domain.OTPCode, error)
}

type SMSSender interface {
	Send(phone string, message string) error
}

type AuthService struct {
	UserRepo  UserRepository
	OTPRepo   OTPRepository
	SMSSender SMSSender
	JWTSecret string
}

func NewAuthService(
	userRepo UserRepository,
	otpRepo OTPRepository,
	smsSender SMSSender,
	jwtSecret string,
) *AuthService {
	return &AuthService{
		UserRepo:  userRepo,
		OTPRepo:   otpRepo,
		SMSSender: smsSender,
		JWTSecret: jwtSecret,
	}
}

func (s *AuthService) SendOTP(rawPhone string) error {
	phoneNumber, err := phone.Normalize(rawPhone)
	if err != nil {
		return domain.ErrInvalidPhone
	}

	code, err := otp.Generate()
	if err != nil {
		return err
	}

	if err := s.OTPRepo.Save(phoneNumber, code, time.Now().Add(otpTTL), otpLimits); err != nil {
		return err
	}

	return s.SMSSender.Send(phoneNumber, fmt.Sprintf("Your OTP code is: %s", code))
}

func (s *AuthService) Register(rawPhone, code, username, rawPassword string) (string, *domain.User, error) {
	phoneNumber, err := phone.Normalize(rawPhone)
	if err != nil {
		return "", nil, domain.ErrInvalidPhone
	}
	if len(rawPassword) > password.MaxBytes {
		return "", nil, domain.ErrPasswordTooLong
	}

	// The OTP comes first: whether a number is registered is only revealed to
	// whoever holds that phone.
	otpRow, err := s.OTPRepo.ConsumeAttempt(phoneNumber, otpMaxAttempts)
	if errors.Is(err, domain.ErrNotFound) {
		return "", nil, domain.ErrInvalidOTP
	}
	if err != nil {
		return "", nil, err
	}
	if subtle.ConstantTimeCompare([]byte(otpRow.Code), []byte(code)) != 1 {
		return "", nil, domain.ErrInvalidOTP
	}
	if time.Now().After(otpRow.ExpiresAt) {
		return "", nil, domain.ErrOTPExpired
	}

	hashed, err := password.Hash(rawPassword)
	if err != nil {
		return "", nil, err
	}

	user := &domain.User{
		Phone:           phoneNumber,
		Username:        username,
		PasswordHash:    hashed,
		IsPhoneVerified: true,
	}

	// A taken phone or username is reported by the unique constraints.
	if err := s.UserRepo.Register(user, otpRow.ID); err != nil {
		return "", nil, err
	}

	jwtToken, err := token.GenerateJWT(user.ID, user.Phone, s.JWTSecret)
	if err != nil {
		return "", nil, err
	}

	return jwtToken, user, nil
}

func (s *AuthService) Login(rawPhone, rawPassword string) (string, *domain.User, error) {
	phoneNumber, err := phone.Normalize(rawPhone)
	if err != nil {
		return "", nil, domain.ErrInvalidPhone
	}

	user, err := s.UserRepo.FindByPhone(phoneNumber)
	if errors.Is(err, domain.ErrNotFound) {
		return "", nil, domain.ErrInvalidCredentials
	}
	if err != nil {
		return "", nil, err
	}

	if err := password.Check(user.PasswordHash, rawPassword); err != nil {
		return "", nil, domain.ErrInvalidCredentials
	}

	jwtToken, err := token.GenerateJWT(user.ID, user.Phone, s.JWTSecret)
	if err != nil {
		return "", nil, err
	}

	return jwtToken, user, nil
}
