package repository

import (
	"auth-service/internal/domain"
	"database/sql"
	"errors"
	"time"
)

type OTPRepository struct {
	DB *sql.DB
}

func NewOTPRepository(db *sql.DB) *OTPRepository {
	return &OTPRepository{DB: db}
}

// Save stores a new code, or returns domain.ErrTooManyRequests if the phone
// number has reached its limits.
func (r *OTPRepository) Save(phone, code string, expiresAt time.Time, limits domain.OTPLimits) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Serialize requests for the same phone, so that parallel ones cannot all
	// pass the check below.
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext($1))`, phone); err != nil {
		return err
	}

	var inCooldown, inWindow int
	err = tx.QueryRow(`
	SELECT
		COUNT(*) FILTER (WHERE created_at > NOW() - make_interval(secs => $2)),
		COUNT(*) FILTER (WHERE created_at > NOW() - make_interval(secs => $3))
	FROM otp_codes
	WHERE phone = $1
	`, phone, limits.Cooldown.Seconds(), limits.Window.Seconds()).Scan(&inCooldown, &inWindow)
	if err != nil {
		return err
	}
	if inCooldown > 0 || inWindow >= limits.MaxPerWindow {
		return domain.ErrTooManyRequests
	}

	if _, err := tx.Exec(`
	INSERT INTO otp_codes(phone, code, expires_at, used)
	VALUES($1, $2, $3, FALSE)
	`, phone, code, expiresAt); err != nil {
		return err
	}

	return tx.Commit()
}

// ConsumeAttempt returns the newest code of a phone number and counts one
// attempt against it. Counting and reading are a single statement, so parallel
// guesses cannot exceed maxAttempts. Older codes are never returned. It returns
// domain.ErrNotFound if the newest code is used or out of attempts.
func (r *OTPRepository) ConsumeAttempt(phone string, maxAttempts int) (*domain.OTPCode, error) {
	query := `
	UPDATE otp_codes
	SET attempts = attempts + 1
	WHERE id = (SELECT id FROM otp_codes WHERE phone = $1 ORDER BY id DESC LIMIT 1)
		AND used = FALSE
		AND attempts < $2
	RETURNING id, phone, code, expires_at, used, attempts, created_at
	`

	o := &domain.OTPCode{}
	err := r.DB.QueryRow(query, phone, maxAttempts).Scan(
		&o.ID,
		&o.Phone,
		&o.Code,
		&o.ExpiresAt,
		&o.Used,
		&o.Attempts,
		&o.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	return o, nil
}
