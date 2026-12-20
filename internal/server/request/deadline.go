package request

import (
	"context"

	"github.com/gofiber/fiber/v3"
)

func Deadline(ctx fiber.Ctx) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, ctx.App().Config().WriteTimeout)
}
