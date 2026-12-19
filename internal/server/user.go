package server

import (
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/audit"
	"github.com/tubblelive/star/internal/birthday"
	"github.com/tubblelive/star/internal/cache"
	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/export"
	"github.com/tubblelive/star/internal/login"
	"github.com/tubblelive/star/internal/mfa"
	"github.com/tubblelive/star/internal/openid"
	"github.com/tubblelive/star/internal/password"
	"github.com/tubblelive/star/internal/permission"
	"github.com/tubblelive/star/internal/server/common"
	"github.com/tubblelive/star/internal/server/middleware"
	"github.com/tubblelive/star/internal/server/request"
	"github.com/tubblelive/star/internal/server/transformer"
	"github.com/tubblelive/star/internal/server/types"
	"github.com/tubblelive/star/internal/state"
	"github.com/tubblelive/star/internal/username"
)

func userRouter(router fiber.Router) {
	router.Get(
		"/",
		middleware.RequireAuth,
		middleware.RequireScope(openid.ScopeAdminUsersRead),
		middleware.RequirePermission(permission.PermissionAdminReadUsers),
		getAllUsers,
	)

	router.Post("/", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersWrite), middleware.RequirePermission(permission.PermissionAdminWriteUsers), middleware.RequireFingerprint, createUser)

	router.Route("/import", importRouter)

	router.Get("/register", getRegisterRequirements)
	router.Post("/register", middleware.RequireCaptcha, registerUser)

	router.Post("/password/change", middleware.RequireAuth, middleware.RequireScope(openid.ScopeUserPasswordWrite), middleware.RequirePermission(permission.PermissionChangePassword), middleware.RequireFingerprint, changePassword)
	router.Delete("/password", middleware.RequireAuth, middleware.RequireScope(openid.ScopeUserPasswordWrite), middleware.RequirePermission(permission.PermissionChangePassword), middleware.RequireFingerprint, deletePassword)
	router.Route("/password/reset", passwordResetRouter)
	router.Post(
		"/password/require-change",
		middleware.RequireAuth,
		middleware.RequireScope(openid.ScopeAdminUsersWrite),
		middleware.RequireScope(openid.ScopeAdminTokensWrite),
		middleware.RequirePermission(permission.PermissionAdminRequirePasswordChange),
		middleware.RequireFingerprint,
		adminRequirePasswordChangeForAll,
	)

	router.Route("/login", loginRouter)

	router.Post("/session", middleware.RateLimit(30), refreshUserSession)
	router.Delete("/session", middleware.RateLimit(30), endUserSession)

	router.Get("/me", middleware.RequireAuth, middleware.RequireScope(openid.ScopeUserRead), getUser)
	router.Patch("/me", middleware.RequireAuth, middleware.RequireScope(openid.ScopeUserWrite), middleware.RequirePermission(permission.PermissionModifySelf), patchUser)

	router.Get("/me/export", middleware.RequireAuth, middleware.RequireScope(openid.ScopeUserRead), middleware.RequirePermission(permission.PermissionExportSelf), exportSelf)
	router.Get("/me/deletion", middleware.RequireAuth, middleware.RequireScope(openid.ScopeUserRead), getDeletionOptions)
	router.Post("/me/deletion", middleware.RateLimit(5), middleware.RequireAuth, middleware.RequireScope(openid.ScopeUserDelete), middleware.RequirePermission(permission.PermissionDeleteSelf), requestDeletion)
	router.Post("/deletion/verify", middleware.RateLimit(10), verifyDeletionRequest)
	router.Post("/deletion/confirm", middleware.RateLimit(10), confirmDeletionRequest)
	router.Get("/:user/export", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersRead), middleware.RequirePermission(permission.PermissionAdminExportUsers), middleware.RequireFingerprint, adminExportUser)

	router.Get("/:user", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersRead), middleware.RequirePermission(permission.PermissionAdminReadUsers), adminGetUser)
	router.Patch("/:user", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersWrite), middleware.RequirePermission(permission.PermissionAdminWriteUsers), middleware.RequireFingerprint, adminUpdateUser)
	router.Delete("/:user", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersDelete), middleware.RequirePermission(permission.PermissionAdminDeleteUsers), middleware.RequireFingerprint, adminDeleteUser)
	router.Get("/:user/sign-in-methods", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersRead), middleware.RequirePermission(permission.PermissionAdminReadUsers), adminGetSignInMethods)
	router.Get("/:user/sessions", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersRead), middleware.RequirePermission(permission.PermissionAdminReadUsers), adminGetUserSessions)
	router.Delete("/:user/sessions", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersDelete), middleware.RequirePermission(permission.PermissionAdminDeleteUsers), middleware.RequireFingerprint, adminInvalidateUserSessions)
	router.Delete("/:user/sessions/:session", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersDelete), middleware.RequirePermission(permission.PermissionAdminDeleteUsers), middleware.RequireFingerprint, adminInvalidateUserSession)
	router.Get("/:user/emails", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersRead), middleware.RequirePermission(permission.PermissionAdminReadUsers), adminGetUserEmails)
	router.Post("/:user/emails", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersWrite), middleware.RequirePermission(permission.PermissionAdminWriteUsers), middleware.RequireFingerprint, adminAddUserEmail)
	router.Patch("/:user/emails/:email", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersWrite), middleware.RequirePermission(permission.PermissionAdminWriteUsers), middleware.RequireFingerprint, adminUpdateUserEmail)
	router.Delete("/:user/emails/:email", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersWrite), middleware.RequirePermission(permission.PermissionAdminWriteUsers), middleware.RequireFingerprint, adminDeleteUserEmail)
	router.Post("/:user/emails/:email/primary", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersWrite), middleware.RequirePermission(permission.PermissionAdminWriteUsers), middleware.RequireFingerprint, adminSetPrimaryEmail)
	router.Post("/:user/password", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersWrite), middleware.RequirePermission(permission.PermissionAdminWriteUsers), middleware.RequireFingerprint, adminSetPassword)
	router.Post("/:user/password/reset", middleware.RateLimit(10), middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersWrite), middleware.RequirePermission(permission.PermissionAdminWriteUsers), middleware.RequireFingerprint, adminSendPasswordReset)
	router.Post("/:user/password/require-change", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersWrite), middleware.RequirePermission(permission.PermissionAdminWriteUsers), middleware.RequireFingerprint, adminRequirePasswordChange)
	router.Get("/:user/impersonate/applications", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersImpersonate), middleware.RequirePermission(permission.PermissionAdminImpersonateUsers), getImpersonationApplications)
	router.Post("/:user/impersonate", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersImpersonate), middleware.RequirePermission(permission.PermissionAdminImpersonateUsers), middleware.RequireFingerprint, impersonateUser)
	router.Delete("/:user/lockout", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersWrite), middleware.RequirePermission(permission.PermissionAdminWriteUsers), middleware.RequireFingerprint, adminClearLockout)
	router.Get("/:user/suspensions", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersRead), middleware.RequirePermission(permission.PermissionAdminReadUsers), adminGetUserSuspensions)
	router.Post("/:user/suspend", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersWrite), middleware.RequirePermission(permission.PermissionAdminSuspendUsers), middleware.RequireFingerprint, adminSuspendUser)
	router.Post("/:user/unsuspend", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersWrite), middleware.RequirePermission(permission.PermissionAdminSuspendUsers), middleware.RequireFingerprint, adminUnsuspendUser)
	router.Post("/:user/deletion", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersDelete), middleware.RequirePermission(permission.PermissionAdminDeleteUsers), middleware.RequireFingerprint, adminScheduleDeletion)
	router.Delete("/:user/deletion", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersDelete), middleware.RequirePermission(permission.PermissionAdminDeleteUsers), middleware.RequireFingerprint, adminCancelDeletion)
	router.Post("/:user/invite", middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersWrite), middleware.RequirePermission(permission.PermissionAdminInviteUsers), middleware.RequireFingerprint, regenerateInvite)
	router.Post("/:user/invite/email", middleware.RateLimit(10), middleware.RequireAuth, middleware.RequireScope(openid.ScopeAdminUsersWrite), middleware.RequirePermission(permission.PermissionAdminInviteUsers), middleware.RequireFingerprint, emailInvite)
}

// misc: maybe move this to transformer?
func populateUser(ctx fiber.Ctx, user *database.User) transformer.AdminUser {
	star := common.GetState(ctx)

	email := star.Database.GetPrimaryEmail(ctx, user.ID)
	roles := star.Database.GetUserRoles(ctx, user.ID)

	reach, err := request.GetWeight(ctx)
	if err != nil {
		slog.Error("failed to get requester weight", "err", err)
		reach = database.DefaultRoleWeight
	}

	transformed := make([]transformer.AdminRole, len(roles))
	for idx, role := range roles {
		permissions := star.Database.GetRolePermissions(ctx, role.ID)
		transformed[idx] = transformer.TransformRole(role, permissions, reach)
	}

	attempts, err := star.Database.GetLoginAttempts(ctx, user.ID)
	if err != nil {
		slog.Error("failed to get login attempts", "user", user.ID, "err", err)
	}

	suspension, err := star.Database.GetActiveSuspension(ctx, user.ID)
	if err != nil {
		slog.Error("failed to get active suspension", "user", user.ID, "err", err)
	}

	invite, err := star.Database.GetUserInvite(ctx, user.ID)
	if err != nil {
		slog.Error("failed to get user invite", "user", user.ID, "err", err)
	}

	deletion, err := star.Database.GetUserDeletion(ctx, user.ID)
	if err != nil {
		slog.Error("failed to get user deletion", "user", user.ID, "err", err)
	}

	account := star.Database.GetInternalAccountByUserID(ctx, user.ID)

	twoFactor, err := mfa.HasSecondFactor(ctx, star, user.ID)
	if err != nil {
		slog.Error("failed to get two-factor status", "user", user.ID, "err", err)
	}

	return transformer.TransformAdminUser(user, email, transformed, attempts, account, suspension, invite, deletion, twoFactor, linkedProviders(ctx, star, user.ID), reach)
}

func linkedProviders(ctx fiber.Ctx, star *state.StarServer, userID string) []transformer.LinkedProvider {
	linked := []transformer.LinkedProvider{}

	for _, account := range star.Database.GetAccountsByUserID(ctx, userID) {
		if account.ProviderID == nil {
			continue
		}

		provider := star.Database.GetProviderByID(ctx, *account.ProviderID)
		if provider == nil {
			continue
		}

		linked = append(linked, transformer.LinkedProvider{
			ID:       provider.ID,
			Name:     provider.Name,
			Enabled:  provider.Enabled,
			LinkedAt: account.CreatedAt,
		})
	}

	return linked
}

func requireManagement(ctx fiber.Ctx, user *database.User) error {
	star := common.GetState(ctx)

	reach, err := request.GetWeight(ctx)
	if err != nil {
		return err
	}

	weight, err := star.Database.GetUserWeight(ctx, user.ID)
	if err != nil {
		return err
	}

	if weight > reach {
		return fiber.NewError(403, "You are not permitted to manage a user with a higher role than your own")
	}

	return nil
}

func getRegisterRequirements(ctx fiber.Ctx) error {
	settings := common.GetState(ctx).Settings.Load()
	policy := settings.GetAgePolicy()

	return ctx.JSON(types.RegisterRequirements{
		Username:         *settings.GetUsernameSettings(),
		BirthdayTracked:  policy.Tracked,
		BirthdayRequired: policy.Enabled(),
		AllowPasswords:   settings.AllowPasswords,
	})
}

func optionalName(value *string) *string {
	if value != nil && len(*value) == 0 {
		return nil
	}

	return value
}

func newManagedUser(settings *database.Settings, profile *types.UserProfileRequest, created time.Time) (*database.User, *database.UserEmail, error) {
	name, err := username.ValidateUsername(profile.Username, settings.GetUsernameSettings())
	if err != nil {
		return nil, nil, fiber.NewError(400, err.Error())
	}

	if err := settings.GetEmailDomainPolicy().Check(profile.Email); err != nil {
		return nil, nil, err
	}

	if !settings.TrackBirthdays {
		profile.Birthday = nil
	}

	declaredBirthday, err := birthday.Parse(profile.Birthday)
	if err != nil {
		return nil, nil, err
	}

	if declaredBirthday != nil {
		if err := settings.GetAgePolicy().Check(declaredBirthday); err != nil {
			return nil, nil, err
		}
	}

	user := &database.User{
		ID:        database.CreateID(database.UserKey),
		Name:      name,
		FirstName: optionalName(profile.FirstName),
		LastName:  optionalName(profile.LastName),
		Birthday:  declaredBirthday,
		CreatedAt: created,
	}

	email := database.NewUserEmail(settings, user.ID, profile.Email, true, created)
	email.Verified = true
	email.SelfAsserted = false

	return user, email, nil
}

func registerUser(ctx fiber.Ctx) error {
	star := common.GetState(ctx)
	settings := star.Settings.Load()

	if !settings.AllowRegistration {
		return fiber.NewError(403, "Registration is currently disabled")
	} else if !settings.AllowPasswords {
		return login.ErrPasswordsDisabled
	}

	var request types.RegisterRequest
	if err := ctx.Bind().Body(&request); err != nil {
		return err
	}

	request.FirstName = optionalName(request.FirstName)
	request.LastName = optionalName(request.LastName)

	if !settings.TrackBirthdays {
		request.Birthday = nil
	}

	declaredBirthday, err := birthday.Parse(request.Birthday)
	if err != nil {
		return err
	}

	if err := settings.GetAgePolicy().Check(declaredBirthday); err != nil {
		return err
	}

	username, err := username.ValidateUsername(request.Username, settings.GetUsernameSettings())
	if err != nil {
		return fiber.NewError(400, err.Error())
	}

	password, err := password.ValidatePassword(request.Password, settings.GetPasswordSettings())
	if err != nil {
		return fiber.NewError(400, err.Error())
	}

	if err := settings.GetEmailDomainPolicy().Check(request.Email); err != nil {
		return err
	}

	hasher := star.PasswordHasher()
	hashed, err := hasher.Hash(ctx, password)

	if err != nil {
		return err
	}

	if star.Database.EmailClaimed(ctx, request.Email) {
		return fiber.NewError(400, "username or email already taken")
	}

	if len(star.Database.GetUsersByName(ctx, username)) > 0 {
		return fiber.NewError(400, "username or email already taken")
	}

	created := time.Now()
	user := &database.User{
		ID:        database.CreateID(database.UserKey),
		Name:      username,
		FirstName: request.FirstName,
		LastName:  request.LastName,
		Birthday:  declaredBirthday,
		CreatedAt: created,
	}

	email := database.NewUserEmail(settings, user.ID, request.Email, true, created)

	account := &database.Account{
		ID:          database.CreateID(database.AccountKey),
		Type:        "internal",
		UserID:      user.ID,
		Email:       &request.Email,
		Name:        &username,
		Password:    &hashed,
		PasswordAlg: hasher.Algorithm(),
		CreatedAt:   created,
	}

	err = star.Database.CreateUserIdentity(ctx, user, email, account)
	if errors.Is(err, database.ErrDuplicate) {
		return fiber.NewError(400, "username or email already taken")
	} else if err != nil {
		return err
	}

	if !email.Verified {
		sendVerificationEmail(star, username, request.Email, email.Code)
	}

	audit.Log(ctx, audit.UserRegister, audit.By(user))

	return ctx.JSON(fiber.Map{
		"success":               true,
		"verification_required": !email.Verified,
	})
}

func createUser(ctx fiber.Ctx) error {
	var data types.CreateUserRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	switch data.Type {
	case database.UserTypeRegular:
		return createRegularUser(ctx)
	case database.UserTypeService:
		return createServiceUser(ctx)
	}

	return fiber.NewError(400, "Unsupported user type")
}

func createServiceUser(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	var data types.CreateServiceUserRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	name, err := username.ValidateUsername(data.Username, star.Settings.Load().GetUsernameSettings())
	if err != nil {
		return fiber.NewError(400, err.Error())
	}

	user := &database.User{
		ID:        database.CreateID(database.UserKey),
		Name:      name,
		Type:      database.UserTypeService,
		CreatedAt: time.Now(),
	}

	err = star.Database.CreateUser(ctx, user)
	if errors.Is(err, database.ErrDuplicate) {
		return fiber.NewError(400, "username already taken")
	} else if err != nil {
		return err
	}

	audit.Log(ctx, audit.UserCreate, audit.OnUser(user), audit.With("type", user.Type))

	return ctx.JSON(populateUser(ctx, user))
}

func createRegularUser(ctx fiber.Ctx) error {
	star := common.GetState(ctx)
	settings := star.Settings.Load()

	if !settings.AllowPasswords {
		return fiber.NewError(403, "Passwords are disabled on this server, invite the user instead")
	}

	requesterID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	var data types.CreateRegularUserRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	created := time.Now()
	user, email, err := newManagedUser(settings, &data.UserProfileRequest, created)
	if err != nil {
		return err
	}

	sanitized, err := password.ValidatePassword(data.Password, settings.GetPasswordSettings())
	if err != nil {
		return fiber.NewError(400, err.Error())
	}

	hasher := star.PasswordHasher()
	hashed, err := hasher.Hash(ctx, sanitized)

	if err != nil {
		return err
	}

	account := &database.Account{
		ID:                     database.CreateID(database.AccountKey),
		Type:                   "internal",
		UserID:                 user.ID,
		Email:                  &email.Email,
		Name:                   &user.Name,
		Password:               &hashed,
		PasswordAlg:            hasher.Algorithm(),
		PasswordChangeRequired: data.RequirePasswordChange,
		CreatedAt:              created,
	}

	err = star.Database.CreateUserIdentity(ctx, user, email, account)
	if errors.Is(err, database.ErrDuplicate) {
		return fiber.NewError(400, "username or email already taken")
	} else if err != nil {
		return err
	}

	slog.Info("user created", "user", user.ID, "by", requesterID, "password_change_required", data.RequirePasswordChange)
	audit.Log(
		ctx,
		audit.UserCreate,
		audit.OnUser(user),
		audit.With("type", user.Type),
		audit.With("password_change_required", data.RequirePasswordChange),
		audit.Private("email", email.Email),
	)

	return ctx.JSON(populateUser(ctx, user))
}

func changePassword(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	var data types.ChangePasswordRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	user, err := request.GetUser(ctx)
	if err != nil {
		return err
	}

	if !login.PasswordsAllowed(ctx, star, user.ID) {
		return login.ErrPasswordsDisabled
	}

	hasher := star.PasswordHasher()
	account := star.Database.GetInternalAccountByUserID(ctx, user.ID)

	if err := verifyCurrentPassword(ctx, star, account, data.OldPassword); err != nil {
		return err
	}

	sanitized, err := password.ValidatePassword(data.NewPassword, star.Settings.Load().GetPasswordSettings())
	if err != nil {
		return fiber.NewError(400, err.Error())
	}

	hashed, err := hasher.Hash(ctx, sanitized)
	if err != nil {
		return err
	}

	if account != nil {
		// Update if we have an internal account
		account.Password = &hashed
		account.PasswordAlg = hasher.Algorithm()
		account.PasswordChangeRequired = false

		if err := star.Database.UpdateAccount(ctx, account); err != nil {
			return err
		}
	} else {
		// Create if we have no internal account
		email := star.Database.GetPrimaryEmail(ctx, user.ID)
		if email == nil {
			return errors.New("no primary email found for user")
		}

		account = &database.Account{
			ID:          database.CreateID(database.AccountKey),
			Type:        "internal",
			UserID:      user.ID,
			Email:       &email.Email,
			Name:        &user.Name,
			Password:    &hashed,
			PasswordAlg: hasher.Algorithm(),
			CreatedAt:   time.Now(),
		}

		if err := star.Database.CreateAccount(ctx, account); err != nil {
			return err
		}
	}

	jwt, err := request.GetJWT(ctx)
	if err != nil {
		return err
	}

	if err := star.Database.RevokeOtherUserSessions(ctx, user.ID, jwt.SessionID); err != nil {
		return err
	}

	cache.UpdateRevocations(ctx, star)
	notifyPasswordChanged(ctx, star, user.ID, star.ClientIP(ctx))
	audit.Log(ctx, audit.PasswordChange)

	return ctx.JSON(fiber.Map{
		"success": true,
	})
}

func verifyCurrentPassword(ctx fiber.Ctx, star *state.StarServer, account *database.Account, current *string) error {
	if account == nil || account.Password == nil {
		return nil
	}

	if current == nil {
		return fiber.NewError(401, "Your current password is required")
	}

	success, err := star.PasswordHasher().Verify(ctx, *current, *account.Password)
	if err != nil {
		return err
	} else if !success {
		return fiber.NewError(401, "Your current password is incorrect")
	}

	return nil
}

func deletePassword(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	userID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	accounts := star.Database.GetAccountsByUserID(ctx, userID)
	var internalAccount *database.Account = nil
	for _, account := range accounts {
		if account.Type == "internal" {
			internalAccount = &account
			break
		}
	}

	if internalAccount == nil {
		return fiber.NewError(400, "You do not have a password set")
	}

	removable, err := star.Database.CanRemoveAccount(ctx, internalAccount, false)
	if err != nil {
		return err
	} else if !removable {
		return fiber.NewError(400, "You must add another form of authentication before deleting your password")
	}

	if err := star.Database.DeleteAccountByID(ctx, internalAccount.ID); err != nil {
		return err
	}

	audit.Log(ctx, audit.PasswordRemove)

	return ctx.JSON(fiber.Map{
		"success": true,
	})
}

func getUser(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	user, err := request.GetUser(ctx)
	if err != nil {
		return err
	}

	emails := star.Database.GetEmailsByUserID(ctx, user.ID)
	roles := []database.Role{}
	permissions := []database.Permission{}
	sessions := []database.Session{}
	accounts := []database.Account{}

	if request.HasScope(ctx, openid.ScopeUserRolesRead) {
		roles = star.Database.GetUserRoles(ctx, user.ID)
		permissions = star.Database.GetUserPermissions(ctx, user.ID)
	}

	if request.HasScope(ctx, openid.ScopeUserSessionsRead) {
		sessions = star.Database.GetUserSessions(ctx, user.ID)
	}

	if request.HasScope(ctx, openid.ScopeUserAccountRead) {
		accounts = star.Database.GetAccountsByUserID(ctx, user.ID)
	}

	response := transformer.TransformUser(
		user,
		emails,
		roles,
		permissions,
		sessions,
		accounts,
		request.HasScope(ctx, openid.ScopeUserEmailRead),
		star.Settings.Load().TrackBirthdays && request.HasScope(ctx, openid.ScopeUserBirthdayRead),
	)

	return ctx.JSON(response)
}

func patchUser(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	var data types.UpdateUserRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	user, err := request.GetUser(ctx)
	if err != nil {
		return err
	}

	before := *user

	if data.Username != nil && *data.Username != user.Name {
		sanitized, err := username.ValidateUsername(*data.Username, star.Settings.Load().GetUsernameSettings())
		if err != nil {
			return fiber.NewError(400, err.Error())
		}

		for _, existing := range star.Database.GetUsersByName(ctx, sanitized) {
			if existing.ID != user.ID {
				return fiber.NewError(400, "This username is already taken")
			}
		}

		user.Name = sanitized
	}

	if data.FirstName != nil {
		user.FirstName = data.FirstName
	}

	if data.LastName != nil {
		user.LastName = data.LastName
	}

	if data.Birthday != nil && star.Settings.Load().TrackBirthdays {
		user.Birthday, err = birthday.Parse(data.Birthday)
		if err != nil {
			return err
		}

		if err := star.Settings.Load().GetAgePolicy().Check(user.Birthday); err != nil {
			return err
		}
	}

	if err := star.Database.UpdateUser(ctx, user); err != nil {
		return err
	}

	audit.Log(ctx, audit.UserUpdate, audit.Changes(before, *user))

	return ctx.JSON(populateUser(ctx, user))
}

func getAllUsers(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	page, limit, err := request.GetPagination(ctx)
	if err != nil {
		return err
	}

	filter := database.UserFilter{
		Query:  ctx.Query("query"),
		Type:   database.UserType(ctx.Query("type")),
		Sort:   database.UserSort(ctx.Query("sort", string(database.UserSortRole))),
		SignIn: database.UserSignIn(ctx.Query("sign_in")),

		AllowPasswords:           star.Settings.Load().AllowPasswords,
		PasswordBypassPermission: permission.PermissionBypassNoPassword.Name,
	}

	if !filter.Sort.Valid() {
		return fiber.NewError(400, "sort must be one of role, newest, or oldest")
	} else if !filter.SignIn.Valid() {
		return fiber.NewError(400, "sign_in must be one of no_passkey, no_2fa, unavailable, or provider")
	}

	users := star.Database.GetUsers(ctx, filter, page, limit)

	transformed := make([]transformer.AdminUser, len(users))
	for idx := range users {
		transformed[idx] = populateUser(ctx, &users[idx])
	}

	return ctx.JSON(transformed)
}

func adminGetUser(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	return ctx.JSON(populateUser(ctx, user))
}

func adminGetSignInMethods(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	passkeys, err := star.Database.GetUserPasskeys(ctx, user.ID)
	if err != nil {
		return err
	}

	totp, err := star.Database.IsTotpEnabled(ctx, user.ID)
	if err != nil {
		return err
	}

	backupCodes, err := star.Database.CountBackupCodes(ctx, user.ID)
	if err != nil {
		return err
	}

	return ctx.JSON(transformer.SignInMethods{
		Passkeys:        transformer.TransformPasskeys(passkeys),
		Totp:            totp,
		BackupCodes:     backupCodes,
		PasswordAllowed: login.PasswordsAllowed(ctx, star, user.ID),
	})
}

func exportSelf(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	userID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	user := star.Database.GetUserByID(ctx, userID)
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	return sendExport(ctx, user)
}

func adminExportUser(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	return sendExport(ctx, user)
}

func sendExport(ctx fiber.Ctx, user *database.User) error {
	star := common.GetState(ctx)

	requesterID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	slog.Info("user data exported", "user", user.ID, "requester", requesterID)
	audit.Log(ctx, audit.UserExport, audit.OnUser(user))

	ctx.Set(fiber.HeaderCacheControl, "no-store")
	ctx.Attachment("star-export-" + user.Name + "-" + time.Now().UTC().Format(time.DateOnly) + ".json")

	exported, err := export.User(ctx, star.Database, user)
	if err != nil {
		return err
	}

	return ctx.JSON(exported)
}

func adminUpdateUser(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	var data types.AdminUpdateUserRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	if err := requireManagement(ctx, user); err != nil {
		return err
	}

	before := *user

	if data.Username != nil && *data.Username != user.Name {
		sanitized, err := username.ValidateUsername(*data.Username, star.Settings.Load().GetUsernameSettings())
		if err != nil {
			return fiber.NewError(400, err.Error())
		}

		for _, existing := range star.Database.GetUsersByName(ctx, sanitized) {
			if existing.ID != user.ID {
				return fiber.NewError(400, "This username is already taken")
			}
		}

		user.Name = sanitized
	}

	if data.FirstName != nil {
		user.FirstName = data.FirstName
	}

	if data.LastName != nil {
		user.LastName = data.LastName
	}

	if data.Birthday != nil && star.Settings.Load().TrackBirthdays {
		parsed, err := birthday.Parse(data.Birthday)
		if err != nil {
			return err
		}

		user.Birthday = parsed
	}

	if err := star.Database.UpdateUser(ctx, user); err != nil {
		return err
	}

	if data.Username != nil || data.FirstName != nil || data.LastName != nil || data.Birthday != nil {
		audit.Log(ctx, audit.UserUpdate, audit.OnUser(user), audit.Changes(before, *user))
	}

	if data.Roles != nil {
		if err := setUserRoles(ctx, user, *data.Roles); err != nil {
			return err
		}
	}

	if data.Type != nil {
		if err := setUserType(ctx, user, *data.Type); err != nil {
			return err
		}
	}

	return ctx.JSON(populateUser(ctx, user))
}

func setUserType(ctx fiber.Ctx, user *database.User, userType database.UserType) error {
	star := common.GetState(ctx)

	if user.Type == userType {
		return nil
	}

	requesterID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	if requesterID == user.ID {
		return fiber.NewError(403, "You are not permitted to change your own account type")
	}

	invite, err := star.Database.GetUserInvite(ctx, user.ID)
	if err != nil {
		return err
	} else if invite != nil {
		return fiber.NewError(400, "This user has a pending invite, their account type can not be changed")
	}

	if err := star.Database.SetUserType(ctx, user.ID, userType); err != nil {
		return err
	}

	cache.UpdateRevocations(ctx, star)
	audit.Log(ctx, audit.UserTypeChange, audit.OnUser(user), audit.With("from", user.Type), audit.With("to", userType))

	user.Type = userType

	return nil
}

func setUserRoles(ctx fiber.Ctx, user *database.User, roleIDs []string) error {
	star := common.GetState(ctx)

	requesterID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	reach, err := request.GetWeight(ctx)
	if err != nil {
		return err
	}

	requested := slices.Compact(slices.Sorted(slices.Values(roleIDs)))

	if requesterID == user.ID {
		current := star.Database.GetUserRoles(ctx, user.ID)
		if len(current) > 0 && !slices.Contains(requested, current[0].ID) {
			return fiber.NewError(403, "You are not permitted to remove your highest role")
		}
	}

	for _, roleID := range requested {
		role := star.Database.GetRoleByID(ctx, roleID)
		if role == nil {
			return fiber.NewError(400, "Unknown role: "+roleID)
		} else if role.IsDefault() {
			return fiber.NewError(400, "The default role is already applied to every user")
		} else if role.Weight > reach {
			return fiber.NewError(403, "You are not permitted to assign a role higher than your own")
		}
	}

	changed, err := star.Database.SetUserRoles(ctx, user.ID, requested)
	if err != nil || !changed {
		return err
	}

	cache.UpdateRevocations(ctx, star)
	audit.Log(ctx, audit.UserRolesUpdate, audit.OnUser(user), audit.With("roles", requested))

	return nil
}

func adminSetPassword(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	requesterID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	if requesterID == user.ID {
		return fiber.NewError(403, "Use the password change endpoint to update your own password")
	}

	if err := requireManagement(ctx, user); err != nil {
		return err
	}

	if user.Type == database.UserTypeService {
		return fiber.NewError(400, "Service accounts can not have a password")
	}

	if !login.PasswordsAllowed(ctx, star, user.ID) {
		return login.ErrPasswordsDisabled
	}

	invite, err := star.Database.GetUserInvite(ctx, user.ID)
	if err != nil {
		return err
	} else if invite != nil {
		return fiber.NewError(400, "This user has a pending invite and sets their own password when accepting it")
	}

	var data types.AdminSetPasswordRequest
	if err := ctx.Bind().Body(&data); err != nil {
		return err
	}

	sanitized, err := password.ValidatePassword(data.Password, star.Settings.Load().GetPasswordSettings())
	if err != nil {
		return fiber.NewError(400, err.Error())
	}

	hasher := star.PasswordHasher()
	hashed, err := hasher.Hash(ctx, sanitized)

	if err != nil {
		return err
	}

	account := star.Database.GetInternalAccountByUserID(ctx, user.ID)
	if account == nil {
		var address *string
		if email := star.Database.GetPrimaryEmail(ctx, user.ID); email != nil {
			address = &email.Email
		}

		account = &database.Account{
			ID:          database.CreateID(database.AccountKey),
			Type:        "internal",
			UserID:      user.ID,
			Email:       address,
			Name:        &user.Name,
			Password:    &hashed,
			PasswordAlg: hasher.Algorithm(),
			CreatedAt:   time.Now(),
		}

		if err := star.Database.CreateAccount(ctx, account); err != nil {
			return err
		}
	} else {
		account.Password = &hashed
		account.PasswordAlg = hasher.Algorithm()

		if err := star.Database.UpdateAccount(ctx, account); err != nil {
			return err
		}
	}

	if err := star.Database.RevokeUserSessions(ctx, user.ID, database.RevocationReasonPasswordReset); err != nil {
		return err
	}

	cache.UpdateRevocations(ctx, star)
	notifyPasswordChanged(ctx, star, user.ID, "")
	audit.Log(ctx, audit.PasswordSet, audit.OnUser(user))

	return ctx.JSON(fiber.Map{
		"success": true,
	})
}

func adminRequirePasswordChange(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	requesterID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	if requesterID == user.ID {
		return fiber.NewError(403, "Use the password change endpoint to update your own password")
	}

	if err := requireManagement(ctx, user); err != nil {
		return err
	}

	required, err := star.Database.RequirePasswordChange(ctx, user.ID)
	if err != nil {
		return err
	} else if !required {
		return fiber.NewError(400, "This user does not have a password to change")
	}

	cache.UpdateRevocations(ctx, star)
	slog.Info("password change required", "user", user.ID, "by", requesterID)
	audit.Log(ctx, audit.PasswordRequireChange, audit.OnUser(user))

	return ctx.JSON(populateUser(ctx, user))
}

func adminRequirePasswordChangeForAll(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	requesterID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	affected, err := star.Database.RequirePasswordChangeForAll(ctx)
	if err != nil {
		return err
	}

	cache.UpdateRevocations(ctx, star)
	slog.Warn("password change required for all users", "affected", affected, "by", requesterID)
	audit.Log(ctx, audit.PasswordRequireAll, audit.With("affected", affected))

	return ctx.JSON(fiber.Map{
		"affected": affected,
	})
}

func adminDeleteUser(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	requesterID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	if user.ID == requesterID {
		return fiber.NewError(403, "You are not permitted to delete your own user")
	}

	if err := requireManagement(ctx, user); err != nil {
		return err
	}

	if err := star.Database.DeleteUser(ctx, user.ID); err != nil {
		return err
	}

	cache.UpdateRevocations(ctx, star)
	audit.Log(ctx, audit.UserDelete, audit.OnUser(user))

	return ctx.JSON(fiber.Map{
		"success": true,
	})
}

func adminClearLockout(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	requesterID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	if err := requireManagement(ctx, user); err != nil {
		return err
	}

	attempts, err := star.Database.GetLoginAttempts(ctx, user.ID)
	if err != nil {
		return err
	} else if attempts == nil {
		return ctx.JSON(populateUser(ctx, user))
	}

	if err := star.Database.ClearLoginAttempts(ctx, user.ID); err != nil {
		return err
	}

	slog.Info("login attempts cleared", "user", user.ID, "by", requesterID, "attempts", attempts.Attempts, "locked", attempts.IsLocked())
	audit.Log(ctx, audit.UserLockoutClear, audit.OnUser(user), audit.With("attempts", attempts.Attempts), audit.With("locked", attempts.IsLocked()))

	return ctx.JSON(populateUser(ctx, user))
}

func adminGetUserSessions(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	_, limit, err := request.GetPagination(ctx)
	if err != nil {
		return err
	}

	before, err := request.GetCursor(ctx)
	if err != nil {
		return err
	}

	sessions, err := star.Database.GetActiveUserSessions(ctx, user.ID, before, limit+1)
	if err != nil {
		return err
	}

	page := types.NewPage(sessions, limit, func(last database.Session) database.Cursor {
		return database.Cursor{CreatedAt: last.CreatedAt, ID: last.ID}
	})

	return ctx.JSON(types.Page[transformer.UserSession]{
		Items: transformer.TransformSessions(page.Items),
		Next:  page.Next,
	})
}

func adminInvalidateUserSessions(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	if err := requireManagement(ctx, user); err != nil {
		return err
	}

	if err := star.Database.RevokeUserSessions(ctx, user.ID, database.RevocationReasonSessionsCleared); err != nil {
		return err
	}

	cache.UpdateRevocations(ctx, star)
	audit.Log(ctx, audit.SessionRevokeAll, audit.OnUser(user))

	return ctx.JSON(fiber.Map{
		"success": true,
	})
}

func adminInvalidateUserSession(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	user := star.Database.GetUserByID(ctx, ctx.Params("user"))
	if user == nil {
		return fiber.NewError(404, "User not found")
	}

	if err := requireManagement(ctx, user); err != nil {
		return err
	}

	session := star.Database.GetSessionByFamily(ctx, ctx.Params("session"))
	if session == nil || session.UserID != user.ID {
		return fiber.NewError(404, "Session not found")
	}

	if err := star.Database.RevokeSessionFamily(ctx, user.ID, session.FamilyID, database.RevocationReasonSignedOut); err != nil {
		return err
	}

	cache.UpdateRevocations(ctx, star)
	audit.Log(ctx, audit.SessionRevoke, audit.OnUser(user), audit.With("session", session.FamilyID))

	return ctx.JSON(fiber.Map{
		"success": true,
	})
}
