package repository

import (
	"auth-service/internal/domain"
	"database/sql"
	"errors"
)

type ProfileRepository struct {
	DB *sql.DB
}

func NewProfileRepository(db *sql.DB) *ProfileRepository {
	return &ProfileRepository{DB: db}
}

func (r *ProfileRepository) GetByUserID(userID int) (*domain.Profile, error) {
	query := `
	SELECT id, user_id, first_name, last_name, bio
	FROM profiles
	WHERE user_id = $1
	`

	p := &domain.Profile{}
	err := r.DB.QueryRow(query, userID).Scan(
		&p.ID,
		&p.UserID,
		&p.FirstName,
		&p.LastName,
		&p.Bio,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	return p, nil
}

func (r *ProfileRepository) Update(profile *domain.Profile) error {
	query := `
	UPDATE profiles
	SET first_name = $1, last_name = $2, bio = $3
	WHERE user_id = $4
	`
	res, err := r.DB.Exec(query,
		profile.FirstName,
		profile.LastName,
		profile.Bio,
		profile.UserID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
