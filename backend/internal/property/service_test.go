package property

import (
	"context"
	"testing"

	"rental/internal/apperr"
	"rental/internal/auth"
)

// fakeRepo хранит объекты в памяти.
type fakeRepo struct {
	photos int
	items  map[int64]Property
	filter Filter // последний фильтр, переданный в Search
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{items: map[int64]Property{
		1: {ID: 1, OwnerID: 10, Title: "Квартира у парка", Kind: KindApartment, City: "Москва", IsActive: true},
	}}
}

func (f *fakeRepo) Search(_ context.Context, flt Filter) ([]Property, int, error) {
	f.filter = flt
	return []Property{f.items[1]}, 1, nil
}
func (f *fakeRepo) Get(_ context.Context, id int64) (Property, error) {
	p, ok := f.items[id]
	if !ok {
		return Property{}, apperr.NotFound("объявление не найдено")
	}
	return p, nil
}
func (f *fakeRepo) Create(_ context.Context, ownerID int64, in Input) (int64, error) {
	id := int64(len(f.items) + 1)
	f.items[id] = Property{ID: id, OwnerID: ownerID, Title: in.Title, IsActive: true}
	return id, nil
}
func (f *fakeRepo) Update(_ context.Context, id int64, in Input, isActive bool) error {
	p := f.items[id]
	p.Title, p.IsActive = in.Title, isActive
	f.items[id] = p
	return nil
}
func (f *fakeRepo) Deactivate(_ context.Context, id int64) error {
	p := f.items[id]
	p.IsActive = false
	f.items[id] = p
	return nil
}
func (f *fakeRepo) Photos(_ context.Context, id int64) ([]Photo, error) {
	return make([]Photo, f.photos), nil
}
func (f *fakeRepo) AddPhoto(context.Context, int64, string) (int64, error) {
	f.photos++
	return int64(f.photos), nil
}
func (f *fakeRepo) PhotoInfo(_ context.Context, id int64) (int64, int64, string, error) {
	return 1, 10, "a.jpg", nil
}
func (f *fakeRepo) DeletePhoto(context.Context, int64) error             { f.photos--; return nil }
func (f *fakeRepo) Favorites(context.Context, int64) ([]Property, error) { return nil, nil }
func (f *fakeRepo) AddFavorite(context.Context, int64, int64) error      { return nil }
func (f *fakeRepo) RemoveFavorite(context.Context, int64, int64) error   { return nil }
func (f *fakeRepo) ByOwner(context.Context, int64) ([]Property, error)   { return nil, nil }

// fakeFiles запоминает сохранённые файлы вместо записи на диск.
type fakeFiles struct{ saved, removed int }

func (f *fakeFiles) SavePhoto(int64, string, []byte) (string, error) { f.saved++; return "x.jpg", nil }
func (f *fakeFiles) RemovePhoto(int64, string) error                 { f.removed++; return nil }

// Минимальные заголовки файлов, по которым определяется тип.
var (
	jpegBytes = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, 100)...)
	htmlBytes = []byte("<html><script>alert(1)</script></html>")
)

func TestAddPhotoChecksOwnerTypeAndLimit(t *testing.T) {
	repo, files := newFakeRepo(), &fakeFiles{}
	svc := NewService(repo, files)
	ctx := context.Background()
	if _, err := svc.AddPhoto(ctx, stranger, 1, jpegBytes); apperr.KindOf(err) != apperr.KindForbidden {
		t.Errorf("чужой объект — 403, получено %v", err)
	}
	if _, err := svc.AddPhoto(ctx, owner, 1, htmlBytes); apperr.KindOf(err) != apperr.KindValidation {
		t.Errorf("HTML под видом фото должен отклоняться, получено %v", err)
	}
	if _, err := svc.AddPhoto(ctx, owner, 1, make([]byte, MaxPhotoSize+1)); apperr.KindOf(err) != apperr.KindValidation {
		t.Errorf("файл больше 5 МБ должен отклоняться, получено %v", err)
	}
	ph, err := svc.AddPhoto(ctx, owner, 1, jpegBytes)
	if err != nil || ph.URL != "/uploads/properties/1/x.jpg" || files.saved != 1 {
		t.Fatalf("JPEG владельца должен сохраниться: %+v, %v", ph, err)
	}
	repo.photos = MaxPhotos
	if _, err := svc.AddPhoto(ctx, owner, 1, jpegBytes); apperr.KindOf(err) != apperr.KindConflict {
		t.Errorf("больше %d фото — 409, получено %v", MaxPhotos, err)
	}
	if err := svc.DeletePhoto(ctx, stranger, 1); apperr.KindOf(err) != apperr.KindForbidden {
		t.Errorf("удалять чужие фото нельзя, получено %v", err)
	}
	if err := svc.DeletePhoto(ctx, owner, 1); err != nil || files.removed != 1 {
		t.Errorf("владелец должен удалить фото и файл: %v", err)
	}
}
func (f *fakeRepo) Cities(context.Context) ([]CityCount, error) { return nil, nil }

var (
	owner    = auth.Principal{UserID: 10, Role: auth.RoleLandlord}
	stranger = auth.Principal{UserID: 20, Role: auth.RoleLandlord}
	goodIn   = Input{Title: "  Светлая студия  ", Kind: KindApartment, City: "Казань", Address: "ул. Баумана, 5", Rooms: 0, AreaM2: 28, PriceMonth: 25000}
)

func TestSearchNormalizesPaging(t *testing.T) {
	repo := newFakeRepo()
	page, err := NewService(repo, &fakeFiles{}).Search(context.Background(), Filter{Page: 0, PerPage: 500, City: " Москва "})
	if err != nil {
		t.Fatal(err)
	}
	if repo.filter.Page != 1 || repo.filter.PerPage != 20 || repo.filter.City != "Москва" {
		t.Errorf("фильтр не нормализован: %+v", repo.filter)
	}
	if page.Total != 1 || len(page.Items) != 1 {
		t.Errorf("неожиданная страница: %+v", page)
	}
}

func TestCreateTrimsAndValidates(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo, &fakeFiles{})
	p, err := svc.Create(context.Background(), owner, goodIn)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if p.Title != "Светлая студия" || p.OwnerID != owner.UserID {
		t.Errorf("объект сохранён неверно: %+v", p)
	}
	bad := goodIn
	bad.PriceMonth = 10
	if _, err := svc.Create(context.Background(), owner, bad); apperr.KindOf(err) != apperr.KindValidation {
		t.Errorf("слишком низкая цена должна отклоняться, получено %v", err)
	}
}

func TestOnlyOwnerCanEditOrDeactivate(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo, &fakeFiles{})
	if _, err := svc.Update(context.Background(), stranger, 1, goodIn); apperr.KindOf(err) != apperr.KindForbidden {
		t.Errorf("чужой объект нельзя редактировать (НФТ-7), получено %v", err)
	}
	if err := svc.Deactivate(context.Background(), stranger, 1); apperr.KindOf(err) != apperr.KindForbidden {
		t.Errorf("чужой объект нельзя снять с публикации, получено %v", err)
	}
	if err := svc.Deactivate(context.Background(), owner, 1); err != nil || repo.items[1].IsActive {
		t.Errorf("владелец должен снять объект с публикации: %v", err)
	}
	active := true
	in := goodIn
	in.IsActive = &active
	if p, err := svc.Update(context.Background(), owner, 1, in); err != nil || !p.IsActive {
		t.Errorf("владелец должен опубликовать объект снова: %v", err)
	}
	if _, err := svc.Update(context.Background(), owner, 99, goodIn); apperr.KindOf(err) != apperr.KindNotFound {
		t.Errorf("несуществующий объект — 404, получено %v", err)
	}
}

func TestInputValidation(t *testing.T) {
	floor := 500
	cases := map[string]func(*Input){
		"короткий заголовок": func(in *Input) { in.Title = "Дом" },
		"неизвестный тип":    func(in *Input) { in.Kind = "castle" },
		"нет города":         func(in *Input) { in.City = "" },
		"нулевая площадь":    func(in *Input) { in.AreaM2 = 0 },
		"этаж 500":           func(in *Input) { in.Floor = &floor },
		"21 комната":         func(in *Input) { in.Rooms = 21 },
	}
	for name, mutate := range cases {
		in := goodIn
		mutate(&in)
		if apperr.KindOf(in.Validate()) != apperr.KindValidation {
			t.Errorf("%s: ожидалась ошибка валидации", name)
		}
	}
	if err := goodIn.Validate(); err != nil {
		t.Errorf("корректные данные отклонены: %v", err)
	}
}
