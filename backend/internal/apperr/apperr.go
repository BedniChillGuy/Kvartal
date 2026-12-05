// Package apperr описывает ошибки предметной области.
// Сервисы возвращают эти ошибки, а слой HTTP (пакет httpx) превращает их в коды ответа.
// Так бизнес-логика ничего не знает про HTTP.
package apperr

import "errors"

// Kind — вид ошибки.
type Kind int

const (
	KindValidation   Kind = iota + 1 // неверные входные данные → 400
	KindUnauthorized                 // не выполнен вход → 401
	KindForbidden                    // нет прав на действие → 403
	KindNotFound                     // объект не найден → 404
	KindConflict                     // действие противоречит состоянию данных → 409
)

// Error — ошибка с видом и понятным пользователю сообщением на русском языке.
type Error struct {
	Kind    Kind
	Message string
}

func (e *Error) Error() string { return e.Message }

func Invalid(msg string) error      { return &Error{KindValidation, msg} }
func Unauthorized(msg string) error { return &Error{KindUnauthorized, msg} }
func Forbidden(msg string) error    { return &Error{KindForbidden, msg} }
func NotFound(msg string) error     { return &Error{KindNotFound, msg} }
func Conflict(msg string) error     { return &Error{KindConflict, msg} }

// KindOf возвращает вид ошибки или 0, если это не ошибка предметной области.
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return 0
}
