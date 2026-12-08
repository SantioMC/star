<script lang="ts">
    import { goto } from "$app/navigation";
    import { resolve } from "$app/paths";
    import { PORTAL_ADMIN_TABS } from "@/applications";
    import { branding } from "@/branding";
    import Badge from "@/components/badge.svelte";
    import Button from "@/components/button.svelte";
    import Card from "@/components/card.svelte";
    import Icon from "@/components/icon.svelte";
    import Input from "@/components/input.svelte";
    import Modal from "@/components/modal.svelte";
    import PageHeader from "@/components/page-header.svelte";
    import PortalFields from "@/components/portal-fields.svelte";
    import PortalIcon from "@/components/portal-icon.svelte";
    import SearchInput from "@/components/search-input.svelte";
    import Tabs from "@/components/tabs.svelte";
    import { Label } from "@/components/ui/label";
    import { hasPermission } from "@/index";
    import { loadFolderNames, loadPortal } from "@/portal";
    import * as star from "@/star";
    import { onMount } from "svelte";
    import { toast } from "svelte-sonner";

    const canCreate = hasPermission("application:create");

    let shortcuts = $state<star.AdminShortcut[]>([]);
    let loaded = $state(false);
    let query = $state("");

    let createModal = $state<Modal>();
    let creating = $state(false);
    let name = $state("");
    let url = $state("");
    let description = $state("");
    let openIn = $state<star.OpenIn>("new_tab");
    let folder = $state("");
    let folders = $state<string[]>([]);

    const filtered = $derived.by(() => {
        const needle = query.trim().toLowerCase();
        if (!needle) return shortcuts;

        return shortcuts.filter((shortcut) =>
            [shortcut.name, shortcut.url, shortcut.description].some((value) =>
                value.toLowerCase().includes(needle),
            ),
        );
    });

    onMount(async () => {
        if (!hasPermission("application:read")) return goto("/");

        shortcuts = await star.getShortcuts();
        loaded = true;
        folders = await loadFolderNames(shortcuts);
    });

    const openCreate = () => {
        name = "";
        url = "";
        description = "";
        openIn = "new_tab";
        folder = "";
        createModal?.open();
    };

    const shortcutHref = (id: string) =>
        resolve("/admin/apps/shortcuts/[shortcut]", { shortcut: id });

    const create = async (event: Event) => {
        event.preventDefault();
        if (creating) return;

        creating = true;
        const result = await star.createShortcut({
            name: name.trim(),
            url: url.trim(),
            description: description.trim(),
            open_in: openIn,
            folder: folder.trim(),
        });
        creating = false;

        if ("error" in result) {
            return toast.error(result.message);
        }

        createModal?.close();
        loadPortal();
        toast.success(`Created ${result.name}`);
        goto(shortcutHref(result.id));
    };
</script>

<PageHeader
    title="Applications"
    description="Applications and shortcuts shown on the {$branding.name} portal"
>
    {#snippet actions()}
        {#if canCreate}
            <Button onclick={openCreate}>
                <Icon icon="plus" />
                New shortcut
            </Button>
        {/if}
    {/snippet}
</PageHeader>

<Tabs items={PORTAL_ADMIN_TABS} label="Applications and shortcuts" />

<SearchInput bind:value={query} placeholder="Search by name, URL or description" />

<Card class="p-2 sm:p-3">
    <table class="w-full text-sm">
        <thead>
            <tr class="hover:bg-transparent">
                <th class="px-3 text-xs font-medium text-muted select-none">Shortcut</th>
                <th class="px-3 text-xs font-medium text-muted select-none text-right max-sm:hidden">
                    Visible to
                </th>
            </tr>
        </thead>
        <tbody>
            {#each filtered as shortcut (shortcut.id)}
                <tr class="cursor-pointer hover:bg-hover" onclick={() => goto(shortcutHref(shortcut.id))}>
                    <td class="px-3 py-2.5">
                        <div class="flex items-center gap-3">
                            <PortalIcon name={shortcut.name} src={shortcut.icon_url} class="size-8 text-sm" />
                            <div class="min-w-0">
                                <a
                                    href={shortcutHref(shortcut.id)}
                                    class="truncate font-medium"
                                    onclick={(event) => event.stopPropagation()}
                                >
                                    {shortcut.name}
                                </a>
                                <p class="truncate font-mono text-xs text-muted">{shortcut.url}</p>
                            </div>
                        </div>
                    </td>
                    <td class="px-3 text-right max-sm:hidden">
                        {#if shortcut.role_restricted}
                            <Badge tone="info">{shortcut.roles.length} role(s)</Badge>
                        {:else}
                            <Badge>everyone</Badge>
                        {/if}
                    </td>
                </tr>
            {:else}
                <tr class="hover:bg-transparent">
                    <td colspan="2" class="py-10 text-center text-muted">
                        {#if !loaded}
                            Loading shortcuts...
                        {:else if query}
                            No shortcuts match "{query}".
                        {:else}
                            No shortcuts yet. Add one to link a tool that isn't an application.
                        {/if}
                    </td>
                </tr>
            {/each}
        </tbody>
    </table>
</Card>

{#if canCreate}
    <Modal bind:this={createModal} button>
        <form class="flex flex-col gap-6" onsubmit={create}>
            <div class="flex flex-col gap-1 pr-8">
                <h1 class="text-xl font-semibold">Create shortcut</h1>
                <h2 class="text-sm text-muted">
                    Link a tool that isn't an application, such as one behind a
                    proxy that signs users in with {$branding.name}.
                </h2>
            </div>

            <div class="flex flex-col gap-5">
                <div class="grid gap-2">
                    <Label for="name">Name</Label>
                    <Input bind:value={name} id="name" type="text" maxlength={64} placeholder="Grafana" required />
                </div>

                <div class="grid gap-2">
                    <Label for="url">URL</Label>
                    <Input
                        bind:value={url}
                        id="url"
                        type="url"
                        class="font-mono"
                        placeholder="https://grafana.example.com"
                        required
                    />
                </div>

                <PortalFields id="create" bind:description bind:openIn bind:folder {folders} />
            </div>

            <div class="flex items-center gap-2 justify-end">
                <Button type="button" variant="secondary" onclick={() => createModal?.close()}>
                    Cancel
                </Button>
                <Button type="submit" loading={creating}>Create shortcut</Button>
            </div>
        </form>
    </Modal>
{/if}
