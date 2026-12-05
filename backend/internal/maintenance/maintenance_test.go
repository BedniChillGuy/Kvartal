package maintenance

import (
	"context"
	"testing"
	"time"

	"rental/internal/apperr"
	"rental/internal/auth"
	"rental/internal/notify"
)

func TestCanMove(t *testing.T) {
	allowed := [][2]string{{StatusNew, StatusInProgress}, {StatusNew, StatusDone}, {StatusInProgress, StatusDone}}
	for _, m := range allowed {
		if !CanMove(m[0], m[1]) {
			t.Errorf("%s → %s должен быть разрешён", m[0], m[1])
		}
	}
	forbidden := [][2]string{{StatusDone, StatusNew}, {StatusInProgress, StatusNew}, {StatusDone, StatusInProgress}, {StatusNew, "closed"}}
	for _, m := range forbidden {
		if CanMove(m[0], m[1]) {
			t.Errorf("%s → %s должен быть запрещён", m[0], m[1])
		}
	}
}

// Договор 1: арендатор 2, арендодатель 1, действует ещё месяц. Заявка 5 — новая.
type fakeRepo struct{ status string }

func (f *fakeRepo) LeaseInfo(_ context.Context, id int64) (Info, error) {
	if id != 1 {
		return Info{}, apperr.NotFound("договор не найден")
	}
	return Info{TenantID: 2, LandlordID: 1, EndDate: time.Now().AddDate(0, 1, 0)}, nil
}
func (f *fakeRepo) RequestInfo(context.Context, int64) (Info, error) {
	return Info{TenantID: 2, LandlordID: 1, Status: f.status}, nil
}
func (f *fakeRepo) Create(context.Context, int64, Input) (int64, error)  { return 5, nil }
func (f *fakeRepo) SetStatus(_ context.Context, _ int64, s string) error { f.status = s; return nil }
func (f *fakeRepo) List(context.Context, auth.Principal) ([]Request, error) {
	return nil, nil
}

var (
	landlord = auth.Principal{UserID: 1, Role: auth.RoleLandlord}
	tenant   = auth.Principal{UserID: 2, Role: auth.RoleTenant}
	other    = auth.Principal{UserID: 3, Role: auth.RoleTenant}
)

func TestCreateAndMoveRequest(t *testing.T) {
	repo := &fakeRepo{status: StatusNew}
	svc := NewService(repo, notify.Nop{})
	ctx := context.Background()
	if _, err := svc.Create(ctx, other, 1, Input{Title: "Течёт кран"}); apperr.KindOf(err) != apperr.KindForbidden {
		t.Errorf("посторонний не подаёт заявку, получено %v", err)
	}
	if _, err := svc.Create(ctx, tenant, 1, Input{Title: "Ой"}); apperr.KindOf(err) != apperr.KindValidation {
		t.Errorf("слишком короткое описание — 400, получено %v", err)
	}
	if _, err := svc.Create(ctx, tenant, 1, Input{Title: "Течёт кран на кухне"}); err != nil {
		t.Fatalf("арендатор должен подать заявку: %v", err)
	}
	if err := svc.SetStatus(ctx, tenant, 5, StatusDone); apperr.KindOf(err) != apperr.KindForbidden {
		t.Errorf("статус меняет только арендодатель, получено %v", err)
	}
	if err := svc.SetStatus(ctx, landlord, 5, StatusInProgress); err != nil || repo.status != StatusInProgress {
		t.Fatalf("арендодатель берёт заявку в работу: %v", err)
	}
	if err := svc.SetStatus(ctx, landlord, 5, StatusNew); apperr.KindOf(err) != apperr.KindConflict {
		t.Errorf("вернуть заявку в «новые» нельзя, получено %v", err)
	}
}

func TestCreateOnFinishedLeaseIsConflict(t *testing.T) {
	svc := NewService(&fakeRepo{}, notify.Nop{})
	svc.now = func() time.Time { return time.Now().AddDate(0, 2, 0) } // договор уже закончился
	if _, err := svc.Create(context.Background(), tenant, 1, Input{Title: "Течёт кран"}); apperr.KindOf(err) != apperr.KindConflict {
		t.Errorf("по завершённому договору — 409, получено %v", err)
	}
}
