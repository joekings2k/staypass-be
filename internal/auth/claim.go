package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"time"

	"github.com/google/uuid"
	"github.com/joekings2k/staypass-be/internal/platform/hash"
)

const claimTokenBytes = 32

func IssueClaimToken(ctx context.Context, repo AuthRepository, userID uuid.UUID, ttl time.Duration) (string, error) {
	b := make([]byte, claimTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	raw := base64.RawURLEncoding.EncodeToString(b) // URL-safe, no padding

	_, err := repo.CreateAccountClaimToken(ctx, CreateAccountClaimTokenParams{
		UserID:    userID,
		TokenHash: hash.HashToken(raw),
		ExpiresAt: time.Now().Add(ttl),
	})
	if err != nil {
		return "", err
	}
	return raw, nil
}
