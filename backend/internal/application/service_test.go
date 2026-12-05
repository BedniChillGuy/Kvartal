package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"rental/internal/apperr"
	"rental/internal/auth"
	"rental/internal/lease"
	"rental/internal/notify"
)

// fakeState — «база данных» в памяти для модульных тестов сервиса.
type fakeState struct {
	apps        map[int64]Locked
	activeProps map[int64]bool
	leases      []lease.NewLease
	payments    int
}

func (s fakeState) clone() fakeState {
	c := fakeState{apps: map[int64]Locked{}, activeProps: map[int64]bool{}, payments: s.payments}
	for k, v := range s.apps {
		c.apps[k] = v
	}
	for k, v := range s.activeProps {
		c.activeProps[k] = v
	}
	c.leases = append(c.leases, s.leases...)
	return c
}

// fakeStore реализует Store. InTx работает на копии состояния и сохраняет её,
// только если функция завершилась без ошибки, — как настоящая транзакция.
type fakeStore struct {
	state  fakeState
	failOn string // имя операции Tx, которая вернёт ошибку
}

func (f *fakeStore) PropertyForApply(_ context.Context, id int64) (PropertyInfo, error) {
	active, ok := f.state.activeProps[id]
	if !ok {
		return PropertyInfo{}, apperr.NotFound("объявление не найдено")
	}
	return PropertyInfo{ID: id, OwnerID: landlordID, IsActive: active}, nil
}
func (f *fakeStore) Create(context.Context, NewApplication) (int64, error) { return 100, nil }
func (f *fakeStore) ByID(_ context.Context, id int64) (Application, error) {
	return Application{ID: id, Status: StatusPending}, nil
}
func (f *fakeStore) ListForTenant(context.Context, int64) ([]Application, error)   { return nil, nil }
func (f *fakeStore) ListForLandlord(context.Context, int64) ([]Application, error) { return nil, nil }

func (f *fakeStore) InTx(_ context.Context, fn func(Tx) error) error {
	tx := &fakeTx{state: f.state.clone(), failOn: f.failOn}
	if err := fn(tx); err != nil {
		return err // копия выбрасывается — откат
	}
	f.state = tx.state // фиксация
	return nil
}

type fakeTx struct {
	state  fakeState
	failOn string
}

var errInjected = errors.New("искусственный сбой базы данных")

func (t *fakeTx) fail(op string) error {
	if t.failOn == op {
		return errInjected
	}
	return nil
}

func (t *fakeTx) LockApplication(_ context.Context, id int64) (Locked, error) {
	a, ok := t.state.apps[id]
	if !ok {
		return Locked{}, apperr.NotFound("заявка не найдена")
	}
	return a, nil
}

func (t *fakeTx) SetStatus(_ context.Context, id int64, status string) error {
	if err := t.fail("SetStatus"); err != nil {
		return err
	}
	a := t.state.apps[id]
	a.Status = status
	t.state.apps[id] = a
	return nil
}

func (t *fakeTx) CreateLease(_ context.Context, l lease.NewLease) (int64, error) {
	if err := t.fail("CreateLease"); err != nil {
		return 0, err
	}
	t.state.leases = append(t.state.leases, l)
	return int64(len(t.state.leases)), nil
}

func (t *fakeTx) CreatePayments(_ context.Context, _ int64, ps []lease.NewPayment) error {
	if err := t.fail("CreatePayments"); err != nil {
		return err
	}
	t.state.payments += len(ps)
	return nil
}

func (t *fakeTx) DeactivateProperty(_ context.Context, id int64) error {
	if err := t.fail("DeactivateProperty"); err != nil {
		return err
	}
	t.state.activeProps[id] = false
	return nil
}

func (t *fakeTx) RejectOtherPending(_ context.Context, propertyID, exceptID int64) ([]int64, error) {
	var n []int64
	for id, a := range t.state.apps {
		if a.PropertyID == propertyID && id != exceptID && a.Status == StatusPending {
			a.Status = StatusRejected
			t.state.apps[id] = a
			n = append(n, a.TenantID)
		}
	}
	return n, nil
}

const (
	landlordID = 1
	tenantID   = 2
	otherID    = 3
	propertyID = 10
)

var (
	landlord = auth.Principal{UserID: landlordID, Role: auth.RoleLandlord}
	tenant   = auth.Principal{UserID: tenantID, Role: auth.RoleTenant}
	start    = time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
)

// newFixture: объект 10 арендодателя 1 и две заявки на него в статусе «на рассмотрении».
func newFixture() *fakeStore {
	return &fakeStore{state: fakeState{
		apps: map[int64]Locked{
			1: {ID: 1, PropertyID: propertyID, OwnerID: landlordID, TenantID: tenantID, Status: StatusPending, DesiredStart: start, Months: 3, PriceMonth: 50000},
			2: {ID: 2, PropertyID: propertyID, OwnerID: landlordID, TenantID: otherID, Status: StatusPending, DesiredStart: start, Months: 6, PriceMonth: 50000},
		},
		activeProps: map[int64]bool{propertyID: true},
	}}
}

func TestApproveCreatesLeaseAndSchedule(t *testing.T) {
	store := newFixture()
	res, err := NewService(store, notify.Nop{}).Approve(context.Background(), landlord, 1)
	if err != nil {
		t.Fatalf("Approve: %v", err)
	}
	if res.Payments != 3 || store.state.payments != 3 {
		t.Errorf("ожидалось 3 платежа, получено %d", store.state.payments)
	}
	if len(store.state.leases) != 1 {
		t.Fatalf("ожидался 1 договор, получено %d", len(store.state.leases))
	}
	wantEnd := time.Date(2026, 4, 14, 0, 0, 0, 0, time.UTC)
	if got := store.state.leases[0].EndDate; !got.Equal(wantEnd) {
		t.Errorf("дата окончания %s, ожидалась %s", got.Format(time.DateOnly), wantEnd.Format(time.DateOnly))
	}
	if store.state.apps[1].Status != StatusApproved {
		t.Errorf("заявка 1 должна быть одобрена")
	}
	if store.state.apps[2].Status != StatusRejected || res.RejectedOthers != 1 {
		t.Errorf("заявка 2 должна быть отклонена автоматически")
	}
	if store.state.activeProps[propertyID] {
		t.Errorf("объект должен быть снят с публикации")
	}
}

func TestApproveForeignApplicationIsForbidden(t *testing.T) {
	stranger := auth.Principal{UserID: 99, Role: auth.RoleLandlord}
	_, err := NewService(newFixture(), notify.Nop{}).Approve(context.Background(), stranger, 1)
	if apperr.KindOf(err) != apperr.KindForbidden {
		t.Fatalf("ожидалась ошибка 403, получено %v", err)
	}
}

func TestApproveTwiceIsConflict(t *testing.T) {
	store := newFixture()
	svc := NewService(store, notify.Nop{})
	if _, err := svc.Approve(context.Background(), landlord, 1); err != nil {
		t.Fatalf("первое одобрение: %v", err)
	}
	_, err := svc.Approve(context.Background(), landlord, 1)
	if apperr.KindOf(err) != apperr.KindConflict {
		t.Fatalf("ожидалась ошибка 409, получено %v", err)
	}
	if len(store.state.leases) != 1 {
		t.Errorf("повторное одобрение не должно создавать второй договор (НФТ-4)")
	}
}

// НФТ-3: если любой шаг одобрения падает, ни одно изменение не сохраняется.
func TestApproveIsAtomic(t *testing.T) {
	for _, op := range []string{"SetStatus", "CreateLease", "CreatePayments", "DeactivateProperty"} {
		t.Run(op, func(t *testing.T) {
			store := newFixture()
			store.failOn = op
			_, err := NewService(store, notify.Nop{}).Approve(context.Background(), landlord, 1)
			if !errors.Is(err, errInjected) {
				t.Fatalf("ожидалась внедрённая ошибка, получено %v", err)
			}
			if store.state.apps[1].Status != StatusPending || len(store.state.leases) != 0 ||
				store.state.payments != 0 || !store.state.activeProps[propertyID] {
				t.Errorf("после сбоя на шаге %s данные изменились: %+v", op, store.state)
			}
		})
	}
}

func TestRejectOnlyPending(t *testing.T) {
	store := newFixture()
	svc := NewService(store, notify.Nop{})
	if err := svc.Reject(context.Background(), landlord, 2); err != nil {
		t.Fatalf("Reject: %v", err)
	}
	if store.state.apps[2].Status != StatusRejected {
		t.Errorf("заявка 2 должна быть отклонена")
	}
	if err := svc.Reject(context.Background(), landlord, 2); apperr.KindOf(err) != apperr.KindConflict {
		t.Errorf("повторное отклонение должно давать 409, получено %v", err)
	}
}

func TestApplyValidation(t *testing.T) {
	today := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name       string
		who        auth.Principal
		propertyID int64
		in         ApplyInput
		want       apperr.Kind
	}{
		{"дата в прошлом", tenant, propertyID, ApplyInput{DesiredStart: "2026-11-01", Months: 6}, apperr.KindValidation},
		{"дата не задана", tenant, propertyID, ApplyInput{Months: 6}, apperr.KindValidation},
		{"срок 0 месяцев", tenant, propertyID, ApplyInput{DesiredStart: "2026-12-01", Months: 0}, apperr.KindValidation},
		{"срок 37 месяцев", tenant, propertyID, ApplyInput{DesiredStart: "2026-12-01", Months: 37}, apperr.KindValidation},
		{"свой объект", landlord, propertyID, ApplyInput{DesiredStart: "2026-12-01", Months: 6}, apperr.KindForbidden},
		{"нет объекта", tenant, 404, ApplyInput{DesiredStart: "2026-12-01", Months: 6}, apperr.KindNotFound},
		{"всё верно", tenant, propertyID, ApplyInput{DesiredStart: "2026-11-18", Months: 6}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc := NewService(newFixture(), notify.Nop{})
			svc.now = func() time.Time { return today }
			_, err := svc.Apply(context.Background(), c.who, c.propertyID, c.in)
			if got := apperr.KindOf(err); got != c.want || (c.want == 0 && err != nil) {
				t.Errorf("ожидался вид ошибки %d, получено %v", c.want, err)
			}
		})
	}
}

func TestApplyToInactivePropertyIsConflict(t *testing.T) {
	store := newFixture()
	store.state.activeProps[propertyID] = false
	svc := NewService(store, notify.Nop{})
	svc.now = func() time.Time { return start }
	_, err := svc.Apply(context.Background(), tenant, propertyID, ApplyInput{DesiredStart: "2026-02-01", Months: 6})
	if apperr.KindOf(err) != apperr.KindConflict {
		t.Fatalf("ожидалась ошибка 409, получено %v", err)
	}
}
