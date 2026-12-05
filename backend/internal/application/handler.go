package application

import (
	"net/http"

	"rental/internal/auth"
	"rental/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Apply — POST /api/properties/{id}/applications
func (h *Handler) Apply(w http.ResponseWriter, r *http.Request) error {
	propertyID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in ApplyInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	user, _ := auth.FromContext(r.Context())
	a, err := h.svc.Apply(r.Context(), user, propertyID, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, a)
	return nil
}

// List — GET /api/applications
func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	user, _ := auth.FromContext(r.Context())
	apps, err := h.svc.List(r.Context(), user)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, apps)
	return nil
}

// Approve — POST /api/applications/{id}/approve
func (h *Handler) Approve(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	user, _ := auth.FromContext(r.Context())
	res, err := h.svc.Approve(r.Context(), user, id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, res)
	return nil
}

// Reject — POST /api/applications/{id}/reject
func (h *Handler) Reject(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	user, _ := auth.FromContext(r.Context())
	if err := h.svc.Reject(r.Context(), user, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
