package domain

import "time"

type OTPCode struct {
	ID        int
	Phone     string
	Code      string
	ExpiresAt time.Time
	Used      bool
	Attempts  int
	CreatedAt time.Time
}

// OTPLimits bounds how often a code can be requested for one phone number.
type OTPLimits struct {
	Cooldown     time.Duration // minimum gap between two codes
	Window       time.Duration // period MaxPerWindow applies to
	MaxPerWindow int
}
