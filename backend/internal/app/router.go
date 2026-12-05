// Package app собирает приложение: создаёт репозитории, сервисы и обработчики
// и связывает их с маршрутами HTTP. Здесь видна вся карта API.
package app

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"rental/internal/admin"
	"rental/internal/application"
	"rental/internal/auth"
	"rental/internal/httpx"
	"rental/internal/lease"
	"rental/internal/maintenance"
	"rental/internal/notify"
	"rental/internal/property"
	"rental/internal/review"
	"rental/internal/storage"
)

// Config — настройки HTTP-слоя.
type Config struct {
	JWTSecret string
	TokenTTL  time.Duration
	UploadDir string // каталог с загруженными фотографиями
	StaticDir string // если задан, сервер сам раздаёт фронтенд (удобно для запуска без Docker)
}

// NewRouter создаёт обработчик всех запросов. Зависимости передаются явно
// через конструкторы (Dependency Injection), без глобальных переменных.
func NewRouter(pool *pgxpool.Pool, cfg Config) http.Handler {
	tokens := auth.NewTokens(cfg.JWTSecret, cfg.TokenTTL)
	notifier := notify.NewStore(pool)
	files := storage.NewDisk(cfg.UploadDir)

	authH := auth.NewHandler(auth.NewService(auth.NewRepository(pool), tokens))
	propH := property.NewHandler(property.NewService(property.NewRepository(pool), files))
	appH := application.NewHandler(application.NewService(application.NewStore(pool), notifier))
	leaseH := lease.NewHandler(lease.NewService(lease.NewRepository(pool), notifier))
	reviewH := review.NewHandler(review.NewService(review.NewRepository(pool), notifier))
	maintH := maintenance.NewHandler(maintenance.NewService(maintenance.NewRepository(pool), notifier))
	adminH := admin.New(pool, notifier)

	type h = httpx.HandlerFunc
	landlord := func(f h) http.Handler { return auth.RequireRole(auth.RoleLandlord, f) }
	tenant := func(f h) http.Handler { return auth.RequireRole(auth.RoleTenant, f) }
	adminOnly := func(f h) http.Handler { return auth.RequireRole(auth.RoleAdmin, f) }
	user := func(f h) http.Handler { return auth.RequireAuth(f) }

	mux := http.NewServeMux()

	// Служебное
	mux.Handle("GET /api/health", h(func(w http.ResponseWriter, r *http.Request) error {
		if err := pool.Ping(r.Context()); err != nil {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db unavailable"})
			return nil
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return nil
	}))

	// Пользователи
	mux.Handle("POST /api/auth/register", h(authH.Register))
	mux.Handle("POST /api/auth/login", h(authH.Login))
	mux.Handle("GET /api/me", user(authH.Me))

	// Объекты недвижимости
	mux.Handle("GET /api/properties", h(propH.Search))
	mux.Handle("GET /api/properties/{id}", h(propH.Get))
	mux.Handle("POST /api/properties", landlord(propH.Create))
	mux.Handle("PUT /api/properties/{id}", landlord(propH.Update))
	mux.Handle("DELETE /api/properties/{id}", landlord(propH.Delete))
	mux.Handle("GET /api/my/properties", landlord(propH.Mine))
	mux.Handle("GET /api/cities", h(propH.Cities))

	// Фотографии (ФТ-14) и избранное
	mux.Handle("POST /api/properties/{id}/photos", landlord(propH.UploadPhoto))
	mux.Handle("DELETE /api/photos/{id}", landlord(propH.DeletePhoto))
	mux.Handle("GET /api/favorites", user(propH.Favorites))
	mux.Handle("PUT /api/favorites/{id}", user(propH.AddFavorite))
	mux.Handle("DELETE /api/favorites/{id}", user(propH.RemoveFavorite))

	// Заявки
	mux.Handle("POST /api/properties/{id}/applications", tenant(appH.Apply))
	mux.Handle("GET /api/applications", user(appH.List))
	mux.Handle("POST /api/applications/{id}/approve", landlord(appH.Approve))
	mux.Handle("POST /api/applications/{id}/reject", landlord(appH.Reject))

	// Договоры и платежи
	mux.Handle("GET /api/leases", user(leaseH.List))
	mux.Handle("GET /api/leases/{id}/payments", user(leaseH.Payments))
	mux.Handle("POST /api/payments/{id}/pay", tenant(leaseH.Pay))

	// Отзывы (ФТ-16)
	mux.Handle("GET /api/properties/{id}/reviews", h(reviewH.ByProperty))
	mux.Handle("POST /api/leases/{id}/review", tenant(reviewH.Create))

	// Заявки на ремонт (ФТ-15)
	mux.Handle("GET /api/maintenance", user(maintH.List))
	mux.Handle("POST /api/leases/{id}/maintenance", tenant(maintH.Create))
	mux.Handle("PATCH /api/maintenance/{id}", landlord(maintH.SetStatus))

	// Уведомления (ФТ-17)
	mux.Handle("GET /api/notifications", user(h(notifier.ListHandler)))
	mux.Handle("POST /api/notifications/read", user(h(notifier.ReadAllHandler)))

	// Администрирование (ФТ-18)
	mux.Handle("GET /api/admin/stats", adminOnly(adminH.Stats))
	mux.Handle("GET /api/admin/users", adminOnly(adminH.Users))
	mux.Handle("POST /api/admin/users/{id}/block", adminOnly(adminH.Block))
	mux.Handle("DELETE /api/admin/properties/{id}", adminOnly(adminH.HideProperty))

	// Неизвестный путь внутри /api/ — ответ JSON, а не HTML.
	mux.Handle("/api/", h(func(w http.ResponseWriter, r *http.Request) error {
		httpx.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "метод API не найден"})
		return nil
	}))

	// Фотографии. В Docker их раздаёт Nginx, этот маршрут нужен при запуске без него.
	if cfg.UploadDir != "" {
		mux.Handle("GET /uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir(cfg.UploadDir))))
	}
	if cfg.StaticDir != "" {
		mux.Handle("/", http.FileServer(http.Dir(cfg.StaticDir)))
	}

	// Цепочка middleware (Chain of Responsibility): восстановление после паники → журнал → разбор JWT.
	return httpx.Recoverer(httpx.Logger(tokens.Middleware(mux)))
}
