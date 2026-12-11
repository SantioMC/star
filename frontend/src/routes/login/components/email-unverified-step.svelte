<script lang="ts">
    import Button from "@/components/button.svelte";
    import Notice from "@/components/notice.svelte";
    import { Countdown } from "@/countdown.svelte";
    import * as star from "@/star";
    import { onDestroy } from "svelte";
    import { toast } from "svelte-sonner";

    const {
        flow,
        email,
        oncancel,
    }: {
        flow: string;
        email: string;
        oncancel: () => void;
    } = $props();

    let loading = $state(false);
    let error = $state("");

    const countdown = new Countdown();

    onDestroy(() => countdown.stop());

    const resend = async () => {
        if (loading) return;

        error = "";
        loading = true;
        const response = await star.loginResendVerification(flow, email);
        loading = false;

        if ("error" in response) {
            error = response.message;
            return;
        }

        countdown.start(60);
        toast.success("The verification email has been resent");
    };
</script>

<div>
    <Notice icon="mail" title="Your email is unverified.">
        Please verify <span class="text-foreground">{email}</span> before
        logging in. Check your inbox and spam folder for the verification email.
    </Notice>

    {#if error}
        <p role="alert" class="mt-3 text-sm text-danger">{error}</p>
    {/if}

    <div class="mt-6 flex items-center justify-between gap-2">
        <Button type="button" variant="ghost" onclick={oncancel}>Back</Button>
        <Button
            type="button"
            variant="secondary"
            onclick={resend}
            {loading}
            disabled={countdown.remaining > 0}
        >
            {#if countdown.remaining > 0}
                Resend email ({countdown.remaining}s)
            {:else}
                Resend email
            {/if}
        </Button>
    </div>
</div>
