<script lang="ts">
    import * as star from "$lib/star";
    import Button from "@/components/button.svelte";
    import CheckboxCard from "@/components/checkbox-card.svelte";
    import Input from "@/components/input.svelte";
    import Modal from "@/components/modal.svelte";
    import { Label } from "@/components/ui/label";
    import { toast } from "svelte-sonner";

    const {
        user,
        onsaved,
    }: {
        user: star.AdminUser;
        onsaved: (email: star.Email) => void;
    } = $props();

    let modal = $state<Modal>();
    let editing = $state<star.Email | null>(null);
    let address = $state("");
    let verified = $state(true);
    let saving = $state(false);

    const trimmed = $derived(address.trim());
    const changed = $derived(
        !editing ||
            trimmed !== editing.email ||
            verified !== editing.verified,
    );

    export const add = () => {
        editing = null;
        address = "";
        verified = true;
        modal?.open();
    };

    export const edit = (email: star.Email) => {
        editing = email;
        address = email.email;
        verified = email.verified;
        modal?.open();
    };

    const request = (current: star.Email | null) => {
        if (!current) {
            return star.adminAddEmail(user.id, { email: trimmed, verified });
        }

        const changes: star.AdminEmailChanges = {};
        if (trimmed !== current.email) changes.email = trimmed;
        if (verified !== current.verified) changes.verified = verified;

        return star.adminUpdateEmail(user.id, current.id, changes);
    };

    const save = async (event: Event) => {
        event.preventDefault();
        if (saving || !trimmed || !changed) return;

        saving = true;
        const result = await request(editing);
        saving = false;

        if ("error" in result) {
            return toast.error(result.message);
        }

        modal?.close();
        onsaved(result);
        toast.success(
            editing
                ? `Updated ${result.email}`
                : `Added ${result.email} to ${user.username}`,
        );
    };
</script>

<Modal bind:this={modal} button>
    <form class="flex flex-col gap-6" onsubmit={save}>
        <div class="flex flex-col gap-1 pr-8">
            <h1 class="text-xl font-semibold">
                {editing ? "Edit email address" : "Add email address"}
            </h1>
            <h2 class="text-sm text-muted">
                {#if editing}
                    Changing the address of
                    <span class="text-foreground">{editing.email}</span> updates
                    where {user.username} signs in and receives account notices.
                {:else}
                    {user.username} will be able to sign in with this address
                    once it is verified.
                {/if}
            </h2>
        </div>

        <div class="flex flex-col gap-5">
            <div class="grid gap-2">
                <Label for="adminEmailAddress">Email address</Label>
                <Input
                    bind:value={address}
                    id="adminEmailAddress"
                    type="email"
                    maxlength={255}
                    autocomplete="off"
                    placeholder="name@example.com"
                    required
                />
            </div>

            <CheckboxCard bind:checked={verified} title="Mark as verified">
                {#if verified}
                    The address is trusted right away, without sending a
                    verification email.
                {:else}
                    A verification email is sent to the address, and it can not
                    be used to sign in until the code is confirmed.
                {/if}
            </CheckboxCard>
        </div>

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
                loading={saving}
                disabled={!trimmed || !changed}
            >
                {editing ? "Save changes" : "Add email"}
            </Button>
        </div>
    </form>
</Modal>
