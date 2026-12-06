<script lang="ts">
    import { goto } from "$app/navigation";
    import { page } from "$app/state";
    import Button from "@/components/button.svelte";
    import Card from "@/components/card.svelte";
    import Checkbox from "@/components/checkbox.svelte";
    import ConfirmModal from "@/components/confirm-modal.svelte";
    import Input from "@/components/input.svelte";
    import Menu, { type MenuItem } from "@/components/menu.svelte";
    import Notice from "@/components/notice.svelte";
    import PortalFields from "@/components/portal-fields.svelte";
    import PortalIcon from "@/components/portal-icon.svelte";
    import PortalIconField from "@/components/portal-icon-field.svelte";
    import RoleSelector from "@/components/role-selector.svelte";
    import { Label } from "@/components/ui/label";
    import { hasPermission } from "@/index";
    import { loadFolderNames, loadPortal } from "@/portal";
    import * as star from "@/star";
    import { formatTime } from "@/utils";
    import { onMount } from "svelte";
    import { toast } from "svelte-sonner";

    const canModify = hasPermission("application:write");
    const canReadRoles = hasPermission("admin:role:read");
    const canManageAccess = canModify && canReadRoles;

    let shortcut = $state<star.AdminShortcut | null>(null);

    let name = $state("");
    let url = $state("");
    let description = $state("");
    let openIn = $state<star.OpenIn>("new_tab");
    let folder = $state("");
    let folders = $state<string[]>([]);
    let saving = $state(false);

    let roleRestricted = $state(false);
    let accessRoles = $state<star.Role[]>([]);
    let savingAccess = $state(false);

    let deleteModal = $state<ConfirmModal>();

    const menuItems = $derived<MenuItem[]>(
        hasPermission("application:delete")
            ? [
                  {
                      label: "Delete shortcut",
                      icon: "trash",
                      danger: true,
                      onclick: () => deleteModal?.open(),
                  },
              ]
            : [],
    );

    const resetSettings = (data: star.AdminShortcut) => {
        name = data.name;
        url = data.url;
        description = data.description;
        openIn = data.open_in;
        folder = data.folder;
    };

    const refresh = async () => {
        const data = await star.getShortcut(page.params.shortcut!);
        if (!data) return goto("/admin/apps/shortcuts");

        shortcut = data;
        return data;
    };

    onMount(async () => {
        if (!hasPermission("application:read")) return goto("/");

        const data = await refresh();
        if (!data) return;

        resetSettings(data);
        roleRestricted = data.role_restricted;
        folders = await loadFolderNames();

        if (canReadRoles) {
            const roles = await star.getAllRoles();
            accessRoles = roles.filter((role) => data.roles.includes(role.id));
        }
    });

    const save = async (event: Event) => {
        event.preventDefault();
        if (!shortcut || saving) return;

        saving = true;
        const result = await star.updateShortcut(shortcut.id, {
            name: name.trim(),
            url: url.trim(),
            description: description.trim(),
            open_in: openIn,
            folder: folder.trim(),
        });
        saving = false;

        if ("error" in result) {
            return toast.error(result.message);
        }

        shortcut = result;
        resetSettings(result);
        loadPortal();
        toast.success("Successfully updated shortcut");
    };

    const saveAccess = async () => {
        if (!shortcut || savingAccess) return;

        savingAccess = true;
        const result = await star.updateShortcut(shortcut.id, {
            role_restricted: roleRestricted,
            roles: accessRoles.map((role) => role.id),
        });
        savingAccess = false;

        if ("error" in result) {
            return toast.error(result.message);
        }

        shortcut = result;
        loadPortal();
        toast.success("Successfully updated access");
    };

    const remove = async () => {
        if (!shortcut) return;

        const result = await star.deleteShortcut(shortcut.id);
        if ("error" in result) {
            toast.error(result.message);
            return false;
        }

        loadPortal();
        toast.success(`Deleted ${shortcut.name}`);
        goto("/admin/apps/shortcuts");
    };
</script>

{#if shortcut}
    <div class="flex flex-row items-center gap-4">
        <PortalIcon name={shortcut.name} src={shortcut.icon_url} class="size-14 text-2xl" />

        <div class="min-w-0 flex-1">
            <h1 class="leading-8 text-2xl font-semibold truncate">{shortcut.name}</h1>
            <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted mt-0.5">
                <span class="font-mono text-xs">{shortcut.id}</span>
                <span>Created {formatTime(new Date(shortcut.created_at))}</span>
            </div>
        </div>

        <Menu items={menuItems} label="Shortcut actions" />
    </div>

    <Card title="Icon" icon="photo" description="Shown on the portal. Without an upload, the site's favicon is used when it can be fetched.">
        <div class="mt-6">
            <PortalIconField
                name={shortcut.name}
                icon={shortcut}
                disabled={!canModify}
                upload={(file) => star.uploadShortcutIcon(shortcut!.id, file)}
                remove={() => star.deleteShortcutIcon(shortcut!.id)}
                onchange={refresh}
            />
        </div>
    </Card>

    <Card title="Access" icon="lock" description="Control which users see this shortcut on the portal." class="flex flex-col gap-4">
        <Notice icon="info-circle" title="Visibility only.">
            Protect the tool itself, for example behind an access proxy that
            signs users in.
        </Notice>

        {#if shortcut.role_restricted && shortcut.roles.length === 0}
            <Notice icon="alert-triangle" title="No roles assigned.">
                Every role allowed to see this shortcut was deleted, nobody sees
                it until a new one is selected.
            </Notice>
        {/if}

        <fieldset disabled={!canManageAccess} class="flex flex-col gap-4">
            <label
                class="flex items-start gap-3 rounded-lg border border-background-200 p-3 transition-colors has-checked:border-primary/40 has-checked:bg-hover has-enabled:cursor-pointer has-enabled:hover:bg-hover"
            >
                <Checkbox class="mt-0.5" bind:checked={roleRestricted} />
                <div class="flex flex-col gap-0.5">
                    <span class="text-sm select-none">Restrict to specific roles</span>
                    <span class="text-sm text-muted select-none">
                        Only users with at least one of the selected roles see
                        this shortcut.
                    </span>
                </div>
            </label>

            {#if roleRestricted}
                {#if canReadRoles}
                    <RoleSelector bind:roles={accessRoles} />
                {:else}
                    <p class="text-sm text-muted">
                        {shortcut.roles.length} role(s) selected, viewing them requires
                        permission to read roles.
                    </p>
                {/if}
            {/if}
        </fieldset>

        {#if canManageAccess}
            <div class="flex items-center gap-2 justify-end">
                <Button
                    loading={savingAccess}
                    disabled={roleRestricted && accessRoles.length === 0}
                    onclick={saveAccess}
                >
                    Save access
                </Button>
            </div>
        {/if}
    </Card>

    <Card title="Shortcut Settings" icon="settings">
        <form onsubmit={save} class="mt-6">
            <fieldset disabled={!canModify} class="flex flex-col gap-5">
                <div class="grid gap-2">
                    <Label for="name">Name</Label>
                    <Input bind:value={name} id="name" type="text" maxlength={64} required />
                </div>

                <div class="grid gap-2">
                    <Label for="url">URL</Label>
                    <Input bind:value={url} id="url" type="url" class="font-mono" required />
                </div>

                <PortalFields id="shortcut" bind:description bind:openIn bind:folder {folders} disabled={!canModify} />
            </fieldset>

            {#if canModify}
                <div class="mt-4 flex items-center gap-2 justify-end">
                    <Button type="submit" loading={saving}>Update</Button>
                </div>
            {/if}
        </form>
    </Card>

    <ConfirmModal
        bind:this={deleteModal}
        title="Delete shortcut"
        confirmLabel="Delete shortcut"
        confirmText={shortcut.name}
        onconfirm={remove}
    >
        <span class="text-foreground">{shortcut.name}</span> disappears from the portal
        for everyone. The tool it points to isn't affected.
    </ConfirmModal>
{/if}
