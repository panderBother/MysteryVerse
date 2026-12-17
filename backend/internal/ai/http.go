package ai

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/mysteryverse/mysteryverse/backend/internal/identity"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
"github.com/mysteryverse/mysteryverse/backend/internal/platform/httpjson"
)

// Handler exposes the minimal AI Agent Run endpoint.
type Handler struct {
	service *Service
}

// NewHandler creates the AI handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes registers the AI routes on the given router.
func (h *Handler) RegisterRoutes(r chi.Router, auth *identity.Handler) {
	if h == nil || h.service == nil {
		return
	}
	r.Group(func(protected chi.Router) {
		protected.Use(auth.SessionMiddleware())
		protected.Group(func(writes chi.Router) {
			writes.Use(auth.CSRFMiddleware())
			writes.Post("/api/v1/games/{game_id}/ai/agent-runs", h.startAgentRun)
		})
	})
}

func (h *Handler) startAgentRun(w http.ResponseWriter, r *http.Request) {
	session, ok := identity.SessionFromContext(r.Context())
	if !ok {
		httpjson.WriteError(w, r, authRequired())
		return
	}
	var input StartInput
	if err := httpjson.DecodeJSON(w, r, &input); err != nil {
		httpjson.WriteError(w, r, err)
		return
	}
	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	result, err := h.service.StartAgentRun(
		r.Context(),
		session.UserID,
		chi.URLParam(r, "game_id"),
		input,
		idempotencyKey,
	)
	if err != nil {
		httpjson.WriteError(w, r, err)
		return
	}
	httpjson.WriteSuccess(w, r, http.StatusCreated, result, false)
}

func authRequired() error {
	return apperror.New("AUTH_REQUIRED", "Authentication is required.", false, nil)
}
