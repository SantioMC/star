<script lang="ts">
    import Button from "@/components/button.svelte";
    import Icon from "@/components/icon.svelte";
    import PortalIcon from "@/components/portal-icon.svelte";
    import type { PortalIcon as PortalIconData, StarError } from "@/star";
    import { toast } from "svelte-sonner";

    const MAX_SIZE = 512 * 1024;

    const {
        name,
        icon,
        disabled = false,
        upload,
        remove,
        onchange,
    }: {
        name: string;
        icon: PortalIconData;
        disabled?: boolean;
        upload: (file: File) => Promise<{ success: boolean } | StarError>;
        remove: () => Promise<{ success: boolean } | StarError>;
        onchange: () => void;
    } = $props();

    let input = $state<HTMLInputElement>();
    let busy = $state(false);

    const run = async (action: () => Promise<{ success: boolean } | StarError>) => {
        busy = true;
        const result = await action();
        busy = false;

        if ("error" in result) return toast.error(result.message);
        onchange();
    };

    const pick = (event: Event) => {
        const target = event.currentTarget as HTMLInputElement;
        const file = target.files?.[0];
        target.value = "";

        if (!file) return;
        if (file.size > MAX_SIZE) return toast.error("Icons may not be larger than 512 KB");

        run(() => upload(file));
    };

    const sourceLabel = $derived(
        icon.icon_source === "upload"
            ? "Uploaded icon"
            : icon.icon_source === "favicon"
              ? "Fetched from the site's favicon"
              : "No icon, showing a monogram",
    );
</script>

<div class="flex items-center gap-4">
    <PortalIcon {name} src={icon.icon_url} class="size-14 text-xl" />

    <div class="flex flex-col gap-2">
        <div class="flex items-center gap-2">
            <Button
                type="button"
                variant="secondary"
                loading={busy}
                {disabled}
                onclick={() => input?.click()}
            >
                <Icon icon="upload" />
                Upload icon
            </Button>
            {#if icon.icon_source === "upload"}
                <Button
                    type="button"
                    variant="ghost"
                    {disabled}
                    onclick={() => run(remove)}
                >
                    Remove
                </Button>
            {/if}
        </div>
        <p class="text-xs text-muted select-none">
            {sourceLabel}. ICO, PNG, JPEG or WebP up to 512 KB, square works best.
        </p>
        <input
            bind:this={input}
            type="file"
            accept="image/x-icon,image/vnd.microsoft.icon,image/png,image/jpeg,image/webp"
            class="hidden"
            onchange={pick}
        />
    </div>
</div>
