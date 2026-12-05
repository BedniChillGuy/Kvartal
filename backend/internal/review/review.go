// Package review — отзывы арендаторов об объектах (ФТ-16).
package review

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"rental/internal/apperr"
	"rental/internal/auth"
	"rental/internal/httpx"
	"rental/internal/notify"
)

// Review — отзыв об объекте.
type Review struct {
	ID         int64     `json:"id"`
	Rating     int       `json:"rating"`
	Text       string    `json:"text"`
	AuthorName string    `json:"author_name"`
	CreatedAt  time.Time `json:"created_at"`
}

// Input — данные формы отзыва.
type Input struct {
	Rating int    `json:"rating"`
	Text   string `json:"text"`
}

// LeaseInfo — то, что нужно знать о договоре, чтобы принять отзыв.
type LeaseInfo struct {
	TenantID      int64
	LandlordID    int64
	PropertyID    int64
	PropertyTitle string
	StartDate     time.Time
}

type store interface {
	LeaseInfo(ctx context.Context, leaseID int64) (LeaseInfo, error)
	Create(ctx context.Context, leaseID, propertyID, authorID int64, in Input) (int64, error)
	ByProperty(ctx context.Context, propertyID int64) ([]Review, error)
}

// Service — правила для отзывов.
type Service struct {
	repo   store
	notify notify.Notifier
	now    func() time.Time
}

func NewService(repo store, notifier notify.Notifier) *Service {
	return &Service{repo: repo, notify: notifier, now: time.Now}
}

// Create — отзыв арендатора по своему договору: один на договор и только после начала аренды.
func (s *Service) Create(ctx context.Context, p auth.Principal, leaseID int64, in Input) (int64, error) {
	in.Text = strings.TrimSpace(in.Text)
	if in.Rating < 1 || in.Rating > 5 {
		return 0, apperr.Invalid("оценка — от 1 до 5 звёзд")
	}
	if utf8.RuneCountInString(in.Text) > 2000 {
		return 0, apperr.Invalid("отзыв не должен превышать 2000 символов")
	}
	lease, err := s.repo.LeaseInfo(ctx, leaseID)
	if err != nil {
		return 0, err
	}
	if lease.TenantID != p.UserID {
		return 0, apperr.Forbidden("отзыв может оставить только арендатор по договору")
	}
	if lease.StartDate.After(s.now()) {
		return 0, apperr.Conflict("отзыв можно оставить после начала аренды")
	}
	id, err := s.repo.Create(ctx, leaseID, lease.PropertyID, p.UserID, in)
	if err != nil {
		return 0, err
	}
	s.notify.Notify(ctx, lease.LandlordID, fmt.Sprintf("Новый отзыв (%d из 5) об объекте «%s»", in.Rating, lease.PropertyTitle),
		fmt.Sprintf("/property/%d", lease.PropertyID))
	return id, nil
}

func (s *Service) ByProperty(ctx context.Context, propertyID int64) ([]Review, error) {
	return s.repo.ByProperty(ctx, propertyID)
}

// ---------- Хранилище ----------

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) LeaseInfo(ctx context.Context, leaseID int64) (LeaseInfo, error) {
	var li LeaseInfo
	err := r.pool.QueryRow(ctx, `SELECT l.tenant_id, p.owner_id, p.id, p.title, l.start_date
		FROM leases l JOIN properties p ON p.id = l.property_id WHERE l.id = $1`, leaseID).
		Scan(&li.TenantID, &li.LandlordID, &li.PropertyID, &li.PropertyTitle, &li.StartDate)
	if errors.Is(err, pgx.ErrNoRows) {
		return LeaseInfo{}, apperr.NotFound("договор не найден")
	}
	return li, err
}

func (r *Repository) Create(ctx context.Context, leaseID, propertyID, authorID int64, in Input) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `INSERT INTO reviews (property_id, lease_id, author_id, rating, text)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, propertyID, leaseID, authorID, in.Rating, in.Text).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return 0, apperr.Conflict("отзыв по этому договору уже оставлен")
	}
	return id, err
}

func (r *Repository) ByProperty(ctx context.Context, propertyID int64) ([]Review, error) {
	rows, err := r.pool.Query(ctx, `SELECT r.id, r.rating, r.text, u.full_name, r.created_at
		FROM reviews r JOIN users u ON u.id = r.author_id
		WHERE r.property_id = $1 ORDER BY r.created_at DESC`, propertyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Review{}
	for rows.Next() {
		var rv Review
		if err := rows.Scan(&rv.ID, &rv.Rating, &rv.Text, &rv.AuthorName, &rv.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, rv)
	}
	return items, rows.Err()
}

// ---------- HTTP ----------

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Create — POST /api/leases/{id}/review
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

// ByProperty — GET /api/properties/{id}/reviews
func (h *Handler) ByProperty(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	items, err := h.svc.ByProperty(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, items)
	return nil
}
