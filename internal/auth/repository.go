package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var ErrUserNotFound = errors.New("user not found")

const (
	RoleAdmin   = 1
	RoleGeneral = 2
)

type User struct {
	ID           int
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
		"SELECT id, name, password, role FROM `user` WHERE name = ? LIMIT 1",
		name,
	).Scan(&user.ID, &user.Name, &user.PasswordHash, &user.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("find user by name: %w", err)
	}
	return user, nil
}

func (r *SQLUserRepository) FindPrincipalByName(ctx context.Context, name string) (Principal, error) {
	var principal Principal
	err := r.db.QueryRowContext(ctx,
		"SELECT id, name, role FROM `user` WHERE name = ? LIMIT 1",
		name,
	).Scan(&principal.ID, &principal.Username, &principal.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return Principal{}, ErrUserNotFound
	}
	if err != nil {
		return Principal{}, fmt.Errorf("find principal by name: %w", err)
	}
	return principal, nil
}

func (r *SQLUserRepository) FindPrincipalByID(ctx context.Context, id int) (Principal, error) {
	var principal Principal
	err := r.db.QueryRowContext(ctx,
		"SELECT id, name, role FROM `user` WHERE id = ? LIMIT 1",
		id,
	).Scan(&principal.ID, &principal.Username, &principal.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return Principal{}, ErrUserNotFound
	}
	if err != nil {
		return Principal{}, fmt.Errorf("find principal by ID: %w", err)
	}
	return principal, nil
}
