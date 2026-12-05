package lease

import (
	"testing"
	"time"
)

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestAddMonthsClampsToMonthEnd(t *testing.T) {
	cases := []struct {
		from time.Time
		n    int
		want time.Time
	}{
		{date(2026, 1, 15), 1, date(2026, 2, 15)},
		{date(2026, 1, 31), 1, date(2026, 2, 28)},
		{date(2028, 1, 31), 1, date(2028, 2, 29)}, // високосный год
		{date(2026, 1, 31), 2, date(2026, 3, 31)},
		{date(2026, 11, 30), 3, date(2027, 2, 28)},
		{date(2026, 12, 1), 12, date(2027, 12, 1)},
	}
	for _, c := range cases {
		if got := AddMonths(c.from, c.n); !got.Equal(c.want) {
			t.Errorf("AddMonths(%s, %d) = %s, ожидалось %s",
				c.from.Format(time.DateOnly), c.n, got.Format(time.DateOnly), c.want.Format(time.DateOnly))
		}
	}
}

func TestBuildSchedule(t *testing.T) {
	end, payments := BuildSchedule(date(2026, 12, 1), 11, 45000)
	if len(payments) != 11 {
		t.Fatalf("ожидалось 11 платежей, получено %d", len(payments))
	}
	if !payments[0].DueDate.Equal(date(2026, 12, 1)) || !payments[10].DueDate.Equal(date(2027, 10, 1)) {
		t.Errorf("неверные даты платежей: первый %s, последний %s",
			payments[0].DueDate.Format(time.DateOnly), payments[10].DueDate.Format(time.DateOnly))
	}
	for _, p := range payments {
		if p.Amount != 45000 {
			t.Fatalf("сумма платежа %d, ожидалось 45000", p.Amount)
		}
	}
	if !end.Equal(date(2027, 10, 31)) {
		t.Errorf("дата окончания %s, ожидалась 2027-10-31", end.Format(time.DateOnly))
	}
}
