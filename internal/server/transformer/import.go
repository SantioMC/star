package transformer

import "github.com/tubblelive/star/internal/database"

type ImportJobDetail struct {
	database.ImportJob
	Failures []database.ImportFailure `json:"failures"`
}
