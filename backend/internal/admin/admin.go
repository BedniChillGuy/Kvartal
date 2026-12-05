// Package admin — панель администратора (ФТ-18): статистика, блокировка пользователей,
// модерация объявлений.
package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"rental/internal/apperr"
	"rental/internal/auth"
	"rental/internal/httpx"
	"rental/internal/notify"
)

// Stats — сводка по системе.
type Stats struct {
	Tenants           int `json:"tenants"`
	Landlords         int `json:"landlords"`
	PropertiesActive  int `json:"properties_active"`
	PropertiesTotal   int `json:"properties_total"`
	PhotosTotal       int `json:"photos_total"`
	ApplicationsTotal int `json:"applications_total"`
	ApplicationsOpen  int `json:"applications_open"`
	LeasesActive      int `json:"leases_active"`
	PaymentsOverdue   int `json:"payments_overdue"`
	PaidThisMonth     int `json:"paid_this_month"` // ₽, отмеченные оплаты за текущий месяц
	MaintenanceOpen   int `json:"maintenance_open"`
	ReviewsTotal      int `json:"reviews_total"`
}

// UserRow — пользователь в списке администратора.
type UserRow struct {
	ID         int64     `json:"id"`
	Email      string    `json:"email"`
	FullName   string    `json:"full_name"`
	Phone      string    `json:"phone"`
	Role       string    `json:"role"`
	IsBlocked  bool      `json:"is_blocked"`
	CreatedAt  time.Time `json:"created_at"`
	Properties int       `json:"properties"`
	Leases     int       `json:"leases"`
}

// Admin объединяет хранилище и обработчики: логика здесь простая, отдельный сервисный слой не нужен.
type Admin struct {
	pool   *pgxpool.Pool
	notify notify.Notifier
}

func New(pool *pgxpool.Pool, notifier notify.Notifier) *Admin {
	return &Admin{pool: pool, notify: notifier}
}

// Stats — GET /api/admin/stats
func (a *Admin) Stats(w http.ResponseWriter, r *http.Request) error {
	var s Stats
	err := a.pool.QueryRow(r.Context(), `SELECT
		(SELECT count(*) FROM users WHERE role = 'tenant'),
		(SELECT count(*) FROM users WHERE role = 'landlord'),
		(SELECT count(*) FROM properties WHERE is_active),
		(SELECT count(*) FROM properties),
		(SELECT count(*) FROM property_photos),
		(SELECT count(*) FROM applications),
		(SELECT count(*) FROM applications WHERE status = 'pending'),
		(SELECT count(*) FROM leases WHERE end_date >= current_date),
		(SELECT count(*) FROM payments WHERE paid_at IS NULL AND due_date < current_date),
		(SELECT coalesce(sum(amount), 0) FROM payments WHERE paid_at >= date_trunc('month', now())),
		(SELECT count(*) FROM maintenance_requests WHERE status <> 'done'),
		(SELECT count(*) FROM reviews)`).Scan(&s.Tenants, &s.Landlords, &s.PropertiesActive, &s.PropertiesTotal,
		&s.PhotosTotal, &s.ApplicationsTotal, &s.ApplicationsOpen, &s.LeasesActive, &s.PaymentsOverdue,
		&s.PaidThisMonth, &s.MaintenanceOpen, &s.ReviewsTotal)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, s)
	return nil
}

// Users — GET /api/admin/users
func (a *Admin) Users(w http.ResponseWriter, r *http.Request) error {
	rows, err := a.pool.Query(r.Context(), `SELECT u.id, u.email, u.full_name, u.phone, u.role, u.is_blocked, u.created_at,
			(SELECT count(*) FROM properties p WHERE p.owner_id = u.id),
			(SELECT count(*) FROM leases l JOIN properties p ON p.id = l.property_id
			 WHERE l.tenant_id = u.id OR p.owner_id = u.id)
		FROM users u ORDER BY u.role, u.created_at`)
	if err != nil {
		return err
	}
	defer rows.Close()
	users := []UserRow{}
	for rows.Next() {
		var u UserRow
		if err := rows.Scan(&u.ID, &u.Email, &u.FullName, &u.Phone, &u.Role, &u.IsBlocked, &u.CreatedAt,
			&u.Properties, &u.Leases); err != nil {
			return err
		}
		users = append(users, u)
	}
	httpx.WriteJSON(w, http.StatusOK, users)
	return rows.Err()
}

// Block — POST /api/admin/users/{id}/block {"blocked": true|false}.
// Заблокированный пользователь не сможет войти (проверка в auth.Service.Login).
func (a *Admin) Block(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Blocked bool `json:"blocked"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	if err := a.setBlocked(r.Context(), id, in.Blocked); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *Admin) setBlocked(ctx context.Context, userID int64, blocked bool) error {
	var role string
	err := a.pool.QueryRow(ctx, `SELECT role FROM users WHERE id = $1`, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("пользователь не найден")
	}
	if err != nil {
		return err
	}
	if role == auth.RoleAdmin {
		return apperr.Forbidden("администратора заблокировать нельзя")
	}
	_, err = a.pool.Exec(ctx, `UPDATE users SET is_blocked = $2 WHERE id = $1`, userID, blocked)
	return err
}

// HideProperty — DELETE /api/admin/properties/{id}: снятие объявления модератором.
func (a *Admin) HideProperty(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var ownerID int64
	var title string
	err = a.pool.QueryRow(r.Context(), `UPDATE properties SET is_active = FALSE, updated_at = now()
		WHERE id = $1 RETURNING owner_id, title`, id).Scan(&ownerID, &title)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("объявление не найдено")
	}
	if err != nil {
		return err
	}
	a.notify.Notify(r.Context(), ownerID, fmt.Sprintf("Объявление «%s» снято модератором", title), "/landlord")
	w.WriteHeader(http.StatusNoContent)
	return nil
}
