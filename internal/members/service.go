// Package members is the estate-admin workflow for adding people to an estate:
// provisioning the user (if new), granting the membership, and sending a
// one-time claim link so they can set their own password.
package members

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/joekings2k/staypass-be/internal/auth"
	"github.com/joekings2k/staypass-be/internal/estate"
	"github.com/joekings2k/staypass-be/internal/membership"
	"github.com/joekings2k/staypass-be/internal/platform/database"
	dbgen "github.com/joekings2k/staypass-be/internal/platform/db/gen"
	"github.com/joekings2k/staypass-be/internal/platform/logger"
	"github.com/joekings2k/staypass-be/internal/platform/notify"
	"github.com/joekings2k/staypass-be/internal/user"
)

type Service struct {
	tx               database.TransactionRunner
	sender           notify.Sender
	claimTokenTTL    time.Duration
	claimLinkBaseURL string
}

func NewService(tx database.TransactionRunner, sender notify.Sender, claimTokenTTL time.Duration, claimLinkBaseURL string) *Service {
	return &Service{
		tx:               tx,
		sender:           sender,
		claimTokenTTL:    claimTokenTTL,
		claimLinkBaseURL: claimLinkBaseURL,
	}
}

type ProvisionParams struct {
	EstateID uuid.UUID
	Phone    string
	FullName string
	Email    *string
	Role     membership.MembershipRole
}

type ProvisionResult struct {
	UserID       uuid.UUID
	MembershipID uuid.UUID
	// NewUser is true if the user row was created by this call.
	NewUser bool
	// ClaimLinkSent is true if the user has no password yet and a claim link
	// was delivered. False for users who already have a password (they just
	// gain the new membership) or if delivery failed.
	ClaimLinkSent bool
}

// Provision adds a person to an estate. In one transaction it:
//  1. finds the user by phone, or creates one with no password;
//  2. creates the membership;
//  3. if the user has no password, issues a claim token.
//
// The claim link is sent only after the transaction commits, so a rollback
// never leaves a link pointing at a user that doesn't exist. A failed send does
// not undo the provisioning; the admin can resend.
func (s *Service) Provision(ctx context.Context, params ProvisionParams) (ProvisionResult, error) {
	log := logger.LoggerFrom(ctx).With("op", "members.Provision", "estate_id", params.EstateID)

	var (
		result     ProvisionResult
		rawToken   string
		estateName string
		phone      string
		fullName   string
	)

	err := s.tx.Run(ctx, func(q *dbgen.Queries) error {
		userRepo := user.NewPgUserRepository(q)
		membershipRepo := membership.NewMembershipRepository(q)
		authRepo := auth.NewPgAuthRepository(q)
		estateRepo := estate.NewPgEstateRepository(q)

		e, err := estateRepo.FindEstateByID(ctx, params.EstateID)
		if err != nil {
			return err
		}
		estateName = e.Name

		// Phone is the identity. The same person can belong to several
		// estates, so reuse an existing user instead of failing.
		u, err := userRepo.GetUserByPhone(ctx, params.Phone)
		switch {
		case errors.Is(err, user.ErrUserNotFound):
			u, err = userRepo.CreateUser(ctx, user.CreateUserParams{
				Phone:        params.Phone,
				FullName:     params.FullName,
				Email:        params.Email,
				PasswordHash: nil, // set later via claim
			})
			if err != nil {
				return err
			}
			result.NewUser = true
		case err != nil:
			return err
		}
		result.UserID = u.ID
		phone, fullName = u.Phone, u.FullName

		m, err := membershipRepo.CreateMembership(ctx, membership.CreateMembershipParams{
			EstateID: params.EstateID,
			UserID:   u.ID,
			Role:     params.Role,
		})
		if err != nil {
			return err
		}
		result.MembershipID = m.ID

		if u.PasswordHash == nil {
			rawToken, err = auth.IssueClaimToken(ctx, authRepo, u.ID, s.claimTokenTTL)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		log.Warn("provisioning failed, transaction rolled back", "error", err)
		return ProvisionResult{}, err
	}

	log.Info("member provisioned",
		"user_id", result.UserID,
		"membership_id", result.MembershipID,
		"new_user", result.NewUser,
	)

	if rawToken != "" {
		if err := s.sender.SendClaimLink(ctx, notify.ClaimLinkMessage{
			Phone:      phone,
			FullName:   fullName,
			EstateName: estateName,
			Link:       s.claimLink(rawToken),
		}); err != nil {
			log.Error("failed to send claim link", "error", err, "user_id", result.UserID)
		} else {
			result.ClaimLinkSent = true
		}
	}

	return result, nil
}

func (s *Service) claimLink(rawToken string) string {
	return s.claimLinkBaseURL + "?token=" + url.QueryEscape(rawToken)
}
