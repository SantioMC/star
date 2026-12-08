package server

import (
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/emails"
	"github.com/tubblelive/star/internal/audit"
	"github.com/tubblelive/star/internal/branding"
	"github.com/tubblelive/star/internal/cache"
	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/permission"
	"github.com/tubblelive/star/internal/server/common"
	"github.com/tubblelive/star/internal/server/request"
	"github.com/tubblelive/star/internal/server/types"
	"github.com/tubblelive/star/internal/state"
)

var ErrDeletionRequestInvalid = fiber.NewError(410, "This deletion link is invalid or has expired, please request a new one")
var ErrDeletionDisabled = fiber.NewError(403, "Account deletion is currently disabled")
var ErrDeletionScheduled = fiber.NewError(400, "This account is already scheduled for deletion")

func canDeleteSelf(ctx fiber.Ctx, star *state.StarServer, user *database.User) bool {
	if !star.Settings.Load().AllowAccountDeletion || user.Type != database.UserTypeRegular {
		return false
	}

	return star.Database.UserHasPermission(ctx, user.ID, permission.PermissionDeleteSelf.Name)
}

func confirmationEmail(ctx fiber.Ctx, star *state.StarServer, userID string) *database.UserEmail {
	settings := star.Settings.Load()
	if !settings.DeletionConfirmation || !settings.GetEmailConfig().IsEnabled() {
		return nil
	}

	return verifiedPrimaryEmail(ctx, star, userID)
}

func newUserDeletion(userID string, requestedBy string) *database.UserDeletion {
	created := time.Now()

	return &database.UserDeletion{
		ID:           database.CreateID(database.UserDeletionKey),
		UserID:       userID,
		RequestedBy:  &requestedBy,
		ScheduledFor: created.Add(time.Hour * 24 * 7),
		CreatedAt:    created,
	}
}

func announceDeletion(ctx fiber.Ctx, star *state.StarServer, user *database.User, deletion *database.UserDeletion, actor audit.Option) {
	cache.UpdateRevocations(ctx, star)

	slog.Info("user scheduled for deletion", "user", user.ID, "by", *deletion.RequestedBy, "scheduled_for", deletion.ScheduledFor)
	audit.Log(ctx, audit.UserDeletionSchedule, actor, audit.With("scheduled_for", deletion.ScheduledFor))

	primary := verifiedPrimaryEmail(ctx, star, user.ID)
	if primary == nil {
		return
	}

	data := emails.DeletionScheduledData{
		Brand:           branding.ForEmail(star.Branding.Load(), star.Config.ServerURL),
		Name:            user.Name,
		ScheduledFor:    emails.FormatTime(deletion.ScheduledFor),
		ByAdministrator: *deletion.RequestedBy != user.ID,
		LoginURL:        emails.LoginURL(star.Config.ServerURL),
	}

	go func() {
		if err := star.Email().Send(primary.Email, "Your account is scheduled for deletion", emails.DeletionScheduled, data); err != nil {
			slog.Warn("failed to send deletion scheduled email", "err", err, "email", primary.Email)
		}
	}()
}

func getDeletionOptions(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	user, err := request.GetUser(ctx)
	if err != nil {
		return err
	}

	account := star.Database.GetInternalAccountByUserID(ctx, user.ID)
	options := types.DeletionOptions{
		Allowed:          canDeleteSelf(ctx, star, user),
		RequiresPassword: account != nil && account.Password != nil,
	}

	if primary := confirmationEmail(ctx, star, user.ID); primary != nil {
		options.ConfirmationEmail = &primary.Email
	}

	return ctx.JSON(options)
}

func requestDeletion(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	var data types.RequestDeletionRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	user, err := request.GetUser(ctx)
	if err != nil {
		return err
	}

	if !canDeleteSelf(ctx, star, user) {
		return ErrDeletionDisabled
	}

	if !strings.EqualFold(strings.TrimSpace(data.Username), user.Name) {
		return fiber.NewError(400, "The username you entered does not match your account")
	}

	account := star.Database.GetInternalAccountByUserID(ctx, user.ID)
	if err := verifyCurrentPassword(ctx, star, account, data.Password); err != nil {
		return err
	}

	if primary := confirmationEmail(ctx, star, user.ID); primary != nil {
		return sendDeletionConfirmation(ctx, star, user, primary)
	}

	deletion := newUserDeletion(user.ID, user.ID)
	if err := star.Database.ScheduleUserDeletion(ctx, deletion); errors.Is(err, database.ErrDuplicate) {
		return ErrDeletionScheduled
	} else if err != nil {
		return err
	}

	clearSessionCookie(ctx, star)
	announceDeletion(ctx, star, user, deletion, audit.By(user))

	return ctx.JSON(types.DeletionResponse{ScheduledFor: &deletion.ScheduledFor})
}

func sendDeletionConfirmation(ctx fiber.Ctx, star *state.StarServer, user *database.User, primary *database.UserEmail) error {
	created := time.Now()
	deletionRequest := &database.DeletionRequest{
		ID:        database.CreateID(database.DeletionRequestKey),
		UserID:    user.ID,
		Token:     database.CreateDeletionRequestToken(),
		ExpiresAt: created.Add(time.Minute * 30),
		CreatedAt: created,
	}

	response := types.DeletionResponse{ConfirmationEmail: &primary.Email}

	issued, err := star.Database.IssueDeletionRequest(ctx, deletionRequest)
	if err != nil {
		return err
	} else if !issued {
		return ctx.JSON(response)
	}

	slog.Info("account deletion requested", "user", user.ID)
	audit.Log(ctx, audit.UserDeletionRequest, audit.By(user))

	data := emails.DeletionConfirmData{
		Brand:      branding.ForEmail(star.Branding.Load(), star.Config.ServerURL),
		Name:       user.Name,
		ConfirmURL: emails.DeletionConfirmURL(star.Config.ServerURL, deletionRequest.Token),
		IPAddress:  star.ClientIP(ctx),
	}

	go func() {
		if err := star.Email().Send(primary.Email, "Confirm your account deletion", emails.DeletionConfirm, data); err != nil {
			slog.Warn("failed to send deletion confirmation email", "err", err, "email", primary.Email)
		}
	}()

	return ctx.JSON(response)
}

func pendingDeletionRequest(ctx fiber.Ctx, star *state.StarServer, token string) (*database.DeletionRequest, *database.User, error) {
	deletionRequest := star.Database.GetDeletionRequestByToken(ctx, token)
	if deletionRequest == nil {
		return nil, nil, ErrDeletionRequestInvalid
	}

	user := star.Database.GetUserByID(ctx, deletionRequest.UserID)
	if user == nil {
		return nil, nil, ErrDeletionRequestInvalid
	}

	if !canDeleteSelf(ctx, star, user) {
		return nil, nil, ErrDeletionDisabled
	}

	return deletionRequest, user, nil
}

func verifyDeletionRequest(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	var data types.DeletionTokenRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	_, user, err := pendingDeletionRequest(ctx, star, data.Token)
	if err != nil {
		return err
	}

	return ctx.JSON(types.DeletionResponse{Username: user.Name})
}

func confirmDeletionRequest(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	var data types.DeletionTokenRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	deletionRequest, user, err := pendingDeletionRequest(ctx, star, data.Token)
	if err != nil {
		return err
	}

	deletion := newUserDeletion(user.ID, user.ID)
	confirmed, err := star.Database.ConfirmDeletionRequest(ctx, deletionRequest, deletion)

	if errors.Is(err, database.ErrDuplicate) {
		return ErrDeletionScheduled
	} else if err != nil {
		return err
	} else if !confirmed {
		return ErrDeletionRequestInvalid
	}

	clearSessionCookie(ctx, star)
	announceDeletion(ctx, star, user, deletion, audit.By(user))

	return ctx.JSON(types.DeletionResponse{Username: user.Name, ScheduledFor: &deletion.ScheduledFor})
}

func adminScheduleDeletion(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	requesterID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	if user.ID == requesterID {
		return fiber.NewError(403, "You are not permitted to schedule your own user for deletion here")
	}

	if err := requireManagement(ctx, user); err != nil {
		return err
	}

	deletion := newUserDeletion(user.ID, requesterID)
	if err := star.Database.ScheduleUserDeletion(ctx, deletion); errors.Is(err, database.ErrDuplicate) {
		return fiber.NewError(400, "This user is already scheduled for deletion")
	} else if err != nil {
		return err
	}

	announceDeletion(ctx, star, user, deletion, audit.OnUser(user))

	return ctx.JSON(populateUser(ctx, user))
}

func adminCancelDeletion(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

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

	cancelled, err := star.Database.CancelUserDeletion(ctx, user.ID)
	if err != nil {
		return err
	} else if !cancelled {
		return fiber.NewError(400, "This user is not scheduled for deletion")
	}

	slog.Info("account deletion cancelled", "user", user.ID, "by", requesterID)
	audit.Log(ctx, audit.UserDeletionCancel, audit.OnUser(user))

	return ctx.JSON(populateUser(ctx, user))
}
