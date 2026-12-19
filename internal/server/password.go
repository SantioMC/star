package server

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/emails"
	"github.com/tubblelive/star/internal/audit"
	"github.com/tubblelive/star/internal/branding"
	"github.com/tubblelive/star/internal/cache"
	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/login"
	"github.com/tubblelive/star/internal/password"
	"github.com/tubblelive/star/internal/permission"
	"github.com/tubblelive/star/internal/server/common"
	"github.com/tubblelive/star/internal/server/middleware"
	"github.com/tubblelive/star/internal/server/request"
	"github.com/tubblelive/star/internal/server/types"
	"github.com/tubblelive/star/internal/state"
)

var ErrPasswordResetInvalid = fiber.NewError(410, "This password reset link is invalid or has expired, please request a new one")

func passwordResetRouter(router fiber.Router) {
	router.Post("/", middleware.RateLimit(5), middleware.RequireCaptcha, requestPasswordReset)
	router.Post("/verify", middleware.RateLimit(10), verifyPasswordReset)
	router.Post("/complete", middleware.RateLimit(10), completePasswordReset)
}

func requestPasswordReset(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	var data types.RequestPasswordResetRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	success := fiber.Map{
		"success": true,
	}

	userEmail := star.Database.GetEmailByName(ctx, data.Email)
	if userEmail == nil || !userEmail.Verified {
		return ctx.JSON(success)
	}

	if !star.Database.UserHasPermission(ctx, userEmail.UserID, permission.PermissionResetPassword.Name) {
		slog.Info("password reset denied", "reason", "missing permission", "user", userEmail.UserID)
		return ctx.JSON(success)
	}

	account := star.Database.GetInternalAccountByUserID(ctx, userEmail.UserID)
	if account == nil || account.Password == nil || !login.PasswordsAllowed(ctx, star, userEmail.UserID) {
		return ctx.JSON(success)
	}

	user := star.Database.GetUserByID(ctx, userEmail.UserID)
	if user == nil {
		return ctx.JSON(success)
	}

	reset, issued, err := issuePasswordReset(ctx, star, user.ID)
	if err != nil {
		return err
	} else if !issued {
		return ctx.JSON(success)
	}

	slog.Info("password reset requested", "user", user.ID)
	audit.Log(ctx, audit.PasswordResetRequest, audit.By(user))

	message := emails.PasswordResetData{
		Name:      user.Name,
		IPAddress: star.ClientIP(ctx),
	}

	go func() {
		if err := sendPasswordResetEmail(star, userEmail.Email, reset.Token, message); err != nil {
			slog.Warn("failed to send password reset email", "err", err, "email", userEmail.Email)
		}
	}()

	return ctx.JSON(success)
}

func adminSendPasswordReset(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	if !star.EmailConfig().IsEnabled() {
		return fiber.NewError(400, "Email is not configured on this server")
	}

	requesterID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	if err := requireManagement(ctx, user); err != nil {
		return err
	}

	if user.Type == database.UserTypeService {
		return fiber.NewError(400, "Service accounts can not have a password")
	}

	if !star.Database.UserHasPermission(ctx, user.ID, permission.PermissionResetPassword.Name) {
		return fiber.NewError(403, "Password resets are not permitted for this account")
	}

	if !login.PasswordsAllowed(ctx, star, user.ID) {
		return login.ErrPasswordsDisabled
	}

	account := star.Database.GetInternalAccountByUserID(ctx, user.ID)
	if account == nil || account.Password == nil {
		return fiber.NewError(400, "This user does not have a password to reset")
	}

	primary := verifiedPrimaryEmail(ctx, star, user.ID)
	if primary == nil {
		return fiber.NewError(400, "This user has no verified primary email to send the reset to")
	}

	reset, issued, err := issuePasswordReset(ctx, star, user.ID)
	if err != nil {
		return err
	} else if !issued {
		return fiber.NewError(429, "A password reset was sent to this user less than a minute ago")
	}

	message := emails.PasswordResetData{
		Name:          user.Name,
		Administrator: true,
	}

	if err := sendPasswordResetEmail(star, primary.Email, reset.Token, message); err != nil {
		slog.Warn("failed to send password reset email", "err", err, "user", user.ID)
		return fiber.NewError(502, "Failed to send the password reset email, try again in a minute")
	}

	slog.Info("password reset sent", "user", user.ID, "by", requesterID)
	audit.Log(ctx, audit.PasswordResetSend, audit.OnUser(user), audit.Private("email", primary.Email))

	return ctx.JSON(fiber.Map{
		"success": true,
	})
}

func issuePasswordReset(ctx fiber.Ctx, star *state.StarServer, userID string) (*database.PasswordReset, bool, error) {
	created := time.Now()
	reset := &database.PasswordReset{
		ID:        database.CreateID(database.PasswordResetKey),
		UserID:    userID,
		Token:     database.CreatePasswordResetToken(),
		ExpiresAt: created.Add(time.Minute * 30),
		CreatedAt: created,
	}

	issued, err := star.Database.IssuePasswordReset(ctx, reset)
	return reset, issued, err
}

func sendPasswordResetEmail(star *state.StarServer, address string, token string, data emails.PasswordResetData) error {
	data.Brand = branding.ForEmail(star.Branding.Load(), star.Config.ServerURL)
	data.ResetURL = emails.PasswordResetURL(star.Config.ServerURL, token)

	return star.Email().Send(address, "Reset your password", emails.PasswordReset, data)
}

func notifyPasswordChanged(ctx fiber.Ctx, star *state.StarServer, userID string, ipAddress string) {
	user := star.Database.GetUserByID(ctx, userID)
	if user == nil {
		return
	}

	primary := verifiedPrimaryEmail(ctx, star, userID)
	if primary == nil {
		return
	}

	data := emails.PasswordChangedData{
		Brand:       branding.ForEmail(star.Branding.Load(), star.Config.ServerURL),
		Name:        user.Name,
		ChangedAt:   emails.FormatTime(time.Now()),
		IPAddress:   ipAddress,
		RecoveryURL: emails.RecoveryURL(star.Config.ServerURL),
	}

	go func() {
		if err := star.Email().Send(primary.Email, "Your password was changed", emails.PasswordChanged, data); err != nil {
			slog.Warn("failed to send password changed email", "err", err, "email", primary.Email)
		}
	}()
}

func verifiedPrimaryEmail(ctx fiber.Ctx, star *state.StarServer, userID string) *database.UserEmail {
	primary := star.Database.GetPrimaryEmail(ctx, userID)
	if primary == nil || !primary.Verified {
		return nil
	}

	return primary
}

func pendingPasswordReset(ctx fiber.Ctx, star *state.StarServer, token string) (*database.PasswordReset, error) {
	reset := star.Database.GetPasswordResetByToken(ctx, token)
	if reset == nil {
		return nil, ErrPasswordResetInvalid
	}

	if !star.Database.UserHasPermission(ctx, reset.UserID, permission.PermissionResetPassword.Name) {
		return nil, fiber.NewError(403, "Password resets are not permitted for this account")
	}

	return reset, nil
}

func verifyPasswordReset(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	var data types.VerifyPasswordResetRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	if _, err := pendingPasswordReset(ctx, star, data.Token); err != nil {
		return err
	}

	return ctx.JSON(fiber.Map{
		"success": true,
	})
}

func completePasswordReset(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	var data types.CompletePasswordResetRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	reset, err := pendingPasswordReset(ctx, star, data.Token)
	if err != nil {
		return err
	} else if !login.PasswordsAllowed(ctx, star, reset.UserID) {
		return login.ErrPasswordsDisabled
	}

	sanitized, err := password.ValidatePassword(data.Password, star.Settings.Load().GetPasswordSettings())
	if err != nil {
		return fiber.NewError(400, err.Error())
	}

	hasher := star.PasswordHasher()
	hashed, err := hasher.Hash(ctx, sanitized)

	if err != nil {
		return err
	}

	completed, err := star.Database.CompletePasswordReset(ctx, reset, hashed, hasher.Algorithm())
	if err != nil {
		return err
	} else if !completed {
		return ErrPasswordResetInvalid
	}

	cache.UpdateRevocations(ctx, star)

	ipAddress := star.ClientIP(ctx)
	slog.Info("password reset completed", "user", reset.UserID, "ip_address", ipAddress)
	notifyPasswordChanged(ctx, star, reset.UserID, ipAddress)
	audit.Log(ctx, audit.PasswordReset, audit.ByID(reset.UserID))

	return ctx.JSON(fiber.Map{
		"success": true,
	})
}
