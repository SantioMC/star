package server

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/audit"
	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/favicon"
	"github.com/tubblelive/star/internal/openid"
	"github.com/tubblelive/star/internal/outbound"
	"github.com/tubblelive/star/internal/permission"
	"github.com/tubblelive/star/internal/server/common"
	"github.com/tubblelive/star/internal/server/middleware"
	"github.com/tubblelive/star/internal/server/request"
	"github.com/tubblelive/star/internal/server/transformer"
	"github.com/tubblelive/star/internal/state"
)

func portalRouter(router fiber.Router) {
	router.Get("/", middleware.RequireAuth, middleware.RequireScope(openid.ScopeUserAppsRead), middleware.RequirePermission(permission.PermissionViewPortal), getPortal)

	// ponytail: public like the branding logo, so <img> works without a bearer token; ids are random and icons are cosmetic
	router.Get("/icon/:entry", getPortalIcon)
}

func getPortal(ctx fiber.Ctx) error {
	star := common.GetState(ctx)
	userID, err := request.GetUserID(ctx)
	if err != nil {
		return err
	}

	userRoleIDs, err := star.Database.GetUserRoleIDs(ctx, userID)
	if err != nil {
		return err
	}

	icons := star.Database.GetPortalIconSummaries(ctx)
	entries := []transformer.PortalEntry{}

	applicationRoles := map[string][]string{}
	for _, binding := range star.Database.GetAllApplicationRoleBindings(ctx) {
		applicationRoles[binding.ApplicationID] = append(applicationRoles[binding.ApplicationID], binding.RoleID)
	}

	for _, application := range star.Database.GetApplications(ctx) {
		if application.Internal || application.PortalHidden || !visibleTo(application.RoleRestricted, applicationRoles[application.ID], userRoleIDs) {
			continue
		}

		entries = append(entries, transformer.PortalEntry{
			Kind:        "application",
			ID:          application.ID,
			Name:        application.Name,
			URL:         application.ApplicationURL,
			Description: application.Description,
			OpenIn:      application.OpenIn,
			Folder:      application.Folder,
			IconURL:     transformer.TransformPortalIcon(application.ID, icons).IconURL,
		})
	}

	shortcutRoles := map[string][]string{}
	for _, binding := range star.Database.GetAllShortcutRoleBindings(ctx) {
		shortcutRoles[binding.ShortcutID] = append(shortcutRoles[binding.ShortcutID], binding.RoleID)
	}

	for _, shortcut := range star.Database.GetShortcuts(ctx) {
		if !visibleTo(shortcut.RoleRestricted, shortcutRoles[shortcut.ID], userRoleIDs) {
			continue
		}

		entries = append(entries, transformer.PortalEntry{
			Kind:        "shortcut",
			ID:          shortcut.ID,
			Name:        shortcut.Name,
			URL:         shortcut.URL,
			Description: shortcut.Description,
			OpenIn:      shortcut.OpenIn,
			Folder:      shortcut.Folder,
			IconURL:     transformer.TransformPortalIcon(shortcut.ID, icons).IconURL,
		})
	}

	transformer.SortPortalEntries(entries)

	return ctx.JSON(entries)
}

func visibleTo(restricted bool, allowed []string, held []string) bool {
	if !restricted {
		return true
	}

	return slices.ContainsFunc(held, func(role string) bool {
		return slices.Contains(allowed, role)
	})
}

func getPortalIcon(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	icon := star.Database.GetPortalIcon(ctx, ctx.Params("entry"))
	if icon == nil {
		return fiber.ErrNotFound
	}

	etag := `"` + strconv.FormatInt(icon.UpdatedAt.UnixNano(), 36) + `"`
	ctx.Set(fiber.HeaderETag, etag)
	ctx.Set(fiber.HeaderCacheControl, "public, max-age=86400")
	ctx.Set(fiber.HeaderXContentTypeOptions, "nosniff")
	ctx.Set(fiber.HeaderContentSecurityPolicy, "default-src 'none'")

	if ctx.Get(fiber.HeaderIfNoneMatch) == etag {
		return ctx.SendStatus(fiber.StatusNotModified)
	}

	ctx.Set(fiber.HeaderContentType, icon.Type)
	return ctx.Send(icon.Data)
}

func requireName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", fiber.NewError(400, "A name is required")
	}

	return trimmed, nil
}

func resolveFolder(ctx fiber.Ctx, star *state.StarServer, name string, entryID string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}

	return star.Database.FindFolderSpelling(ctx, trimmed, entryID)
}

func parseOpenIn(value string) (database.OpenIn, error) {
	openIn := database.OpenIn(value)
	if !slices.Contains(database.OpenInValues, openIn) {
		return "", fiber.NewError(400, "Open in must be new_tab or same_tab")
	}

	return openIn, nil
}

func refreshFavicon(ctx fiber.Ctx, star *state.StarServer, entryID string, url string, urlChanged bool) {
	if urlChanged {
		storeFavicon(ctx, star, entryID, url)
		return
	}

	if star.Database.HasPortalIcon(ctx, entryID, database.PortalIconFavicon) {
		return
	}

	// ponytail: backfills entries saved before they had a favicon without holding up the save; retried on each save while the site has none
	entryID, url = strings.Clone(entryID), strings.Clone(url)

	go func() {
		background, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		storeFavicon(background, star, entryID, url)
	}()
}

func storeFavicon(ctx context.Context, star *state.StarServer, entryID string, url string) {
	var err error

	if data, contentType, ok := favicon.Fetch(ctx, outbound.Public, url); ok {
		err = star.Database.SavePortalIcon(ctx, entryID, database.PortalIconFavicon, data, contentType)
	} else {
		err = star.Database.DeletePortalIcon(ctx, entryID, database.PortalIconFavicon)
	}

	if err != nil {
		slog.Warn("failed to store a favicon", "entry", entryID, "err", err)
	}
}

func savePortalIconUpload(ctx fiber.Ctx, star *state.StarServer, entryID string) error {
	data := ctx.Body()

	if len(data) == 0 {
		return fiber.NewError(400, "No icon was provided")
	}

	if len(data) > favicon.MaxSize {
		return fiber.NewError(413, "Icons may not be larger than 512 KB")
	}

	contentType, allowed := favicon.DetectType(data)
	if !allowed {
		return fiber.NewError(415, "Icons must be an ICO, PNG, JPEG or WebP image")
	}

	return star.Database.SavePortalIcon(ctx, entryID, database.PortalIconUpload, data, contentType)
}

func changePortalIcon(ctx fiber.Ctx, entryID string, remove bool, logChange func()) error {
	star := common.GetState(ctx)

	var err error
	if remove {
		err = star.Database.DeletePortalIcon(ctx, entryID, database.PortalIconUpload)
	} else {
		err = savePortalIconUpload(ctx, star, entryID)
	}

	if err != nil {
		return err
	}

	logChange()
	return ctx.JSON(fiber.Map{"success": true})
}

func uploadApplicationIcon(ctx fiber.Ctx) error {
	return changeApplicationIcon(ctx, false)
}

func deleteApplicationIcon(ctx fiber.Ctx) error {
	return changeApplicationIcon(ctx, true)
}

func changeApplicationIcon(ctx fiber.Ctx, remove bool) error {
	application, err := modifiableApplication(ctx)
	if err != nil {
		return err
	}

	return changePortalIcon(ctx, application.ID, remove, func() {
		audit.Log(ctx, audit.ApplicationUpdate, onApplication(application), audit.With("fields", []string{"icon"}))
	})
}
