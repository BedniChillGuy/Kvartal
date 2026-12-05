package lease

import "time"

// AddMonths прибавляет n месяцев к дате. Если в целевом месяце нет такого дня,
// берётся последний день месяца: 31 января + 1 месяц = 28 (29) февраля.
// Стандартный AddDate дал бы 3 марта, что для графика платежей неверно.
func AddMonths(d time.Time, n int) time.Time {
	year, month, day := d.Date()
	first := time.Date(year, month+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	lastDay := first.AddDate(0, 1, -1).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC)
}

// BuildSchedule строит график ежемесячных платежей (ФТ-11):
// первый платёж — в день начала аренды, далее раз в месяц.
// Возвращает дату окончания договора и список платежей.
func BuildSchedule(start time.Time, months, priceMonth int) (time.Time, []NewPayment) {
	payments := make([]NewPayment, months)
	for i := range payments {
		payments[i] = NewPayment{DueDate: AddMonths(start, i), Amount: priceMonth}
	}
	end := AddMonths(start, months).AddDate(0, 0, -1)
	return end, payments
}
