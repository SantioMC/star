import { browser } from "$app/environment";
import { derived, type Writable } from "svelte/store";
import { persistentStore } from "./store";

export type Theme = "system" | "light" | "dark";

const storageKey = "star_theme";
const stored = persistentStore(storageKey);

const parse = (value: string | null): Theme =>
  value === "light" || value === "dark" ? value : "system";

const serialize = (value: Theme): string | null =>
  value === "system" ? null : value;

export const theme: Writable<Theme> = {
  subscribe: derived(stored, parse).subscribe,
  set: (value) => stored.set(serialize(value)),
  update: (updater) =>
    stored.update((value) => serialize(updater(parse(value)))),
};

if (browser) {
  theme.subscribe((value) => {
    const root = document.documentElement;

    if (value === "system") delete root.dataset.theme;
    else root.dataset.theme = value;
  });

  window.addEventListener("storage", (event) => {
    if (event.key === storageKey) stored.set(event.newValue);
  });
}
