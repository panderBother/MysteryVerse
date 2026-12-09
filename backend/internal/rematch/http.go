package rematch

import (
	"net/http"
	"strings"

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

func (h *Handler) RegisterRoutes(r chi.Router, auth *identity.Handler) {
	r.Group(func(protected chi.Router) {
		protected.Use(auth.SessionMiddleware())
		protected.Group(func(writes chi.Router) {
			writes.Use(auth.CSRFMiddleware())
			writes.Post("/api/v1/games/{game_id}/rematch", h.create)
		})
	})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	session, ok := identity.SessionFromContext(r.Context())
	if !ok {
		httpjson.WriteError(w, r, apperror.New(
			"AUTH_REQUIRED",
			"Authentication is required.",
			false,
			nil,
		))
		return
	}
	result, err := h.service.Create(
		r.Context(),
		session.UserID,
		chi.URLParam(r, "game_id"),
		strings.TrimSpace(r.Header.Get("Idempotency-Key")),
	)
	if err != nil {
		httpjson.WriteError(w, r, err)
		return
	}
	status := http.StatusCreated
	if result.Replay {
		status = http.StatusOK
	}
	httpjson.WriteSuccess(w, r, status, result, result.Replay)
}
