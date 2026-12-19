<script lang="ts">
    import Badge from "@/components/badge.svelte";
    import Card from "@/components/card.svelte";
    import * as star from "@/star";
    import { formatTime } from "@/utils";
    import { onMount } from "svelte";

    const { user }: { user: star.AdminUser } = $props();

    let methods = $state<star.SignInMethods | null>(null);
    let error = $state("");

    onMount(async () => {
        const result = await star.getUserSignInMethods(user.id);

        if ("error" in result) {
            error = result.message;
            return;
        }

        methods = result;
    });
</script>

{#snippet empty(text: string)}
    <span class="text-muted">{text}</span>
{/snippet}

<Card
    title="Sign-in Methods"
    icon="fingerprint"
    description="How this user can sign in, and which second factors they have set up."
>
    {#if error}
        <p role="alert" class="mt-6 text-sm text-danger">{error}</p>
    {:else if !methods}
        <p class="mt-6 text-sm text-muted">Loading sign-in methods...</p>
    {:else}
        <dl
            class="mt-6 grid gap-px overflow-hidden rounded-lg border border-background-200 bg-background-200 sm:grid-cols-2"
        >
            <div class="flex flex-col gap-1 bg-background-100 p-4">
                <dt class="text-sm text-muted select-none">Passkeys</dt>
                {#each methods.passkeys as passkey (passkey.id)}
                    <dd class="min-w-0">
                        <span class="block truncate">{passkey.name}</span>
                        <span class="block text-xs text-muted">
                            Added {formatTime(new Date(passkey.created_at))}
                        </span>
                        <span class="block text-xs text-muted">
                            {passkey.last_used_at
                                ? `Last used ${formatTime(new Date(passkey.last_used_at))}`
                                : "Never used"}
                        </span>
                    </dd>
                {:else}
                    <dd>{@render empty("None")}</dd>
                {/each}
            </div>

            <div class="flex flex-col gap-1 bg-background-100 p-4">
                <dt class="text-sm text-muted select-none">
                    Sign in providers
                </dt>
                {#each user.providers as provider (provider.id)}
                    <dd>
                        <span class="flex items-center gap-2">
                            {provider.name}
                            {#if !provider.enabled}
                                <Badge tone="warning">disabled</Badge>
                            {/if}
                        </span>
                        <span class="block text-xs text-muted">
                            Linked {formatTime(new Date(provider.linked_at))}
                        </span>
                    </dd>
                {:else}
                    <dd>{@render empty("None")}</dd>
                {/each}
            </div>

            <div class="flex flex-col gap-1 bg-background-100 p-4">
                <dt class="text-sm text-muted select-none">
                    Authenticator app
                </dt>
                <dd>
                    {#if methods.totp}
                        Set up
                    {:else}
                        {@render empty("Not set up")}
                    {/if}
                </dd>
            </div>

            <div class="flex flex-col gap-1 bg-background-100 p-4">
                <dt class="text-sm text-muted select-none">Backup codes</dt>
                <dd>
                    {#if methods.backup_codes > 0}
                        {methods.backup_codes} left
                    {:else}
                        {@render empty("None")}
                    {/if}
                </dd>
            </div>

            <div
                class="flex flex-col gap-1 bg-background-100 p-4 sm:col-span-2"
            >
                <dt class="text-sm text-muted select-none">Password</dt>
                <dd class="flex items-center gap-2">
                    {#if !user.has_password}
                        {@render empty("Not set")}
                    {:else}
                        Set
                        {#if !methods.password_allowed}
                            <Badge tone="warning">can't be used</Badge>
                        {/if}
                    {/if}
                </dd>
            </div>
        </dl>
    {/if}
</Card>
