package lease

import (
	"context"
	"testing"
	"time"

	"rental/internal/apperr"
	"rental/internal/auth"
	"rental/internal/notify"
)

// Договор 1: арендатор 2, арендодатель 1. Платёж 7 относится к договору 1.
type fakeRepo struct {
	paid map[int64]bool
}

func (f *fakeRepo) ListForTenant(context.Context, int64) ([]Lease, error) {
	return []Lease{{ID: 1, TenantID: 2}}, nil
}
func (f *fakeRepo) ListForLandlord(context.Context, int64) ([]Lease, error) {
	return []Lease{{ID: 1, LandlordID: 1}}, nil
}
func (f *fakeRepo) Participants(_ context.Context, leaseID int64) (int64, int64, error) {
	if leaseID != 1 {
		return 0, 0, apperr.NotFound("договор не найден")
	}
	return 2, 1, nil
}
func (f *fakeRepo) Payments(context.Context, int64) ([]Payment, error) {
	return []Payment{{ID: 7, LeaseID: 1, Amount: 45000}}, nil
}
func (f *fakeRepo) PaymentInfo(_ context.Context, paymentID int64) (PaymentInfo, error) {
	if paymentID != 7 {
		return PaymentInfo{}, apperr.NotFound("платёж не найден")
	}
	return PaymentInfo{LeaseID: 1, TenantID: 2, LandlordID: 1}, nil
}
func (f *fakeRepo) MarkPaid(_ context.Context, paymentID int64) (Payment, error) {
	if f.paid[paymentID] {
		return Payment{}, apperr.Conflict("платёж уже отмечен как оплаченный")
	}
	f.paid[paymentID] = true
	now := time.Now()
	return Payment{ID: paymentID, PaidAt: &now}, nil
}

var (
	landlord = auth.Principal{UserID: 1, Role: auth.RoleLandlord}
	tenant   = auth.Principal{UserID: 2, Role: auth.RoleTenant}
	outsider = auth.Principal{UserID: 3, Role: auth.RoleTenant}
)

func TestListByRole(t *testing.T) {
	svc := NewService(&fakeRepo{paid: map[int64]bool{}}, notify.Nop{})
	if l, _ := svc.List(context.Background(), tenant); len(l) != 1 || l[0].TenantID != 2 {
		t.Errorf("арендатор должен видеть свои договоры: %+v", l)
	}
	if l, _ := svc.List(context.Background(), landlord); len(l) != 1 || l[0].LandlordID != 1 {
		t.Errorf("арендодатель должен видеть договоры по своим объектам: %+v", l)
	}
}

func TestPaymentsVisibleOnlyToParticipants(t *testing.T) {
	svc := NewService(&fakeRepo{paid: map[int64]bool{}}, notify.Nop{})
	for _, p := range []auth.Principal{tenant, landlord} {
		if _, err := svc.Payments(context.Background(), p, 1); err != nil {
			t.Errorf("участник %d должен видеть график: %v", p.UserID, err)
		}
	}
	if _, err := svc.Payments(context.Background(), outsider, 1); apperr.KindOf(err) != apperr.KindForbidden {
		t.Errorf("посторонний не должен видеть график (НФТ-7), получено %v", err)
	}
	if _, err := svc.Payments(context.Background(), tenant, 99); apperr.KindOf(err) != apperr.KindNotFound {
		t.Errorf("несуществующий договор — 404, получено %v", err)
	}
}

func TestPayOnlyByTenantAndOnce(t *testing.T) {
	svc := NewService(&fakeRepo{paid: map[int64]bool{}}, notify.Nop{})
	if _, err := svc.Pay(context.Background(), landlord, 7); apperr.KindOf(err) != apperr.KindForbidden {
		t.Errorf("арендодатель не отмечает оплату, получено %v", err)
	}
	if p, err := svc.Pay(context.Background(), tenant, 7); err != nil || p.PaidAt == nil {
		t.Fatalf("арендатор должен отметить оплату: %v", err)
	}
	if _, err := svc.Pay(context.Background(), tenant, 7); apperr.KindOf(err) != apperr.KindConflict {
		t.Errorf("повторная отметка — 409, получено %v", err)
	}
}
