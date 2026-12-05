// Package demo наполняет пустую базу правдоподобными демонстрационными данными:
// пользователи, объявления с фотографиями, заявки во всех статусах, договоры с историей
// платежей (в том числе просроченных), отзывы, заявки на ремонт, избранное и уведомления.
//
// Запускается сервером при старте, если включена переменная DEMO_DATA=true и в базе нет пользователей.
// Данные пишутся напрямую в базу одной транзакцией: через API нельзя создать договор «в прошлом»,
// а для демонстрации истории платежей он нужен.
package demo

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"rental/internal/lease"
	"rental/internal/storage"
)

// Password — пароль всех демо-аккаунтов.
const Password = "demo12345"

const (
	propertiesCount = 300
	landlordsCount  = 12
	tenantsCount    = 30
	imageVariants   = 12 // вариантов каждой сцены; файлы у каждого объекта свои
)

// SeedIfEmpty создаёт демо-данные, если в базе ещё нет пользователей.
func SeedIfEmpty(ctx context.Context, pool *pgxpool.Pool, files *storage.Disk) error {
	var users int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users); err != nil {
		return err
	}
	if users > 0 {
		return nil
	}
	started := time.Now()
	slog.Info("база пуста — создаю демо-данные (около минуты)")
	if err := seed(ctx, pool, files); err != nil {
		return fmt.Errorf("демо-данные: %w", err)
	}
	slog.Info("демо-данные созданы", "время", time.Since(started).Round(time.Second).String())
	return nil
}

// seeder держит транзакцию и генератор случайных чисел. Ошибки базы прерывают
// заполнение через panic и превращаются в обычную ошибку в seed — так код короче.
type seeder struct {
	ctx   context.Context
	tx    pgx.Tx
	r     *rand.Rand
	files *storage.Disk
	now   time.Time
	today time.Time
}

type seedErr struct{ err error }

func (s *seeder) id(sql string, args ...any) int64 {
	var id int64
	if err := s.tx.QueryRow(s.ctx, sql, args...).Scan(&id); err != nil {
		panic(seedErr{fmt.Errorf("%w\n%s", err, sql)})
	}
	return id
}

func (s *seeder) exec(sql string, args ...any) {
	if _, err := s.tx.Exec(s.ctx, sql, args...); err != nil {
		panic(seedErr{fmt.Errorf("%w\n%s", err, sql)})
	}
}

// ago — момент в прошлом: days дней назад плюс случайное время суток.
func (s *seeder) ago(days int) time.Time {
	return s.now.AddDate(0, 0, -days).Add(-time.Duration(s.r.IntN(10*60)) * time.Minute)
}

type prop struct {
	id, ownerID int64
	owner       int
	title       string
	price       int
	kind        string
	leased      bool
}

func seed(ctx context.Context, pool *pgxpool.Pool, files *storage.Disk) (err error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	defer func() {
		if v := recover(); v != nil {
			se, ok := v.(seedErr)
			if !ok {
				panic(v)
			}
			err = se.err
		}
	}()

	now := time.Now()
	s := &seeder{ctx: ctx, tx: tx, r: rand.New(rand.NewPCG(42, 2026)), files: files, now: now,
		today: time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)}

	hash, err := bcrypt.GenerateFromPassword([]byte(Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	// ---------- Пользователи ----------
	s.id(`INSERT INTO users (email, password_hash, full_name, phone, role, created_at)
		VALUES ('admin@demo.ru', $1, 'Администратор Квартала', '+7 495 000-00-01', 'admin', $2) RETURNING id`,
		string(hash), s.ago(150))
	user := func(prefix string, i int, role string, offset int) int64 {
		return s.id(`INSERT INTO users (email, password_hash, full_name, phone, role, created_at)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			fmt.Sprintf("%s%d@demo.ru", prefix, i+1), string(hash), personName(i+offset),
			fmt.Sprintf("+7 9%02d %03d-%02d-%02d", 10+(i+offset)%80, 100+i*7%900, 10+i%89, 20+i%79), role, s.ago(140-i*3))
	}
	landlords := make([]int64, landlordsCount)
	for i := range landlords {
		landlords[i] = user("landlord", i, "landlord", 0)
	}
	tenants := make([]int64, tenantsCount)
	for i := range tenants {
		tenants[i] = user("tenant", i, "tenant", 17)
	}

	// ---------- Картинки ----------
	images := map[string][][]byte{}
	for name, draw := range sceneFuncs {
		for v := 0; v < imageVariants; v++ {
			c := newCanvas(rand.New(rand.NewPCG(uint64(v), uint64(len(name)*31))))
			draw(c)
			images[name] = append(images[name], c.jpeg())
		}
	}

	// ---------- Объявления ----------
	props := make([]*prop, propertiesCount)
	for i := range props {
		in := s.listing()
		owner := i % landlordsCount
		created := s.ago(s.r.IntN(90))
		id := s.id(`INSERT INTO properties (owner_id, title, description, kind, city, address, rooms, area_m2, floor,
				price_month, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11) RETURNING id`,
			landlords[owner], in.title, in.description, in.kind, in.city, in.address, in.rooms, in.area, in.floor,
			in.price, created)
		for pos, scene := range sceneNames(in.kind, in.rooms) {
			variants := images[scene]
			name, err := s.files.SavePhoto(id, ".jpg", variants[s.r.IntN(len(variants))])
			if err != nil {
				return err
			}
			s.exec(`INSERT INTO property_photos (property_id, file_name, position, created_at) VALUES ($1, $2, $3, $4)`,
				id, name, pos, created)
		}
		props[i] = &prop{id: id, ownerID: landlords[owner], owner: owner, title: in.title, price: in.price, kind: in.kind}
	}

	// ---------- Договоры: действующие и завершённые ----------
	activeK, finishedK := 0, 0
	for i, p := range props {
		switch {
		case i%13 == 0:
			s.lease(p, tenants, tenants[(activeK*7)%tenantsCount], activeK, false)
			activeK++
		case i%29 == 7:
			s.lease(p, tenants, tenants[(finishedK*11)%tenantsCount], finishedK, true)
			finishedK++
		}
	}

	// ---------- Заявки на рассмотрении и отклонённые ----------
	pending := 0
	for i, p := range props {
		if p.leased || !(i%9 == 2 || (p.owner == 0 && i%24 == 0)) {
			continue
		}
		used := map[int64]bool{}
		for n := 1 + s.r.IntN(3); n > 0; n-- {
			t := tenants[s.r.IntN(tenantsCount)]
			if pending < 2 {
				t = tenants[0] // у tenant1@demo.ru гарантированно есть заявки на рассмотрении
			}
			if used[t] {
				continue
			}
			used[t] = true
			created := s.ago(s.r.IntN(8))
			s.id(`INSERT INTO applications (property_id, tenant_id, message, desired_start, months, created_at)
				VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
				p.id, t, tenantMessages[s.r.IntN(len(tenantMessages))], s.today.AddDate(0, 0, 3+s.r.IntN(40)),
				[]int{3, 6, 11, 12}[s.r.IntN(4)], created)
			s.exec(`INSERT INTO notifications (user_id, text, link, created_at) VALUES ($1, $2, '/landlord?tab=applications', $3)`,
				p.ownerID, fmt.Sprintf("Новая заявка на «%s»", p.title), created)
			pending++
		}
	}
	for i, p := range props {
		if p.leased || i%17 != 4 {
			continue
		}
		created := s.ago(20 + s.r.IntN(40))
		s.id(`INSERT INTO applications (property_id, tenant_id, message, desired_start, months, status, created_at, decided_at)
			VALUES ($1, $2, $3, $4, 6, 'rejected', $5, $6) RETURNING id`,
			p.id, tenants[1+s.r.IntN(tenantsCount-1)], tenantMessages[s.r.IntN(len(tenantMessages))],
			created.AddDate(0, 0, 14), created, created.AddDate(0, 0, 1))
	}

	// ---------- Избранное ----------
	for _, t := range tenants {
		seen := map[int64]bool{}
		for n := 3 + s.r.IntN(6); n > 0; n-- {
			p := props[s.r.IntN(len(props))]
			if !p.leased && !seen[p.id] {
				seen[p.id] = true
				s.exec(`INSERT INTO favorites (user_id, property_id, created_at) VALUES ($1, $2, $3)`, t, p.id, s.ago(s.r.IntN(30)))
			}
		}
	}

	slog.Info("демо-данные", "объявлений", len(props), "действующих договоров", activeK,
		"завершённых", finishedK, "заявок на рассмотрении", pending)
	return tx.Commit(ctx)
}

// lease создаёт одобренную заявку, договор, график платежей с историей оплат,
// а также при случае — отклонённые заявки конкурентов, отзыв и заявки на ремонт.
func (s *seeder) lease(p *prop, tenants []int64, tenant int64, k int, finished bool) {
	var start time.Time
	months := []int{6, 11, 12}[s.r.IntN(3)]
	if finished {
		months = 6
		start = s.today.AddDate(0, -(8 + s.r.IntN(6)), -s.r.IntN(20))
	} else {
		start = s.today.AddDate(0, 0, 10-s.r.IntN(300))
		for lease.AddMonths(start, months).Before(s.today.AddDate(0, 1, 0)) {
			months++
		}
	}
	end, schedule := lease.BuildSchedule(start, months, p.price)

	applied := start.AddDate(0, 0, -(5 + s.r.IntN(15))).Add(time.Duration(9+s.r.IntN(10)) * time.Hour)
	decided := applied.AddDate(0, 0, 1+s.r.IntN(2))
	appID := s.id(`INSERT INTO applications (property_id, tenant_id, message, desired_start, months, status, created_at, decided_at)
		VALUES ($1, $2, $3, $4, $5, 'approved', $6, $7) RETURNING id`,
		p.id, tenant, tenantMessages[s.r.IntN(len(tenantMessages))], start, months, applied, decided)
	for n := s.r.IntN(3); n > 0; n-- { // конкуренты, чьи заявки отклонились автоматически
		other := tenants[s.r.IntN(len(tenants))]
		if other != tenant {
			s.id(`INSERT INTO applications (property_id, tenant_id, message, desired_start, months, status, created_at, decided_at)
				VALUES ($1, $2, $3, $4, 6, 'rejected', $5, $6) RETURNING id`,
				p.id, other, tenantMessages[s.r.IntN(len(tenantMessages))], start, applied.Add(-30*time.Hour), decided)
		}
	}
	status := "active"
	if finished {
		status = "finished"
	}
	leaseID := s.id(`INSERT INTO leases (application_id, property_id, tenant_id, start_date, end_date, price_month, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, appID, p.id, tenant, start, end, p.price, status, decided)
	s.exec(`INSERT INTO notifications (user_id, text, link, is_read, created_at) VALUES ($1, $2, '/leases', TRUE, $3)`,
		tenant, fmt.Sprintf("Заявка на «%s» одобрена — договор № %d создан", p.title, leaseID), decided)

	// История платежей: прошедшие оплачены вовремя, но у части договоров есть просрочка.
	overdue := !finished && k%6 == 3
	var due []time.Time
	for _, pay := range schedule {
		if !pay.DueDate.After(s.today) {
			due = append(due, pay.DueDate)
		}
	}
	for _, pay := range schedule {
		var paidAt *time.Time
		isLastDue := len(due) > 0 && pay.DueDate.Equal(due[len(due)-1])
		if !pay.DueDate.After(s.today) && !(overdue && isLastDue && len(due) > 1) {
			t := pay.DueDate.AddDate(0, 0, s.r.IntN(5)-3).Add(time.Duration(8+s.r.IntN(12)) * time.Hour)
			if t.After(s.now) {
				t = s.now.Add(-time.Hour)
			}
			paidAt = &t
		}
		s.exec(`INSERT INTO payments (lease_id, due_date, amount, paid_at) VALUES ($1, $2, $3, $4)`,
			leaseID, pay.DueDate, pay.Amount, paidAt)
	}
	if overdue && len(due) > 1 {
		s.exec(`INSERT INTO notifications (user_id, text, link, created_at) VALUES ($1, $2, '/leases', $3)`,
			tenant, fmt.Sprintf("Просрочен платёж по договору № %d", leaseID), s.ago(1))
	}

	if finished {
		s.exec(`UPDATE properties SET is_active = TRUE WHERE id = $1`, p.id)
	} else {
		p.leased = true
		s.exec(`UPDATE properties SET is_active = FALSE WHERE id = $1`, p.id)
	}

	// Отзыв: почти всегда после завершённой аренды и иногда — по действующей, если живут давно.
	if (finished && s.r.IntN(10) < 8) || (!finished && start.Before(s.today.AddDate(0, -2, 0)) && s.r.IntN(2) == 0) {
		rating := []int{3, 4, 4, 5, 5, 5}[s.r.IntN(6)]
		at := s.today.AddDate(0, 0, -s.r.IntN(25))
		if finished {
			at = end.AddDate(0, 0, 1+s.r.IntN(10))
		}
		s.exec(`INSERT INTO reviews (property_id, lease_id, author_id, rating, text, created_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			p.id, leaseID, tenant, rating, reviewTexts[rating][s.r.IntN(len(reviewTexts[rating]))], at.Add(12*time.Hour))
	}

	// Заявки на ремонт по действующим договорам.
	if !finished && start.Before(s.today.AddDate(0, 0, -20)) && (k == 0 || s.r.IntN(10) < 4) {
		for n := 1 + s.r.IntN(2); n > 0; n-- {
			created := s.ago(1 + s.r.IntN(min(60, int(s.today.Sub(start).Hours()/24))))
			status := []string{"new", "in_progress", "done", "done"}[s.r.IntN(4)]
			issue := issues[s.r.IntN(len(issues))]
			s.exec(`INSERT INTO maintenance_requests (lease_id, title, description, status, created_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6)`, leaseID, issue[0], issue[1], status, created, created.Add(26*time.Hour))
			if status == "new" {
				s.exec(`INSERT INTO notifications (user_id, text, link, created_at) VALUES ($1, $2, '/maintenance', $3)`,
					p.ownerID, fmt.Sprintf("Заявка на ремонт «%s» по объекту «%s»", issue[0], p.title), created)
			}
		}
	}
}

// ---------- Генерация объявления ----------

type listingData struct {
	title, description, kind, city, address string
	rooms, price                            int
	area                                    float64
	floor                                   *int
}

type cityInfo struct {
	name    string
	price   int // средняя цена однокомнатной квартиры
	weight  int
	streets []string
	metro   []string
}

var cities = []cityInfo{
	{"Москва", 62000, 30, []string{"ул. Тверская", "Ленинский пр-т", "ул. Профсоюзная", "Кутузовский пр-т", "ул. Бауманская", "Варшавское ш.", "ул. Остоженка", "пр-т Мира", "ул. Маросейка", "Мичуринский пр-т"},
		[]string{"Тверская", "Октябрьская", "Профсоюзная", "Киевская", "Бауманская", "Нагатинская", "Парк культуры", "Проспект Мира"}},
	{"Санкт-Петербург", 45000, 20, []string{"Невский пр-т", "ул. Марата", "Московский пр-т", "наб. Фонтанки", "ул. Савушкина", "Лиговский пр-т", "Большой пр-т П.С."},
		[]string{"Маяковская", "Владимирская", "Московская", "Чёрная речка", "Петроградская", "Лиговский проспект"}},
	{"Казань", 30000, 10, []string{"ул. Баумана", "пр-т Победы", "ул. Пушкина", "ул. Чистопольская", "ул. Декабристов"}, []string{"Кремлёвская", "Площадь Тукая", "Козья слобода"}},
	{"Екатеринбург", 32000, 8, []string{"ул. Малышева", "ул. 8 Марта", "ул. Белинского", "пр-т Ленина"}, []string{"Площадь 1905 года", "Геологическая", "Динамо"}},
	{"Новосибирск", 28000, 8, []string{"Красный пр-т", "ул. Кирова", "ул. Гоголя", "ул. Фрунзе"}, []string{"Площадь Ленина", "Октябрьская", "Сибирская"}},
	{"Нижний Новгород", 27000, 8, []string{"ул. Большая Покровская", "ул. Родионова", "пр-т Гагарина"}, []string{"Горьковская", "Московская"}},
	{"Сочи", 48000, 8, []string{"Курортный пр-т", "ул. Навагинская", "ул. Конституции СССР"}, nil},
	{"Краснодар", 29000, 8, []string{"ул. Красная", "ул. Северная", "ул. Ставропольская"}, nil},
}

var (
	features = []string{"свежий ремонт", "вся мебель и техника", "посудомоечная машина", "кондиционер",
		"застеклённый балкон", "окна во двор, тихо", "закрытый двор с детской площадкой", "лифт и консьерж",
		"быстрый интернет", "место на подземной парковке", "панорамные окна", "тёплые полы в ванной"}
	surroundings = []string{"Рядом парк и набережная.", "В шаговой доступности школа и детский сад.",
		"На первом этаже дома — магазин и аптека.", "До центра 15 минут на транспорте.",
		"Во дворе нет машин.", "Рядом торговый центр и фитнес-клуб."}
	conditions = []string{"Можно с детьми.", "Можно с небольшими животными.", "Без животных.",
		"Только на длительный срок.", "Коммунальные платежи по счётчикам.", "Залог — одна месячная плата.",
		"Показ в будни после 18:00 и в выходные."}
	tenantMessages = []string{
		"Добрый день! Ищем жильё на длительный срок, семья из двух человек, без животных.",
		"Здравствуйте! Работаю неподалёку, аккуратный, некурящий. Готов посмотреть в выходные.",
		"Хотели бы заехать с начала месяца. Есть маленькая собака, очень спокойная.",
		"Студентка магистратуры, ищу квартиру на учебный год. Оплата вовремя.",
		"Добрый вечер! Переезжаем по работе, нужна квартира на год. Можем внести оплату за два месяца.",
		"Интересует ваш вариант. Подскажите, можно ли посмотреть квартиру в среду?",
	}
	reviewTexts = map[int][]string{
		3: {"Квартира соответствует описанию, но шумно из-за дороги. Хозяйка всегда на связи.",
			"В целом нормально, но долго чинили стиральную машину."},
		4: {"Хорошая квартира, всё как на фото. Немного устарела сантехника, в остальном отлично.",
			"Удобное расположение, адекватный собственник. Рекомендую.",
			"Тёплая и светлая квартира. Из минусов — маленькая кухня."},
		5: {"Отличная квартира и очень отзывчивый собственник, все вопросы решались за день.",
			"Прожили год без единой проблемы. Чисто, уютно, рядом всё необходимое.",
			"Лучший вариант из всех, что смотрели. Собственник вернул залог в день выезда.",
			"Всё супер: ремонт, техника, тишина. Будем снимать снова."},
	}
	issues = [][2]string{
		{"Течёт кран на кухне", "Капает даже в закрытом положении, под мойкой влажно."},
		{"Не работает стиральная машина", "Не сливает воду, на экране ошибка E21."},
		{"Не греет батарея в спальне", "Остальные батареи тёплые, эта холодная уже два дня."},
		{"Сломался замок входной двери", "Ключ проворачивается с трудом, боюсь, что заклинит."},
		{"Перегорела проводка в коридоре", "Не работает свет и одна розетка в коридоре."},
		{"Засор в ванной", "Вода из ванны уходит очень медленно."},
	}
)

var maleFirst = []string{"Дмитрий", "Алексей", "Сергей", "Андрей", "Иван", "Михаил", "Никита", "Артём", "Павел", "Егор", "Кирилл", "Максим", "Роман", "Олег", "Владимир"}
var femaleFirst = []string{"Анна", "Мария", "Елена", "Ольга", "Татьяна", "Наталья", "Екатерина", "Ирина", "Светлана", "Юлия", "Дарья", "Ксения", "Алина", "Полина", "Виктория"}
var lastNames = []string{"Волков", "Новиков", "Кузнецов", "Попов", "Соколов", "Лебедев", "Козлов", "Морозов", "Петров", "Смирнов", "Фёдоров", "Орлов", "Зайцев", "Беляев", "Тарасов"}

func personName(i int) string {
	last := lastNames[(i*11)%len(lastNames)]
	if i%2 == 0 {
		return maleFirst[(i*7)%len(maleFirst)] + " " + last
	}
	return femaleFirst[(i*7)%len(femaleFirst)] + " " + last + "а"
}

func (s *seeder) listing() listingData {
	total := 0
	for _, c := range cities {
		total += c.weight
	}
	pickN := s.r.IntN(total)
	city := cities[0]
	for _, c := range cities {
		if pickN < c.weight {
			city = c
			break
		}
		pickN -= c.weight
	}

	d := listingData{city: city.name, kind: "apartment"}
	switch k := s.r.IntN(100); {
	case k < 12:
		d.kind = "room"
	case k < 20:
		d.kind = "house"
	}
	var price float64
	var what string
	switch d.kind {
	case "apartment":
		d.rooms = []int{0, 1, 1, 1, 2, 2, 2, 3, 3, 4}[s.r.IntN(10)]
		base := map[int]float64{0: 26, 1: 38, 2: 56, 3: 78, 4: 102}[d.rooms]
		d.area = round1(base * (0.85 + s.r.Float64()*0.4))
		price = float64(city.price) * map[int]float64{0: 0.8, 1: 1, 2: 1.45, 3: 1.95, 4: 2.6}[d.rooms]
		floor := 1 + s.r.IntN(22)
		d.floor = &floor
		what = "студия"
		if d.rooms > 0 {
			what = fmt.Sprintf("%d-комн. квартира", d.rooms)
		}
	case "room":
		d.rooms = 1
		d.area = round1(11 + s.r.Float64()*11)
		price = float64(city.price) * 0.45
		floor := 1 + s.r.IntN(12)
		d.floor = &floor
		what = "комната"
	default:
		d.rooms = 2 + s.r.IntN(4)
		d.area = round1(80 + s.r.Float64()*140)
		price = float64(city.price) * (1.8 + s.r.Float64()*1.6)
		what = "дом с участком"
	}
	d.price = max(5000, int(price*(0.85+s.r.Float64()*0.35))/1000*1000)

	feats := s.r.Perm(len(features))[:3]
	area := strings.Replace(fmt.Sprintf("%g", d.area), ".", ",", 1)
	title := capitalize(what) + ", " + area + " м²"
	if s.r.IntN(2) == 0 {
		title = capitalize(what) + ": " + features[feats[0]]
	}
	if len(city.metro) > 0 && s.r.IntN(3) == 0 {
		title = capitalize(what) + " у метро «" + city.metro[s.r.IntN(len(city.metro))] + "»"
	}
	d.title = title
	d.address = fmt.Sprintf("%s, %d", city.streets[s.r.IntN(len(city.streets))], 1+s.r.IntN(180))

	var b strings.Builder
	fmt.Fprintf(&b, "Сдаётся %s площадью %s м². ", what, area)
	b.WriteString(capitalize(features[feats[0]] + ", " + features[feats[1]] + ", " + features[feats[2]] + ". "))
	b.WriteString(surroundings[s.r.IntN(len(surroundings))] + " ")
	if len(city.metro) > 0 {
		fmt.Fprintf(&b, "До метро «%s» %d минут пешком. ", city.metro[s.r.IntN(len(city.metro))], 3+s.r.IntN(15))
	}
	for _, i := range s.r.Perm(len(conditions))[:2] {
		b.WriteString(conditions[i] + " ")
	}
	d.description = strings.TrimSpace(b.String())
	return d
}

func round1(x float64) float64 { return float64(int(x*10+0.5)) / 10 }

func capitalize(s string) string {
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// ---------- Сцены для фотографий ----------

var sceneFuncs = map[string]func(*canvas){
	"facade": (*canvas).facade, "house": (*canvas).house, "living": (*canvas).living,
	"bedroom": (*canvas).bedroom, "kitchen": (*canvas).kitchen, "bathroom": (*canvas).bathroom,
}

// sceneNames — какие «фотографии» нужны объекту: фасад, затем комнаты.
func sceneNames(kind string, rooms int) []string {
	switch kind {
	case "house":
		return []string{"house", "living", "bedroom", "kitchen"}
	case "room":
		return []string{"bedroom", "kitchen", "bathroom"}
	}
	if rooms == 0 {
		return []string{"facade", "living", "kitchen", "bathroom"}
	}
	return []string{"facade", "living", "bedroom", "kitchen", "bathroom"}
}
