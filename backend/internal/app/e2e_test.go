package app

// Интеграционный тест: настоящий HTTP-роутер и настоящая PostgreSQL.
// Запускается, только если задана переменная TEST_DATABASE_URL, например:
//   TEST_DATABASE_URL=postgres://rental:rental@localhost:5433/rental_test?sslmode=disable go test ./...
// (порт 5433 и отдельная база rental_test — из docker-compose.yml, демо-данные тест не трогает).

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"rental/internal/db"
	"rental/migrations"
)

type client struct {
	t    *testing.T
	base string
}

// call выполняет запрос и проверяет код ответа. Тело ответа декодируется в out, если он задан.
func (c client) call(method, path, token string, body any, wantStatus int, out any) {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, c.base+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		var e map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&e)
		c.t.Fatalf("%s %s: код %d, ожидался %d, ответ %v", method, path, resp.StatusCode, wantStatus, e)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			c.t.Fatalf("%s %s: разбор ответа: %v", method, path, err)
		}
	}
}

func (c client) register(email, role string) string {
	var res struct{ Token string }
	c.call("POST", "/api/auth/register", "", map[string]string{
		"email": email, "password": "password123", "full_name": "Тестовый Пользователь",
		"phone": "+7 900 000-00-00", "role": role,
	}, http.StatusCreated, &res)
	return res.Token
}

func TestEndToEndRentalScenario(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL не задан — интеграционный тест пропущен")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewRouter(pool, Config{JWTSecret: "test", TokenTTL: time.Hour, UploadDir: t.TempDir()}))
	defer srv.Close()
	c := client{t: t, base: srv.URL}

	suffix := time.Now().UnixNano()
	landlord := c.register(fmt.Sprintf("landlord-%d@test.ru", suffix), "landlord")
	tenantA := c.register(fmt.Sprintf("tenant-a-%d@test.ru", suffix), "tenant")
	tenantB := c.register(fmt.Sprintf("tenant-b-%d@test.ru", suffix), "tenant")
	stranger := c.register(fmt.Sprintf("stranger-%d@test.ru", suffix), "landlord")

	// Арендодатель публикует объект; арендатор не может (ФТ-3).
	prop := map[string]any{"title": "2-комн. квартира у метро", "kind": "apartment", "city": "Тестоград",
		"address": "ул. Тестовая, 1", "rooms": 2, "area_m2": 54.5, "floor": 5, "price_month": 45000}
	c.call("POST", "/api/properties", tenantA, prop, http.StatusForbidden, nil)
	var created struct{ ID int64 }
	c.call("POST", "/api/properties", landlord, prop, http.StatusCreated, &created)

	// Чужой арендодатель не может изменить объект (НФТ-7).
	c.call("PUT", fmt.Sprintf("/api/properties/%d", created.ID), stranger, prop, http.StatusForbidden, nil)

	// Объект находится поиском по городу (ФТ-4).
	var page struct{ Total int }
	c.call("GET", "/api/properties?city=Тестоград&rooms=2", "", nil, http.StatusOK, &page)
	if page.Total < 1 {
		t.Fatalf("объект не найден поиском")
	}

	// Два арендатора подают заявки; повторная заявка того же арендатора — 409.
	start := time.Now().AddDate(0, 0, 7).Format(time.DateOnly)
	applyPath := fmt.Sprintf("/api/properties/%d/applications", created.ID)
	var appA, appB struct{ ID int64 }
	c.call("POST", applyPath, tenantA, map[string]any{"desired_start": start, "months": 6}, http.StatusCreated, &appA)
	c.call("POST", applyPath, tenantA, map[string]any{"desired_start": start, "months": 6}, http.StatusConflict, nil)
	c.call("POST", applyPath, tenantB, map[string]any{"desired_start": start, "months": 12}, http.StatusCreated, &appB)

	// Одновременное одобрение обеих заявок: договор должен появиться ровно один (НФТ-4).
	codes := make(chan int, 2)
	var wg sync.WaitGroup
	for _, id := range []int64{appA.ID, appB.ID} {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			req, _ := http.NewRequest("POST", fmt.Sprintf("%s/api/applications/%d/approve", srv.URL, id), nil)
			req.Header.Set("Authorization", "Bearer "+landlord)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			resp.Body.Close()
			codes <- resp.StatusCode
		}(id)
	}
	wg.Wait()
	close(codes)
	ok, conflict := 0, 0
	for code := range codes {
		switch code {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("ожидалось одно успешное одобрение и один конфликт, получено ok=%d conflict=%d", ok, conflict)
	}

	// Объект снят с публикации и больше не ищется.
	var prop2 struct {
		IsActive bool `json:"is_active"`
	}
	c.call("GET", fmt.Sprintf("/api/properties/%d", created.ID), "", nil, http.StatusOK, &prop2)
	if prop2.IsActive {
		t.Errorf("после одобрения объект должен быть снят с публикации")
	}

	// У арендодателя один договор; находим арендатора-победителя.
	var leases []struct {
		ID            int64
		TenantID      int64 `json:"tenant_id"`
		PaymentsTotal int   `json:"payments_total"`
	}
	c.call("GET", "/api/leases", landlord, nil, http.StatusOK, &leases)
	if len(leases) != 1 {
		t.Fatalf("ожидался 1 договор, получено %d", len(leases))
	}
	winner, loser := tenantA, tenantB
	var me struct{ ID int64 }
	c.call("GET", "/api/me", tenantA, nil, http.StatusOK, &me)
	if leases[0].TenantID != me.ID {
		winner, loser = tenantB, tenantA
	}

	// График платежей доступен участникам и недоступен посторонним.
	var payments []struct{ ID int64 }
	paymentsPath := fmt.Sprintf("/api/leases/%d/payments", leases[0].ID)
	c.call("GET", paymentsPath, winner, nil, http.StatusOK, &payments)
	if len(payments) != leases[0].PaymentsTotal || len(payments) == 0 {
		t.Fatalf("число платежей %d не совпадает со сводкой %d", len(payments), leases[0].PaymentsTotal)
	}
	c.call("GET", paymentsPath, loser, nil, http.StatusForbidden, nil)

	// Оплату отмечает только арендатор и только один раз (ФТ-13).
	payPath := fmt.Sprintf("/api/payments/%d/pay", payments[0].ID)
	c.call("POST", payPath, landlord, nil, http.StatusForbidden, nil)
	c.call("POST", payPath, loser, nil, http.StatusForbidden, nil)
	c.call("POST", payPath, winner, nil, http.StatusOK, nil)
	c.call("POST", payPath, winner, nil, http.StatusConflict, nil)

	// Без токена закрытые методы недоступны (НФТ-6).
	c.call("GET", "/api/leases", "", nil, http.StatusUnauthorized, nil)
	c.call("GET", "/api/leases", "not-a-token", nil, http.StatusUnauthorized, nil)

	// ----- Расширенные функции -----

	// Фотография (ФТ-14): загрузить может только владелец, не-картинка отклоняется.
	photoPath := fmt.Sprintf("/api/properties/%d/photos", created.ID)
	c.upload(photoPath, landlord, pngBytes, http.StatusCreated)
	c.upload(photoPath, stranger, pngBytes, http.StatusForbidden)
	c.upload(photoPath, landlord, []byte("<script>alert(1)</script>"), http.StatusBadRequest)
	var withPhoto struct {
		CoverURL string `json:"cover_url"`
		Photos   []struct{ ID int64 }
	}
	c.call("GET", fmt.Sprintf("/api/properties/%d", created.ID), "", nil, http.StatusOK, &withPhoto)
	if len(withPhoto.Photos) != 1 || withPhoto.CoverURL == "" {
		t.Errorf("ожидалась одна фотография-обложка, получено %+v", withPhoto)
	}

	// Избранное.
	favPath := fmt.Sprintf("/api/favorites/%d", created.ID)
	c.call("PUT", favPath, loser, nil, http.StatusNoContent, nil)
	var favs []struct{ ID int64 }
	c.call("GET", "/api/favorites", loser, nil, http.StatusOK, &favs)
	if len(favs) != 1 {
		t.Errorf("в избранном должен быть 1 объект, получено %d", len(favs))
	}

	// Ремонт (ФТ-15): заявку подаёт арендатор, статус меняет арендодатель, назад — нельзя.
	var maint struct{ ID int64 }
	c.call("POST", fmt.Sprintf("/api/leases/%d/maintenance", leases[0].ID), winner,
		map[string]string{"title": "Течёт кран на кухне"}, http.StatusCreated, &maint)
	maintPath := fmt.Sprintf("/api/maintenance/%d", maint.ID)
	c.call("PATCH", maintPath, winner, map[string]string{"status": "done"}, http.StatusForbidden, nil)
	c.call("PATCH", maintPath, landlord, map[string]string{"status": "in_progress"}, http.StatusNoContent, nil)
	c.call("PATCH", maintPath, landlord, map[string]string{"status": "new"}, http.StatusConflict, nil)

	// Отзыв (ФТ-16): аренда начнётся через неделю — отзыв пока нельзя.
	c.call("POST", fmt.Sprintf("/api/leases/%d/review", leases[0].ID), winner,
		map[string]any{"rating": 5, "text": "Отлично"}, http.StatusConflict, nil)

	// Уведомления (ФТ-17): арендодатель получил уведомления о заявках, оплате и ремонте.
	var notes struct {
		Items  []struct{ Text string }
		Unread int
	}
	c.call("GET", "/api/notifications", landlord, nil, http.StatusOK, &notes)
	if notes.Unread < 4 {
		t.Errorf("ожидалось не меньше 4 непрочитанных уведомлений, получено %d", notes.Unread)
	}
	c.call("POST", "/api/notifications/read", landlord, nil, http.StatusNoContent, nil)

	// Администрирование (ФТ-18): делаем stranger администратором напрямую в базе.
	strangerEmail := fmt.Sprintf("stranger-%d@test.ru", suffix)
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'admin' WHERE email = $1`, strangerEmail); err != nil {
		t.Fatal(err)
	}
	var adminLogin struct{ Token string }
	c.call("POST", "/api/auth/login", "", map[string]string{"email": strangerEmail, "password": "password123"}, http.StatusOK, &adminLogin)
	c.call("GET", "/api/admin/stats", landlord, nil, http.StatusForbidden, nil)
	c.call("GET", "/api/admin/stats", adminLogin.Token, nil, http.StatusOK, nil)
	var loserMe struct{ ID int64 }
	c.call("GET", "/api/me", loser, nil, http.StatusOK, &loserMe)
	c.call("POST", fmt.Sprintf("/api/admin/users/%d/block", loserMe.ID), adminLogin.Token, map[string]bool{"blocked": true}, http.StatusNoContent, nil)
	loserEmail := fmt.Sprintf("tenant-b-%d@test.ru", suffix)
	if loser == tenantA {
		loserEmail = fmt.Sprintf("tenant-a-%d@test.ru", suffix)
	}
	c.call("POST", "/api/auth/login", "", map[string]string{"email": loserEmail, "password": "password123"}, http.StatusForbidden, nil)
}

// pngBytes — минимальный корректный PNG 1×1.
var pngBytes = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4, 0x89, 0x00, 0x00,
	0x00, 0x0D, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00, 0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D,
	0xB4, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE, 0x42, 0x60, 0x82}

// upload отправляет файл как multipart/form-data в поле photo.
func (c client) upload(path, token string, data []byte, wantStatus int) {
	c.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, _ := w.CreateFormFile("photo", "photo.png")
	_, _ = part.Write(data)
	_ = w.Close()
	req, _ := http.NewRequest("POST", c.base+path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != wantStatus {
		c.t.Fatalf("POST %s: код %d, ожидался %d", path, resp.StatusCode, wantStatus)
	}
}
