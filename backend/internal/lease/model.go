// Package lease — модуль договоров аренды и платежей.
package lease

import (
	"time"

	"rental/internal/datex"
)

// Lease — договор аренды с краткой сводкой по платежам.
type Lease struct {
	ID              int64       `json:"id"`
	ApplicationID   int64       `json:"application_id"`
	PropertyID      int64       `json:"property_id"`
	PropertyTitle   string      `json:"property_title"`
	PropertyCity    string      `json:"property_city"`
	PropertyAddress string      `json:"property_address"`
	TenantID        int64       `json:"tenant_id"`
	TenantName      string      `json:"tenant_name"`
	TenantPhone     string      `json:"tenant_phone"`
	LandlordID      int64       `json:"landlord_id"`
	LandlordName    string      `json:"landlord_name"`
	LandlordPhone   string      `json:"landlord_phone"`
	StartDate       datex.Date  `json:"start_date"`
	EndDate         datex.Date  `json:"end_date"`
	PriceMonth      int         `json:"price_month"`
	Status          string      `json:"status"` // active | finished
	PaymentsTotal   int         `json:"payments_total"`
	PaymentsPaid    int         `json:"payments_paid"`
	NextDueDate     *datex.Date `json:"next_due_date"`
	OverdueCount    int         `json:"overdue_count"` // просроченные платежи
	ReviewID        *int64      `json:"review_id"`     // отзыв арендатора, если оставлен
	CreatedAt       time.Time   `json:"created_at"`
}

// Payment — один ежемесячный платёж по графику.
type Payment struct {
	ID      int64      `json:"id"`
	LeaseID int64      `json:"lease_id"`
	DueDate datex.Date `json:"due_date"`
	Amount  int        `json:"amount"`
	PaidAt  *time.Time `json:"paid_at"`
	Overdue bool       `json:"overdue"` // срок прошёл, а оплаты нет
}

// NewLease — данные для создания договора при одобрении заявки.
type NewLease struct {
	ApplicationID int64
	PropertyID    int64
	TenantID      int64
	StartDate     time.Time
	EndDate       time.Time
	PriceMonth    int
}

// PaymentInfo — участники договора, к которому относится платёж.
type PaymentInfo struct {
	LeaseID    int64
	TenantID   int64
	LandlordID int64
}

// NewPayment — строка графика платежей.
type NewPayment struct {
	DueDate time.Time
	Amount  int
}
