package users

import (
	"context"
	"errors"
	"testing"

	"hms/internal/auth"

	"golang.org/x/crypto/bcrypt"
)

type serviceRepository struct {
	createdName         string
	createdPasswordHash string
	createdRole         int
	createdActorID      int
	updatedPasswordHash *string
	updatedRole         int
	updatedActorID      int
}

func (r *serviceRepository) List(context.Context) ([]User, error) {
	return []User{{ID: 1, Name: "admin", Role: auth.RoleAdmin}}, nil
}

func (r *serviceRepository) Get(_ context.Context, id int) (User, error) {
	return User{ID: id, Name: "admin", Role: auth.RoleAdmin}, nil
}

func (r *serviceRepository) Create(_ context.Context, name, passwordHash string, role, actorID int) (User, error) {
	r.createdName = name
	r.createdPasswordHash = passwordHash
	r.createdRole = role
	r.createdActorID = actorID
	return User{ID: 7, Name: name, Role: role, CreatedBy: actorID, UpdatedBy: actorID}, nil
}

func (r *serviceRepository) Update(_ context.Context, id int, name string, passwordHash *string, role, _ int, actorID int) (User, error) {
	r.updatedPasswordHash = passwordHash
	r.updatedRole = role
	r.updatedActorID = actorID
	return User{ID: id, Name: name, Role: role, UpdatedBy: actorID}, nil
}

func TestServiceCreateDefaultsRoleAndStoresSpringBCryptEncoding(t *testing.T) {
	repository := &serviceRepository{}
	service := NewService(repository)

	created, err := service.Create(context.Background(), "new-user", "secret123", "", 4)
	if err != nil {
		t.Fatal(err)
	}
	if repository.createdRole != auth.RoleGeneral || created.Role != auth.RoleGeneral {
		t.Fatalf("role = %d, want GENERAL (%d)", repository.createdRole, auth.RoleGeneral)
	}
	if repository.createdActorID != 4 || created.CreatedBy != 4 || created.UpdatedBy != 4 {
		t.Fatalf("audit user = %+v, want actor ID 4", created)
	}
	hash, ok := trimBcryptPrefix(repository.createdPasswordHash)
	if !ok {
		t.Fatalf("stored hash %q does not have Spring {bcrypt} prefix", repository.createdPasswordHash)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("secret123")); err != nil {
		t.Fatalf("stored password hash does not match: %v", err)
	}
}

func TestServiceUpdateLeavesPasswordUnchangedWhenOmitted(t *testing.T) {
	repository := &serviceRepository{}
	service := NewService(repository)

	updated, err := service.Update(context.Background(), 7, "updated", "", "ADMIN", 2, 4)
	if err != nil {
		t.Fatal(err)
	}
	if repository.updatedPasswordHash != nil {
		t.Fatalf("password hash = %v, want nil for unchanged password", *repository.updatedPasswordHash)
	}
	if repository.updatedRole != auth.RoleAdmin || repository.updatedActorID != 4 || updated.UpdatedBy != 4 {
		t.Fatalf("updated user = %+v; role=%d actor=%d", updated, repository.updatedRole, repository.updatedActorID)
	}
}

func TestServiceRejectsInvalidRoleAndPassword(t *testing.T) {
	service := NewService(&serviceRepository{})

	tests := []struct {
		name string
		call func() error
	}{
		{
			name: "invalid role",
			call: func() error {
				_, err := service.Create(context.Background(), "new-user", "secret123", "ROOT", 4)
				return err
			},
		},
		{
			name: "invalid password",
			call: func() error {
				_, err := service.Create(context.Background(), "new-user", "bad!", "GENERAL", 4)
				return err
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.call(); !errors.Is(err, ErrInvalidUser) {
				t.Fatalf("error = %v, want ErrInvalidUser", err)
			}
		})
	}
}

func trimBcryptPrefix(encoded string) (string, bool) {
	const prefix = "{bcrypt}"
	if len(encoded) < len(prefix) || encoded[:len(prefix)] != prefix {
		return "", false
	}
	return encoded[len(prefix):], true
}
