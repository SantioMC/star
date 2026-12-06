<script lang="ts">
    import { goto } from "$app/navigation";
    import PageHeader from "@/components/page-header.svelte";
    import PortalIcon from "@/components/portal-icon.svelte";
    import { branding } from "@/branding";
    import { groupPortal, loadPortal, portalEntries } from "@/portal";
    import { onMount } from "svelte";

    const groups = $derived(groupPortal($portalEntries ?? []));

    onMount(async () => {
        const entries = await loadPortal();
        if (entries?.length === 0) goto("/profile", { replaceState: true });
    });
</script>

{#if groups.length > 0}
    <PageHeader
        title="Portal"
        description="Everything you can open with your {$branding.name} account"
    />

    {#each groups as group (group.folder)}
        <section class="flex flex-col gap-3">
            {#if group.folder}
                <h2 class="text-sm font-semibold">{group.folder}</h2>
            {/if}

            <ul class="grid gap-3 sm:grid-cols-2">
                {#each group.entries as entry (entry.id)}
                    {@const newTab = entry.open_in === "new_tab"}
                    <li>
                        <a
                            href={entry.url}
                            target={newTab ? "_blank" : undefined}
                            rel={newTab ? "noopener noreferrer" : undefined}
                            class="flex h-full items-center gap-4 rounded-lg border border-background-200 bg-background-100 p-4 transition-colors hover:bg-hover focus-visible:outline-2 focus-visible:outline-primary"
                        >
                            <PortalIcon name={entry.name} src={entry.icon_url} class="size-12 text-lg" />
                            <div class="min-w-0 flex-1">
                                <p class="truncate font-medium">{entry.name}</p>
                                {#if entry.description}
                                    <p class="line-clamp-2 text-sm text-muted">
                                        {entry.description}
                                    </p>
                                {/if}
                            </div>
                            {#if newTab}
                                <span class="sr-only">(opens in a new tab)</span>
                            {/if}
                        </a>
                    </li>
                {/each}
            </ul>
        </section>
    {/each}
{/if}
