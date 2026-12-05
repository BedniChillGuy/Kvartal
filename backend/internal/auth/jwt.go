package auth

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"rental/internal/apperr"
	"rental/internal/httpx"
)

// Principal — кто выполняет запрос. Его кладёт в контекст middleware.
type Principal struct {
	UserID int64
	Role   string
}

type claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// Tokens выпускает и проверяет JWT, подписанные алгоритмом HS256.
type Tokens struct {
	secret []byte
	ttl    time.Duration
}

func NewTokens(secret string, ttl time.Duration) *Tokens {
	return &Tokens{secret: []byte(secret), ttl: ttl}
}

// Issue выпускает токен для пользователя. Срок жизни — ttl (по умолчанию 24 ч, НФТ-6).
func (t *Tokens) Issue(u User) (string, error) {
	now := time.Now()
	c := claims{
		Role: u.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(u.ID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(t.ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(t.secret)
}

// Parse проверяет подпись и срок действия токена.
func (t *Tokens) Parse(token string) (Principal, error) {
	var c claims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return t.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil {
		return Principal{}, err
	}
	id, err := strconv.ParseInt(c.Subject, 10, 64)
	if err != nil {
		return Principal{}, errors.New("некорректный subject")
	}
	return Principal{UserID: id, Role: c.Role}, nil
}

type ctxKey struct{}

// FromContext возвращает пользователя текущего запроса, если он вошёл в систему.
func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// Middleware читает заголовок Authorization: Bearer <token>.
// Запрос без заголовка проходит как гостевой; с неверным токеном — получает 401.
func (t *Tokens) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if header == "" {
			next.ServeHTTP(w, r)
			return
		}
		token, ok := strings.CutPrefix(header, "Bearer ")
		if !ok {
			httpx.WriteError(w, r, apperr.Unauthorized("ожидается заголовок Authorization: Bearer <token>"))
			return
		}
		p, err := t.Parse(token)
		if err != nil {
			httpx.WriteError(w, r, apperr.Unauthorized("сессия истекла, войдите заново"))
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, p)))
	})
}

// RequireAuth пропускает только вошедших пользователей (ФТ-3).
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := FromContext(r.Context()); !ok {
			httpx.WriteError(w, r, apperr.Unauthorized("войдите в систему"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireRole пропускает только пользователей с указанной ролью (ФТ-3).
func RequireRole(role string, next http.Handler) http.Handler {
	return RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := FromContext(r.Context())
		if p.Role != role {
			httpx.WriteError(w, r, apperr.Forbidden("действие недоступно для вашей роли"))
			return
		}
		next.ServeHTTP(w, r)
	}))
}
