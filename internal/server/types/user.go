package types

import (
	"encoding/json"
	"time"

	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/database/models"
	"github.com/tubblelive/star/internal/username"
)

type ImpersonateUserRequest struct {
	ApplicationID string `json:"application_id" validate:"required"`
}

type ImpersonateUserResponse struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

type LoginRequest struct {
	Username string `json:"username" validate:"required"`
	Password string `json:"password" validate:"required"`
}

type LoginFlowRequest struct {
	Flow string `json:"flow" validate:"required,max=64"`
}

type LoginFlowPasswordRequest struct {
	Flow     string `json:"flow" validate:"required,max=64"`
	Password string `json:"password" validate:"required"`
}

type LoginFlowEmailRequest struct {
	Flow  string `json:"flow" validate:"required,max=64"`
	Email string `json:"email" validate:"required,email"`
}

type LoginFlowBirthdayRequest struct {
	Flow     string `json:"flow" validate:"required,max=64"`
	Birthday string `json:"birthday" validate:"required,max=10"`
}

type RegisterRequirements struct {
	Username         username.Settings `json:"username"`
	BirthdayTracked  bool              `json:"birthday_tracked"`
	BirthdayRequired bool              `json:"birthday_required"`
	AllowPasswords   bool              `json:"allow_passwords"`
}

type RegisterRequest struct {
	Username  string  `json:"username" validate:"required"`
	Email     string  `json:"email" validate:"required,email"`
	Password  string  `json:"password" validate:"required"`
	FirstName *string `json:"first_name"`
	LastName  *string `json:"last_name"`
	Birthday  *string `json:"birthday" validate:"omitempty,max=10"`
}

type UserProfileRequest struct {
	Username  string  `json:"username" validate:"required"`
	Email     string  `json:"email" validate:"required,email,max=255"`
	FirstName *string `json:"first_name" validate:"omitempty,max=255"`
	LastName  *string `json:"last_name" validate:"omitempty,max=255"`
	Birthday  *string `json:"birthday" validate:"omitempty,max=10"`
}

type CreateInviteRequest struct {
	UserProfileRequest
	ExpiresIn int `json:"expires_in" validate:"required,min=1,max=168"`
}

type CreateRegularUserRequest struct {
	UserProfileRequest
	Password              string `json:"password" validate:"required"`
	RequirePasswordChange bool   `json:"require_password_change"`
}

type CreateUserRequest struct {
	Type database.UserType `json:"type" validate:"required,oneof=regular service"`
}

type CreateServiceUserRequest struct {
	Username string `json:"username" validate:"required"`
}

type RegenerateInviteRequest struct {
	ExpiresIn int `json:"expires_in" validate:"required,min=1,max=168"`
}

type EmailInviteRequest struct {
	Code string `json:"code" validate:"required,max=64"`
}

type LookupInviteRequest struct {
	Code string `json:"code" validate:"required,max=64"`
}

type AcceptInviteRequest struct {
	Code       string          `json:"code" validate:"required,max=64"`
	Password   string          `json:"password"`
	Challenge  string          `json:"challenge" validate:"max=64"`
	Credential json.RawMessage `json:"credential"`
	FirstName  *string         `json:"first_name" validate:"omitempty,max=255"`
	LastName   *string         `json:"last_name" validate:"omitempty,max=255"`
	Birthday   *string         `json:"birthday" validate:"omitempty,max=10"`
}

type InviteLink struct {
	UserID       string    `json:"user_id"`
	Code         string    `json:"code"`
	URL          string    `json:"url"`
	ExpiresAt    time.Time `json:"expires_at"`
	EmailEnabled bool      `json:"email_enabled"`
}

type InviteDetails struct {
	Username         string       `json:"username"`
	Email            string       `json:"email"`
	FirstName        *string      `json:"first_name"`
	LastName         *string      `json:"last_name"`
	Birthday         *models.Date `json:"birthday"`
	BirthdayTracked  bool         `json:"birthday_tracked"`
	BirthdayRequired bool         `json:"birthday_required"`
	AllowPasswords   bool         `json:"allow_passwords"`
	ExpiresAt        time.Time    `json:"expires_at"`
}

type ChangePasswordRequest struct {
	OldPassword *string `json:"old_password" validate:"omitempty"`
	NewPassword string  `json:"new_password" validate:"required"`
}

type RequestPasswordResetRequest struct {
	Email string `json:"email" validate:"required,email,max=255"`
}

type VerifyPasswordResetRequest struct {
	Token string `json:"token" validate:"required,max=64"`
}

type CompletePasswordResetRequest struct {
	Token    string `json:"token" validate:"required,max=64"`
	Password string `json:"password" validate:"required"`
}

type UpdateUserRequest struct {
	Username  *string `json:"username" validate:"omitempty"`
	FirstName *string `json:"first_name" validate:"omitempty,max=255"`
	LastName  *string `json:"last_name" validate:"omitempty,max=255"`
	Birthday  *string `json:"birthday" validate:"omitempty,max=10"`
}

type AdminSetPasswordRequest struct {
	Password string `json:"password" validate:"required"`
}

type AdminUpdateUserRequest struct {
	Username  *string   `json:"username" validate:"omitempty"`
	FirstName *string   `json:"first_name" validate:"omitempty,max=255"`
	LastName  *string   `json:"last_name" validate:"omitempty,max=255"`
	Birthday  *string   `json:"birthday" validate:"omitempty,max=10"`
	Roles     *[]string `json:"roles" validate:"omitempty"`

	Type *database.UserType `json:"type" validate:"omitempty,oneof=regular service"`
}

type SuspendUserRequest struct {
	Reason    string     `json:"reason" validate:"required,max=500"`
	ExpiresAt *time.Time `json:"expires_at" validate:"omitempty"`
}

type UnsuspendUserRequest struct {
	Reason string `json:"reason" validate:"required,max=500"`
}

type AddUserEmailRequest struct {
	Email string `json:"email" validate:"required,email"`
}

type AdminAddEmailRequest struct {
	Email    string `json:"email" validate:"required,email,max=255"`
	Verified bool   `json:"verified"`
}

type AdminUpdateEmailRequest struct {
	Email    *string `json:"email" validate:"omitnil,email,max=255"`
	Verified *bool   `json:"verified"`
}

type VerifyEmailRequest struct {
	Email string `json:"email" validate:"required,email"`
	Code  string `json:"code" validate:"required,min=1,max=64"`
}

type ResendVerificationRequest struct {
	Email string `json:"email" validate:"required,email"`
}
