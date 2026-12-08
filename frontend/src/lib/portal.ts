import { writable } from "svelte/store";
import { hasPermission } from "@/index";
import {
  getAllApps,
  getPortal,
  getShortcuts,
  type AdminShortcut,
  type PortalEntry,
} from "@/star";

export const UNGROUPED_FOLDER = "Other";

export interface FolderGroup {
  folder: string | null;
  entries: PortalEntry[];
}

export const portalEntries = writable<PortalEntry[] | null>(null);

// Resolves to null when the portal couldn't be loaded, leaving the last known entries in place
export const loadPortal = async () => {
  const entries = hasPermission("portal:view") ? await getPortal() : [];
  if (entries) portalEntries.set(entries);
  return entries;
};

const byName = (a: string, b: string) =>
  a.localeCompare(b, undefined, { sensitivity: "base" });

// Entries arrive sorted by name, so each group keeps that order.
export const groupPortal = (entries: PortalEntry[]): FolderGroup[] => {
  const ungrouped = UNGROUPED_FOLDER.toLowerCase();
  const folders = new Map<string, FolderGroup>();
  const loose: PortalEntry[] = [];

  for (const entry of entries) {
    const key = entry.folder.toLowerCase();
    if (!key || key === ungrouped) {
      loose.push(entry);
      continue;
    }

    const group = folders.get(key) ?? { folder: entry.folder, entries: [] };
    group.entries.push(entry);
    folders.set(key, group);
  }

  const groups = [...folders.values()].sort((a, b) =>
    byName(a.folder!, b.folder!),
  );

  if (loose.length === 0) return groups;
  if (groups.length === 0) return [{ folder: null, entries: loose }];

  return [...groups, { folder: UNGROUPED_FOLDER, entries: loose }];
};

export const loadFolderNames = async (knownShortcuts?: AdminShortcut[]) => {
  const [apps, shortcuts] = await Promise.all([
    getAllApps(),
    knownShortcuts ?? getShortcuts(),
  ]);
  const names = new Map<string, string>();

  for (const { folder } of [...apps, ...shortcuts]) {
    if (folder) names.set(folder.toLowerCase(), folder);
  }

  return [...names.values()].sort(byName);
};
