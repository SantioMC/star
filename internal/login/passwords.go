package login

import (
	"context"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/permission"
	"github.com/tubblelive/star/internal/state"
)

var ErrPasswordsDisabled = fiber.NewError(403, "Passwords are disabled on this server, use a passkey instead")

func PasswordsAllowed(ctx context.Context, star *state.StarServer, userID string) bool {
	return star.Settings.Load().AllowPasswords ||
		star.Database.UserHasPermission(ctx, userID, permission.PermissionBypassNoPassword.Name)
}
