<script lang="ts">
    import { page } from "$app/state";
    import * as star from "$lib/star";
    import AuthShell from "@/components/auth-shell.svelte";
    import Button from "@/components/button.svelte";
    import Icon from "@/components/icon.svelte";
    import { clearSession } from "@/index";
    import { onMount } from "svelte";

    const blockedProtocols = ["javascript:", "data:", "vbscript:"];

    let error = $state<string | null>(null);

    const destination = (): string => {
        const redirectUri = page.url.searchParams.get(
            "post_logout_redirect_uri",
        );

        if (!redirectUri || !URL.canParse(redirectUri)) return "/";

        const url = new URL(redirectUri);
        if (blockedProtocols.includes(url.protocol)) return "/";

        const state = page.url.searchParams.get("state");
        if (state) {
            url.searchParams.set("state", state);
        }

        return url.toString();
    };

    onMount(async () => {
        error = page.url.searchParams.get("error");
        if (error) return;

        await star.endSession();
        clearSession();

        location.replace(destination());
    });
</script>

<AuthShell>
    {#if error}
        <div class="flex flex-col">
            <h1 class="text-lg">An error has occurred</h1>
            <p class="text-muted text-sm">
                Failed to sign you out, please try again or contact the site
                administrator if the problem persists.
            </p>
        </div>
        <p
            class="my-6 rounded-lg border border-danger/30 bg-danger/5 px-3 py-2 text-sm text-danger break-words"
        >
            {error}
        </p>
        <Button href="/logout" class="w-full">Sign out</Button>
    {:else}
        <div class="flex flex-col">
            <h1 class="text-lg">Signing out</h1>
            <p class="text-muted text-sm">
                One moment while we sign you out...
            </p>
        </div>
        <div class="flex items-center justify-center h-40 w-full">
            <Icon icon="loader-2" class="animate-spin text-3xl text-muted" />
        </div>
    {/if}
</AuthShell>
