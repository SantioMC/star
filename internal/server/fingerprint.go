package server

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/fingerprint"
	"github.com/tubblelive/star/internal/server/common"
	"github.com/tubblelive/star/internal/server/middleware"
	"github.com/tubblelive/star/internal/server/request"
	"github.com/tubblelive/star/internal/server/types"
)

func fingerprintRouter(router fiber.Router) {
	router.Post("/", middleware.RateLimit(20), issueFingerprint)
}

func issueFingerprint(ctx fiber.Ctx) error {
	if len(ctx.Body()) > 1024*256 {
		return fiber.ErrRequestEntityTooLarge
	}

	payload := fingerprint.Payload{}
	if err := ctx.Bind().Body(&payload); err != nil {
		return fiber.ErrBadRequest
	}

	star := common.GetState(ctx)
	result := star.Fingerprints.Analyze(payload, request.FingerprintRequest(ctx))
	token, expiresAt, err := star.Fingerprints.Issue(result)

	if err != nil {
		return err
	}

	ctx.Set(fiber.HeaderCacheControl, "no-store")
	return ctx.JSON(types.FingerprintResponse{
		Token:     token,
		ExpiresIn: int64(time.Until(expiresAt).Seconds()),
		Stable:    result.IDs.Stable != "",
	})
}
