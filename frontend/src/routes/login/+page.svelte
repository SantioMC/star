<script lang="ts">
    import { env } from "$env/dynamic/public";
    import { branding } from "@/branding";
    import { afterNavigate, replaceState } from "$app/navigation";
    import { page } from "$app/state";
    import * as star from "$lib/star";
    import AuthShell from "@/components/auth-shell.svelte";
    import Icon from "@/components/icon.svelte";
    import {
        continueFlow,
        getLoginIntent,
        startSession,
        user,
    } from "@/index";
    import { authenticateWithPasskey } from "@/passkey";
    import {
        browserSupportsWebAuthn,
        browserSupportsWebAuthnAutofill,
        WebAuthnAbortService,
    } from "@simplewebauthn/browser";
    import { onMount, untrack } from "svelte";
    import BirthdayStep from "./components/birthday-step.svelte";
    import CaptchaStep from "./components/captcha-step.svelte";
    import CredentialsStep from "./components/credentials-step.svelte";
    import EmailRequiredStep from "./components/email-required-step.svelte";
    import EmailUnverifiedStep from "./components/email-unverified-step.svelte";
    import MfaStep from "./components/mfa-step.svelte";
    import PasswordChangeStep from "./components/password-change-step.svelte";
    import RestoreStep from "./components/restore-step.svelte";

    type Step =
        | { kind: "credentials" }
        | { kind: "captcha" }
        | { kind: "mfa"; flow: string; factors: star.MFAMethod[] }
        | { kind: "password-change"; flow: string }
        | { kind: "birthday"; flow: string }
        | { kind: "restore"; flow: string; scheduledFor: string }
        | { kind: "email-unverified"; flow: string; email: string }
        | { kind: "email-required"; flow: string; suggested: string | null };

    const intent = getLoginIntent();
    const knownUsername = $user?.username;
    const reauthenticating = intent?.reason === "reauthenticate" && !!knownUsername;

    let step = $state<Step>({ kind: "credentials" });
    let notice = $state<string | null>(null);
    let error = $state("");
    let loading = $state(false);
    let mfaMethod = $state<star.MFAMethod>("totp");
    let providers = $state<star.LoginProvider[]>([]);

    let username = $state(reauthenticating ? knownUsername! : "");
    let password = $state("");

    let allowPasswords = $state<boolean | null>(null);
    let usePassword = $state(false);

    const showPassword = $derived(!!allowPasswords || usePassword);
    const passkeysEnabled = $derived(
        browserSupportsWebAuthn() && (!reauthenticating || !allowPasswords),
    );

    const heading = $derived.by(() => {
        switch (step.kind) {
            case "captcha":
                return {
                    title: "Verify you're human",
                    description: "Complete the challenge below to continue signing in",
                };
            case "mfa":
                if (intent?.reason === "verify") {
                    return {
                        title: "Confirm it's you",
                        description:
                            "Your session was used from a different browser, use a second factor to continue",
                    };
                }

                return {
                    title: "Two-factor authentication",
                    description: {
                        totp: "Enter the 6-digit code from your authenticator app to finish signing in",
                        passkey: "Use one of your passkeys to finish signing in",
                        backup_code:
                            "Enter one of the backup codes you saved when setting up two-factor authentication",
                    }[mfaMethod],
                };
            case "password-change":
                return {
                    title: "Choose a new password",
                    description:
                        "You need to set a new password before you can continue",
                };
            case "birthday":
                return {
                    title: "Enter your birthday",
                    description:
                        "We need your birthday before you can continue",
                };
            case "restore":
                return {
                    title: "Restore your account",
                    description:
                        "Your account is scheduled for deletion",
                };
            case "email-unverified":
                return {
                    title: "Verify your email",
                    description:
                        "You need to verify your email before you can log in",
                };
            case "email-required":
                return {
                    title: "Add your email",
                    description:
                        "Your account needs an email address before you can continue",
                };
        }

        if (reauthenticating) {
            return {
                title: "Confirm it's you",
                description: showPassword
                    ? "For your security, enter your password to continue"
                    : "For your security, use your passkey to continue",
            };
        }

        if (intent?.reason === "authorize" && intent.label) {
            return {
                title: `Sign in to ${intent.label}`,
                description: `Use your ${$branding.name} account to continue to ${intent.label}`,
            };
        }

        return {
            title: "Login to your account",
            description: showPassword
                ? "Enter your account details below to login to your account"
                : "Use your passkey to login to your account",
        };
    });

    onMount(async () => {
        star.getRegisterRequirements().then(
            (value) => (allowPasswords = value?.allow_passwords ?? true),
        );

        notice = localStorage.getItem("star-login-note");
        if (notice) localStorage.removeItem("star-login-note");

        const pending = sessionStorage.getItem("star-verification");
        if (pending) {
            sessionStorage.removeItem("star-verification");
            return handleStage(JSON.parse(pending));
        }

        const flow = page.url.searchParams.get("flow");
        error = page.url.searchParams.get("error") ?? "";

        if (!reauthenticating) {
            star.getLoginProviders().then((value) => (providers = value));
        }

        if (!flow) return;

        loading = true;
        const response = await star.completeProviderLogin(flow);
        loading = false;

        if ("error" in response) {
            return restart(response.message);
        }

        handleStage(response);
    });

    afterNavigate(() => {
        if (page.url.search) replaceState("/login", {});
    });

    $effect(() => {
        if (step.kind !== "credentials" || !passkeysEnabled) return;
        if (!showPassword || reauthenticating) return;

        untrack(() => passkeyLogin(true));
        return () => WebAuthnAbortService.cancelCeremony();
    });

    const restart = (message: string = "") => {
        error = message;
        password = "";
        step = { kind: "credentials" };
    };

    const complete = (response: star.LoginSuccessResponse) => {
        user.set(null);
        startSession(response.access_token);

        continueFlow();
    };

    const handleStage = (response: star.LoginResponse) => {
        switch (response.next) {
            case "complete":
                return complete(response);
            case "mfa_required":
                if (response.factors.includes("passkey")) {
                    mfaMethod = "passkey";
                } else if (response.factors.includes("totp")) {
                    mfaMethod = "totp";
                } else {
                    return restart(
                        "Your account requires an authentication factor that is not supported yet",
                    );
                }

                step = {
                    kind: "mfa",
                    flow: response.flow,
                    factors: response.factors,
                };
                return;
            case "pass_change":
                error = "";
                step = { kind: "password-change", flow: response.flow };
                return;
            case "birthday":
                error = "";
                step = { kind: "birthday", flow: response.flow };
                return;
            case "restore":
                error = "";
                step = {
                    kind: "restore",
                    flow: response.flow,
                    scheduledFor: response.scheduled_for,
                };
                return;
            case "email_unverified":
                error = "";
                step = {
                    kind: "email-unverified",
                    flow: response.flow,
                    email: response.email,
                };
                return;
            case "email_required":
                error = "";
                step = {
                    kind: "email-required",
                    flow: response.flow,
                    suggested: response.email,
                };
                return;
            default:
                return restart(
                    "Your account requires a sign in step that is not supported yet",
                );
        }
    };

    const login = async (captcha?: string) => {
        if (loading) return;

        if (env.PUBLIC_SITE_KEY && !captcha) {
            step = { kind: "captcha" };
            return;
        }

        error = "";
        loading = true;
        const response = await star.login({ username, password, captcha });
        loading = false;

        if ("error" in response) {
            return restart(response.message);
        }

        handleStage(response);
    };

    const passkeyLogin = async (autofill: boolean = false) => {
        if (autofill && !(await browserSupportsWebAuthnAutofill())) return;
        if (!autofill) {
            if (loading) return;

            error = "";
            loading = true;
        }

        const response = await authenticateWithPasskey(undefined, autofill);
        if (!autofill) loading = false;

        if (response === null) {
            if (!autofill && showPassword) passkeyLogin(true);
            return;
        }

        if ("error" in response) {
            error = response.message;
            return;
        }

        handleStage(response);
    };

    const submitCredentials = (event: Event) => {
        event.preventDefault();
        login();
    };
</script>

{#snippet banner()}
    <div
        class="w-full flex items-center gap-2 rounded-lg border border-info/30 bg-info/10 px-4 py-3 text-sm text-info-strong"
    >
        <Icon icon="alert-circle" class="text-lg shrink-0" />
        <span>{notice}</span>
    </div>
{/snippet}

<AuthShell banner={notice ? banner : undefined}>
    <div class="flex flex-col mb-6">
        <h1 class="text-lg">{heading.title}</h1>
        <p class="text-muted text-sm">{heading.description}</p>
    </div>

    {#if error}
        <div
            role="alert"
            class="mb-6 flex items-start gap-2 rounded-lg border border-danger/30 bg-danger/5 px-3 py-2 text-sm text-danger"
        >
            <Icon icon="alert-triangle" class="mt-0.5 shrink-0" />
            <span>{error}</span>
        </div>
    {/if}

    {#if step.kind === "credentials" && allowPasswords === null}
        <div class="flex items-center justify-center h-40 w-full">
            <Icon icon="loader-2" class="animate-spin text-3xl text-muted" />
        </div>
    {:else if step.kind === "credentials"}
        <form onsubmit={submitCredentials}>
            <CredentialsStep
                bind:username
                bind:password
                {loading}
                lockUsername={reauthenticating}
                allowRegistration={!reauthenticating && !!allowPasswords}
                {showPassword}
                onusepassword={() => (usePassword = true)}
                submitLabel={reauthenticating ? "Confirm" : "Login"}
                {providers}
                onpasskey={passkeysEnabled
                    ? () => passkeyLogin()
                    : undefined}
            />
        </form>
    {:else if step.kind === "captcha"}
        <CaptchaStep onsolve={login} oncancel={() => restart()} />
    {:else if step.kind === "mfa"}
        <MfaStep
            bind:method={mfaMethod}
            flow={step.flow}
            factors={step.factors}
            onstage={handleStage}
            oncancel={() => restart()}
        />
    {:else if step.kind === "password-change"}
        <PasswordChangeStep
            flow={step.flow}
            onstage={handleStage}
            oncancel={() => restart()}
        />
    {:else if step.kind === "birthday"}
        <BirthdayStep
            flow={step.flow}
            onstage={handleStage}
            onrejected={restart}
            oncancel={() => restart()}
        />
    {:else if step.kind === "restore"}
        <RestoreStep
            flow={step.flow}
            scheduledFor={step.scheduledFor}
            onstage={handleStage}
            oncancel={() => restart()}
        />
    {:else if step.kind === "email-unverified"}
        <EmailUnverifiedStep
            flow={step.flow}
            email={step.email}
            oncancel={() => restart()}
        />
    {:else if step.kind === "email-required"}
        <EmailRequiredStep
            flow={step.flow}
            suggested={step.suggested}
            onstage={handleStage}
            onrejected={restart}
            oncancel={() => restart()}
        />
    {/if}
</AuthShell>
