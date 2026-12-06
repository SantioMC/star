package types

type CreateShortcutRequest struct {
	Name           string   `json:"name" validate:"required,min=1,max=64"`
	URL            string   `json:"url" validate:"required,max=255"`
	Description    string   `json:"description" validate:"max=255"`
	OpenIn         *string  `json:"open_in" validate:"omitempty"`
	Folder         string   `json:"folder" validate:"max=64"`
	RoleRestricted bool     `json:"role_restricted"`
	Roles          []string `json:"roles" validate:"omitempty,max=64"`
}

type UpdateShortcutRequest struct {
	Name           *string  `json:"name" validate:"omitempty,min=1,max=64"`
	URL            *string  `json:"url" validate:"omitempty,max=255"`
	Description    *string  `json:"description" validate:"omitempty,max=255"`
	OpenIn         *string  `json:"open_in" validate:"omitempty"`
	Folder         *string  `json:"folder" validate:"omitempty,max=64"`
	RoleRestricted *bool    `json:"role_restricted" validate:"omitempty"`
	Roles          []string `json:"roles" validate:"omitempty,max=64"`
}
