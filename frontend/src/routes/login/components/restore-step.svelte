<script lang="ts">
    import Button from "@/components/button.svelte";
    import Notice from "@/components/notice.svelte";
    import * as star from "@/star";
    import { formatTime } from "@/utils";

    const {
        flow,
        scheduledFor,
        onstage,
        oncancel,
    }: {
        flow: string;
        scheduledFor: string;
        onstage: (response: star.LoginResponse) => void;
        oncancel: () => void;
    } = $props();

    let loading = $state(false);
    let error = $state("");

    const deletionDate = $derived(formatTime(new Date(scheduledFor)));

    const submit = async (event: Event) => {
        event.preventDefault();
        if (loading) return;

        error = "";
        loading = true;
        const response = await star.loginRestore(flow);
        loading = false;

        if ("error" in response) {
            error = response.message;
            return;
        }

        onstage(response);
    };
</script>

<form onsubmit={submit}>
    <Notice icon="clock" title="Scheduled for deletion on {deletionDate}.">
        By logging in, your account will no longer be marked for deletion and
        all of your data will be restored.
    </Notice>

    {#if error}
        <p role="alert" class="mt-3 text-sm text-danger">{error}</p>
    {/if}

    <div class="mt-6 flex items-center justify-between gap-2">
        <Button type="button" variant="ghost" onclick={oncancel}>Back</Button>
        <Button type="submit" {loading}>Restore and log in</Button>
    </div>
</form>
