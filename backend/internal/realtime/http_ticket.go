package realtime

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/mysteryverse/mysteryverse/backend/internal/identity"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/httpjson"
)

type TicketHandler struct {
	service *TicketService
}

func NewTicketHandler(service *TicketService) *TicketHandler {
	return &TicketHandler{service: service}
}

func (h *TicketHandler) RegisterRoutes(
	r chi.Router,
	identityHandler *identity.Handler,
) {
	r.Group(func(group chi.Router) {
		group.Use(identityHandler.SessionMiddleware())
		group.Use(identityHandler.CSRFMiddleware())
		group.Post("/api/v1/realtime/tickets", h.issue)
	})
}

func (h *TicketHandler) issue(w http.ResponseWriter, r *http.Request) {
	session, ok := identity.SessionFromContext(r.Context())
	if !ok {
		httpjson.WriteError(w, r, appError("AUTH_REQUIRED", "Authentication is required."))
		return
	}
	var input TicketIssueInput
	if err := httpjson.DecodeJSON(w, r, &input); err != nil {
		httpjson.WriteError(w, r, err)
		return
	}
	result, err := h.service.Issue(r.Context(), session.UserID, input)
	if err != nil {
		httpjson.WriteError(w, r, err)
		return
	}
	httpjson.WriteSuccess(w, r, http.StatusCreated, result, false)
}
