<script lang="ts">
    import { portalIconSrc } from "@/star";
    import { cn } from "@/utils";
    import type { ClassValue } from "svelte/elements";

    const {
        name,
        src,
        class: className,
    }: { name: string; src: string | null; class?: ClassValue } = $props();

    const initial = $derived(name.trim().charAt(0).toUpperCase() || "?");
</script>

<div
    class={cn(
        "flex shrink-0 items-center justify-center overflow-hidden rounded-xl bg-background-200",
        className,
    )}
>
    {#if src}
        <img src={portalIconSrc(src)} alt="" class="size-full object-contain" />
    {:else}
        <span class="font-semibold text-foreground select-none" aria-hidden="true">
            {initial}
        </span>
    {/if}
</div>
