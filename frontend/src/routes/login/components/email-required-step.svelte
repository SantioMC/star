<script lang="ts">
    import Button from "@/components/button.svelte";
    import Input from "@/components/input.svelte";
    import { Label } from "@/components/ui/label";
    import * as star from "@/star";
    import { untrack } from "svelte";

    const {
        flow,
        suggested,
        onstage,
        onrejected,
        oncancel,
    }: {
        flow: string;
        suggested: string | null;
        onstage: (response: star.LoginResponse) => void;
        onrejected: (message: string) => void;
        oncancel: () => void;
    } = $props();

    let email = $state(untrack(() => suggested ?? ""));
    let loading = $state(false);
    let error = $state("");

    const submit = async (event: Event) => {
        event.preventDefault();
        if (loading) return;

        error = "";
        loading = true;
        const response = await star.loginEmail(flow, email.trim());
        loading = false;

        if ("error" in response) {
            if (response.status === 403 || response.status === 410) {
                return onrejected(response.message);
            }

            error = response.message;
            return;
        }

        onstage(response);
    };
</script>

<form onsubmit={submit}>
    <div class="grid gap-2">
        <Label for="email" class="select-none">Email</Label>
        <Input
            bind:value={email}
            id="email"
            type="email"
            autocomplete="email"
            aria-invalid={error ? true : undefined}
            aria-describedby="email-hint"
            required
        />
        <p id="email-hint" class="text-xs text-muted select-none">
            We'll send a verification link to this address.
        </p>
    </div>

    {#if error}
        <p role="alert" class="mt-3 text-sm text-danger">{error}</p>
    {/if}

    <div class="mt-6 flex items-center justify-between gap-2">
        <Button type="button" variant="ghost" onclick={oncancel}>Back</Button>
        <Button type="submit" {loading}>Continue</Button>
    </div>
</form>
