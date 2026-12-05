package auth

import (
	"context"
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"rental/internal/apperr"
)

// userStore — то, что сервису нужно от хранилища. Интерфейс позволяет
// подменить базу данных в модульных тестах.
type userStore interface {
	Create(ctx context.Context, u User) (User, error)
	ByEmail(ctx context.Context, email string) (User, error)
	ByID(ctx context.Context, id int64) (User, error)
}

// Service — бизнес-логика регистрации и входа.
type Service struct {
	users  userStore
	tokens *Tokens
}

func NewService(users userStore, tokens *Tokens) *Service {
	return &Service{users: users, tokens: tokens}
}

// Register создаёт пользователя и сразу выдаёт токен (ФТ-1).
func (s *Service) Register(ctx context.Context, in RegisterInput) (AuthResult, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.FullName = strings.TrimSpace(in.FullName)
	in.Phone = strings.TrimSpace(in.Phone)

	if _, err := mail.ParseAddress(in.Email); err != nil || !strings.Contains(in.Email, "@") {
		return AuthResult{}, apperr.Invalid("укажите корректную электронную почту")
	}
	if utf8.RuneCountInString(in.Password) < 8 {
		return AuthResult{}, apperr.Invalid("пароль должен содержать не менее 8 символов")
	}
	if len(in.Password) > 72 { // ограничение алгоритма bcrypt
		return AuthResult{}, apperr.Invalid("пароль слишком длинный")
	}
	if n := utf8.RuneCountInString(in.FullName); n < 2 || n > 100 {
		return AuthResult{}, apperr.Invalid("укажите имя и фамилию")
	}
	if !validPhone(in.Phone) {
		return AuthResult{}, apperr.Invalid("укажите телефон, например +7 999 123-45-67")
	}
	if in.Role != RoleTenant && in.Role != RoleLandlord {
		return AuthResult{}, apperr.Invalid("выберите роль: арендатор или арендодатель")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return AuthResult{}, err
	}
	u, err := s.users.Create(ctx, User{
		Email: in.Email, PasswordHash: string(hash), FullName: in.FullName, Phone: in.Phone, Role: in.Role,
	})
	if err != nil {
		return AuthResult{}, err
	}
	return s.result(u)
}

// Login проверяет почту и пароль и выдаёт токен (ФТ-2).
func (s *Service) Login(ctx context.Context, in LoginInput) (AuthResult, error) {
	wrong := apperr.Unauthorized("неверная почта или пароль")
	u, err := s.users.ByEmail(ctx, strings.ToLower(strings.TrimSpace(in.Email)))
	if apperr.KindOf(err) == apperr.KindNotFound {
		return AuthResult{}, wrong
	}
	if err != nil {
		return AuthResult{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Password)) != nil {
		return AuthResult{}, wrong
	}
	if u.IsBlocked {
		return AuthResult{}, apperr.Forbidden("аккаунт заблокирован администратором")
	}
	return s.result(u)
}

// Me возвращает профиль текущего пользователя.
func (s *Service) Me(ctx context.Context, p Principal) (User, error) {
	return s.users.ByID(ctx, p.UserID)
}

func (s *Service) result(u User) (AuthResult, error) {
	token, err := s.tokens.Issue(u)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{Token: token, User: u}, nil
}

// validPhone принимает номер с любыми разделителями, если в нём от 10 до 15 цифр.
func validPhone(phone string) bool {
	digits := 0
	for _, r := range phone {
		switch {
		case unicode.IsDigit(r):
			digits++
		case strings.ContainsRune("+-() ", r):
		default:
			return false
		}
	}
	return digits >= 10 && digits <= 15
}
