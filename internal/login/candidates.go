package login

import (
	"errors"
	"log/slog"
	"slices"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/audit"
	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/state"
)

type Candidate struct {
	User    database.User
	Account *database.Account
	attempt *database.LoginAttempts
}

type PasswordCheck struct {
	Matched []Candidate
	Failed  []Candidate
	Locked  bool
}

func CheckPassword(ctx fiber.Ctx, star *state.StarServer, users []database.User, password string) (*PasswordCheck, error) {
	hasher := star.PasswordHasher()
	check := &PasswordCheck{}

	for _, user := range users {
		account := star.Database.GetInternalAccountByUserID(ctx, user.ID)
		if account == nil || account.Password == nil {
			if err := hasher.SimulateVerify(ctx, password); err != nil {
				return nil, errors.Join(err, check.Release(ctx, star))
			}

			slog.Warn("login attempt failed", "reason", "no internal account")
			audit.Log(ctx, audit.LoginFailed, audit.By(&user), audit.With("reason", "no_password"))
			continue
		}

		attempt, err := ReserveAttempt(ctx, star, user.ID)
		if errors.Is(err, ErrLoginLocked) {
			check.Locked = true
			continue
		} else if err != nil {
			return nil, errors.Join(err, check.Release(ctx, star))
		}

		candidate := Candidate{User: user, Account: account, attempt: attempt}
		success, err := hasher.Verify(ctx, password, *account.Password)

		if err != nil {
			check.Failed = append(check.Failed, candidate)
			return nil, errors.Join(err, check.Release(ctx, star))
		}

		if success {
			check.Matched = append(check.Matched, candidate)
		} else {
			check.Failed = append(check.Failed, candidate)
		}
	}

	return check, nil
}

func (c *PasswordCheck) Release(ctx fiber.Ctx, star *state.StarServer) error {
	var errs []error
	for _, candidate := range slices.Concat(c.Matched, c.Failed) {
		if err := star.Database.ReleaseLoginAttempt(ctx, candidate.User.ID); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func (c *PasswordCheck) ReportFailures(ctx fiber.Ctx, star *state.StarServer) {
	for _, candidate := range c.Failed {
		slog.Warn("login attempt failed", "reason", "invalid password")
		audit.Log(ctx, audit.LoginFailed, audit.By(&candidate.User), audit.With("reason", "invalid_password"))
		ReportFailure(ctx, star, candidate.attempt, database.SecurityAlertPasswordBruteForce)
	}
}
