-- Расширение прототипа: фотографии (ФТ-14), заявки на ремонт (ФТ-15), отзывы (ФТ-16),
-- уведомления (ФТ-17), администрирование (ФТ-18), избранное.

-- Роль администратора и блокировка пользователей (ФТ-18).
ALTER TABLE users DROP CONSTRAINT users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('tenant', 'landlord', 'admin'));
ALTER TABLE users ADD COLUMN is_blocked BOOLEAN NOT NULL DEFAULT FALSE;

-- Фотографии объектов. Сами файлы лежат на диске (том uploads), в базе — только имена.
CREATE TABLE property_photos (
    id          BIGSERIAL PRIMARY KEY,
    property_id BIGINT      NOT NULL REFERENCES properties (id) ON DELETE CASCADE,
    file_name   TEXT        NOT NULL,
    position    INT         NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_photos_property ON property_photos (property_id, position, id);

-- Избранные объявления пользователя.
CREATE TABLE favorites (
    user_id     BIGINT      NOT NULL REFERENCES users (id),
    property_id BIGINT      NOT NULL REFERENCES properties (id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, property_id)
);

-- Отзывы арендаторов: не больше одного на договор (ФТ-16).
CREATE TABLE reviews (
    id          BIGSERIAL PRIMARY KEY,
    property_id BIGINT      NOT NULL REFERENCES properties (id),
    lease_id    BIGINT      NOT NULL UNIQUE REFERENCES leases (id),
    author_id   BIGINT      NOT NULL REFERENCES users (id),
    rating      INT         NOT NULL CHECK (rating BETWEEN 1 AND 5),
    text        TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_reviews_property ON reviews (property_id, created_at DESC);

-- Заявки на ремонт по действующему договору (ФТ-15).
CREATE TABLE maintenance_requests (
    id          BIGSERIAL PRIMARY KEY,
    lease_id    BIGINT      NOT NULL REFERENCES leases (id),
    title       TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    status      TEXT        NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'in_progress', 'done')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_maintenance_lease ON maintenance_requests (lease_id);

-- Уведомления внутри сайта (ФТ-17; отправка писем — вне рамок прототипа).
CREATE TABLE notifications (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users (id),
    text       TEXT        NOT NULL,
    link       TEXT        NOT NULL DEFAULT '',
    is_read    BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_notifications_user ON notifications (user_id, created_at DESC);
