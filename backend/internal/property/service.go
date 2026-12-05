package property

import (
	"context"
	"net/http"
	"strings"

	"rental/internal/apperr"
	"rental/internal/auth"
	"rental/internal/storage"
)

type store interface {
	Search(ctx context.Context, f Filter) ([]Property, int, error)
	Get(ctx context.Context, id int64) (Property, error)
	Create(ctx context.Context, ownerID int64, in Input) (int64, error)
	Update(ctx context.Context, id int64, in Input, isActive bool) error
	Deactivate(ctx context.Context, id int64) error
	ByOwner(ctx context.Context, ownerID int64) ([]Property, error)
	Cities(ctx context.Context) ([]CityCount, error)
	Photos(ctx context.Context, propertyID int64) ([]Photo, error)
	AddPhoto(ctx context.Context, propertyID int64, fileName string) (int64, error)
	PhotoInfo(ctx context.Context, photoID int64) (propertyID, ownerID int64, fileName string, err error)
	DeletePhoto(ctx context.Context, photoID int64) error
	Favorites(ctx context.Context, userID int64) ([]Property, error)
	AddFavorite(ctx context.Context, userID, propertyID int64) error
	RemoveFavorite(ctx context.Context, userID, propertyID int64) error
}

// files — хранилище файлов фотографий (реализация — storage.Disk).
type files interface {
	SavePhoto(propertyID int64, ext string, data []byte) (string, error)
	RemovePhoto(propertyID int64, name string) error
}

// Service — бизнес-логика объявлений.
type Service struct {
	repo  store
	files files
}

func NewService(repo store, files files) *Service { return &Service{repo: repo, files: files} }

// Search — поиск с фильтрами и постраничным выводом (ФТ-4).
func (s *Service) Search(ctx context.Context, f Filter) (Page, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 50 {
		f.PerPage = 20
	}
	f.City = strings.TrimSpace(f.City)
	f.Query = strings.TrimSpace(f.Query)
	items, total, err := s.repo.Search(ctx, f)
	if err != nil {
		return Page{}, err
	}
	return Page{Items: items, Total: total, Page: f.Page, PerPage: f.PerPage}, nil
}

// Get — карточка объекта (ФТ-5).
func (s *Service) Get(ctx context.Context, id int64) (Property, error) {
	return s.repo.Get(ctx, id)
}

// Create — публикация объекта арендодателем (ФТ-6).
func (s *Service) Create(ctx context.Context, p auth.Principal, in Input) (Property, error) {
	in = normalize(in)
	if err := in.Validate(); err != nil {
		return Property{}, err
	}
	id, err := s.repo.Create(ctx, p.UserID, in)
	if err != nil {
		return Property{}, err
	}
	return s.repo.Get(ctx, id)
}

// Update — редактирование только своего объекта (ФТ-7, НФТ-7).
func (s *Service) Update(ctx context.Context, p auth.Principal, id int64, in Input) (Property, error) {
	current, err := s.owned(ctx, p, id)
	if err != nil {
		return Property{}, err
	}
	in = normalize(in)
	if err := in.Validate(); err != nil {
		return Property{}, err
	}
	isActive := current.IsActive
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	if err := s.repo.Update(ctx, id, in, isActive); err != nil {
		return Property{}, err
	}
	return s.repo.Get(ctx, id)
}

// Deactivate — снятие своего объекта с публикации (ФТ-7).
func (s *Service) Deactivate(ctx context.Context, p auth.Principal, id int64) error {
	if _, err := s.owned(ctx, p, id); err != nil {
		return err
	}
	return s.repo.Deactivate(ctx, id)
}

// Mine — объекты текущего арендодателя.
func (s *Service) Mine(ctx context.Context, p auth.Principal) ([]Property, error) {
	return s.repo.ByOwner(ctx, p.UserID)
}

// Cities — список городов для фильтра.
func (s *Service) Cities(ctx context.Context) ([]CityCount, error) {
	return s.repo.Cities(ctx)
}

// allowedImages — допустимые форматы фотографий. Тип определяется по содержимому файла,
// а не по расширению или заголовку от клиента, поэтому под видом картинки нельзя загрузить скрипт.
var allowedImages = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

// AddPhoto — загрузка фотографии своего объекта (ФТ-14).
func (s *Service) AddPhoto(ctx context.Context, p auth.Principal, propertyID int64, data []byte) (Photo, error) {
	if _, err := s.owned(ctx, p, propertyID); err != nil {
		return Photo{}, err
	}
	if len(data) == 0 {
		return Photo{}, apperr.Invalid("выберите файл с фотографией")
	}
	if len(data) > MaxPhotoSize {
		return Photo{}, apperr.Invalid("фотография больше 5 МБ")
	}
	ext, ok := allowedImages[http.DetectContentType(data)]
	if !ok {
		return Photo{}, apperr.Invalid("поддерживаются фотографии JPEG, PNG и WebP")
	}
	existing, err := s.repo.Photos(ctx, propertyID)
	if err != nil {
		return Photo{}, err
	}
	if len(existing) >= MaxPhotos {
		return Photo{}, apperr.Conflict("у объявления уже 12 фотографий — удалите лишние")
	}
	name, err := s.files.SavePhoto(propertyID, ext, data)
	if err != nil {
		return Photo{}, err
	}
	id, err := s.repo.AddPhoto(ctx, propertyID, name)
	if err != nil {
		_ = s.files.RemovePhoto(propertyID, name)
		return Photo{}, err
	}
	return Photo{ID: id, URL: storage.PhotoURL(propertyID, name)}, nil
}

// DeletePhoto — удаление фотографии своего объекта.
func (s *Service) DeletePhoto(ctx context.Context, p auth.Principal, photoID int64) error {
	propertyID, ownerID, name, err := s.repo.PhotoInfo(ctx, photoID)
	if err != nil {
		return err
	}
	if ownerID != p.UserID {
		return apperr.Forbidden("можно удалять только фотографии своих объявлений")
	}
	if err := s.repo.DeletePhoto(ctx, photoID); err != nil {
		return err
	}
	return s.files.RemovePhoto(propertyID, name)
}

// Favorites — избранные объявления пользователя.
func (s *Service) Favorites(ctx context.Context, p auth.Principal) ([]Property, error) {
	return s.repo.Favorites(ctx, p.UserID)
}

// SetFavorite добавляет объявление в избранное или убирает из него.
func (s *Service) SetFavorite(ctx context.Context, p auth.Principal, propertyID int64, on bool) error {
	if !on {
		return s.repo.RemoveFavorite(ctx, p.UserID, propertyID)
	}
	if _, err := s.repo.Get(ctx, propertyID); err != nil {
		return err
	}
	return s.repo.AddFavorite(ctx, p.UserID, propertyID)
}

// owned возвращает объект, если он принадлежит пользователю, иначе — ошибку 403.
func (s *Service) owned(ctx context.Context, p auth.Principal, id int64) (Property, error) {
	prop, err := s.repo.Get(ctx, id)
	if err != nil {
		return Property{}, err
	}
	if prop.OwnerID != p.UserID {
		return Property{}, apperr.Forbidden("можно изменять только свои объявления")
	}
	return prop, nil
}

func normalize(in Input) Input {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.City = strings.TrimSpace(in.City)
	in.Address = strings.TrimSpace(in.Address)
	return in
}
