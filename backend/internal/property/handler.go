package property

import (
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"rental/internal/apperr"
	"rental/internal/auth"
	"rental/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Search — GET /api/properties?city=&kind=&min_price=&max_price=&rooms=1,2,4&sort=&page=&per_page=
func (h *Handler) Search(w http.ResponseWriter, r *http.Request) error {
	f, err := parseFilter(r.URL.Query())
	if err != nil {
		return err
	}
	page, err := h.svc.Search(r.Context(), f)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

// Get — GET /api/properties/{id}
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p, err := h.svc.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

// Create — POST /api/properties
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) error {
	var in Input
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	user, _ := auth.FromContext(r.Context())
	p, err := h.svc.Create(r.Context(), user, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, p)
	return nil
}

// Update — PUT /api/properties/{id}
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in Input
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	user, _ := auth.FromContext(r.Context())
	p, err := h.svc.Update(r.Context(), user, id, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

// Delete — DELETE /api/properties/{id}: снимает объект с публикации.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	user, _ := auth.FromContext(r.Context())
	if err := h.svc.Deactivate(r.Context(), user, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Mine — GET /api/my/properties
func (h *Handler) Mine(w http.ResponseWriter, r *http.Request) error {
	user, _ := auth.FromContext(r.Context())
	items, err := h.svc.Mine(r.Context(), user)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, items)
	return nil
}

// Cities — GET /api/cities
func (h *Handler) Cities(w http.ResponseWriter, r *http.Request) error {
	cities, err := h.svc.Cities(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, cities)
	return nil
}

// UploadPhoto — POST /api/properties/{id}/photos, multipart/form-data, поле photo.
func (h *Handler) UploadPhoto(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxPhotoSize+1<<20)
	file, _, err := r.FormFile("photo")
	if err != nil {
		return apperr.Invalid("файл не получен или больше 5 МБ (поле формы photo)")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxPhotoSize+1))
	if err != nil {
		return apperr.Invalid("не удалось прочитать файл")
	}
	user, _ := auth.FromContext(r.Context())
	photo, err := h.svc.AddPhoto(r.Context(), user, id, data)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, photo)
	return nil
}

// DeletePhoto — DELETE /api/photos/{id}
func (h *Handler) DeletePhoto(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	user, _ := auth.FromContext(r.Context())
	if err := h.svc.DeletePhoto(r.Context(), user, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Favorites — GET /api/favorites
func (h *Handler) Favorites(w http.ResponseWriter, r *http.Request) error {
	user, _ := auth.FromContext(r.Context())
	items, err := h.svc.Favorites(r.Context(), user)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, items)
	return nil
}

// AddFavorite — PUT /api/favorites/{id}
func (h *Handler) AddFavorite(w http.ResponseWriter, r *http.Request) error {
	return h.setFavorite(w, r, true)
}

// RemoveFavorite — DELETE /api/favorites/{id}
func (h *Handler) RemoveFavorite(w http.ResponseWriter, r *http.Request) error {
	return h.setFavorite(w, r, false)
}

func (h *Handler) setFavorite(w http.ResponseWriter, r *http.Request, on bool) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	user, _ := auth.FromContext(r.Context())
	if err := h.svc.SetFavorite(r.Context(), user, id, on); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func parseFilter(q url.Values) (Filter, error) {
	f := Filter{Query: q.Get("q"), City: q.Get("city"), Kind: q.Get("kind"), Sort: q.Get("sort")}
	ints := map[string]*int{"min_price": &f.MinPrice, "max_price": &f.MaxPrice, "min_area": &f.MinArea,
		"page": &f.Page, "per_page": &f.PerPage}
	for name, dst := range ints {
		if v := q.Get(name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return Filter{}, apperr.Invalid("параметр " + name + " должен быть неотрицательным числом")
			}
			*dst = n
		}
	}
	if v := q.Get("rooms"); v != "" {
		for _, part := range strings.Split(v, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil || n < 0 {
				return Filter{}, apperr.Invalid("параметр rooms — список чисел через запятую, например 1,2,4")
			}
			f.Rooms = append(f.Rooms, n)
		}
	}
	return f, nil
}
