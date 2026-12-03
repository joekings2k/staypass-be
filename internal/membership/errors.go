package membership

import "github.com/joekings2k/staypass-be/internal/app"

var (
	// ErrMembershipExists means the user already holds this role in this
	// estate (UNIQUE (estate_id, user_id, role)).
	ErrMembershipExists = app.Conflict("user already has this role in the estate")
)
