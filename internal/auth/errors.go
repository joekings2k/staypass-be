package auth

import "github.com/joekings2k/staypass-be/internal/app"

// The auth package's error vocabulary.
var (
	ErrInvalidCredentials = app.Unauthorized("invalid credentials")

	ErrUnAuthorized = app.Unauthorized("unauthorized")

	ErrUserNotFound = app.NotFound("user not found")

	ErrSessionNotFound = app.Unauthorized("session not found")

	ErrInvalidClaimToken = app.Invalid("invalid or expired claim link")
)
