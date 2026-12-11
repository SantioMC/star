package login

import (
	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/state"
)

type RequireEmailVerificationStage struct {
	Next  string `json:"next"`
	Flow  string `json:"flow"`
	Email string `json:"email"`
}

func CreateRequireEmailVerificationStage(
	ctx fiber.Ctx,
	star *state.StarServer,
	user *database.User,
	account *database.Account,
	email string,
) (*RequireEmailVerificationStage, error) {
	token, err := createFlow(ctx, star, user, account, database.StageEmailUnverified)
	if err != nil {
		return nil, err
	}

	return &RequireEmailVerificationStage{
		Next:  string(database.StageEmailUnverified),
		Flow:  token,
		Email: email,
	}, nil
}
