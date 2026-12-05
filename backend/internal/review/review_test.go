package review

import (
	"context"
	"testing"
	"time"

	"rental/internal/apperr"
	"rental/internal/auth"
	"rental/internal/notify"
)

// Договор 1 арендатора 2 начался неделю назад, договор 2 начнётся через месяц.
type fakeRepo struct{ created map[int64]bool }

func (f *fakeRepo) LeaseInfo(_ context.Context, id int64) (LeaseInfo, error) {
	start := time.Now().AddDate(0, 0, -7)
	if id == 2 {
		start = time.Now().AddDate(0, 1, 0)
	}
	return LeaseInfo{TenantID: 2, LandlordID: 1, PropertyID: 10, StartDate: start}, nil
}

func (f *fakeRepo) Create(_ context.Context, leaseID, _, _ int64, _ Input) (int64, error) {
	if f.created[leaseID] {
		return 0, apperr.Conflict("отзыв по этому договору уже оставлен")
	}
	f.created[leaseID] = true
	return 1, nil
}

func (f *fakeRepo) ByProperty(context.Context, int64) ([]Review, error) { return nil, nil }

func TestReviewRules(t *testing.T) {
	svc := NewService(&fakeRepo{created: map[int64]bool{}}, notify.Nop{})
	ctx := context.Background()
	tenant := auth.Principal{UserID: 2, Role: auth.RoleTenant}
	stranger := auth.Principal{UserID: 3, Role: auth.RoleTenant}

	if _, err := svc.Create(ctx, tenant, 1, Input{Rating: 6}); apperr.KindOf(err) != apperr.KindValidation {
		t.Errorf("оценка 6 — 400, получено %v", err)
	}
	if _, err := svc.Create(ctx, stranger, 1, Input{Rating: 5}); apperr.KindOf(err) != apperr.KindForbidden {
		t.Errorf("отзыв по чужому договору — 403, получено %v", err)
	}
	if _, err := svc.Create(ctx, tenant, 2, Input{Rating: 5}); apperr.KindOf(err) != apperr.KindConflict {
		t.Errorf("отзыв до начала аренды — 409, получено %v", err)
	}
	if _, err := svc.Create(ctx, tenant, 1, Input{Rating: 5, Text: "Отлично"}); err != nil {
		t.Fatalf("арендатор оставляет отзыв: %v", err)
	}
	if _, err := svc.Create(ctx, tenant, 1, Input{Rating: 4}); apperr.KindOf(err) != apperr.KindConflict {
		t.Errorf("второй отзыв по договору — 409, получено %v", err)
	}
}
