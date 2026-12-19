<script lang="ts">
    import * as star from "$lib/star";
    import Button from "@/components/button.svelte";
    import Icon from "@/components/icon.svelte";
    import Input from "@/components/input.svelte";
    import { Label } from "@/components/ui/label";
    import { titleCase } from "@/utils";

    let {
        username = $bindable(""),
        password = $bindable(""),
        lockUsername = false,
        allowRegistration = true,
        showPassword = true,
        submitLabel = "Login",
        loading = false,
        providers = [],
        onpasskey,
        onusepassword,
    }: {
        username?: string;
        password?: string;
        lockUsername?: boolean;
        allowRegistration?: boolean;
        showPassword?: boolean;
        submitLabel?: string;
        loading?: boolean;
        providers?: star.LoginProvider[];
        onpasskey?: () => void;
        onusepassword?: () => void;
    } = $props();
</script>

<div class="grid grid-cols-[1fr_auto] items-center">
    {#if showPassword}
        <Label for="username" class="col-span-2 mb-2">Username or Email</Label>
        <div class="col-span-2 grid">
            <Input
                bind:value={username}
                id="username"
                type="text"
                autocomplete={onpasskey ? "username webauthn" : "username"}
                readonly={lockUsername}
                class={lockUsername ? "text-muted" : ""}
                required
            />
        </div>

        <Label for="password" class="mt-6 mb-2">Password</Label>
        <div class="col-span-2 grid">
            <Input
                bind:value={password}
                id="password"
                type="password"
                autocomplete="current-password"
                required
            />
        </div>
    {/if}

    <div class={["col-span-2 flex flex-col gap-2", showPassword && "mt-6"]}>
        {#if showPassword}
            <Button type="submit" class="w-full" {loading}>{submitLabel}</Button>
        {/if}

        {#if onpasskey}
            <Button
                type="button"
                variant={showPassword ? "secondary" : undefined}
                class="w-full"
                disabled={loading}
                onclick={onpasskey}
            >
                <Icon icon="fingerprint" />
                Sign in with a passkey
            </Button>
        {/if}

        {#each providers as provider (provider.id)}
            <Button
                type="button"
                variant="secondary"
                class="w-full"
                disabled={loading}
                onclick={() =>
                    location.assign(star.getProviderLoginUrl(provider.id))}
            >
                <Icon icon={provider.icon || "login"} />
                Continue with {titleCase(provider.name)}
            </Button>
        {/each}

        {#if !showPassword}
            <button
                type="button"
                class="mt-2 self-center text-sm text-muted hover:text-foreground transition-colors cursor-pointer"
                onclick={onusepassword}
            >
                Use a password instead
            </button>
        {/if}

        {#if allowRegistration}
            <div class="flex items-center gap-1 text-sm text-muted select-none">
                New user?
                <a
                    href="/register"
                    class="text-primary-text hover:text-primary-text/80 transition-colors"
                >
                    Create an account
                </a>
            </div>
        {/if}
    </div>

    {#if showPassword && !lockUsername}
        <a
            href="/forgot-password"
            class="col-start-2 row-start-3 mt-6 mb-2 text-sm text-primary-text hover:text-primary-text/80 transition-colors"
        >
            Forgot password?
        </a>
    {/if}
</div>
