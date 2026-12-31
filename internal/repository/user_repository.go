package repository

import (
	"auth-service/internal/domain"
	"database/sql"
	"errors"

	"github.com/lib/pq"
)

type UserRepository struct {
	DB *sql.DB
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{DB: db}
}

// Register marks the OTP as used and creates the user with an empty profile.
// Either all of it happens or none of it.
func (r *UserRepository) Register(user *domain.User, otpID int) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE otp_codes SET used = TRUE WHERE id = $1 AND used = FALSE`, otpID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrInvalidOTP
	}

	err = tx.QueryRow(`
	INSERT INTO users(phone, username, password_hash, is_phone_verified)
	VALUES($1, $2, $3, $4)
	RETURNING id, created_at
	`,
		user.Phone,
		user.Username,
		user.PasswordHash,
		user.IsPhoneVerified,
	).Scan(&user.ID, &user.CreatedAt)
	if err != nil {
		return mapUniqueViolation(err)
	}

	if _, err := tx.Exec(`
	INSERT INTO profiles(user_id, first_name, last_name, bio)
	VALUES($1, '', '', '')
	`, user.ID); err != nil {
		return err
	}

	return tx.Commit()
}

func mapUniqueViolation(err error) error {
	var pqErr *pq.Error
	if !errors.As(err, &pqErr) || pqErr.Code != "23505" {
		return err
	}
	switch pqErr.Constraint {
	case "users_phone_key":
		return domain.ErrUserExists
	case "users_username_key":
		return domain.ErrUsernameTaken
	}
	return err
}

func (r *UserRepository) FindByPhone(phone string) (*domain.User, error) {
	query := `
	SELECT id, phone, username, password_hash, is_phone_verified, created_at
	FROM users
	WHERE phone = $1
	`

	u := &domain.User{}
	err := r.DB.QueryRow(query, phone).Scan(
		&u.ID,
		&u.Phone,
		&u.Username,
		&u.PasswordHash,
		&u.IsPhoneVerified,
		&u.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	return u, nil
}

func (r *UserRepository) FindByID(id int) (*domain.User, error) {
	query := `
	SELECT id, phone, username, password_hash, is_phone_verified, created_at
	FROM users
	WHERE id = $1
	`

	u := &domain.User{}
	err := r.DB.QueryRow(query, id).Scan(
		&u.ID,
		&u.Phone,
		&u.Username,
		&u.PasswordHash,
		&u.IsPhoneVerified,
		&u.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	return u, nil
}
