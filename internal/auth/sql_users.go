package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var ErrUserNotFound = errors.New("user not found")

type User struct {
	Name         string
	PasswordHash string
	Role         int
}

type UserRepository interface {
	FindByName(ctx context.Context, name string) (User, error)
}

type SQLUserRepository struct {
	db *sql.DB
}

func NewSQLUserRepository(db *sql.DB) *SQLUserRepository {
	return &SQLUserRepository{db: db}
}

func (r *SQLUserRepository) FindByName(ctx context.Context, name string) (User, error) {
	var user User
	err := r.db.QueryRowContext(ctx,
		"SELECT name, password, role FROM `user` WHERE name = ? LIMIT 1",
		name,
	).Scan(&user.Name, &user.PasswordHash, &user.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("find user by name: %w", err)
	}
	return user, nil
}
