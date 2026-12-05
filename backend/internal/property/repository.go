package property

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"rental/internal/apperr"
	"rental/internal/storage"
)

// Repository хранит объекты недвижимости, их фотографии и избранное в PostgreSQL.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// columns — поля объекта плюс сводка: обложка, число фото, рейтинг и число отзывов.
const columns = `p.id, p.owner_id, u.full_name, p.title, p.description, p.kind, p.city, p.address,
	p.rooms, p.area_m2, p.floor, p.price_month, p.is_active, p.created_at, p.updated_at,
	(SELECT ph.file_name FROM property_photos ph WHERE ph.property_id = p.id ORDER BY ph.position, ph.id LIMIT 1),
	(SELECT count(*) FROM property_photos ph WHERE ph.property_id = p.id),
	(SELECT round(avg(r.rating), 1)::float8 FROM reviews r WHERE r.property_id = p.id),
	(SELECT count(*) FROM reviews r WHERE r.property_id = p.id)`

const fromSQL = ` FROM properties p JOIN users u ON u.id = p.owner_id`

func scan(row pgx.Row, extra ...any) (Property, error) {
	var p Property
	var cover *string
	dest := []any{&p.ID, &p.OwnerID, &p.OwnerName, &p.Title, &p.Description, &p.Kind, &p.City, &p.Address,
		&p.Rooms, &p.AreaM2, &p.Floor, &p.PriceMonth, &p.IsActive, &p.CreatedAt, &p.UpdatedAt,
		&cover, &p.PhotoCount, &p.RatingAvg, &p.ReviewCount}
	err := row.Scan(append(dest, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return Property{}, apperr.NotFound("объявление не найдено")
	}
	if cover != nil {
		p.CoverURL = storage.PhotoURL(p.ID, *cover)
	}
	return p, err
}

func collect(rows pgx.Rows, err error) ([]Property, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Property{}
	for rows.Next() {
		p, err := scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

// sortOrders — разрешённые варианты сортировки. Пользовательская строка
// никогда не попадает в SQL напрямую, только ключ из этого словаря.
var sortOrders = map[string]string{
	"new":        "p.created_at DESC, p.id DESC",
	"price_asc":  "p.price_month ASC, p.id",
	"price_desc": "p.price_month DESC, p.id",
	"area_desc":  "p.area_m2 DESC, p.id",
	"rating":     "(SELECT avg(r.rating) FROM reviews r WHERE r.property_id = p.id) DESC NULLS LAST, p.id",
}

// Search ищет активные объявления по фильтру и возвращает страницу и общее число найденных.
func (r *Repository) Search(ctx context.Context, f Filter) ([]Property, int, error) {
	where := []string{"p.is_active"}
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "$?", fmt.Sprintf("$%d", len(args))))
	}
	if f.Query != "" {
		add("(p.title ILIKE $? OR p.address ILIKE $? OR p.description ILIKE $?)", "%"+f.Query+"%")
	}
	if f.City != "" {
		add("lower(p.city) = lower($?)", f.City)
	}
	if f.Kind != "" {
		add("p.kind = $?", f.Kind)
	}
	if f.MinPrice > 0 {
		add("p.price_month >= $?", f.MinPrice)
	}
	if f.MaxPrice > 0 {
		add("p.price_month <= $?", f.MaxPrice)
	}
	if f.MinArea > 0 {
		add("p.area_m2 >= $?", f.MinArea)
	}
	if len(f.Rooms) > 0 {
		var exact []int
		var conds []string
		for _, n := range f.Rooms {
			if n >= 4 {
				conds = append(conds, "p.rooms >= 4")
			} else {
				exact = append(exact, n)
			}
		}
		if len(exact) > 0 {
			args = append(args, exact)
			conds = append(conds, fmt.Sprintf("p.rooms = ANY($%d)", len(args)))
		}
		where = append(where, "("+strings.Join(conds, " OR ")+")")
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM properties p WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	order, ok := sortOrders[f.Sort]
	if !ok {
		order = sortOrders["new"]
	}
	args = append(args, f.PerPage, (f.Page-1)*f.PerPage)
	query := fmt.Sprintf(`SELECT %s %s WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`,
		columns, fromSQL, whereSQL, order, len(args)-1, len(args))
	items, err := collect(r.pool.Query(ctx, query, args...))
	return items, total, err
}

func (r *Repository) Get(ctx context.Context, id int64) (Property, error) {
	p, err := scan(r.pool.QueryRow(ctx, `SELECT `+columns+fromSQL+` WHERE p.id = $1`, id))
	if err != nil {
		return Property{}, err
	}
	p.Photos, err = r.Photos(ctx, id)
	return p, err
}

func (r *Repository) Create(ctx context.Context, ownerID int64, in Input) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		INSERT INTO properties (owner_id, title, description, kind, city, address, rooms, area_m2, floor, price_month)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		ownerID, in.Title, in.Description, in.Kind, in.City, in.Address, in.Rooms, in.AreaM2, in.Floor, in.PriceMonth,
	).Scan(&id)
	return id, err
}

func (r *Repository) Update(ctx context.Context, id int64, in Input, isActive bool) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE properties SET title = $2, description = $3, kind = $4, city = $5, address = $6,
			rooms = $7, area_m2 = $8, floor = $9, price_month = $10, is_active = $11, updated_at = now()
		WHERE id = $1`,
		id, in.Title, in.Description, in.Kind, in.City, in.Address, in.Rooms, in.AreaM2, in.Floor, in.PriceMonth, isActive)
	return err
}

func (r *Repository) Deactivate(ctx context.Context, id int64) error {
	_, err := r.pool.Exec(ctx, `UPDATE properties SET is_active = FALSE, updated_at = now() WHERE id = $1`, id)
	return err
}

// ByOwner возвращает все объекты арендодателя (и снятые с публикации) с числом новых заявок.
func (r *Repository) ByOwner(ctx context.Context, ownerID int64) ([]Property, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+columns+`,
			(SELECT count(*) FROM applications a WHERE a.property_id = p.id AND a.status = 'pending')
		`+fromSQL+` WHERE p.owner_id = $1 ORDER BY p.created_at DESC`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Property{}
	for rows.Next() {
		var pending int
		p, err := scan(rows, &pending)
		if err != nil {
			return nil, err
		}
		p.PendingApplications = &pending
		items = append(items, p)
	}
	return items, rows.Err()
}

func (r *Repository) Cities(ctx context.Context) ([]CityCount, error) {
	rows, err := r.pool.Query(ctx, `SELECT city, count(*) FROM properties WHERE is_active
		GROUP BY city ORDER BY count(*) DESC, city`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cities := []CityCount{}
	for rows.Next() {
		var c CityCount
		if err := rows.Scan(&c.City, &c.Count); err != nil {
			return nil, err
		}
		cities = append(cities, c)
	}
	return cities, rows.Err()
}

// ---------- Фотографии (ФТ-14) ----------

func (r *Repository) Photos(ctx context.Context, propertyID int64) ([]Photo, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, file_name FROM property_photos
		WHERE property_id = $1 ORDER BY position, id`, propertyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	photos := []Photo{}
	for rows.Next() {
		var ph Photo
		var name string
		if err := rows.Scan(&ph.ID, &name); err != nil {
			return nil, err
		}
		ph.URL = storage.PhotoURL(propertyID, name)
		photos = append(photos, ph)
	}
	return photos, rows.Err()
}

func (r *Repository) AddPhoto(ctx context.Context, propertyID int64, fileName string) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `INSERT INTO property_photos (property_id, file_name, position)
		VALUES ($1, $2, (SELECT coalesce(max(position), 0) + 1 FROM property_photos WHERE property_id = $1))
		RETURNING id`, propertyID, fileName).Scan(&id)
	return id, err
}

// PhotoInfo возвращает объект, владельца и имя файла фотографии.
func (r *Repository) PhotoInfo(ctx context.Context, photoID int64) (propertyID, ownerID int64, fileName string, err error) {
	err = r.pool.QueryRow(ctx, `SELECT ph.property_id, p.owner_id, ph.file_name FROM property_photos ph
		JOIN properties p ON p.id = ph.property_id WHERE ph.id = $1`, photoID).Scan(&propertyID, &ownerID, &fileName)
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperr.NotFound("фотография не найдена")
	}
	return
}

func (r *Repository) DeletePhoto(ctx context.Context, photoID int64) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM property_photos WHERE id = $1`, photoID)
	return err
}

// ---------- Избранное ----------

func (r *Repository) Favorites(ctx context.Context, userID int64) ([]Property, error) {
	return collect(r.pool.Query(ctx, `SELECT `+columns+fromSQL+`
		JOIN favorites f ON f.property_id = p.id WHERE f.user_id = $1 ORDER BY f.created_at DESC`, userID))
}

func (r *Repository) AddFavorite(ctx context.Context, userID, propertyID int64) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO favorites (user_id, property_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		userID, propertyID)
	return err
}

func (r *Repository) RemoveFavorite(ctx context.Context, userID, propertyID int64) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM favorites WHERE user_id = $1 AND property_id = $2`, userID, propertyID)
	return err
}
