-- Начальная схема базы данных системы управления арендой.

CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    email         TEXT        NOT NULL UNIQUE,
    password_hash TEXT        NOT NULL,
    full_name     TEXT        NOT NULL,
    phone         TEXT        NOT NULL,
    role          TEXT        NOT NULL CHECK (role IN ('tenant', 'landlord')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE properties (
    id          BIGSERIAL PRIMARY KEY,
    owner_id    BIGINT        NOT NULL REFERENCES users (id),
    title       TEXT          NOT NULL,
    description TEXT          NOT NULL DEFAULT '',
    kind        TEXT          NOT NULL CHECK (kind IN ('apartment', 'room', 'house')),
    city        TEXT          NOT NULL,
    address     TEXT          NOT NULL,
    rooms       INT           NOT NULL CHECK (rooms BETWEEN 0 AND 20), -- 0 = студия
    area_m2     NUMERIC(7, 1) NOT NULL CHECK (area_m2 > 0),
    floor       INT,
    price_month INT           NOT NULL CHECK (price_month > 0),        -- рублей в месяц
    is_active   BOOLEAN       NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ   NOT NULL DEFAULT now()
);

-- Поиск идёт по активным объектам с фильтром по городу и цене.
CREATE INDEX idx_properties_search ON properties (city, price_month) WHERE is_active;
CREATE INDEX idx_properties_owner ON properties (owner_id);

CREATE TABLE applications (
    id            BIGSERIAL PRIMARY KEY,
    property_id   BIGINT      NOT NULL REFERENCES properties (id),
    tenant_id     BIGINT      NOT NULL REFERENCES users (id),
    message       TEXT        NOT NULL DEFAULT '',
    desired_start DATE        NOT NULL,
    months        INT         NOT NULL CHECK (months BETWEEN 1 AND 36),
    status        TEXT        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at    TIMESTAMPTZ
);

CREATE INDEX idx_applications_property ON applications (property_id);
CREATE INDEX idx_applications_tenant ON applications (tenant_id);
-- У арендатора может быть только одна заявка «на рассмотрении» на один объект.
CREATE UNIQUE INDEX uq_applications_pending ON applications (property_id, tenant_id) WHERE status = 'pending';

CREATE TABLE leases (
    id             BIGSERIAL PRIMARY KEY,
    application_id BIGINT      NOT NULL UNIQUE REFERENCES applications (id),
    property_id    BIGINT      NOT NULL REFERENCES properties (id),
    tenant_id      BIGINT      NOT NULL REFERENCES users (id),
    start_date     DATE        NOT NULL,
    end_date       DATE        NOT NULL CHECK (end_date >= start_date),
    price_month    INT         NOT NULL CHECK (price_month > 0),
    status         TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'finished')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_leases_tenant ON leases (tenant_id);
CREATE INDEX idx_leases_property ON leases (property_id);

CREATE TABLE payments (
    id       BIGSERIAL PRIMARY KEY,
    lease_id BIGINT      NOT NULL REFERENCES leases (id),
    due_date DATE        NOT NULL,
    amount   INT         NOT NULL CHECK (amount > 0),
    paid_at  TIMESTAMPTZ -- NULL = ещё не оплачен
);

CREATE INDEX idx_payments_lease ON payments (lease_id, due_date);
