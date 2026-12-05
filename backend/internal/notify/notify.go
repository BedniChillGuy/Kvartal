// Package notify — уведомления пользователей внутри сайта (ФТ-17).
// Другие модули зависят только от интерфейса Notifier, а не от этого пакета целиком.
package notify

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"rental/internal/auth"
	"rental/internal/httpx"
)

// Notifier отправляет уведомление пользователю. Ошибка отправки не должна ломать
// основное действие (заявка уже подана, договор уже создан), поэтому метод ничего не возвращает.
type Notifier interface {
	Notify(ctx context.Context, userID int64, text, link string)
}

// Nop — «пустой» Notifier для модульных тестов.
type Nop struct{}

func (Nop) Notify(context.Context, int64, string, string) {}

// Notification — одно уведомление.
type Notification struct {
	ID        int64     `json:"id"`
	Text      string    `json:"text"`
	Link      string    `json:"link"`
	IsRead    bool      `json:"is_read"`
	CreatedAt time.Time `json:"created_at"`
}

// Store хранит уведомления в PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) Notify(ctx context.Context, userID int64, text, link string) {
	if _, err := s.pool.Exec(ctx, `INSERT INTO notifications (user_id, text, link) VALUES ($1, $2, $3)`,
		userID, text, link); err != nil {
		slog.Warn("не удалось сохранить уведомление", "user", userID, "err", err)
	}
}

// List возвращает последние 50 уведомлений и число непрочитанных.
func (s *Store) List(ctx context.Context, userID int64) ([]Notification, int, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, text, link, is_read, created_at FROM notifications
		WHERE user_id = $1 ORDER BY created_at DESC, id DESC LIMIT 50`, userID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []Notification{}
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.Text, &n.Link, &n.IsRead, &n.CreatedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, n)
	}
	var unread int
	err = s.pool.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE user_id = $1 AND NOT is_read`, userID).Scan(&unread)
	return items, unread, err
}

func (s *Store) ReadAll(ctx context.Context, userID int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE notifications SET is_read = TRUE WHERE user_id = $1 AND NOT is_read`, userID)
	return err
}

// List — GET /api/notifications
func (s *Store) ListHandler(w http.ResponseWriter, r *http.Request) error {
	user, _ := auth.FromContext(r.Context())
	items, unread, err := s.List(r.Context(), user.UserID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "unread": unread})
	return nil
}

// ReadAllHandler — POST /api/notifications/read
func (s *Store) ReadAllHandler(w http.ResponseWriter, r *http.Request) error {
	user, _ := auth.FromContext(r.Context())
	if err := s.ReadAll(r.Context(), user.UserID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
