<script lang="ts">
    import { Switch } from "bits-ui";
    import { cn } from "@/utils";
    import type { ClassValue } from "svelte/elements";

    let {
        checked = $bindable(false),
        label,
        disabled = false,
        onchange,
        class: className,
    }: {
        checked?: boolean;
        label: string;
        disabled?: boolean;
        onchange?: (checked: boolean) => void;
        class?: ClassValue;
    } = $props();
</script>

<Switch.Root
    bind:checked
    {disabled}
    aria-label={label}
    onCheckedChange={(value) => onchange?.(value)}
    class={cn(
        "relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors duration-150 motion-reduce:transition-none",
        "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary",
        "disabled:cursor-not-allowed disabled:opacity-50 enabled:cursor-pointer",
        "border-muted bg-background-200 data-[state=checked]:border-primary-text data-[state=checked]:bg-primary",
        className,
    )}
>
    <Switch.Thumb
        class="size-3.5 translate-x-0.5 rounded-full bg-muted transition-transform duration-150 ease-out motion-reduce:transition-none data-[state=checked]:translate-x-4.5 data-[state=checked]:bg-primary-foreground"
    />
</Switch.Root>
