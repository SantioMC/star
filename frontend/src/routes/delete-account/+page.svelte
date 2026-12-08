<script lang="ts">
    import { goto, replaceState } from "$app/navigation";
    import { page } from "$app/state";
    import * as star from "$lib/star";
    import AuthShell from "@/components/auth-shell.svelte";
    import Button from "@/components/button.svelte";
    import Icon from "@/components/icon.svelte";
    import { clearSession } from "@/index";
    import { scheduledDeletionNote } from "@/utils";
    import { onMount } from "svelte";

    let token = $state("");
    let username = $state("");
    let verifying = $state(true);
    let invalid = $state<string | null>(null);
    let loading = $state(false);
    let error = $state("");

    onMount(async () => {
        token = page.url.searchParams.get("token") ?? "";
        replaceState("/delete-account", {});

        if (!token) {
            invalid = "This deletion link is invalid, please request a new one";
            verifying = false;
            return;
        }

        const response = await star.verifyDeletionRequest(token);
        verifying = false;

        if ("error" in response) {
            invalid = response.message;
            return;
        }

        username = response.username ?? "";
    });

    const confirm = async () => {
        if (loading) return;

        error = "";
        loading = true;
        const response = await star.confirmDeletionRequest(token);
        loading = false;

        if ("error" in response) {
            if (response.status === 403 || response.status === 410) {
                invalid = response.message;
                return;
            }

            error = response.message;
            return;
        }

        clearSession();
        localStorage.setItem(
            "star-login-note",
            scheduledDeletionNote(response.scheduled_for!),
        );

        goto("/login");
    };
</script>

<svelte:head>
    <meta name="referrer" content="no-referrer" />
</svelte:head>

<AuthShell>
    {#if verifying}
        <div class="flex flex-col">
            <h1 class="text-lg">Checking your link</h1>
            <p class="text-muted text-sm">
                One moment while we verify your deletion link...
            </p>
        </div>
        <div class="flex items-center justify-center h-40 w-full">
            <Icon icon="loader-2" class="animate-spin text-3xl text-muted" />
        </div>
    {:else if invalid}
        <div class="flex flex-col">
            <h1 class="text-lg">Unable to delete your account</h1>
            <p class="text-danger text-sm mt-1">{invalid}</p>
        </div>
        <div class="mt-6 flex flex-col gap-2">
            <Button class="w-full" onclick={() => goto("/profile")}>
                Go to your profile
            </Button>
        </div>
    {:else}
        <div class="flex flex-col mb-6">
            <h1 class="text-lg">Delete your account</h1>
            <p class="text-muted text-sm">
                Confirm the deletion of
                <span class="font-mono text-foreground">{username}</span>
            </p>
        </div>

        {#if error}
            <div
                role="alert"
                class="mb-6 flex items-start gap-2 rounded-lg border border-danger/30 bg-danger/5 px-3 py-2 text-sm text-danger"
            >
                <Icon icon="alert-triangle" class="mt-0.5 shrink-0" />
                <span>{error}</span>
            </div>
        {/if}

        <p class="text-sm text-muted">
            You will be signed out of every device and your account will be
            permanently deleted after 7 days. Logging in before then cancels
            the deletion and restores all of your data.
        </p>

        <div class="mt-6 flex flex-col gap-2">
            <Button class="w-full" variant="danger" {loading} onclick={confirm}>
                Delete my account
            </Button>
            <Button
                class="w-full"
                variant="secondary"
                onclick={() => goto("/profile")}
            >
                Keep my account
            </Button>
        </div>
    {/if}
</AuthShell>
