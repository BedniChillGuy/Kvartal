"""Нагрузочный тест для проверки НФТ-1 и НФТ-2.

Подготовка (один раз):
    pip install -r loadtest/requirements.txt
    python loadtest/seed.py --count 500

Запуск без интерфейса, 50 пользователей, 2 минуты, результаты в CSV:
    locust -f loadtest/locustfile.py --host http://localhost:8080 --headless \
           --users 50 --spawn-rate 10 --run-time 2m --csv loadtest/results

Критерии: 95-й процентиль поиска ≤ 300 мс (НФТ-1), остальных операций ≤ 500 мс (НФТ-2).
Смотрите столбец 95% в loadtest/results_stats.csv.
"""

import random

from locust import HttpUser, between, task

CITIES = ["Москва", "Санкт-Петербург", "Казань", "Екатеринбург", "Новосибирск", "Нижний Новгород", "Сочи", "Краснодар"]
ROOMS = ["0", "1", "2", "3", "4", "1,2", "2,3"]
SORTS = ["new", "price_asc", "price_desc", "area_desc"]


class Visitor(HttpUser):
    """Типичный посетитель: в основном ищет и смотрит объявления."""

    wait_time = between(0.5, 2)

    def on_start(self):
        self.ids = []

    @task(6)
    def search(self):
        params = {"per_page": 10, "sort": random.choice(SORTS)}
        if random.random() < 0.8:
            params["city"] = random.choice(CITIES)
        if random.random() < 0.5:
            params["rooms"] = random.choice(ROOMS)
        if random.random() < 0.3:
            params["max_price"] = random.choice([30000, 50000, 80000, 120000])
        if random.random() < 0.3:
            params["page"] = random.randint(1, 3)
        with self.client.get("/api/properties", params=params, name="GET /api/properties (поиск)", catch_response=True) as resp:
            if resp.status_code == 200:
                self.ids = [p["id"] for p in resp.json()["items"]] or self.ids
            else:
                resp.failure(f"код {resp.status_code}")

    @task(3)
    def view(self):
        if self.ids:
            self.client.get(f"/api/properties/{random.choice(self.ids)}", name="GET /api/properties/{id}")

    @task(1)
    def cities(self):
        self.client.get("/api/cities", name="GET /api/cities")


class Tenant(HttpUser):
    """Вошедший арендатор: смотрит свои заявки и договоры."""

    wait_time = between(1, 3)
    weight = 1  # на каждых 6 посетителей примерно 1 арендатор (у Visitor вес по умолчанию 1 — см. ниже)

    def on_start(self):
        n = random.randint(1, 3)
        resp = self.client.post("/api/auth/login", json={"email": f"tenant{n}@demo.ru", "password": "demo12345"},
                                name="POST /api/auth/login")
        self.headers = {"Authorization": "Bearer " + resp.json()["token"]} if resp.ok else {}

    @task(2)
    def applications(self):
        self.client.get("/api/applications", headers=self.headers, name="GET /api/applications")

    @task(1)
    def leases(self):
        self.client.get("/api/leases", headers=self.headers, name="GET /api/leases")


Visitor.weight = 6
