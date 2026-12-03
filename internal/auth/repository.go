package auth

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	dbgen "github.com/joekings2k/staypass-be/internal/platform/db/gen"
)

type Session struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}

type CreateSessionParams struct {
	UserID           uuid.UUID
	RefreshTokenHash string
	UserAgent        *string
	IP               *netip.Addr
	ExpiresAt        time.Time
}

type AccountClaimToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

type CreateAccountClaimTokenParams struct {
	UserID    uuid.UUID
	TokenHash string
	ExpiresAt time.Time
}

type AuthRepository interface {
	CreateSession(ctx context.Context, params CreateSessionParams) (Session, error)
	GetActiveSessionByTokenHash(ctx context.Context, tokenHash string) (Session, error)
	GetActiveSessionUserByTokenHash(ctx context.Context, tokenHash string, userID uuid.UUID) (Session, error)
	RevokeSession(ctx context.Context, sessionID uuid.UUID) (uuid.UUID, error)
	RevokeAllSessionsForUser(ctx context.Context, userID uuid.UUID) error
	CreateAccountClaimToken(ctx context.Context, params CreateAccountClaimTokenParams) (AccountClaimToken, error)
	ConsumeAccountClaimToken(ctx context.Context, tokenHash string) (AccountClaimToken, error)
}

type pgAuthRepository struct {
	queries *dbgen.Queries
}

func NewPgAuthRepository(db *dbgen.Queries) AuthRepository {
	return &pgAuthRepository{
		queries: db,
	}
}

func (r *pgAuthRepository) CreateSession(ctx context.Context, params CreateSessionParams) (Session, error) {
	dbSession, err := r.queries.CreateSession(ctx, toDBCreateSessionParams(params))
	if err != nil {
		return Session{}, err
	}
	return toDomainSession(dbSession), nil
}
func (r *pgAuthRepository) GetActiveSessionByTokenHash(ctx context.Context, tokenHash string) (Session, error) {
	dbSession, err := r.queries.GetActiveSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Session{}, ErrSessionNotFound
		}
		return Session{}, err
	}
	return toDomainSession(dbSession), nil
}

func (r *pgAuthRepository) RevokeSession(ctx context.Context, sessionID uuid.UUID) (uuid.UUID, error) {
	revokedSessionID, err := r.queries.RevokeSession(ctx, pgtype.UUID{Bytes: sessionID, Valid: true})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.UUID{}, ErrSessionNotFound
		}
		return uuid.UUID{}, err
	}
	return uuid.UUID(revokedSessionID.ID.Bytes), nil
}

func (r *pgAuthRepository) RevokeAllSessionsForUser(ctx context.Context, userID uuid.UUID) error {
	return r.queries.RevokeAllSessionsForUser(ctx, pgtype.UUID{Bytes: userID, Valid: true})
}

func (r *pgAuthRepository) GetActiveSessionUserByTokenHash(ctx context.Context, tokenHash string, userID uuid.UUID) (Session, error) {
	arg := dbgen.GetActiveSessionUserByTokenHashParams{
		RefreshTokenHash: tokenHash,
		UserID:           pgtype.UUID{Bytes: userID, Valid: true},
	}
	dbSession, err := r.queries.GetActiveSessionUserByTokenHash(ctx, arg)
	if err != nil {
		return Session{}, err
	}
	return toDomainSession(dbSession), nil
}

func (r *pgAuthRepository) CreateAccountClaimToken(ctx context.Context, params CreateAccountClaimTokenParams) (AccountClaimToken, error) {
	dbToken, err := r.queries.CreateAccountClaimToken(ctx, dbgen.CreateAccountClaimTokenParams{
		UserID:    pgtype.UUID{Bytes: params.UserID, Valid: true},
		TokenHash: params.TokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: params.ExpiresAt, Valid: true},
	})
	if err != nil {
		return AccountClaimToken{}, err
	}
	return toDomainAccountClaim(dbToken), nil
}

func (r *pgAuthRepository) ConsumeAccountClaimToken(ctx context.Context, tokenHash string) (AccountClaimToken, error) {
	dbToken, err := r.queries.ConsumeAccountClaimToken(ctx, tokenHash)
	if err != nil {

		if errors.Is(err, pgx.ErrNoRows) {
			return AccountClaimToken{}, ErrInvalidClaimToken
		}
		return AccountClaimToken{}, err
	}
	return toDomainAccountClaim(dbToken), nil
}

func toDBCreateSessionParams(p CreateSessionParams) dbgen.CreateSessionParams {
	return dbgen.CreateSessionParams{
		UserID:           pgtype.UUID{Bytes: p.UserID, Valid: true},
		RefreshTokenHash: p.RefreshTokenHash,
		UserAgent:        p.UserAgent,
		Ip:               p.IP,
		ExpiresAt:        pgtype.Timestamptz{Time: p.ExpiresAt, Valid: true},
	}
}

func toDomainSession(s dbgen.Session) Session {
	session := Session{
		ID:        uuid.UUID(s.ID.Bytes),
		UserID:    uuid.UUID(s.UserID.Bytes),
		ExpiresAt: s.ExpiresAt.Time,
		CreatedAt: s.CreatedAt.Time,
	}
	if s.RevokedAt.Valid {
		revokedAt := s.RevokedAt.Time
		session.RevokedAt = &revokedAt
	}
	return session
}

func toDomainAccountClaim(claim dbgen.AccountClaimToken) AccountClaimToken {
	accountClaimToken := AccountClaimToken{
		ID:        uuid.UUID(claim.ID.Bytes),
		UserID:    uuid.UUID(claim.UserID.Bytes),
		TokenHash: claim.TokenHash,
		ExpiresAt: claim.ExpiresAt.Time,
		CreatedAt: claim.CreatedAt.Time,
	}
	if claim.UsedAt.Valid {
		usedAt := claim.UsedAt.Time
		accountClaimToken.UsedAt = &usedAt
	}
	return accountClaimToken
}
