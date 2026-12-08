<script lang="ts">
    import * as star from "$lib/star";
    import CollapsibleCard from "./collapsible-card.svelte";
    import EmailPreview from "./email-preview.svelte";
    import Select from "./select.svelte";
    import { Label } from "./ui/label";

    const {
        branding,
        removeLogo = false,
    }: {
        branding: star.UpdateBrandingRequest;
        removeLogo?: boolean;
    } = $props();

    let template = $state<star.EmailTemplate>("verification");
</script>

<CollapsibleCard
    title="Email Templates"
    icon="mail-opened"
    description="Example emails with your unsaved changes applied. Newly uploaded logos appear once saved."
>
    <div class="mt-6 grid gap-2 sm:max-w-xs">
        <Label for="emailTemplate" class="select-none">Email template</Label>
        <Select
            bind:value={template}
            id="emailTemplate"
            options={[
                { value: "verification", label: "Verification" },
                { value: "password-reset", label: "Password Reset" },
                { value: "password-changed", label: "Password Changed" },
                { value: "invite", label: "Invite" },
                { value: "deletion-confirm", label: "Deletion Confirmation" },
                { value: "deletion-scheduled", label: "Deletion Scheduled" },
                { value: "test", label: "Test" },
            ]}
        />
    </div>

    <EmailPreview {template} {branding} {removeLogo} class="mt-4 h-[680px]" />
</CollapsibleCard>
