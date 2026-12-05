"""Дополнительные объявления через REST API (например, для нагрузочного теста).

Основные демо-данные с фотографиями сервер создаёт сам при первом запуске (DEMO_DATA=true).
Этот скрипт пригодится, если объявлений нужно больше или API запущен без демо-данных.

Использует только стандартную библиотеку Python, устанавливать ничего не нужно.

    python loadtest/seed.py                 # 120 объявлений + демо-сценарий
    python loadtest/seed.py --count 500     # 500 объявлений для нагрузочного теста (НФТ-1)

Создаёт аккаунты (пароль у всех demo12345):
    landlord1@demo.ru … landlord5@demo.ru — арендодатели
    tenant1@demo.ru  … tenant3@demo.ru   — арендаторы
и демо-сценарий: заявки tenant1 и tenant2, одобренная заявка с договором и одной оплатой.
Повторный запуск безопасен: существующие аккаунты переиспользуются.
"""

import argparse
import datetime as dt
import json
import random
import sys
import urllib.error
import urllib.request

PASSWORD = "demo12345"

CITIES = {  # город: (средняя цена 1-комн., районы/улицы)
    "Москва": (62000, ["ул. Тверская", "Ленинский пр-т", "ул. Профсоюзная", "Кутузовский пр-т", "ул. Бауманская", "Варшавское ш.", "ул. Арбат", "пр-т Мира"]),
    "Санкт-Петербург": (45000, ["Невский пр-т", "ул. Марата", "Московский пр-т", "наб. Фонтанки", "ул. Савушкина", "Лиговский пр-т"]),
    "Казань": (30000, ["ул. Баумана", "пр-т Победы", "ул. Пушкина", "ул. Чистопольская", "ул. Декабристов"]),
    "Екатеринбург": (32000, ["ул. Малышева", "ул. 8 Марта", "ул. Белинского", "пр-т Ленина"]),
    "Новосибирск": (28000, ["Красный пр-т", "ул. Кирова", "ул. Гоголя", "ул. Фрунзе"]),
    "Нижний Новгород": (27000, ["ул. Большая Покровская", "ул. Родионова", "пр-т Гагарина"]),
    "Сочи": (48000, ["Курортный пр-т", "ул. Навагинская", "ул. Конституции СССР"]),
    "Краснодар": (29000, ["ул. Красная", "ул. Северная", "ул. Ставропольская"]),
}
CITY_WEIGHTS = [30, 20, 10, 8, 8, 8, 8, 8]

INTROS = ["Сдаётся", "Без комиссии сдаётся", "Долгосрочная аренда:", "Свободна с ближайших выходных:"]
FEATURES = [
    "свежий ремонт", "вся мебель и техника", "посудомоечная машина", "кондиционер", "застеклённый балкон",
    "окна во двор, тихо", "рядом метро", "парк в пяти минутах", "школа и детский сад рядом",
    "закрытый двор", "лифт и консьерж", "быстрый интернет", "подземный паркинг", "вид на город",
]
CONDITIONS = [
    "Можно с детьми.", "Можно с небольшими животными.", "Без животных.", "Только на длительный срок.",
    "Предпочтительно семейная пара.", "Показ в любой день после 18:00.", "Коммунальные платежи по счётчикам.",
]
TENANT_MESSAGES = [
    "Добрый день! Ищем жильё на длительный срок, семья из двух человек, без животных.",
    "Здравствуйте! Работаю в этом районе, аккуратный, некурящий. Готов посмотреть в выходные.",
    "Хотели бы заехать с начала месяца. Есть маленькая собака, очень спокойная.",
]


class Api:
    def __init__(self, base):
        self.base = base.rstrip("/")

    def call(self, method, path, body=None, token=None):
        data = json.dumps(body).encode() if body is not None else None
        req = urllib.request.Request(self.base + path, data=data, method=method)
        req.add_header("Content-Type", "application/json")
        if token:
            req.add_header("Authorization", "Bearer " + token)
        try:
            with urllib.request.urlopen(req, timeout=30) as resp:
                raw = resp.read()
                return resp.status, json.loads(raw) if raw else None
        except urllib.error.HTTPError as e:
            raw = e.read()
            return e.code, json.loads(raw) if raw else None

    def account(self, email, full_name, phone, role):
        """Регистрирует пользователя или входит, если он уже есть. Возвращает (token, user)."""
        status, res = self.call("POST", "/auth/register", {
            "email": email, "password": PASSWORD, "full_name": full_name, "phone": phone, "role": role})
        if status == 409:
            status, res = self.call("POST", "/auth/login", {"email": email, "password": PASSWORD})
        if status not in (200, 201):
            sys.exit(f"Не удалось создать {email}: {status} {res}")
        return res["token"], res["user"]


def make_property(rnd):
    city = rnd.choices(list(CITIES), weights=CITY_WEIGHTS)[0]
    base_price, streets = CITIES[city]
    kind = rnd.choices(["apartment", "room", "house"], weights=[80, 12, 8])[0]
    if kind == "apartment":
        rooms = rnd.choices([0, 1, 2, 3, 4, 5], weights=[12, 34, 30, 16, 6, 2])[0]
        area = round({0: 26, 1: 38, 2: 56, 3: 78, 4: 102, 5: 130}[rooms] * rnd.uniform(0.85, 1.25), 1)
        price = base_price * {0: 0.8, 1: 1, 2: 1.45, 3: 1.95, 4: 2.6, 5: 3.4}[rooms]
        floor = rnd.randint(1, 25)
        what = "студия" if rooms == 0 else f"{rooms}-комнатная квартира"
    elif kind == "room":
        rooms, area, floor = 1, round(rnd.uniform(11, 22), 1), rnd.randint(1, 12)
        price = base_price * 0.45
        what = "комната в квартире"
    else:
        rooms, area, floor = rnd.randint(2, 6), round(rnd.uniform(80, 220), 1), None
        price = base_price * rnd.uniform(1.8, 3.5)
        what = "дом с участком"
    price = int(round(price * rnd.uniform(0.85, 1.2), -3))
    features = rnd.sample(FEATURES, 3)
    area_text = f"{area:g}".replace(".", ",")  # 42,7 м² — десятичная запятая
    title = f"{what.capitalize()}, {area_text} м²" if rnd.random() < 0.5 else f"{what.capitalize()}: {features[0]}"
    description = (
        f"{rnd.choice(INTROS)} {what}, {area_text} м². "
        + ", ".join(features).capitalize() + ". "
        + " ".join(rnd.sample(CONDITIONS, 2))
    )
    return {
        "title": title[:120], "description": description, "kind": kind, "city": city,
        "address": f"{rnd.choice(streets)}, {rnd.randint(1, 180)}",
        "rooms": rooms, "area_m2": area, "floor": floor, "price_month": max(price, 5000),
    }


def main():
    parser = argparse.ArgumentParser(description="Демо-данные для системы аренды")
    parser.add_argument("--api", default="http://localhost:8080/api", help="адрес API")
    parser.add_argument("--count", type=int, default=120, help="сколько объявлений создать")
    parser.add_argument("--seed", type=int, default=42, help="зерно генератора для воспроизводимости")
    args = parser.parse_args()

    api = Api(args.api)
    status, _ = api.call("GET", "/health")
    if status != 200:
        sys.exit(f"API недоступен по адресу {args.api} — запустите docker compose up")
    rnd = random.Random(args.seed)

    landlord_names = ["Ольга Иванова", "Сергей Кузнецов", "Марина Соколова", "Андрей Попов", "Елена Морозова"]
    tenant_names = ["Дмитрий Волков", "Анна Лебедева", "Игорь Новиков"]
    landlords = [api.account(f"landlord{i + 1}@demo.ru", n, f"+7 916 {100 + i:03d}-10-{10 + i:02d}", "landlord")
                 for i, n in enumerate(landlord_names)]
    tenants = [api.account(f"tenant{i + 1}@demo.ru", n, f"+7 925 {200 + i:03d}-20-{20 + i:02d}", "tenant")
               for i, n in enumerate(tenant_names)]
    print(f"Аккаунты готовы: {len(landlords)} арендодателей, {len(tenants)} арендаторов (пароль {PASSWORD})")

    created = []
    for i in range(args.count):
        token, _ = landlords[i % len(landlords)]
        status, res = api.call("POST", "/properties", make_property(rnd), token)
        if status != 201:
            sys.exit(f"Ошибка создания объявления: {status} {res}")
        created.append(res)
        if (i + 1) % 100 == 0:
            print(f"  создано {i + 1} объявлений")
    print(f"Создано объявлений: {len(created)}")

    # Демо-сценарий — только если у tenant1 ещё нет заявок.
    t1_token, _ = tenants[0]
    _, existing = api.call("GET", "/applications", token=t1_token)
    if existing:
        print("Демо-сценарий уже создан ранее — пропускаю")
        return

    l1_token, l1_user = landlords[0]
    own = [p for p in created if p["owner_id"] == l1_user["id"]][:3]
    start = (dt.date.today() + dt.timedelta(days=3)).isoformat()
    apps = []
    for prop, (token, _), msg in zip(own, tenants, TENANT_MESSAGES):
        status, app = api.call("POST", f"/properties/{prop['id']}/applications",
                               {"desired_start": start, "months": 11, "message": msg}, token)
        if status == 201:
            apps.append(app)
    # tenant2 тоже подаёт заявку на первый объект — после одобрения она отклонится автоматически.
    api.call("POST", f"/properties/{own[0]['id']}/applications",
             {"desired_start": start, "months": 6, "message": TENANT_MESSAGES[1]}, tenants[1][0])

    _, approved = api.call("POST", f"/applications/{apps[0]['id']}/approve", token=l1_token)
    _, payments = api.call("GET", f"/leases/{approved['lease_id']}/payments", token=t1_token)
    api.call("POST", f"/payments/{payments[0]['id']}/pay", token=t1_token)
    print(f"Демо-сценарий: договор № {approved['lease_id']} на {approved['payments']} платежей, "
          f"первый платёж отмечен; ещё {len(apps) - 1} заявки ждут решения landlord1@demo.ru")


if __name__ == "__main__":
    main()
