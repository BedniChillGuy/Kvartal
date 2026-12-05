// Package auth — модуль пользователей: регистрация, вход, JWT и проверка ролей.
package auth

import "time"

// Роли пользователей.
const (
	RoleTenant   = "tenant"   // арендатор
	RoleLandlord = "landlord" // арендодатель
	RoleAdmin    = "admin"    // администратор (ФТ-18); создаётся только демо-данными, не регистрацией
)

// User — зарегистрированный пользователь. Хеш пароля никогда не попадает в JSON (НФТ-5).
type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	FullName     string    `json:"full_name"`
	Phone        string    `json:"phone"`
	Role         string    `json:"role"`
	IsBlocked    bool      `json:"is_blocked"`
	CreatedAt    time.Time `json:"created_at"`
}

// RegisterInput — данные формы регистрации.
type RegisterInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"full_name"`
	Phone    string `json:"phone"`
	Role     string `json:"role"`
}

// LoginInput — данные формы входа.
type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// AuthResult — ответ на регистрацию и вход: токен и профиль.
type AuthResult struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}
