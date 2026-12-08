package login

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/state"
)

type RequireRestoreStage struct {
	Next         string    `json:"next"`
	Flow         string    `json:"flow"`
	ScheduledFor time.Time `json:"scheduled_for"`
}

func CreateRequireRestoreStage(
	ctx fiber.Ctx,
	star *state.StarServer,
	user *database.User,
	account *database.Account,
	deletion *database.UserDeletion,
) (*RequireRestoreStage, error) {
	token, err := createFlow(ctx, star, user, account, database.StageRestore)
	if err != nil {
		return nil, err
	}

	return &RequireRestoreStage{
		Next:         string(database.StageRestore),
		Flow:         token,
		ScheduledFor: deletion.ScheduledFor,
	}, nil
}
