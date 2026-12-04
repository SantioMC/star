<script lang="ts">
    import { page } from "$app/state";
    import Badge from "@/components/badge.svelte";
    import Button from "@/components/button.svelte";
    import Card from "@/components/card.svelte";
    import ConfirmModal from "@/components/confirm-modal.svelte";
    import Menu, { type MenuItem } from "@/components/menu.svelte";
    import { hasPermission, user as currentUser } from "@/index";
    import { getResource } from "@/resource.svelte";
    import * as star from "@/star";
    import { formatTime } from "@/utils";
    import { onMount } from "svelte";
    import { toast } from "svelte-sonner";
    import EmailModal from "../components/email-modal.svelte";

    const context = getResource<star.AdminUser>();
    const user = $derived(context.current);

    const canManage = $derived(
        hasPermission("admin:user:write") &&
            user?.manageable &&
            user.id !== $currentUser?.id,
    );

    let emails = $state<star.Email[]>([]);
    let loaded = $state(false);
    let pending = $state<star.Email | null>(null);

    let emailModal = $state<EmailModal>();
    let unverifyModal = $state<ConfirmModal>();
    let removeModal = $state<ConfirmModal>();

    const sorted = $derived(
        [...emails].sort((a, b) => {
            if (a.primary !== b.primary) return a.primary ? -1 : 1;
            return Date.parse(a.created_at) - Date.parse(b.created_at);
        }),
    );

    const load = async () => {
        const result = await star.getUserEmails(page.params.user!);
        loaded = true;

        if ("error" in result) {
            emails = [];
            return toast.error(result.message);
        }

        emails = result;
    };

    const refresh = async () => {
        await load();

        const updated = await star.getUser(page.params.user!);
        if (updated) context.current = updated;
    };

    onMount(load);

    const setVerified = async (email: star.Email, verified: boolean) => {
        if (!user) return false;

        const result = await star.adminUpdateEmail(user.id, email.id, {
            verified,
        });

        if ("error" in result) {
            toast.error(result.message);
            return false;
        }

        toast.success(
            verified
                ? `${result.email} is now verified`
                : `${result.email} must be verified again`,
        );

        refresh();
    };

    const makePrimary = async (email: star.Email) => {
        if (!user) return;

        const result = await star.adminSetPrimaryEmail(user.id, email.id);
        if ("error" in result) {
            return toast.error(result.message);
        }

        toast.success(`${email.email} is now ${user.username}'s primary email`);
        refresh();
    };

    const resendVerification = async (email: star.Email) => {
        const result = await star.resendVerification(email.email);
        if ("error" in result) {
            return toast.error(result.message);
        }

        toast.success(`A verification email has been sent to ${email.email}`);
    };

    const remove = async () => {
        if (!user || !pending) return false;

        const email = pending;
        const result = await star.adminDeleteEmail(user.id, email.id);

        if ("error" in result) {
            toast.error(result.message);
            return false;
        }

        toast.success(`Removed ${email.email} from ${user.username}`);
        refresh();
    };

    const confirm = (modal: ConfirmModal | undefined, email: star.Email) => {
        pending = email;
        modal?.open();
    };

    const menuItems = (email: star.Email) => {
        const items: MenuItem[] = [
            {
                label: "Edit address",
                icon: "pencil",
                group: "edit",
                onclick: () => emailModal?.edit(email),
            },
        ];

        if (email.verified && !email.primary) {
            items.push({
                label: "Make primary",
                icon: "star",
                group: "edit",
                onclick: () => makePrimary(email),
            });
        }

        if (email.verified) {
            items.push({
                label: "Mark as unverified",
                icon: "circle-x",
                group: "verification",
                onclick: () => confirm(unverifyModal, email),
            });
        } else {
            items.push(
                {
                    label: "Mark as verified",
                    icon: "circle-check",
                    group: "verification",
                    onclick: () => setVerified(email, true),
                },
                {
                    label: "Resend verification",
                    icon: "mail-forward",
                    group: "verification",
                    onclick: () => resendVerification(email),
                },
            );
        }

        if (!email.primary) {
            items.push({
                label: "Remove email",
                icon: "trash",
                danger: true,
                group: "danger",
                onclick: () => confirm(removeModal, email),
            });
        }

        return items;
    };
</script>

<Card
    title="Email Addresses"
    icon="mail"
    description="Addresses this user receives account notices at. Only verified addresses can be used to sign in."
    class="flex flex-col gap-4"
>
    {#snippet actions()}
        {#if canManage}
            <Button variant="secondary" onclick={() => emailModal?.add()}>
                Add email
            </Button>
        {/if}
    {/snippet}

    <table class="w-full">
        <tbody>
            {#each sorted as email (email.id)}
                <tr>
                    <td class="py-2.5 pl-1">
                        <div class="flex flex-wrap items-center gap-2">
                            <span class="min-w-0 break-all">{email.email}</span>
                            {#if email.primary}
                                <Badge tone="info">primary</Badge>
                            {/if}
                            {#if email.verified}
                                <Badge tone="success">verified</Badge>
                            {:else}
                                <Badge tone="warning">unverified</Badge>
                            {/if}
                        </div>
                        <p class="text-muted text-xs mt-0.5 select-none">
                            Added {formatTime(new Date(email.created_at))}
                        </p>
                    </td>
                    {#if canManage}
                        <td class="w-10 pr-1 text-right!">
                            <Menu
                                items={menuItems(email)}
                                label="Actions for {email.email}"
                            />
                        </td>
                    {/if}
                </tr>
            {:else}
                <tr class="hover:bg-transparent">
                    <td class="py-6 text-center text-sm text-muted">
                        {loaded
                            ? "This user has no email addresses."
                            : "Loading email addresses..."}
                    </td>
                </tr>
            {/each}
        </tbody>
    </table>
</Card>

{#if user}
    <EmailModal bind:this={emailModal} {user} onsaved={refresh} />

    <ConfirmModal
        bind:this={unverifyModal}
        title="Mark as unverified"
        confirmLabel="Mark as unverified"
        onconfirm={() => (pending ? setVerified(pending, false) : false)}
    >
        <span class="text-foreground">{pending?.email}</span> can no longer be
        used to sign in until {user.username} confirms the code in the
        verification email that will be sent to it.
    </ConfirmModal>

    <ConfirmModal
        bind:this={removeModal}
        title="Remove email address"
        confirmLabel="Remove email"
        onconfirm={remove}
    >
        <span class="text-foreground">{pending?.email}</span> will be removed
        from {user.username}'s account. This action can not be reversed.
    </ConfirmModal>
{/if}
