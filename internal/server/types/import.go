package types

type CreateImportJobRequest struct {
	FileName string `json:"file_name" validate:"required,max=255"`
}
