package lease

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"rental/internal/apperr"
	"rental/internal/datex"
)

// Repository читает договоры и платежи. Создаются договоры в модуле заявок,
// внутри транзакции одобрения (см. application.Service.Approve).
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const leaseQuery = `
	SELECT l.id, l.application_id, l.property_id, p.title, p.city, p.address,
	       l.tenant_id, t.full_name, t.phone, p.owner_id, o.full_name, o.phone,
	       l.start_date, l.end_date, l.price_month,
	       CASE WHEN l.end_date < current_date THEN 'finished' ELSE l.status END,
	       (SELECT count(*) FROM payments x WHERE x.lease_id = l.id),
	       (SELECT count(*) FROM payments x WHERE x.lease_id = l.id AND x.paid_at IS NOT NULL),
	       (SELECT min(x.due_date) FROM payments x WHERE x.lease_id = l.id AND x.paid_at IS NULL),
	       (SELECT count(*) FROM payments x WHERE x.lease_id = l.id AND x.paid_at IS NULL AND x.due_date < current_date),
	       (SELECT rv.id FROM reviews rv WHERE rv.lease_id = l.id),
	       l.created_at
	FROM leases l
	JOIN properties p ON p.id = l.property_id
	JOIN users t ON t.id = l.tenant_id
	JOIN users o ON o.id = p.owner_id`

func (r *Repository) ListForTenant(ctx context.Context, tenantID int64) ([]Lease, error) {
	return r.list(ctx, leaseQuery+` WHERE l.tenant_id = $1 ORDER BY l.created_at DESC`, tenantID)
}

func (r *Repository) ListForLandlord(ctx context.Context, landlordID int64) ([]Lease, error) {
	return r.list(ctx, leaseQuery+` WHERE p.owner_id = $1 ORDER BY l.created_at DESC`, landlordID)
}

func (r *Repository) list(ctx context.Context, query string, userID int64) ([]Lease, error) {
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	leases := []Lease{}
	for rows.Next() {
		var l Lease
		var start, end time.Time
		var nextDue *time.Time
		if err := rows.Scan(&l.ID, &l.ApplicationID, &l.PropertyID, &l.PropertyTitle, &l.PropertyCity, &l.PropertyAddress,
			&l.TenantID, &l.TenantName, &l.TenantPhone, &l.LandlordID, &l.LandlordName, &l.LandlordPhone,
			&start, &end, &l.PriceMonth, &l.Status, &l.PaymentsTotal, &l.PaymentsPaid, &nextDue,
			&l.OverdueCount, &l.ReviewID, &l.CreatedAt); err != nil {
			return nil, err
		}
		l.StartDate, l.EndDate = datex.Of(start), datex.Of(end)
		if nextDue != nil {
			d := datex.Of(*nextDue)
			l.NextDueDate = &d
		}
		leases = append(leases, l)
	}
	return leases, rows.Err()
}

// Participants возвращает арендатора и арендодателя договора.
func (r *Repository) Participants(ctx context.Context, leaseID int64) (tenantID, landlordID int64, err error) {
	err = r.pool.QueryRow(ctx, `SELECT l.tenant_id, p.owner_id FROM leases l
		JOIN properties p ON p.id = l.property_id WHERE l.id = $1`, leaseID).Scan(&tenantID, &landlordID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperr.NotFound("договор не найден")
	}
	return
}

func (r *Repository) Payments(ctx context.Context, leaseID int64) ([]Payment, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, lease_id, due_date, amount, paid_at
		FROM payments WHERE lease_id = $1 ORDER BY due_date`, leaseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	payments := []Payment{}
	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			return nil, err
		}
		payments = append(payments, p)
	}
	return payments, rows.Err()
}

// PaymentInfo возвращает договор и его участников по платежу.
func (r *Repository) PaymentInfo(ctx context.Context, paymentID int64) (PaymentInfo, error) {
	var pi PaymentInfo
	err := r.pool.QueryRow(ctx, `SELECT l.id, l.tenant_id, p.owner_id FROM payments x
		JOIN leases l ON l.id = x.lease_id JOIN properties p ON p.id = l.property_id
		WHERE x.id = $1`, paymentID).Scan(&pi.LeaseID, &pi.TenantID, &pi.LandlordID)
	if errors.Is(err, pgx.ErrNoRows) {
		return PaymentInfo{}, apperr.NotFound("платёж не найден")
	}
	return pi, err
}

// MarkPaid отмечает платёж оплаченным. Условие paid_at IS NULL в самом UPDATE
// гарантирует, что два одновременных запроса не отметят оплату дважды.
func (r *Repository) MarkPaid(ctx context.Context, paymentID int64) (Payment, error) {
	p, err := scanPayment(r.pool.QueryRow(ctx, `UPDATE payments SET paid_at = now()
		WHERE id = $1 AND paid_at IS NULL RETURNING id, lease_id, due_date, amount, paid_at`, paymentID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Payment{}, apperr.Conflict("платёж уже отмечен как оплаченный")
	}
	return p, err
}

func scanPayment(row pgx.Row) (Payment, error) {
	var p Payment
	var due time.Time
	if err := row.Scan(&p.ID, &p.LeaseID, &due, &p.Amount, &p.PaidAt); err != nil {
		return Payment{}, err
	}
	p.DueDate = datex.Of(due)
	today := datex.Of(time.Now())
	p.Overdue = p.PaidAt == nil && p.DueDate.Before(today.Time)
	return p, nil
}
