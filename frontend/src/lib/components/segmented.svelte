<script lang="ts" generics="T extends string">
    import { tooltip } from "@/tooltip";
    import { cn } from "@/utils";
    import type { ClassValue } from "svelte/elements";
    import Icon from "./icon.svelte";
    import type { SelectOption } from "./select.svelte";

    let {
        value = $bindable(),
        options,
        label,
        iconOnly = false,
        class: className,
    }: {
        value: T;
        options: SelectOption<T>[];
        label: string;
        iconOnly?: boolean;
        class?: ClassValue;
    } = $props();

    const name = $props.id();
</script>

<div
    role="radiogroup"
    aria-label={label}
    class={cn(
        "flex w-fit max-w-full items-center gap-1 overflow-x-auto rounded-lg border border-background-200 bg-background p-1",
        className,
    )}
>
    {#each options as option (option.value)}
        <label
            class={cn(
                "flex shrink-0 items-center justify-center gap-1.5 rounded-md px-3 py-1 text-sm text-muted select-none transition-colors cursor-pointer hover:bg-background-200/60 hover:text-foreground has-checked:bg-background-200 has-checked:text-foreground has-focus-visible:outline-2 has-focus-visible:outline-primary has-focus-visible:-outline-offset-2",
                iconOnly && "flex-1 shrink",
            )}
            {@attach tooltip(iconOnly ? option.label : null)}
        >
            <input
                type="radio"
                {name}
                value={option.value}
                bind:group={value}
                class="sr-only"
            />
            {#if option.icon}
                <Icon icon={option.icon} class="text-base" />
            {/if}
            <span class={cn(iconOnly && "sr-only")}>{option.label}</span>
        </label>
    {/each}
</div>
