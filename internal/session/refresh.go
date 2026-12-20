package session

import (
	"errors"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/cache"
	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/security"
	"github.com/tubblelive/star/internal/state"
)

var ErrSessionExpired = errors.New("this session has expired")
var ErrSessionRotated = errors.New("this session has already been rotated")

func RefreshSession(
	ctx fiber.Ctx,
	server *state.StarServer,
	current *database.Session,
	duration time.Duration,
	sameHolder bool,
) (*database.Session, error) {
	if current.Status != database.SessionStateActive {
		successor := recoverLostRotation(ctx, server, current, sameHolder)
		if successor == nil {
			RevokeReplayedSession(ctx, server, current)
			return nil, ErrSessionRotated
		}

		successor.Fingerprint = current.Fingerprint
		current = successor
	}

	if current.ExpiresAt.Before(time.Now()) {
		return nil, ErrSessionExpired
	}

	if err := rejectService(ctx, server, current.UserID); err != nil {
		return nil, err
	}

	if err := rejectRestricted(ctx, server, current.UserID); err != nil {
		return nil, err
	}

	if current.ImpersonatorID != nil {
		if err := CheckImpersonation(ctx, server, *current.ImpersonatorID, current.UserID); err != nil {
			return nil, err
		}
	} else if err := rejectAgeRestricted(ctx, server, current.UserID); err != nil {
		return nil, err
	}

	session := buildSession(
		ctx,
		server,
		current.FamilyID,
		current.UserID,
		current.ImpersonatorID,
		current.AccountID,
		current.ApplicationID,
		current.Scopes,
		duration,
		current.AuthenticatedAt,
		current.Fingerprint,
	)

	rotated, err := server.Database.RotateSession(ctx, current, session)
	if err != nil {
		return nil, err
	} else if !rotated {
		RevokeReplayedSession(ctx, server, current)
		return nil, ErrSessionRotated
	}

	return session, nil
}

func recoverLostRotation(
	ctx fiber.Ctx,
	server *state.StarServer,
	rotated *database.Session,
	sameHolder bool,
) *database.Session {
	if !sameHolder || time.Since(rotated.UpdatedAt) > 30*time.Second {
		return nil
	}

	successor := server.Database.GetUnusedSuccessor(ctx, rotated)
	if successor != nil {
		slog.Info("recovered a refresh token lost in transit", "user", rotated.UserID, "family", rotated.FamilyID)
	}

	return successor
}

func RevokeReplayedSession(ctx fiber.Ctx, server *state.StarServer, current *database.Session) {
	err := server.Database.RevokeSessionFamily(ctx, current.UserID, current.FamilyID, database.RevocationReasonTokenReplayed)
	if err != nil {
		slog.Error("failed to revoke replayed session family", "err", err, "user", current.UserID, "family", current.FamilyID)
	}

	cache.UpdateRevocations(ctx, server)

	security.Report(server, ctx, &database.SecurityAlert{
		Kind:        database.SecurityAlertASessionReused,
		Severity:    database.SecurityAlertSeverityHigh,
		Message:     "A rotated refresh token was used again, the session it belongs to has been revoked",
		UserID:      &current.UserID,
		Application: &current.ApplicationID,
		Data: map[string]any{
			"session":    current.FamilyID,
			"ip_address": server.ClientIP(ctx),
			"user_agent": ctx.UserAgent(),
		},
	})
}
