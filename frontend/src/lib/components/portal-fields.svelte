<script lang="ts">
    import { OPEN_IN_OPTIONS } from "@/applications";
    import Combobox from "@/components/combobox.svelte";
    import Input from "@/components/input.svelte";
    import Select from "@/components/select.svelte";
    import { Label } from "@/components/ui/label";
    import type { OpenIn } from "@/star";

    let {
        id,
        description = $bindable(),
        openIn = $bindable(),
        folder = $bindable(),
        folders = [],
        disabled = false,
    }: {
        id: string;
        description: string;
        openIn: OpenIn;
        folder: string;
        folders?: string[];
        disabled?: boolean;
    } = $props();
</script>

<div class="grid gap-2">
    <Label for="{id}-description">Description</Label>
    <Input
        bind:value={description}
        id="{id}-description"
        type="text"
        maxlength={255}
        placeholder="Optional, shown under the name on the portal"
    />
</div>

<div class="grid gap-2">
    <Label for="{id}-folder">Folder</Label>
    <Combobox
        bind:value={folder}
        id="{id}-folder"
        suggestions={folders}
        maxlength={64}
        {disabled}
        placeholder="Optional. Entries in the same folder are grouped on the portal"
    />
</div>

<div class="grid gap-2">
    <Label for="{id}-open-in">Open in</Label>
    <Select bind:value={openIn} id="{id}-open-in" options={OPEN_IN_OPTIONS} {disabled} />
</div>
