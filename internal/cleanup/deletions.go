package cleanup

import (
	"context"
	"log/slog"

	"github.com/tubblelive/star/internal/audit"
	"github.com/tubblelive/star/internal/cache"
	"github.com/tubblelive/star/internal/state"
)

func CleanupScheduledDeletions(ctx context.Context, star *state.StarServer) {
	due, err := star.Database.GetDueUserDeletions(ctx)
	if err != nil {
		slog.Error("failed to get scheduled user deletions", "err", err)
		return
	}

	deletedAny := false
	for idx := range due {
		user := star.Database.GetUserByID(ctx, due[idx].UserID)

		deleted, err := star.Database.DeleteScheduledUser(ctx, &due[idx])
		if err != nil {
			slog.Error("failed to delete scheduled user", "user", due[idx].UserID, "err", err)
			continue
		} else if !deleted {
			continue
		}

		deletedAny = true
		slog.Info("scheduled user deletion completed", "user", due[idx].UserID)

		target := audit.On(audit.TargetUser, due[idx].UserID, "")
		if user != nil {
			target = audit.OnUser(user)
		}

		audit.LogSystem(ctx, star, audit.UserDelete, target, audit.With("reason", "scheduled"))
	}

	if deletedAny {
		cache.UpdateRevocations(ctx, star)
	}
}

func CleanupDeletionRequests(ctx context.Context, star *state.StarServer) {
	deleted, err := star.Database.DeleteExpiredDeletionRequests(ctx)
	if err != nil {
		slog.Error("failed to delete expired deletion requests", "err", err)
		return
	}

	if deleted != 0 {
		slog.Debug("deleted expired deletion requests", "amount", deleted)
	}
}
