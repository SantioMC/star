<script lang="ts">
    import { Combobox } from "bits-ui";
    import { cn } from "@/utils";
    import Icon from "./icon.svelte";

    let {
        value = $bindable(""),
        suggestions = [],
        id,
        placeholder,
        maxlength,
        disabled = false,
    }: {
        value?: string;
        suggestions?: string[];
        id?: string;
        placeholder?: string;
        maxlength?: number;
        disabled?: boolean;
    } = $props();

    let open = $state(false);

    const needle = $derived(value.trim().toLowerCase());
    const matches = $derived(
        needle ? suggestions.filter((name) => name.toLowerCase().includes(needle)) : suggestions,
    );
</script>

<Combobox.Root
    type="single"
    allowDeselect={false}
    bind:open
    {disabled}
    value={value}
    inputValue={value}
    onValueChange={(picked) => (value = picked)}
    items={matches.map((name) => ({ value: name, label: name }))}
>
    <div class="relative">
        <Combobox.Input
            {id}
            {placeholder}
            {maxlength}
            autocomplete="off"
            oninput={(event) => {
                value = event.currentTarget.value;
                open = matches.length > 0;
            }}
            class={cn(
                "border-background-200 bg-background selection:bg-primary selection:text-primary-foreground placeholder:text-muted flex h-9 w-full min-w-0 rounded-md border py-1 pr-9 pl-3 text-base shadow-xs transition-[color,box-shadow] outline-none disabled:cursor-not-allowed disabled:opacity-50 md:text-sm",
                "focus-visible:border-foreground/80 focus-visible:ring-foreground/50 focus-visible:ring-1",
            )}
        />
        {#if suggestions.length > 0}
            <Combobox.Trigger
                aria-label="Show suggestions"
                class="absolute inset-y-0 right-0 flex w-9 items-center justify-center text-muted hover:text-foreground disabled:cursor-not-allowed"
            >
                <Icon icon="chevron-down" class="transition-transform {open ? 'rotate-180' : ''}" />
            </Combobox.Trigger>
        {/if}
    </div>

    <Combobox.Content
        sideOffset={4}
        class="z-50 max-h-64 w-(--bits-combobox-anchor-width) overflow-y-auto overscroll-contain rounded-lg border border-background-200 bg-background-100 p-1 text-sm text-foreground shadow-popover"
    >
        {#each matches as name (name)}
            <Combobox.Item
                value={name}
                label={name}
                class="flex w-full cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 data-highlighted:bg-background-200"
            >
                {#snippet children({ selected })}
                    <Icon icon="check" class={cn("text-primary-text", !selected && "invisible")} />
                    <span class="truncate">{name}</span>
                {/snippet}
            </Combobox.Item>
        {/each}
    </Combobox.Content>
</Combobox.Root>
