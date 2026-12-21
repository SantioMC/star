package middleware

import (
	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/server/common"
	"github.com/tubblelive/star/internal/server/request"
)

func Unidentified(ctx fiber.Ctx) error {
	ctx.Set("X-Star-Fingerprint-Required", "true")
	return fiber.NewError(428, "Your browser could not be identified, please try again")
}

func RequireFingerprint(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	jwt, err := common.RequestJWT(ctx)
	if err != nil {
		return err
	}

	if jwt.ClientID != star.DefaultApp.Load().ClientID {
		return ctx.Next()
	}

	fingerprint := request.GetFingerprint(ctx)
	if fingerprint == nil || fingerprint.IDs.Stable == "" {
		return Unidentified(ctx)
	}

	current := star.Database.GetSessionByFamily(ctx, jwt.SessionID)
	if current != nil && current.Newer() {
		return Unidentified(ctx)
	}

	if current == nil || current.UserID != jwt.Subject || !current.Matches(fingerprint) {
		return unauthorized(ctx, "This session was used from a different browser and must be verified again")
	}

	return ctx.Next()
}
