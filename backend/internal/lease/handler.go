package lease

import (
	"net/http"

	"rental/internal/auth"
	"rental/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// List — GET /api/leases
func (h *Handler) List(w http.ResponseWriter, r *http.Request) error {
	user, _ := auth.FromContext(r.Context())
	leases, err := h.svc.List(r.Context(), user)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, leases)
	return nil
}

// Payments — GET /api/leases/{id}/payments
func (h *Handler) Payments(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	user, _ := auth.FromContext(r.Context())
	payments, err := h.svc.Payments(r.Context(), user, id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, payments)
	return nil
}

// Pay — POST /api/payments/{id}/pay
func (h *Handler) Pay(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	user, _ := auth.FromContext(r.Context())
	payment, err := h.svc.Pay(r.Context(), user, id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, payment)
	return nil
}
