package server

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/audit"
	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/openid"
	"github.com/tubblelive/star/internal/permission"
	"github.com/tubblelive/star/internal/server/common"
	"github.com/tubblelive/star/internal/server/middleware"
	"github.com/tubblelive/star/internal/server/oauth"
	"github.com/tubblelive/star/internal/server/transformer"
	"github.com/tubblelive/star/internal/server/types"
)

func shortcutRouter(router fiber.Router) {
	readApplications := middleware.RequireScope(openid.ScopeApplicationsRead)
	writeApplications := middleware.RequireScope(openid.ScopeApplicationsWrite)
	deleteApplications := middleware.RequireScope(openid.ScopeApplicationsDelete)

	router.Get("/", middleware.RequireAuth, readApplications, middleware.RequirePermission(permission.PermissionReadApplications), getShortcuts)
	router.Post("/", middleware.RequireAuth, writeApplications, middleware.RequirePermission(permission.PermissionCreateApplications), createShortcut)

	router.Get("/:shortcut", middleware.RequireAuth, readApplications, middleware.RequirePermission(permission.PermissionReadApplications), getShortcut)
	router.Patch("/:shortcut", middleware.RequireAuth, writeApplications, middleware.RequirePermission(permission.PermissionWriteApplications), updateShortcut)
	router.Delete("/:shortcut", middleware.RequireAuth, deleteApplications, middleware.RequirePermission(permission.PermissionDeleteApplications), deleteShortcut)

	router.Put("/:shortcut/icon", middleware.RequireAuth, writeApplications, middleware.RequirePermission(permission.PermissionWriteApplications), uploadShortcutIcon)
	router.Delete("/:shortcut/icon", middleware.RequireAuth, writeApplications, middleware.RequirePermission(permission.PermissionWriteApplications), deleteShortcutIcon)
}

func onShortcut(shortcut *database.Shortcut) audit.Option {
	return audit.On(audit.TargetShortcut, shortcut.ID, shortcut.Name)
}

func findShortcut(ctx fiber.Ctx) (*database.Shortcut, error) {
	star := common.GetState(ctx)

	shortcut := star.Database.GetShortcutByID(ctx, ctx.Params("shortcut"))
	if shortcut == nil {
		return nil, fiber.NewError(404, "Shortcut not found")
	}

	return shortcut, nil
}

func getShortcuts(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	shortcuts := star.Database.GetShortcuts(ctx)
	bindings := star.Database.GetAllShortcutRoleBindings(ctx)
	icons := star.Database.GetPortalIconSummaries(ctx)

	return ctx.JSON(transformer.TransformShortcuts(shortcuts, bindings, icons))
}

func getShortcut(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	shortcut, err := findShortcut(ctx)
	if err != nil {
		return err
	}

	roles := star.Database.GetShortcutRoleIDs(ctx, shortcut.ID)
	icons := star.Database.GetPortalIconSummaries(ctx, shortcut.ID)

	return ctx.JSON(transformer.TransformShortcut(*shortcut, roles, icons))
}

func createShortcut(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	var request types.CreateShortcutRequest
	if err := ctx.Bind().Body(&request); err != nil {
		return err
	}

	name, err := requireName(request.Name)
	if err != nil {
		return err
	}

	url := strings.TrimSpace(request.URL)
	if err := oauth.ValidateShortcutURL(url); err != nil {
		return fiber.NewError(400, err.Error())
	}

	openIn := database.OpenInNewTab
	if request.OpenIn != nil {
		parsed, err := parseOpenIn(*request.OpenIn)
		if err != nil {
			return err
		}

		openIn = parsed
	}

	roles, err := validateRestrictionRoles(ctx, star, request.Roles, request.RoleRestricted, "a shortcut")
	if err != nil {
		return err
	}

	shortcut := &database.Shortcut{
		ID:             database.CreateID(database.ShortcutKey),
		Name:           name,
		URL:            url,
		Description:    strings.TrimSpace(request.Description),
		OpenIn:         openIn,
		RoleRestricted: request.RoleRestricted,
		CreatedAt:      time.Now(),
	}

	shortcut.Folder = resolveFolder(ctx, star, request.Folder, shortcut.ID)

	if err := star.Database.SaveShortcut(ctx, shortcut, roles, true); err != nil {
		return err
	}

	refreshFavicon(ctx, star, shortcut.ID, shortcut.URL, true)
	audit.Log(ctx, audit.ShortcutCreate, onShortcut(shortcut), audit.With("roles", roles))

	icons := star.Database.GetPortalIconSummaries(ctx, shortcut.ID)
	return ctx.JSON(transformer.TransformShortcut(*shortcut, roles, icons))
}

func updateShortcut(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	shortcut, err := findShortcut(ctx)
	if err != nil {
		return err
	}

	var request types.UpdateShortcutRequest
	if err := ctx.Bind().Body(&request); err != nil {
		return err
	}

	before := *shortcut

	if request.Name != nil {
		name, err := requireName(*request.Name)
		if err != nil {
			return err
		}

		shortcut.Name = name
	}

	if request.URL != nil {
		url := strings.TrimSpace(*request.URL)
		if err := oauth.ValidateShortcutURL(url); err != nil {
			return fiber.NewError(400, err.Error())
		}

		shortcut.URL = url
	}

	if request.Description != nil {
		shortcut.Description = strings.TrimSpace(*request.Description)
	}

	if request.OpenIn != nil {
		openIn, err := parseOpenIn(*request.OpenIn)
		if err != nil {
			return err
		}

		shortcut.OpenIn = openIn
	}

	if request.Folder != nil {
		shortcut.Folder = resolveFolder(ctx, star, *request.Folder, shortcut.ID)
	}

	if request.RoleRestricted != nil {
		shortcut.RoleRestricted = *request.RoleRestricted
	}

	requested := request.Roles
	if requested == nil {
		requested = star.Database.GetShortcutRoleIDs(ctx, shortcut.ID)
	}

	roles, err := validateRestrictionRoles(ctx, star, requested, shortcut.RoleRestricted, "a shortcut")
	if err != nil {
		return err
	}

	if err := star.Database.SaveShortcut(ctx, shortcut, roles, false); err != nil {
		return err
	}

	refreshFavicon(ctx, star, shortcut.ID, shortcut.URL, before.URL != shortcut.URL)
	audit.Log(ctx, audit.ShortcutUpdate, onShortcut(shortcut), audit.Changes(before, *shortcut), audit.With("roles", roles))

	icons := star.Database.GetPortalIconSummaries(ctx, shortcut.ID)
	return ctx.JSON(transformer.TransformShortcut(*shortcut, roles, icons))
}

func deleteShortcut(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	shortcut, err := findShortcut(ctx)
	if err != nil {
		return err
	}

	if err := star.Database.DeleteShortcutByID(ctx, shortcut.ID); err != nil {
		return err
	}

	audit.Log(ctx, audit.ShortcutDelete, onShortcut(shortcut))

	return ctx.JSON(fiber.Map{"success": true})
}

func uploadShortcutIcon(ctx fiber.Ctx) error {
	return changeShortcutIcon(ctx, false)
}

func deleteShortcutIcon(ctx fiber.Ctx) error {
	return changeShortcutIcon(ctx, true)
}

func changeShortcutIcon(ctx fiber.Ctx, remove bool) error {
	shortcut, err := findShortcut(ctx)
	if err != nil {
		return err
	}

	return changePortalIcon(ctx, shortcut.ID, remove, func() {
		audit.Log(ctx, audit.ShortcutUpdate, onShortcut(shortcut), audit.With("fields", []string{"icon"}))
	})
}
