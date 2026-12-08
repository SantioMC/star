<script lang="ts">
    import { goto } from "$app/navigation";
    import Button from "@/components/button.svelte";
    import Card from "@/components/card.svelte";
    import Icon from "@/components/icon.svelte";
    import Input from "@/components/input.svelte";
    import Modal from "@/components/modal.svelte";
    import { Label } from "@/components/ui/label";
    import { clearSession, user } from "@/index";
    import * as star from "@/star";
    import { scheduledDeletionNote } from "@/utils";
    import { onMount } from "svelte";

    let options = $state<star.DeletionOptions | null>(null);
    let modal = $state<Modal>();
    let typed = $state("");
    let password = $state("");
    let loading = $state(false);
    let error = $state("");
    let sentTo = $state<string | null>(null);

    const username = $derived($user?.username ?? "");
    const matches = $derived(
        typed.trim().toLowerCase() === username.toLowerCase(),
    );

    onMount(async () => {
        const response = await star.getDeletionOptions();
        if ("error" in response) return;

        options = response;
    });

    const open = () => {
        typed = "";
        password = "";
        error = "";
        sentTo = null;
        modal?.open();
    };

    const submit = async (event: Event) => {
        event.preventDefault();
        if (!matches || loading) return;

        error = "";
        loading = true;
        const response = await star.requestDeletion(
            typed.trim(),
            options?.requires_password ? password : undefined,
        );
        loading = false;

        if ("error" in response) {
            error = response.message;
            return;
        }

        if (response.confirmation_email) {
            sentTo = response.confirmation_email;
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

{#if options?.allowed}
    <Card
        title="Delete account"
        description="Schedule your account for permanent deletion, once deletedd it can not be restored."
    >
        {#snippet actions()}
            <Button variant="danger" onclick={open}>Delete account</Button>
        {/snippet}
    </Card>

    <Modal bind:this={modal} button>
        {#if sentTo}
            <div class="flex flex-col gap-6">
                <div class="flex flex-col gap-1 pr-8">
                    <h1 class="text-xl font-semibold">Check your inbox</h1>
                    <p class="text-sm text-muted">
                        We sent a confirmation link to
                        <span class="text-foreground">{sentTo}</span>. Open it
                        within 30 minutes to schedule your account for
                        deletion.
                    </p>
                </div>

                <div class="flex items-center justify-end">
                    <Button variant="secondary" onclick={() => modal?.close()}>
                        Close
                    </Button>
                </div>
            </div>
        {:else}
            <form class="flex flex-col gap-6" onsubmit={submit}>
                <div class="flex flex-col gap-1 pr-8">
                    <h1 class="text-xl font-semibold">Delete your account</h1>
                    <p class="text-sm text-muted">
                        You will be signed out of every device and your account
                        will be permanently deleted after 7 days. Logging in
                        before then cancels the deletion.
                        {#if options.confirmation_email}
                            A confirmation link will be sent to
                            <span class="text-foreground">
                                {options.confirmation_email}
                            </span> first.
                        {/if}
                    </p>
                </div>

                {#if error}
                    <div
                        role="alert"
                        class="flex items-start gap-2 rounded-lg border border-danger/30 bg-danger/5 px-3 py-2 text-sm text-danger"
                    >
                        <Icon icon="alert-triangle" class="mt-0.5 shrink-0" />
                        <span>{error}</span>
                    </div>
                {/if}

                {#if options.requires_password}
                    <div class="grid gap-2">
                        <Label for="deletionPassword">Current password</Label>
                        <Input
                            bind:value={password}
                            id="deletionPassword"
                            type="password"
                            autocomplete="current-password"
                            required
                        />
                    </div>
                {/if}

                <label class="grid gap-2 text-sm">
                    <span class="select-none">
                        Type <span class="font-mono text-foreground"
                            >{username}</span
                        > to confirm
                    </span>
                    <Input bind:value={typed} autocomplete="off" />
                </label>

                <div class="flex items-center gap-2 justify-end">
                    <Button
                        type="button"
                        variant="secondary"
                        onclick={() => modal?.close()}
                    >
                        Cancel
                    </Button>
                    <Button
                        type="submit"
                        variant="danger"
                        {loading}
                        disabled={!matches}
                    >
                        {options.confirmation_email
                            ? "Send confirmation"
                            : "Delete account"}
                    </Button>
                </div>
            </form>
        {/if}
    </Modal>
{/if}
