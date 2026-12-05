package application

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"rental/internal/apperr"
	"rental/internal/datex"
	"rental/internal/lease"
)

// PgStore — хранилище заявок в PostgreSQL.
type PgStore struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *PgStore { return &PgStore{pool: pool} }

func (s *PgStore) PropertyForApply(ctx context.Context, propertyID int64) (PropertyInfo, error) {
	var p PropertyInfo
	err := s.pool.QueryRow(ctx, `SELECT id, owner_id, title, is_active FROM properties WHERE id = $1`, propertyID).
		Scan(&p.ID, &p.OwnerID, &p.Title, &p.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return PropertyInfo{}, apperr.NotFound("объявление не найдено")
	}
	return p, err
}

func (s *PgStore) Create(ctx context.Context, a NewApplication) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO applications (property_id, tenant_id, message, desired_start, months)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		a.PropertyID, a.TenantID, a.Message, a.DesiredStart, a.Months).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // сработал индекс uq_applications_pending
		return 0, apperr.Conflict("у вас уже есть заявка на этот объект, дождитесь решения")
	}
	return id, err
}

const appQuery = `
	SELECT a.id, a.property_id, p.title, p.city, p.address, p.price_month,
	       a.tenant_id, t.full_name, t.phone, a.message, a.desired_start, a.months,
	       a.status, a.created_at, a.decided_at, l.id
	FROM applications a
	JOIN properties p ON p.id = a.property_id
	JOIN users t ON t.id = a.tenant_id
	LEFT JOIN leases l ON l.application_id = a.id`

func scanApp(row pgx.Row) (Application, error) {
	var a Application
	var start time.Time
	err := row.Scan(&a.ID, &a.PropertyID, &a.PropertyTitle, &a.PropertyCity, &a.PropertyAddress, &a.PriceMonth,
		&a.TenantID, &a.TenantName, &a.TenantPhone, &a.Message, &start, &a.Months,
		&a.Status, &a.CreatedAt, &a.DecidedAt, &a.LeaseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Application{}, apperr.NotFound("заявка не найдена")
	}
	a.DesiredStart = datex.Of(start)
	return a, err
}

func (s *PgStore) ByID(ctx context.Context, id int64) (Application, error) {
	return scanApp(s.pool.QueryRow(ctx, appQuery+` WHERE a.id = $1`, id))
}

func (s *PgStore) ListForTenant(ctx context.Context, tenantID int64) ([]Application, error) {
	return s.list(ctx, appQuery+` WHERE a.tenant_id = $1
		ORDER BY a.status = 'pending' DESC, a.created_at DESC`, tenantID)
}

func (s *PgStore) ListForLandlord(ctx context.Context, landlordID int64) ([]Application, error) {
	return s.list(ctx, appQuery+` WHERE p.owner_id = $1
		ORDER BY a.status = 'pending' DESC, a.created_at DESC`, landlordID)
}

func (s *PgStore) list(ctx context.Context, query string, userID int64) ([]Application, error) {
	rows, err := s.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	apps := []Application{}
	for rows.Next() {
		a, err := scanApp(rows)
		if err != nil {
			return nil, err
		}
		apps = append(apps, a)
	}
	return apps, rows.Err()
}

// InTx открывает транзакцию, выполняет fn и фиксирует результат.
// Если fn вернула ошибку, отложенный Rollback отменяет все изменения.
func (s *PgStore) InTx(ctx context.Context, fn func(tx Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // после успешного Commit ничего не делает
	if err := fn(&pgTx{tx: tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// pgTx — реализация Tx поверх транзакции pgx.
type pgTx struct {
	tx pgx.Tx
}

// LockApplication блокирует (FOR UPDATE) строку объекта, а затем строку заявки.
//
// Порядок важен. Первая версия блокировала заявку и объект одним запросом, и интеграционный
// тест поймал взаимоблокировку (deadlock): транзакция A держала заявку 1 и объект и ждала
// заявку 2, чтобы её отклонить, а транзакция B держала заявку 2 и ждала объект.
// Теперь все одобрения заявок на один объект сначала встают в очередь на строку объекта,
// поэтому выполняются строго по очереди, и вторая транзакция видит, что её заявка уже отклонена.
func (t *pgTx) LockApplication(ctx context.Context, id int64) (Locked, error) {
	notFound := apperr.NotFound("заявка не найдена")
	var propertyID int64
	// Объект заявки никогда не меняется, поэтому его можно прочитать без блокировки.
	err := t.tx.QueryRow(ctx, `SELECT property_id FROM applications WHERE id = $1`, id).Scan(&propertyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Locked{}, notFound
	}
	if err != nil {
		return Locked{}, err
	}

	l := Locked{PropertyID: propertyID}
	// 1. Объект.
	if err := t.tx.QueryRow(ctx, `SELECT owner_id, price_month, title FROM properties WHERE id = $1 FOR UPDATE`, propertyID).
		Scan(&l.OwnerID, &l.PriceMonth, &l.PropertyTitle); err != nil {
		return Locked{}, err
	}
	// 2. Заявка. Статус читается уже после ожидания блокировки — то есть актуальный.
	err = t.tx.QueryRow(ctx, `SELECT id, tenant_id, status, desired_start, months FROM applications WHERE id = $1 FOR UPDATE`, id).
		Scan(&l.ID, &l.TenantID, &l.Status, &l.DesiredStart, &l.Months)
	if errors.Is(err, pgx.ErrNoRows) {
		return Locked{}, notFound
	}
	return l, err
}

func (t *pgTx) SetStatus(ctx context.Context, id int64, status string) error {
	_, err := t.tx.Exec(ctx, `UPDATE applications SET status = $2, decided_at = now() WHERE id = $1`, id, status)
	return err
}

func (t *pgTx) CreateLease(ctx context.Context, l lease.NewLease) (int64, error) {
	var id int64
	err := t.tx.QueryRow(ctx, `
		INSERT INTO leases (application_id, property_id, tenant_id, start_date, end_date, price_month)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		l.ApplicationID, l.PropertyID, l.TenantID, l.StartDate, l.EndDate, l.PriceMonth).Scan(&id)
	return id, err
}

func (t *pgTx) CreatePayments(ctx context.Context, leaseID int64, payments []lease.NewPayment) error {
	for _, p := range payments {
		if _, err := t.tx.Exec(ctx, `INSERT INTO payments (lease_id, due_date, amount) VALUES ($1, $2, $3)`,
			leaseID, p.DueDate, p.Amount); err != nil {
			return err
		}
	}
	return nil
}

func (t *pgTx) DeactivateProperty(ctx context.Context, propertyID int64) error {
	_, err := t.tx.Exec(ctx, `UPDATE properties SET is_active = FALSE, updated_at = now() WHERE id = $1`, propertyID)
	return err
}

// RejectOtherPending отклоняет остальные заявки на объект и возвращает их арендаторов (для уведомлений).
func (t *pgTx) RejectOtherPending(ctx context.Context, propertyID, exceptID int64) ([]int64, error) {
	rows, err := t.tx.Query(ctx, `UPDATE applications SET status = 'rejected', decided_at = now()
		WHERE property_id = $1 AND id <> $2 AND status = 'pending' RETURNING tenant_id`, propertyID, exceptID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}
