package auth

import (
	"context"
	"strings"
	"testing"
	"time"

	"rental/internal/apperr"
)

type fakeUsers struct {
	byEmail map[string]User
}

func (f *fakeUsers) Create(_ context.Context, u User) (User, error) {
	if _, ok := f.byEmail[u.Email]; ok {
		return User{}, apperr.Conflict("пользователь с такой почтой уже зарегистрирован")
	}
	u.ID = int64(len(f.byEmail) + 1)
	f.byEmail[u.Email] = u
	return u, nil
}

func (f *fakeUsers) ByEmail(_ context.Context, email string) (User, error) {
	u, ok := f.byEmail[email]
	if !ok {
		return User{}, apperr.NotFound("пользователь не найден")
	}
	return u, nil
}

func (f *fakeUsers) ByID(_ context.Context, id int64) (User, error) {
	for _, u := range f.byEmail {
		if u.ID == id {
			return u, nil
		}
	}
	return User{}, apperr.NotFound("пользователь не найден")
}

func newService() (*Service, *Tokens) {
	tokens := NewTokens("test-secret", time.Hour)
	return NewService(&fakeUsers{byEmail: map[string]User{}}, tokens), tokens
}

var valid = RegisterInput{Email: "Anna@Example.ru ", Password: "secret123", FullName: "Анна Смирнова", Phone: "+7 (999) 123-45-67", Role: RoleTenant}

func TestRegisterHashesPasswordAndIssuesToken(t *testing.T) {
	svc, tokens := newService()
	res, err := svc.Register(context.Background(), valid)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if res.User.Email != "anna@example.ru" {
		t.Errorf("почта должна приводиться к нижнему регистру, получено %q", res.User.Email)
	}
	if res.User.PasswordHash == valid.Password || !strings.HasPrefix(res.User.PasswordHash, "$2") {
		t.Errorf("пароль должен храниться только как хеш bcrypt (НФТ-5)")
	}
	p, err := tokens.Parse(res.Token)
	if err != nil || p.UserID != res.User.ID || p.Role != RoleTenant {
		t.Errorf("токен не соответствует пользователю: %+v, %v", p, err)
	}
}

func TestRegisterValidation(t *testing.T) {
	cases := map[string]func(*RegisterInput){
		"плохая почта":     func(in *RegisterInput) { in.Email = "anna" },
		"короткий пароль":  func(in *RegisterInput) { in.Password = "123" },
		"нет имени":        func(in *RegisterInput) { in.FullName = " " },
		"плохой телефон":   func(in *RegisterInput) { in.Phone = "звоните" },
		"неизвестная роль": func(in *RegisterInput) { in.Role = "admin" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			svc, _ := newService()
			in := valid
			mutate(&in)
			if _, err := svc.Register(context.Background(), in); apperr.KindOf(err) != apperr.KindValidation {
				t.Errorf("ожидалась ошибка валидации, получено %v", err)
			}
		})
	}
}

func TestLogin(t *testing.T) {
	svc, _ := newService()
	if _, err := svc.Register(context.Background(), valid); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(context.Background(), LoginInput{Email: "anna@example.ru", Password: "secret123"}); err != nil {
		t.Errorf("вход с верным паролем: %v", err)
	}
	for _, in := range []LoginInput{
		{Email: "anna@example.ru", Password: "wrong-pass"},
		{Email: "nobody@example.ru", Password: "secret123"},
	} {
		if _, err := svc.Login(context.Background(), in); apperr.KindOf(err) != apperr.KindUnauthorized {
			t.Errorf("ожидалась ошибка 401 для %s, получено %v", in.Email, err)
		}
	}
}

func TestExpiredAndForeignTokensRejected(t *testing.T) {
	expired := NewTokens("test-secret", -time.Minute)
	token, _ := expired.Issue(User{ID: 1, Role: RoleTenant})
	if _, err := NewTokens("test-secret", time.Hour).Parse(token); err == nil {
		t.Errorf("просроченный токен должен отклоняться (НФТ-6)")
	}
	foreign, _ := NewTokens("other-secret", time.Hour).Issue(User{ID: 1, Role: RoleTenant})
	if _, err := NewTokens("test-secret", time.Hour).Parse(foreign); err == nil {
		t.Errorf("токен с чужой подписью должен отклоняться")
	}
}
