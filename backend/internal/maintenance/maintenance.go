// Package maintenance — заявки на ремонт по действующему договору (ФТ-15).
package maintenance

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"rental/internal/apperr"
	"rental/internal/auth"
	"rental/internal/httpx"
	"rental/internal/notify"
)

// Статусы заявки на ремонт.
const (
	StatusNew        = "new"         // новая
	StatusInProgress = "in_progress" // в работе
	StatusDone       = "done"        // выполнена
)

// Request — заявка на ремонт.
type Request struct {
	ID              int64     `json:"id"`
	LeaseID         int64     `json:"lease_id"`
	PropertyID      int64     `json:"property_id"`
	PropertyTitle   string    `json:"property_title"`
	PropertyAddress string    `json:"property_address"`
	TenantName      string    `json:"tenant_name"`
	TenantPhone     string    `json:"tenant_phone"`
	Title           string    `json:"title"`
	Description     string    `json:"description"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Input — данные новой заявки.
type Input struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// Info — участники и состояние для проверки прав.
type Info struct {
	TenantID      int64
	LandlordID    int64
	PropertyTitle string
	Status        string
	EndDate       time.Time
}

// CanMove описывает допустимые переходы статуса: новая → в работе → выполнена
// (или сразу «выполнена»). Вернуть заявку назад нельзя.
func CanMove(from, to string) bool {
	switch from {
	case StatusNew:
		return to == StatusInProgress || to == StatusDone
	case StatusInProgress:
		return to == StatusDone
	}
	return false
}

type store interface {
	LeaseInfo(ctx context.Context, leaseID int64) (Info, error)
	RequestInfo(ctx context.Context, id int64) (Info, error)
	Create(ctx context.Context, leaseID int64, in Input) (int64, error)
	SetStatus(ctx context.Context, id int64, status string) error
	List(ctx context.Context, p auth.Principal) ([]Request, error)
}

type Service struct {
	repo   store
	notify notify.Notifier
	now    func() time.Time
}

func NewService(repo store, notifier notify.Notifier) *Service {
	return &Service{repo: repo, notify: notifier, now: time.Now}
}

// Create — арендатор сообщает о неисправности по своему действующему договору.
func (s *Service) Create(ctx context.Context, p auth.Principal, leaseID int64, in Input) (int64, error) {
	in.Title, in.Description = strings.TrimSpace(in.Title), strings.TrimSpace(in.Description)
	if n := utf8.RuneCountInString(in.Title); n < 3 || n > 120 {
		return 0, apperr.Invalid("кратко опишите проблему: от 3 до 120 символов")
	}
	if utf8.RuneCountInString(in.Description) > 2000 {
		return 0, apperr.Invalid("описание не должно превышать 2000 символов")
	}
	info, err := s.repo.LeaseInfo(ctx, leaseID)
	if err != nil {
		return 0, err
	}
	if info.TenantID != p.UserID {
		return 0, apperr.Forbidden("заявку на ремонт подаёт арендатор по договору")
	}
	if info.EndDate.Before(s.now().Truncate(24 * time.Hour)) {
		return 0, apperr.Conflict("договор уже завершён")
	}
	id, err := s.repo.Create(ctx, leaseID, in)
	if err != nil {
		return 0, err
	}
	s.notify.Notify(ctx, info.LandlordID, fmt.Sprintf("Заявка на ремонт «%s» по объекту «%s»", in.Title, info.PropertyTitle), "/maintenance")
	return id, nil
}

// SetStatus — арендодатель меняет статус заявки по своему объекту.
func (s *Service) SetStatus(ctx context.Context, p auth.Principal, id int64, status string) error {
	info, err := s.repo.RequestInfo(ctx, id)
	if err != nil {
		return err
	}
	if info.LandlordID != p.UserID {
		return apperr.Forbidden("статус меняет арендодатель объекта")
	}
	if !CanMove(info.Status, status) {
		return apperr.Conflict("недопустимый переход статуса")
	}
	if err := s.repo.SetStatus(ctx, id, status); err != nil {
		return err
	}
	text := map[string]string{StatusInProgress: "взята в работу", StatusDone: "выполнена"}[status]
	s.notify.Notify(ctx, info.TenantID, fmt.Sprintf("Заявка на ремонт по объекту «%s» %s", info.PropertyTitle, text), "/maintenance")
	return nil
}

func (s *Service) List(ctx context.Context, p auth.Principal) ([]Request, error) {
	return s.repo.List(ctx, p)
}

// ---------- Хранилище ----------

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) LeaseInfo(ctx context.Context, leaseID int64) (Info, error) {
	var i Info
	err := r.pool.QueryRow(ctx, `SELECT l.tenant_id, p.owner_id, p.title, l.end_date
		FROM leases l JOIN properties p ON p.id = l.property_id WHERE l.id = $1`, leaseID).
		Scan(&i.TenantID, &i.LandlordID, &i.PropertyTitle, &i.EndDate)
	if errors.Is(err, pgx.ErrNoRows) {
		return Info{}, apperr.NotFound("договор не найден")
	}
	return i, err
}

func (r *Repository) RequestInfo(ctx context.Context, id int64) (Info, error) {
	var i Info
	err := r.pool.QueryRow(ctx, `SELECT l.tenant_id, p.owner_id, p.title, m.status, l.end_date
		FROM maintenance_requests m JOIN leases l ON l.id = m.lease_id JOIN properties p ON p.id = l.property_id
		WHERE m.id = $1`, id).Scan(&i.TenantID, &i.LandlordID, &i.PropertyTitle, &i.Status, &i.EndDate)
	if errors.Is(err, pgx.ErrNoRows) {
		return Info{}, apperr.NotFound("заявка на ремонт не найдена")
	}
	return i, err
}

func (r *Repository) Create(ctx context.Context, leaseID int64, in Input) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `INSERT INTO maintenance_requests (lease_id, title, description)
		VALUES ($1, $2, $3) RETURNING id`, leaseID, in.Title, in.Description).Scan(&id)
	return id, err
}

func (r *Repository) SetStatus(ctx context.Context, id int64, status string) error {
	_, err := r.pool.Exec(ctx, `UPDATE maintenance_requests SET status = $2, updated_at = now() WHERE id = $1`, id, status)
	return err
}

func (r *Repository) List(ctx context.Context, p auth.Principal) ([]Request, error) {
	filter := "l.tenant_id = $1"
	if p.Role == auth.RoleLandlord {
		filter = "pr.owner_id = $1"
	}
	rows, err := r.pool.Query(ctx, `SELECT m.id, m.lease_id, pr.id, pr.title, pr.address, t.full_name, t.phone,
			m.title, m.description, m.status, m.created_at, m.updated_at
		FROM maintenance_requests m
		JOIN leases l ON l.id = m.lease_id
		JOIN properties pr ON pr.id = l.property_id
		JOIN users t ON t.id = l.tenant_id
		WHERE `+filter+`
		ORDER BY m.status = 'done', m.created_at DESC`, p.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Request{}
	for rows.Next() {
		var m Request
		if err := rows.Scan(&m.ID, &m.LeaseID, &m.PropertyID, &m.PropertyTitle, &m.PropertyAddress, &m.TenantName,
			&m.TenantPhone, &m.Title, &m.Description, &m.Status, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

// ---------- HTTP ----------

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Create — POST /api/leases/{id}/maintenance
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) error {
	leaseID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in Input
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	user, _ := auth.FromContext(r.Context())
	id, err := h.svc.Create(r.Context(), user, leaseID, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]int64{"id": id})
	return nil
}

// List — GET /api/maintenance
func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	user, _ := auth.FromContext(r.Context())
	items, err := h.svc.List(r.Context(), user)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, items)
	return nil
}

// SetStatus — PATCH /api/maintenance/{id} {"status": "in_progress" | "done"}
func (h *Handler) SetStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	user, _ := auth.FromContext(r.Context())
	if err := h.svc.SetStatus(r.Context(), user, id, in.Status); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
