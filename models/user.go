package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
)

type UserRole string

const (
	RoleAdmin UserRole = "admin"
	RoleUser  UserRole = "user"
)

func (r UserRole) IsAdmin() bool {
	return r == RoleAdmin
}

type User struct {
	model.Model

	ID            int64     `json:"id"`
	Username      string    `json:"username"`
	Email         string    `json:"email"`
	Password      string    `json:"-"`
	Role          UserRole  `json:"role" db:",default"`
	RememberToken *string   `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	return u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

func (u User) IsAdmin() bool {
	return u.Role.IsAdmin()
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}

func ViewAnyUser() auth.Ability[User] {
	return func(_ context.Context, _ *User) error {
		return nil
	}
}

func CreateUser() auth.Ability[User] {
	return func(_ context.Context, actor *User) error {
		return requireAdmin(actor)
	}
}

func UpdateUser(_ *User) auth.Ability[User] {
	return func(_ context.Context, actor *User) error {
		return requireAdmin(actor)
	}
}

func SetUserRole(target *User, newRole UserRole) auth.Ability[User] {
	return func(_ context.Context, actor *User) error {
		if err := requireAdmin(actor); err != nil {
			return err
		}

		if actor.ID == target.ID && newRole != RoleAdmin {
			return auth.Deny("You cannot remove your own admin role")
		}

		return nil
	}
}

func DeleteUser(target *User) auth.Ability[User] {
	return func(_ context.Context, actor *User) error {
		if err := requireAdmin(actor); err != nil {
			return err
		}

		if actor.ID == target.ID {
			return auth.Deny("You cannot delete your own account")
		}

		return nil
	}
}

func requireAdmin(actor *User) error {
	if actor.IsAdmin() {
		return nil
	}

	return auth.Deny("Only administrators can manage users")
}
