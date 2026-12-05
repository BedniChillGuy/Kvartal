# Архитектура системы «Квартал»

Документ связывает разделы отчёта курсовой работы с материалами в репозитории.
Диаграммы — исходники PlantUML в `docs/diagrams/*.puml`, изображения — в `docs/diagrams/png/`,
скриншоты интерфейса — в `docs/screenshots/`.

## Кратко

- **Стиль:** клиент-серверная архитектура; сервер — модульный монолит со слоями ([ADR-0001](adr/0001-architecture-style.md)).
- **Клиент:** веб-приложение на JavaScript без сборки (ES-модули, hash-роутер) — `frontend/`.
- **Сервер:** Go 1.26, `net/http`, `pgx`, JWT — `backend/` ([ADR-0002](adr/0002-backend-go.md), [ADR-0003](adr/0003-sql-without-orm.md), [ADR-0004](adr/0004-jwt-auth.md)).
- **Данные:** PostgreSQL 16, 10 таблиц — `backend/migrations/`; фотографии — файлы в Docker-томе `uploads`.
- **Инфраструктура:** Docker Compose — `nginx` + `api` + `db` ([ADR-0005](adr/0005-nginx-docker-compose.md)).
- **Контракт API:** OpenAPI 3, 34 операции — `api/openapi.yaml`, интерактивно — http://localhost:8080/swagger/.

## Материалы для разделов отчёта

| Раздел отчёта | Что брать из репозитория |
| --- | --- |
| 1. Предметная область, требования | `01-use-case`, `13-gantt` |
| 2. Выбор архитектурного стиля | [ADR-0001](adr/0001-architecture-style.md) |
| 3.1 Компоненты системы | `02-c4-context`, `03-c4-container`, `04-components` |
| 3.2 Взаимодействие компонентов | `05-sequence-approve`, `06-states`, `07-dfd-level0`, `08-dfd-level1` |
| 3.3 API и контракты | `api/openapi.yaml`, скриншот `06-swagger`, таблица ниже |
| 3.4 Модель данных | `09-er`, `backend/migrations/*.sql` |
| 3.5 Инфраструктура, CI/CD | `10-deployment`, `11-deployment-target`, `12-ci`, `docker-compose.yml`, `.github/workflows/ci.yml` |
| 4. Паттерны | таблица «требование → паттерн → код» ниже |
| 5. Технологии | ADR-0002…0005, `backend/Dockerfile` |
| 6. Прототип | скриншоты, [test-results.md](test-results.md) |

## Модули сервера

| Модуль | Ответственность | Ключевые файлы |
| --- | --- | --- |
| `auth` | Регистрация, вход, JWT, роли (арендатор, арендодатель, администратор), блокировка | `jwt.go`, `service.go` |
| `property` | Объявления: поиск с фильтрами и текстом, фото, избранное, кабинет | `repository.go` (`Search`), `service.go` (`AddPhoto`) |
| `application` | Заявки и транзакция одобрения | `service.go` (`Approve`), `repository.go` (`InTx`, `LockApplication`) |
| `lease` | Договоры, график платежей, отметка оплаты | `schedule.go`, `repository.go` (`MarkPaid`) |
| `review` | Отзывы и рейтинг (ФТ-16) | `review.go` |
| `maintenance` | Заявки на ремонт, автомат статусов (ФТ-15) | `maintenance.go` (`CanMove`) |
| `notify` | Уведомления (ФТ-17), интерфейс `Notifier` | `notify.go` |
| `admin` | Сводка, блокировка, модерация (ФТ-18) | `admin.go` |
| `storage` | Файлы фотографий на диске | `storage.go` |
| `demo` | Первичное заполнение базы, встроенные изображения и обновление старых демо-иллюстраций | `demo.go`, `images.go`, `photos/` |
| `app` | Сборка зависимостей и карта маршрутов | `router.go` |
| `apperr`, `httpx`, `datex`, `db` | Ошибки, HTTP-помощники, даты, миграции | — |

## Эндпоинты REST API

| Метод и путь | Доступ | Назначение |
| --- | --- | --- |
| `POST /api/auth/register` · `POST /api/auth/login` · `GET /api/me` | все / вошедшие | Регистрация, вход, профиль (ФТ-1, ФТ-2) |
| `GET /api/properties` | все | Поиск: текст, город, тип, комнаты, цена, площадь, сортировка (ФТ-4) |
| `GET /api/properties/{id}` | все | Карточка с фото и рейтингом (ФТ-5) |
| `POST /api/properties` · `PUT /api/properties/{id}` · `DELETE /api/properties/{id}` | арендодатель, владелец | Публикация, редактирование, снятие (ФТ-6, ФТ-7) |
| `GET /api/my/properties` · `GET /api/cities` | арендодатель / все | Кабинет, города для фильтра |
| `POST /api/properties/{id}/photos` · `DELETE /api/photos/{id}` | владелец | Фотографии (ФТ-14) |
| `GET /api/favorites` · `PUT|DELETE /api/favorites/{id}` | вошедшие | Избранное |
| `POST /api/properties/{id}/applications` · `GET /api/applications` | арендатор / вошедшие | Заявки (ФТ-8, ФТ-9) |
| `POST /api/applications/{id}/approve` · `.../reject` | владелец объекта | Решение по заявке, договор и график (ФТ-10, ФТ-11) |
| `GET /api/leases` · `GET /api/leases/{id}/payments` · `POST /api/payments/{id}/pay` | участники | Договоры, график, оплата (ФТ-12, ФТ-13) |
| `GET /api/properties/{id}/reviews` · `POST /api/leases/{id}/review` | все / арендатор | Отзывы (ФТ-16) |
| `GET /api/maintenance` · `POST /api/leases/{id}/maintenance` · `PATCH /api/maintenance/{id}` | участники | Ремонт (ФТ-15) |
| `GET /api/notifications` · `POST /api/notifications/read` | вошедшие | Уведомления (ФТ-17) |
| `GET /api/admin/stats` · `GET /api/admin/users` · `POST /api/admin/users/{id}/block` · `DELETE /api/admin/properties/{id}` | администратор | Администрирование (ФТ-18) |
| `GET /api/health` | все | Проверка сервиса и БД |

## Паттерны: требование → паттерн → код

| Требование | Паттерн | Где в коде |
| --- | --- | --- |
| Разделение ответственности, тестируемость | Многоуровневая архитектура (Layered): handler → service → repository | каждый модуль в `backend/internal/*` |
| Независимость логики от СУБД, модульные тесты | Repository + интерфейсы хранилищ | `property/service.go` (`store`), `application/service.go` (`Store`, `Tx`) |
| Атомарное одобрение заявки (ФТ-11, НФТ-3) | Unit of Work (транзакция) | `application/repository.go` — `InTx` |
| Защита от двойного одобрения (НФТ-4) | Пессимистическая блокировка с фиксированным порядком | `pgTx.LockApplication` (`FOR UPDATE`) |
| Защита от двойной оплаты | Условное обновление (compare-and-set) | `lease/repository.go` — `MarkPaid` |
| Слабая связность модулей при уведомлениях | Observer (наблюдатель) через интерфейс `Notifier` | `notify`, вызовы в `application`, `lease`, `review`, `maintenance` |
| Допустимые переходы статуса ремонта | State machine (конечный автомат) | `maintenance.CanMove` |
| Явные зависимости, подмена в тестах | Dependency Injection через конструкторы | `app/router.go` |
| Аутентификация, журнал, обработка паники | Middleware (Chain of Responsibility) | `httpx.Recoverer`, `httpx.Logger`, `auth.Middleware` |
| Ошибки домена без привязки к HTTP | Доменные ошибки + отображение на коды | `apperr`, `httpx.WriteError` |
| Передача данных между слоями | DTO | `RegisterInput`, `property.Input`, `ApplyInput` |
| Разделение по предметным областям | Ограниченные контексты (идея DDD) | модули `auth`, `property`, `application`, `lease`, … |
| Единая точка входа, раздача файлов | Reverse Proxy / простой API Gateway | `nginx/nginx.conf` |
| Чтение сводных данных без отдельных запросов | Денормализация в запросе чтения (элемент CQRS) | подзапросы обложки и рейтинга в `property/repository.go` |

Рассмотрены и **не применены**: полноценный CQRS с отдельной моделью чтения — нагрузка мала;
Saga — нет распределённых транзакций в монолите; Event Sourcing — история изменений не требуется;
MVVM-фреймворк в клиенте — интерфейс небольшой.

## Найденная при тестировании проблема

Первая версия `LockApplication` блокировала заявку и объект одним запросом `… JOIN … FOR UPDATE`.
Интеграционный тест с двумя **одновременными** одобрениями заявок на один объект получил
`ERROR: deadlock detected (SQLSTATE 40P01)`:

1. Транзакция A заблокировала заявку 1 и объект, затем пыталась отклонить заявку 2.
2. Транзакция B к этому моменту заблокировала заявку 2 и ждала объект.

Исправление: сначала блокируется строка объекта, затем заявки. Все одобрения по одному объекту
выстраиваются в очередь, вторая транзакция видит, что её заявка уже отклонена, и получает 409.
