// Package datex содержит тип «дата без времени» для JSON в формате 2006-01-02.
package datex

import (
	"encoding/json"
	"time"
)

const layout = "2006-01-02"

// Date — календарная дата. В JSON записывается как "2026-12-01".
type Date struct{ time.Time }

// Of отбрасывает время суток и возвращает дату.
func Of(t time.Time) Date {
	return Date{time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)}
}

// Parse разбирает строку вида 2026-12-01.
func Parse(s string) (Date, error) {
	t, err := time.Parse(layout, s)
	if err != nil {
		return Date{}, err
	}
	return Date{t}, nil
}

func (d Date) String() string { return d.Format(layout) }

func (d Date) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.Format(layout))
}

func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	parsed, err := Parse(s)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}
