<script lang="ts">
    import { hasPermission } from "@/index";
    import * as star from "@/star";
    import { onMount } from "svelte";
    import PageHeader from "@/components/page-header.svelte";
    import ChangePasswordCard from "./components/change-password-card.svelte";
    import MultiFactorCard from "./components/multi-factor-card.svelte";
    import SessionsCard from "./components/sessions-card.svelte";

    let passwordChanges = $state(0);
    let passwordsAllowed = $state(false);

    onMount(async () => {
        const requirements = await star.getRegisterRequirements();

        passwordsAllowed =
            (requirements?.allow_passwords ?? true) ||
            hasPermission("user:password:bypass");
    });
</script>

<PageHeader
    title="Account Security"
    description="Protect and secure your account"
/>

{#if passwordsAllowed}
    <ChangePasswordCard onchanged={() => passwordChanges++} />
{/if}
<MultiFactorCard />
{#key passwordChanges}
    <SessionsCard />
{/key}
