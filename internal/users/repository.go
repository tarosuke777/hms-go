package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrNameAlreadyExists = errors.New("user name already exists")
	ErrUserNotFound      = errors.New("user not found")
	ErrVersionConflict   = errors.New("user version conflict")
)

type User struct {
	ID        int
	Name      string
	Role      int
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy int
	UpdatedBy int
	Version   int
}

type Repository interface {
	List(ctx context.Context) ([]User, error)
	Get(ctx context.Context, id int) (User, error)
	Create(ctx context.Context, name, passwordHash string, role, actorID int) (User, error)
	Update(ctx context.Context, id int, name string, passwordHash *string, role, version, actorID int) (User, error)
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) List(ctx context.Context) ([]User, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, role, created_at, updated_at, created_by, updated_by, version
		FROM `+"`user`"+`
		ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	users := make([]User, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate users: %w", err)
	}
	return users, nil
}

func (r *SQLRepository) Get(ctx context.Context, id int) (User, error) {
	user, err := findUser(ctx, r.db, id)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("find user by ID: %w", err)
	}
	return user, nil
}

func (r *SQLRepository) Create(ctx context.Context, name, passwordHash string, role, actorID int) (User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, fmt.Errorf("begin create user: %w", err)
	}
	defer tx.Rollback()

	if err := ensureNameAvailable(ctx, tx, name, 0); err != nil {
		return User{}, err
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO `+"`user`"+`
			(name, password, role, created_at, updated_at, created_by, updated_by, version)
		VALUES (?, ?, ?, CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6), ?, ?, 0)`,
		name, passwordHash, role, actorID, actorID)
	if err != nil {
		return User{}, fmt.Errorf("insert user: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return User{}, fmt.Errorf("get inserted user ID: %w", err)
	}
	user, err := findUser(ctx, tx, int(id))
	if err != nil {
		return User{}, fmt.Errorf("load inserted user: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return User{}, fmt.Errorf("commit create user: %w", err)
	}
	return user, nil
}

func (r *SQLRepository) Update(ctx context.Context, id int, name string, passwordHash *string, role, version, actorID int) (User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, fmt.Errorf("begin update user: %w", err)
	}
	defer tx.Rollback()

	if err := ensureNameAvailable(ctx, tx, name, id); err != nil {
		return User{}, err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE `+"`user`"+`
		SET name = ?, password = COALESCE(?, password), role = ?,
		    updated_at = CURRENT_TIMESTAMP(6), updated_by = ?, version = version + 1
		WHERE id = ? AND version = ?`,
		name, passwordHash, role, actorID, id, version)
	if err != nil {
		return User{}, fmt.Errorf("update user: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return User{}, fmt.Errorf("read updated user count: %w", err)
	}
	if affected == 0 {
		var currentVersion int
		err := tx.QueryRowContext(ctx, "SELECT version FROM `user` WHERE id = ?", id).Scan(&currentVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrUserNotFound
		}
		if err != nil {
			return User{}, fmt.Errorf("check user version: %w", err)
		}
		return User{}, ErrVersionConflict
	}
	user, err := findUser(ctx, tx, id)
	if err != nil {
		return User{}, fmt.Errorf("load updated user: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return User{}, fmt.Errorf("commit update user: %w", err)
	}
	return user, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func ensureNameAvailable(ctx context.Context, tx *sql.Tx, name string, exceptID int) error {
	var existingID int
	err := tx.QueryRowContext(ctx,
		"SELECT id FROM `user` WHERE name = ? AND id <> ? LIMIT 1",
		name,
		exceptID,
	).Scan(&existingID)
	if err == nil {
		return ErrNameAlreadyExists
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("check user name: %w", err)
	}
	return nil
}

func findUser(ctx context.Context, queryer queryRower, id int) (User, error) {
	row := queryer.QueryRowContext(ctx, `
		SELECT id, name, role, created_at, updated_at, created_by, updated_by, version
		FROM `+"`user`"+`
		WHERE id = ?`, id)
	return scanUser(row)
}

func scanUser(row rowScanner) (User, error) {
	var user User
	err := row.Scan(
		&user.ID,
		&user.Name,
		&user.Role,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.CreatedBy,
		&user.UpdatedBy,
		&user.Version,
	)
	return user, err
}
