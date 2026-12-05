// Package application — модуль заявок на аренду: подача, просмотр, одобрение и отклонение.
package application

import (
	"time"

	"rental/internal/datex"
)

// Статусы заявки.
const (
	StatusPending  = "pending"  // на рассмотрении
	StatusApproved = "approved" // одобрена, создан договор
	StatusRejected = "rejected" // отклонена
)

// Application — заявка арендатора на объект.
type Application struct {
	ID              int64      `json:"id"`
	PropertyID      int64      `json:"property_id"`
	PropertyTitle   string     `json:"property_title"`
	PropertyCity    string     `json:"property_city"`
	PropertyAddress string     `json:"property_address"`
	PriceMonth      int        `json:"price_month"`
	TenantID        int64      `json:"tenant_id"`
	TenantName      string     `json:"tenant_name"`
	TenantPhone     string     `json:"tenant_phone"` // видит только арендатор и арендодатель этого объекта (НФТ-9)
	Message         string     `json:"message"`
	DesiredStart    datex.Date `json:"desired_start"`
	Months          int        `json:"months"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"created_at"`
	DecidedAt       *time.Time `json:"decided_at"`
	LeaseID         *int64     `json:"lease_id"` // заполнен у одобренной заявки
}

// ApplyInput — данные формы заявки (ФТ-8).
type ApplyInput struct {
	DesiredStart string `json:"desired_start"` // ГГГГ-ММ-ДД
	Months       int    `json:"months"`
	Message      string `json:"message"`
}

// NewApplication — проверенные данные для сохранения заявки.
type NewApplication struct {
	PropertyID   int64
	TenantID     int64
	Message      string
	DesiredStart time.Time
	Months       int
}

// PropertyInfo — то, что нужно знать об объекте при подаче заявки.
type PropertyInfo struct {
	ID       int64
	OwnerID  int64
	Title    string
	IsActive bool
}

// Locked — заявка, заблокированная внутри транзакции одобрения, вместе с данными объекта.
type Locked struct {
	ID            int64
	PropertyID    int64
	PropertyTitle string
	OwnerID       int64
	TenantID      int64
	Status        string
	DesiredStart  time.Time
	Months        int
	PriceMonth    int
}

// ApproveResult — итог одобрения заявки.
type ApproveResult struct {
	ApplicationID  int64 `json:"application_id"`
	LeaseID        int64 `json:"lease_id"`
	Payments       int   `json:"payments"`
	RejectedOthers int64 `json:"rejected_others"`
}
