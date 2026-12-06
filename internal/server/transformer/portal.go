package transformer

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/tubblelive/star/internal/database"
)

type PortalIcon struct {
	IconURL    *string                    `json:"icon_url"`
	IconSource *database.PortalIconSource `json:"icon_source"`
}

type PortalEntry struct {
	Kind        string          `json:"kind"`
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	URL         string          `json:"url"`
	Description string          `json:"description"`
	OpenIn      database.OpenIn `json:"open_in"`
	Folder      string          `json:"folder"`
	IconURL     *string         `json:"icon_url"`
}

type AdminShortcut struct {
	database.Shortcut
	PortalIcon
	Roles []string `json:"roles"`
}

func TransformPortalIcon(entryID string, icons map[string]database.PortalIcon) PortalIcon {
	icon, ok := icons[entryID]
	if !ok {
		return PortalIcon{}
	}

	url := "api/portal/icon/" + entryID + "?v=" + strconv.FormatInt(icon.UpdatedAt.UnixMilli(), 36)
	return PortalIcon{IconURL: &url, IconSource: &icon.Source}
}

func TransformShortcut(shortcut database.Shortcut, roles []string, icons map[string]database.PortalIcon) AdminShortcut {
	if roles == nil {
		roles = []string{}
	}

	return AdminShortcut{
		Shortcut:   shortcut,
		PortalIcon: TransformPortalIcon(shortcut.ID, icons),
		Roles:      roles,
	}
}

func TransformShortcuts(
	shortcuts []database.Shortcut,
	bindings []database.ShortcutRoleBinding,
	icons map[string]database.PortalIcon,
) []AdminShortcut {
	roles := make(map[string][]string, len(shortcuts))
	for _, binding := range bindings {
		roles[binding.ShortcutID] = append(roles[binding.ShortcutID], binding.RoleID)
	}

	transformed := make([]AdminShortcut, len(shortcuts))
	for idx, shortcut := range shortcuts {
		transformed[idx] = TransformShortcut(shortcut, roles[shortcut.ID], icons)
	}

	return transformed
}

func SortPortalEntries(entries []PortalEntry) {
	slices.SortStableFunc(entries, func(a, b PortalEntry) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
}
