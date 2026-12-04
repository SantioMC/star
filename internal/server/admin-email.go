package server

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/audit"
	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/email"
	"github.com/tubblelive/star/internal/server/common"
	"github.com/tubblelive/star/internal/server/request"
	"github.com/tubblelive/star/internal/server/transformer"
	"github.com/tubblelive/star/internal/server/types"
)

var errEmailVerifiedElsewhere = fiber.NewError(400, "This email address is already verified on another account")

func adminGetUserEmails(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	emails := star.Database.GetEmailsByUserID(ctx, user.ID)
	return ctx.JSON(transformer.TransformAdminEmails(emails))
}

func managedEmailUser(ctx fiber.Ctx) (*database.User, error) {
	star := common.GetState(ctx)

	requesterID, err := request.GetUserID(ctx)
	if err != nil {
		return nil, err
	}

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return nil, fiber.NewError(404, "User not found")
	}

	if user.ID == requesterID {
		return nil, fiber.NewError(403, "Manage your own email addresses from your account page")
	}

	if err := requireManagement(ctx, user); err != nil {
		return nil, err
	}

	return user, nil
}

func managedEmail(ctx fiber.Ctx, user *database.User) (*database.UserEmail, error) {
	star := common.GetState(ctx)

	userEmail := star.Database.GetEmailByID(ctx, ctx.Params("email"))
	if userEmail == nil || userEmail.UserID != user.ID {
		return nil, fiber.NewError(404, "Email not found")
	}

	return userEmail, nil
}

func checkEmailAvailable(ctx fiber.Ctx, user *database.User, address string, excludeID string) error {
	star := common.GetState(ctx)

	if err := star.Settings.Load().GetEmailDomainPolicy().Check(address); err != nil {
		return err
	}

	for _, existing := range star.Database.GetEmailsByUserID(ctx, user.ID) {
		if existing.ID != excludeID && strings.EqualFold(existing.Email, address) {
			return fiber.NewError(400, "This user already has this email address")
		}
	}

	claimed := star.Database.GetEmailByName(ctx, address)
	if claimed != nil && claimed.Verified && claimed.UserID != user.ID {
		return errEmailVerifiedElsewhere
	}

	return nil
}

func adminAddUserEmail(ctx fiber.Ctx) error {
	star := common.GetState(ctx)
	settings := star.Settings.Load()

	user, err := managedEmailUser(ctx)
	if err != nil {
		return err
	}

	var data types.AdminAddEmailRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	if err := checkEmailAvailable(ctx, user, data.Email, ""); err != nil {
		return err
	}

	primary := star.Database.GetPrimaryEmail(ctx, user.ID) == nil
	userEmail := newUserEmail(settings, user.ID, data.Email, primary, time.Now())
	userEmail.Verified = data.Verified
	userEmail.SelfAsserted = false

	err = star.Database.CreateEmail(ctx, userEmail)
	if errors.Is(err, database.ErrDuplicate) {
		return errEmailVerifiedElsewhere
	} else if err != nil {
		return err
	}

	if !userEmail.Verified {
		sendVerificationEmail(star, user.Name, userEmail.Email, userEmail.Code)
	}

	audit.Log(
		ctx,
		audit.EmailAdd,
		audit.OnUser(user),
		audit.With("email_id", userEmail.ID),
		audit.With("verified", userEmail.Verified),
		audit.Private("email", userEmail.Email),
	)

	return ctx.JSON(transformer.TransformAdminEmail(userEmail))
}

func adminUpdateUserEmail(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	user, err := managedEmailUser(ctx)
	if err != nil {
		return err
	}

	target, err := managedEmail(ctx, user)
	if err != nil {
		return err
	}

	var data types.AdminUpdateEmailRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	address := target.Email
	if data.Email != nil {
		address = *data.Email
	}

	verified := target.Trusted()
	if data.Verified != nil {
		verified = *data.Verified
	}

	if address == target.Email && verified == target.Trusted() {
		return ctx.JSON(transformer.TransformAdminEmail(target))
	}

	if address != target.Email {
		if err := checkEmailAvailable(ctx, user, address, target.ID); err != nil {
			return err
		}
	}

	code := email.CreateCode(star.Settings.Load().EmailCodeLength)
	updated, err := star.Database.UpdateEmail(ctx, target.ID, address, verified, code)

	if errors.Is(err, database.ErrDuplicate) {
		return errEmailVerifiedElsewhere
	} else if err != nil {
		return err
	} else if !updated {
		return fiber.NewError(404, "Email not found")
	}

	if !verified {
		sendVerificationEmail(star, user.Name, address, code)
	}

	audit.Log(
		ctx,
		audit.EmailUpdate,
		audit.OnUser(user),
		audit.With("email_id", target.ID),
		audit.With("verified", verified),
		audit.Private("from", target.Email),
		audit.Private("to", address),
	)

	target.Email = address
	target.Verified = verified
	target.SelfAsserted = false

	return ctx.JSON(transformer.TransformAdminEmail(target))
}

func adminSetPrimaryEmail(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	user, err := managedEmailUser(ctx)
	if err != nil {
		return err
	}

	target, err := managedEmail(ctx, user)
	if err != nil {
		return err
	}

	updated, err := star.Database.SetPrimaryEmail(ctx, user.ID, target.ID)
	if err != nil {
		return err
	} else if !updated {
		return fiber.NewError(400, "Only verified email addresses can be made primary")
	}

	audit.Log(ctx, audit.EmailPrimary, audit.OnUser(user), audit.With("email_id", target.ID), audit.Private("email", target.Email))

	return ctx.JSON(fiber.Map{
		"success": true,
	})
}

func adminDeleteUserEmail(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	user, err := managedEmailUser(ctx)
	if err != nil {
		return err
	}

	target, err := managedEmail(ctx, user)
	if err != nil {
		return err
	}

	deleted, err := star.Database.DeleteEmail(ctx, target.ID)
	if err != nil {
		return err
	} else if !deleted {
		return fiber.NewError(400, "Make another email primary before removing this one")
	}

	audit.Log(ctx, audit.EmailRemove, audit.OnUser(user), audit.With("email_id", target.ID), audit.Private("email", target.Email))

	return ctx.JSON(fiber.Map{
		"success": true,
	})
}
