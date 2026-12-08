package types

import "time"

type DeletionOptions struct {
	Allowed           bool    `json:"allowed"`
	RequiresPassword  bool    `json:"requires_password"`
	ConfirmationEmail *string `json:"confirmation_email"`
}

type RequestDeletionRequest struct {
	Username string  `json:"username" validate:"required,max=255"`
	Password *string `json:"password" validate:"omitempty,max=1024"`
}

type DeletionTokenRequest struct {
	Token string `json:"token" validate:"required,max=64"`
}

type DeletionResponse struct {
	Username          string     `json:"username,omitempty"`
	ConfirmationEmail *string    `json:"confirmation_email,omitempty"`
	ScheduledFor      *time.Time `json:"scheduled_for,omitempty"`
}
