package members

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/joekings2k/staypass-be/internal/membership"
	"github.com/joekings2k/staypass-be/internal/platform/web"
)

type Provisioner interface {
	Provision(ctx context.Context, params ProvisionParams) (ProvisionResult, error)
}

type Handler struct {
	service Provisioner
}

func NewHandler(s Provisioner) *Handler {
	return &Handler{service: s}
}

// RegisterRoutes mounts under /estates/{estate_id}/members. The server wraps
// this in RequireAuth, RequireEstate and RequireRole(estate_admin).
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Post("/", h.Create)
}

type createMemberRequest struct {
	Phone    string  `json:"phone" validate:"required,min=8"`
	FullName string  `json:"fullName" validate:"required"`
	Email    *string `json:"email" validate:"omitempty,email"`
	// super_admin is platform-level and can't be granted by an estate admin.
	Role string `json:"role" validate:"required,oneof=estate_admin gateman landlord resident"`
}

type createMemberResponse struct {
	UserID        string `json:"userId"`
	MembershipID  string `json:"membershipId"`
	NewUser       bool   `json:"newUser"`
	ClaimLinkSent bool   `json:"claimLinkSent"`
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	estateID, err := uuid.Parse(chi.URLParam(r, "estate_id"))
	if err != nil {
		web.BadRequest(w, "invalid estate id")
		return
	}

	var req createMemberRequest
	if err := web.DecodeAndValidate(w, r, &req); err != nil {
		web.RespondWithError(w, r, err)
		return
	}

	res, err := h.service.Provision(r.Context(), ProvisionParams{
		EstateID: estateID,
		Phone:    req.Phone,
		FullName: req.FullName,
		Email:    req.Email,
		Role:     membership.MembershipRole(req.Role),
	})
	if err != nil {
		web.RespondWithError(w, r, err)
		return
	}

	web.JSON(w, http.StatusCreated, createMemberResponse{
		UserID:        res.UserID.String(),
		MembershipID:  res.MembershipID.String(),
		NewUser:       res.NewUser,
		ClaimLinkSent: res.ClaimLinkSent,
	})
}
