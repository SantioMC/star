package cleanup

import (
	"context"
	"log/slog"
	"time"

	"github.com/tubblelive/star/internal/state"
)

func CleanupImportFailures(ctx context.Context, star *state.StarServer) {
	cutoff := time.Now().Add(-time.Hour)

	var deleted int64

	for !star.Restoring.Load() {
		count, err := star.Database.DeleteImportFailuresFinishedBefore(ctx, cutoff, 5000)
		if err != nil {
			slog.Error("failed to delete old import failures", "err", err)
			return
		}

		deleted += count
		if count < 5000 {
			break
		}
	}

	if deleted != 0 {
		slog.Info("purged old import failures", "rows", deleted)
	}
}
