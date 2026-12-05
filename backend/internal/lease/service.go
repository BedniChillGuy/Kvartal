package lease

import (
	"context"
	"fmt"

	"rental/internal/apperr"
	"rental/internal/auth"
	"rental/internal/notify"
)

type store interface {
	ListForTenant(ctx context.Context, tenantID int64) ([]Lease, error)
	ListForLandlord(ctx context.Context, landlordID int64) ([]Lease, error)
	Participants(ctx context.Context, leaseID int64) (tenantID, landlordID int64, err error)
	Payments(ctx context.Context, leaseID int64) ([]Payment, error)
	PaymentInfo(ctx context.Context, paymentID int64) (PaymentInfo, error)
	MarkPaid(ctx context.Context, paymentID int64) (Payment, error)
}

// Service — бизнес-логика договоров и платежей.
type Service struct {
	repo   store
	notify notify.Notifier
}

func NewService(repo store, notifier notify.Notifier) *Service {
	return &Service{repo: repo, notify: notifier}
}

// List возвращает договоры пользователя: арендатору — его, арендодателю — по его объектам (ФТ-12).
func (s *Service) List(ctx context.Context, p auth.Principal) ([]Lease, error) {
	if p.Role == auth.RoleLandlord {
		return s.repo.ListForLandlord(ctx, p.UserID)
	}
	return s.repo.ListForTenant(ctx, p.UserID)
}

// Payments возвращает график платежей участнику договора (ФТ-12, НФТ-7).
func (s *Service) Payments(ctx context.Context, p auth.Principal, leaseID int64) ([]Payment, error) {
	tenantID, landlordID, err := s.repo.Participants(ctx, leaseID)
	if err != nil {
		return nil, err
	}
	if p.UserID != tenantID && p.UserID != landlordID {
		return nil, apperr.Forbidden("нет доступа к этому договору")
	}
	return s.repo.Payments(ctx, leaseID)
}

// Pay отмечает платёж оплаченным. Сделать это может только арендатор по договору (ФТ-13).
func (s *Service) Pay(ctx context.Context, p auth.Principal, paymentID int64) (Payment, error) {
	info, err := s.repo.PaymentInfo(ctx, paymentID)
	if err != nil {
		return Payment{}, err
	}
	if p.UserID != info.TenantID {
		return Payment{}, apperr.Forbidden("отметить оплату может только арендатор по договору")
	}
	paid, err := s.repo.MarkPaid(ctx, paymentID)
	if err == nil {
		s.notify.Notify(ctx, info.LandlordID, fmt.Sprintf("Арендатор отметил оплату %d ₽ по договору № %d (срок %s)",
			paid.Amount, info.LeaseID, paid.DueDate.Format("02.01.2006")), "/leases")
	}
	return paid, err
}
