package application

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"rental/internal/apperr"
	"rental/internal/auth"
	"rental/internal/datex"
	"rental/internal/lease"
	"rental/internal/notify"
)

// Store — хранилище заявок. Реализации: PgStore (PostgreSQL) и фейк в тестах.
type Store interface {
	PropertyForApply(ctx context.Context, propertyID int64) (PropertyInfo, error)
	Create(ctx context.Context, a NewApplication) (int64, error)
	ByID(ctx context.Context, id int64) (Application, error)
	ListForTenant(ctx context.Context, tenantID int64) ([]Application, error)
	ListForLandlord(ctx context.Context, landlordID int64) ([]Application, error)
	// InTx выполняет fn в одной транзакции: либо применяются все изменения, либо ни одно
	// (паттерн Unit of Work, НФТ-3).
	InTx(ctx context.Context, fn func(tx Tx) error) error
}

// Tx — операции, доступные внутри транзакции одобрения.
type Tx interface {
	LockApplication(ctx context.Context, id int64) (Locked, error)
	SetStatus(ctx context.Context, id int64, status string) error
	CreateLease(ctx context.Context, l lease.NewLease) (int64, error)
	CreatePayments(ctx context.Context, leaseID int64, payments []lease.NewPayment) error
	DeactivateProperty(ctx context.Context, propertyID int64) error
	RejectOtherPending(ctx context.Context, propertyID, exceptID int64) ([]int64, error)
}

// Service — бизнес-логика заявок.
type Service struct {
	store  Store
	notify notify.Notifier
	now    func() time.Time // подменяется в тестах
}

func NewService(store Store, notifier notify.Notifier) *Service {
	return &Service{store: store, notify: notifier, now: time.Now}
}

// Apply — подача заявки арендатором на объект (ФТ-8).
func (s *Service) Apply(ctx context.Context, p auth.Principal, propertyID int64, in ApplyInput) (Application, error) {
	start, err := datex.Parse(strings.TrimSpace(in.DesiredStart))
	if err != nil {
		return Application{}, apperr.Invalid("укажите желаемую дату заезда")
	}
	today := datex.Of(s.now())
	switch {
	case start.Before(today.Time):
		return Application{}, apperr.Invalid("дата заезда не может быть в прошлом")
	case start.After(today.AddDate(1, 0, 0)):
		return Application{}, apperr.Invalid("дата заезда — не позднее чем через год")
	case in.Months < 1 || in.Months > 36:
		return Application{}, apperr.Invalid("срок аренды — от 1 до 36 месяцев")
	case utf8.RuneCountInString(in.Message) > 1000:
		return Application{}, apperr.Invalid("сообщение не должно превышать 1000 символов")
	}

	prop, err := s.store.PropertyForApply(ctx, propertyID)
	if err != nil {
		return Application{}, err
	}
	if prop.OwnerID == p.UserID {
		return Application{}, apperr.Forbidden("нельзя подать заявку на собственный объект")
	}
	if !prop.IsActive {
		return Application{}, apperr.Conflict("объявление снято с публикации")
	}

	id, err := s.store.Create(ctx, NewApplication{
		PropertyID: propertyID, TenantID: p.UserID, Message: strings.TrimSpace(in.Message),
		DesiredStart: start.Time, Months: in.Months,
	})
	if err != nil {
		return Application{}, err
	}
	s.notify.Notify(ctx, prop.OwnerID, fmt.Sprintf("Новая заявка на «%s»", prop.Title), "/landlord?tab=applications")
	return s.store.ByID(ctx, id)
}

// List — заявки пользователя: арендатору — его собственные,
// арендодателю — поступившие на его объекты (ФТ-9).
func (s *Service) List(ctx context.Context, p auth.Principal) ([]Application, error) {
	if p.Role == auth.RoleLandlord {
		return s.store.ListForLandlord(ctx, p.UserID)
	}
	return s.store.ListForTenant(ctx, p.UserID)
}

// Approve — одобрение заявки арендодателем (ФТ-10, ФТ-11).
// В одной транзакции: заявка → «одобрена», создаётся договор и график платежей,
// объект снимается с публикации, остальные заявки на объект отклоняются.
func (s *Service) Approve(ctx context.Context, p auth.Principal, id int64) (ApproveResult, error) {
	var res ApproveResult
	var title string
	var tenantID int64
	var rejectedTenants []int64
	err := s.store.InTx(ctx, func(tx Tx) error {
		a, err := s.lockOwnPending(ctx, tx, p, id)
		if err != nil {
			return err
		}
		end, payments := lease.BuildSchedule(a.DesiredStart, a.Months, a.PriceMonth)

		if err := tx.SetStatus(ctx, a.ID, StatusApproved); err != nil {
			return err
		}
		leaseID, err := tx.CreateLease(ctx, lease.NewLease{
			ApplicationID: a.ID, PropertyID: a.PropertyID, TenantID: a.TenantID,
			StartDate: a.DesiredStart, EndDate: end, PriceMonth: a.PriceMonth,
		})
		if err != nil {
			return err
		}
		if err := tx.CreatePayments(ctx, leaseID, payments); err != nil {
			return err
		}
		if err := tx.DeactivateProperty(ctx, a.PropertyID); err != nil {
			return err
		}
		rejected, err := tx.RejectOtherPending(ctx, a.PropertyID, a.ID)
		if err != nil {
			return err
		}
		res = ApproveResult{ApplicationID: a.ID, LeaseID: leaseID, Payments: len(payments), RejectedOthers: int64(len(rejected))}
		title, tenantID, rejectedTenants = a.PropertyTitle, a.TenantID, rejected
		return nil
	})
	if err != nil {
		return res, err
	}
	// Уведомления отправляются после фиксации транзакции: о договоре сообщаем, только когда он точно создан.
	s.notify.Notify(ctx, tenantID, fmt.Sprintf("Заявка на «%s» одобрена — договор № %d создан", title, res.LeaseID), "/leases")
	for _, id := range rejectedTenants {
		s.notify.Notify(ctx, id, fmt.Sprintf("Заявка на «%s» отклонена: объект сдан другому арендатору", title), "/applications")
	}
	return res, nil
}

// Reject — отклонение заявки арендодателем (ФТ-10).
func (s *Service) Reject(ctx context.Context, p auth.Principal, id int64) error {
	var a Locked
	err := s.store.InTx(ctx, func(tx Tx) error {
		var err error
		if a, err = s.lockOwnPending(ctx, tx, p, id); err != nil {
			return err
		}
		return tx.SetStatus(ctx, a.ID, StatusRejected)
	})
	if err == nil {
		s.notify.Notify(ctx, a.TenantID, fmt.Sprintf("Заявка на «%s» отклонена арендодателем", a.PropertyTitle), "/applications")
	}
	return err
}

// lockOwnPending блокирует заявку и проверяет, что она относится к объекту
// пользователя и ещё не рассмотрена (НФТ-4, НФТ-7).
func (s *Service) lockOwnPending(ctx context.Context, tx Tx, p auth.Principal, id int64) (Locked, error) {
	a, err := tx.LockApplication(ctx, id)
	if err != nil {
		return Locked{}, err
	}
	if a.OwnerID != p.UserID {
		return Locked{}, apperr.Forbidden("заявка относится к чужому объекту")
	}
	if a.Status != StatusPending {
		return Locked{}, apperr.Conflict("заявка уже рассмотрена")
	}
	return a, nil
}
