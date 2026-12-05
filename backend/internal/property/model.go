// Package property — модуль объектов недвижимости: публикация, поиск, редактирование.
package property

import (
	"time"
	"unicode/utf8"

	"rental/internal/apperr"
)

// Типы объектов.
const (
	KindApartment = "apartment" // квартира
	KindRoom      = "room"      // комната
	KindHouse     = "house"     // дом
)

// Property — объект недвижимости, выставленный на аренду.
type Property struct {
	ID          int64     `json:"id"`
	OwnerID     int64     `json:"owner_id"`
	OwnerName   string    `json:"owner_name"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Kind        string    `json:"kind"`
	City        string    `json:"city"`
	Address     string    `json:"address"`
	Rooms       int       `json:"rooms"` // 0 — студия
	AreaM2      float64   `json:"area_m2"`
	Floor       *int      `json:"floor"`
	PriceMonth  int       `json:"price_month"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	CoverURL    string    `json:"cover_url"`    // первая фотография; пусто, если фото нет
	PhotoCount  int       `json:"photo_count"`  // сколько всего фотографий
	RatingAvg   *float64  `json:"rating_avg"`   // средняя оценка по отзывам (ФТ-16)
	ReviewCount int       `json:"review_count"` // число отзывов
	Photos      []Photo   `json:"photos,omitempty"`
	// Только в кабинете арендодателя: сколько заявок ждут решения.
	PendingApplications *int `json:"pending_applications,omitempty"`
}

// Photo — фотография объекта (ФТ-14).
type Photo struct {
	ID  int64  `json:"id"`
	URL string `json:"url"`
}

// Ограничения на фотографии.
const (
	MaxPhotos    = 12
	MaxPhotoSize = 5 << 20 // 5 МБ
)

// Input — данные формы объявления.
type Input struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Kind        string  `json:"kind"`
	City        string  `json:"city"`
	Address     string  `json:"address"`
	Rooms       int     `json:"rooms"`
	AreaM2      float64 `json:"area_m2"`
	Floor       *int    `json:"floor"`
	PriceMonth  int     `json:"price_month"`
	IsActive    *bool   `json:"is_active,omitempty"` // учитывается только при редактировании
}

// Validate проверяет поля объявления и возвращает понятную ошибку.
func (in Input) Validate() error {
	switch {
	case !between(utf8.RuneCountInString(in.Title), 5, 120):
		return apperr.Invalid("заголовок должен содержать от 5 до 120 символов")
	case utf8.RuneCountInString(in.Description) > 3000:
		return apperr.Invalid("описание не должно превышать 3000 символов")
	case in.Kind != KindApartment && in.Kind != KindRoom && in.Kind != KindHouse:
		return apperr.Invalid("тип объекта: квартира, комната или дом")
	case !between(utf8.RuneCountInString(in.City), 2, 60):
		return apperr.Invalid("укажите город")
	case !between(utf8.RuneCountInString(in.Address), 3, 200):
		return apperr.Invalid("укажите адрес")
	case !between(in.Rooms, 0, 20):
		return apperr.Invalid("число комнат — от 0 (студия) до 20")
	case in.AreaM2 <= 0 || in.AreaM2 > 10000:
		return apperr.Invalid("площадь должна быть больше 0 и не больше 10 000 м²")
	case in.Floor != nil && !between(*in.Floor, -2, 200):
		return apperr.Invalid("этаж указан некорректно")
	case !between(in.PriceMonth, 1000, 10_000_000):
		return apperr.Invalid("цена должна быть от 1 000 до 10 000 000 ₽ в месяц")
	}
	return nil
}

func between(v, lo, hi int) bool { return v >= lo && v <= hi }

// Filter — параметры поиска (ФТ-4).
type Filter struct {
	Query    string // поиск по заголовку, адресу и описанию
	City     string
	Kind     string
	MinArea  int
	MinPrice int
	MaxPrice int
	Rooms    []int // 4 означает «4 и больше»
	Sort     string
	Page     int
	PerPage  int
}

// Page — страница результатов поиска.
type Page struct {
	Items   []Property `json:"items"`
	Total   int        `json:"total"`
	Page    int        `json:"page"`
	PerPage int        `json:"per_page"`
}

// CityCount — город и число активных объявлений в нём.
type CityCount struct {
	City  string `json:"city"`
	Count int    `json:"count"`
}
