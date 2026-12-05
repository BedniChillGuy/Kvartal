// Package httpx содержит общие помощники HTTP-слоя: JSON-ответы, разбор запросов,
// преобразование ошибок в коды ответа и общие middleware.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"rental/internal/apperr"
)

// HandlerFunc — обработчик, который возвращает ошибку вместо того,
// чтобы самому писать ответ об ошибке. Это убирает повторяющийся код из обработчиков.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

func (f HandlerFunc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := f(w, r); err != nil {
		WriteError(w, r, err)
	}
}

// WriteJSON записывает ответ в формате JSON.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// WriteError превращает ошибку в ответ {"error": "..."} с подходящим кодом.
// Непредвиденные ошибки пишутся в лог, а клиент получает общее сообщение.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	switch apperr.KindOf(err) {
	case apperr.KindValidation:
		status = http.StatusBadRequest
	case apperr.KindUnauthorized:
		status = http.StatusUnauthorized
	case apperr.KindForbidden:
		status = http.StatusForbidden
	case apperr.KindNotFound:
		status = http.StatusNotFound
	case apperr.KindConflict:
		status = http.StatusConflict
	}
	msg := err.Error()
	if status == http.StatusInternalServerError {
		slog.Error("необработанная ошибка", "method", r.Method, "path", r.URL.Path, "err", err)
		msg = "внутренняя ошибка сервера"
	}
	WriteJSON(w, status, map[string]string{"error": msg})
}

// DecodeJSON читает тело запроса в dst. Размер тела ограничен 1 МБ.
func DecodeJSON(r *http.Request, dst any) error {
	body := http.MaxBytesReader(nil, r.Body, 1<<20)
	if err := json.NewDecoder(body).Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return apperr.Invalid("пустое тело запроса")
		}
		return apperr.Invalid("некорректный JSON в теле запроса")
	}
	return nil
}

// PathID достаёт числовой идентификатор из пути, например {id} в /api/properties/{id}.
func PathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.NotFound("ресурс не найден")
	}
	return id, nil
}

// statusRecorder запоминает код ответа для журнала запросов.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Logger пишет в журнал метод, путь, код ответа и длительность каждого запроса.
func Logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("запрос", "method", r.Method, "path", r.URL.Path, "status", rec.status, "duration", time.Since(start).String())
	})
}

// Recoverer перехватывает панику в обработчике, чтобы один сбойный запрос не уронил сервер.
func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				slog.Error("паника в обработчике", "path", r.URL.Path, "panic", v)
				WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "внутренняя ошибка сервера"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
