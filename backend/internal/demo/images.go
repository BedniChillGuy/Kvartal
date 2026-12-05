package demo

import (
	"context"
	"embed"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"rental/internal/storage"
)

//go:embed photos/*.jpg
var photos embed.FS

var sceneFiles = map[string][]string{
	"facade":   {"apartment-modern.jpg", "apartment-classic.jpg"},
	"house":    {"house.jpg"},
	"living":   {"living.jpg", "studio.jpg"},
	"bedroom":  {"bedroom.jpg"},
	"kitchen":  {"kitchen.jpg"},
	"bathroom": {"bathroom.jpg"},
}

func scenePhoto(scene string, variant int) ([]byte, error) {
	names := sceneFiles[scene]
	if len(names) == 0 {
		return nil, fmt.Errorf("неизвестный вид демонстрационной фотографии %q", scene)
	}
	return photos.ReadFile("photos/" + names[variant%len(names)])
}

type seededPhoto struct {
	id, propertyID  int64
	name, kind      string
	rooms, position int
}

// refreshSeedPhotos меняет изображения из старых наборов демо-данных.
// Seed записывал для фотографий точное время создания объявления, а форма
// загрузки всегда использует самостоятельную дату создания фотографии.
func refreshSeedPhotos(ctx context.Context, pool *pgxpool.Pool, files *storage.Disk) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT ph.id, ph.property_id, ph.file_name, p.kind, p.rooms, ph.position
		FROM property_photos ph
		JOIN properties p ON p.id = ph.property_id
		JOIN users u ON u.id = p.owner_id
		WHERE u.email ~ '^landlord([1-9]|1[0-2])@demo[.]ru$'
		  AND ph.created_at = p.created_at
		  AND ph.file_name ~ '^[0-9a-f]{24}[.]jpg$'
		ORDER BY ph.id
		FOR UPDATE OF ph`)
	if err != nil {
		return err
	}
	legacy, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (seededPhoto, error) {
		var p seededPhoto
		err := row.Scan(&p.id, &p.propertyID, &p.name, &p.kind, &p.rooms, &p.position)
		return p, err
	})
	if err != nil {
		return err
	}

	updated := make([]seededPhoto, 0, len(legacy))
	for _, p := range legacy {
		scenes := sceneNames(p.kind, p.rooms)
		if p.position < 0 || p.position >= len(scenes) {
			continue
		}
		data, err := scenePhoto(scenes[p.position], int(p.propertyID%imageVariants))
		if err != nil {
			return err
		}
		// Новое имя не переиспользует URL старого файла из кэша браузера.
		name, err := files.SaveDemoPhoto(p.propertyID, p.name, data)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE property_photos SET file_name = $1 WHERE id = $2", name, p.id); err != nil {
			return err
		}
		updated = append(updated, p)
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	for _, p := range updated {
		if err := files.RemovePhoto(p.propertyID, p.name); err != nil {
			slog.Warn("не удалось удалить старую демо-иллюстрацию", "файл", p.name, "ошибка", err)
		}
	}
	if len(updated) > 0 {
		slog.Info("демонстрационные фотографии обновлены", "количество", len(updated))
	}
	return nil
}
