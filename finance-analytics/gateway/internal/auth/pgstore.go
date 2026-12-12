package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

const uniqueViolation = "23505"

type PgStore struct {
	db *sql.DB
}

func NewPgStore(db *sql.DB) *PgStore {
	return &PgStore{db: db}
}

func (s *PgStore) Create(
	ctx context.Context,
	username, passwordHash string,
) (User, error) {
	user := User{Username: username, PasswordHash: passwordHash}

	err := s.db.QueryRowContext(
		ctx,
		`INSERT INTO users (username, password_hash)
 VALUES ($1, $2)
 RETURNING id`,
		username,
		passwordHash,
	).Scan(&user.ID)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return User{}, ErrUserExists
	}

	if err != nil {
		return User{}, fmt.Errorf("insert user: %w", err)
	}

	return user, nil
}

func (s *PgStore) FindByUsername(
	ctx context.Context,
	username string,
) (User, error) {
	var user User

	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, username, password_hash
 FROM users
 WHERE username = $1`,
		username,
	).Scan(&user.ID, &user.Username, &user.PasswordHash)

	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUserNotFound
	}

	if err != nil {
		return User{}, fmt.Errorf("select user: %w", err)
	}

	return user, nil
}
