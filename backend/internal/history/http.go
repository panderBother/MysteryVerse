package history

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/mysteryverse/mysteryverse/backend/internal/identity"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/httpjson"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes attaches the history endpoints. History is read-only, so
// only session authentication is required (no CSRF middleware).
func (h *Handler) RegisterRoutes(r chi.Router, auth *identity.Handler) {
	r.Group(func(protected chi.Router) {
		protected.Use(auth.SessionMiddleware())
		protected.Get("/api/v1/me/history", h.list)
		protected.Get("/api/v1/me/history/{game_id}", h.detail)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	session, ok := identity.SessionFromContext(r.Context())
	if !ok {
		httpjson.WriteError(w, r, authRequired())
		return
	}
	page, pageSize, err := ParsePagination(r.URL.Query().Get("page"), r.URL.Query().Get("page_size"))
	if err != nil {
		httpjson.WriteError(w, r, err)
		return
	}
	result, err := h.service.List(r.Context(), session.UserID, page, pageSize)
	if err != nil {
		httpjson.WriteError(w, r, err)
		return
	}
	httpjson.WriteSuccess(w, r, http.StatusOK, result, false)
}

func (h *Handler) detail(w http.ResponseWriter, r *http.Request) {
	session, ok := identity.SessionFromContext(r.Context())
	if !ok {
		httpjson.WriteError(w, r, authRequired())
		return
	}
	result, err := h.service.Detail(r.Context(), session.UserID, chi.URLParam(r, "game_id"))
	if err != nil {
		httpjson.WriteError(w, r, err)
		return
	}
	httpjson.WriteSuccess(w, r, http.StatusOK, result, false)
}

func authRequired() error {
	return apperror.New("AUTH_REQUIRED", "Authentication is required.", false, nil)
}
