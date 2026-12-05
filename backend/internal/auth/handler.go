package auth

import (
	"net/http"

	"rental/internal/httpx"
)

// Handler переводит HTTP-запросы в вызовы сервиса и обратно.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register — POST /api/auth/register.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) error {
	var in RegisterInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	res, err := h.svc.Register(r.Context(), in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
	return nil
}

// Login — POST /api/auth/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) error {
	var in LoginInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	res, err := h.svc.Login(r.Context(), in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, res)
	return nil
}

// Me — GET /api/me.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) error {
	p, _ := FromContext(r.Context())
	u, err := h.svc.Me(r.Context(), p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, u)
	return nil
}
