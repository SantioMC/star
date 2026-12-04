<script lang="ts">
    import { formatBytes } from "@/backups";
    import Badge from "@/components/badge.svelte";
    import Button from "@/components/button.svelte";
    import Icon from "@/components/icon.svelte";
    import Modal from "@/components/modal.svelte";
    import Notice from "@/components/notice.svelte";
    import * as star from "@/star";
    import {
        IMPORT_EXAMPLE,
        IMPORT_STATUS_LABELS,
        IMPORT_STATUS_TONES,
        importProgress,
        isImportActive,
        readUploadChunks,
    } from "@/user-import";
    import { downloadFile, formatTime } from "@/utils";

    const {
        onfinished,
    }: {
        onfinished: () => void;
    } = $props();

    const titles: Record<star.ImportStatus, string> = {
        uploading: "Upload incomplete",
        queued: "Import queued",
        running: "Importing users",
        succeeded: "Import finished",
        failed: "Import failed",
        cancelled: "Import cancelled",
    };

    let modal = $state<Modal>();
    let input = $state<HTMLInputElement>();
    let view = $state<"select" | "upload" | "job">("select");
    let file = $state<File | null>(null);
    let jobs = $state<star.ImportJob[]>([]);
    let job = $state<star.ImportJobDetail | null>(null);
    let sourceRead = $state(0);
    let uploaded = $state(0);
    let stopUpload = $state(false);
    let error = $state<string | null>(null);
    let busy = $state(false);

    const uploadProgress = $derived(
        file && file.size > 0 ? Math.min(100, (sourceRead / file.size) * 100) : 0,
    );

    const loadJobs = async () => {
        const result = await star.getImportJobs();
        jobs = "error" in result ? [] : result;
    };

    const show = async (id: string) => {
        const result = await star.getImportJob(id);
        if ("error" in result) {
            error = result.message;
            return;
        }

        const wasActive = job?.id === id && isImportActive(job);
        job = result;
        view = "job";

        if (wasActive && result.status === "succeeded") onfinished();
    };

    export const open = async () => {
        file = null;
        job = null;
        error = null;
        view = "select";
        modal?.open();

        await loadJobs();

        const active = jobs.find((candidate) => candidate.status === "queued" || candidate.status === "running");
        if (active) await show(active.id);
    };

    const pick = (event: Event) => {
        const target = event.currentTarget as HTMLInputElement;
        file = target.files?.[0] ?? null;
        target.value = "";
    };

    const drop = (event: DragEvent) => {
        event.preventDefault();
        file = event.dataTransfer?.files[0] ?? file;
    };

    const upload = async (id: string, source: File) => {
        const counter = { read: 0 };
        let offset = 0;

        for await (const chunk of readUploadChunks(source, 4 * 1024 * 1024, counter)) {
            if (stopUpload) return "cancelled";

            const result = await star.uploadImportChunk(id, offset, chunk);
            if ("error" in result) return result.message;

            offset += chunk.byteLength;
            uploaded = offset;
            sourceRead = counter.read;
        }

        return null;
    };

    const start = async (event: Event) => {
        event.preventDefault();
        if (!file) return;

        const created = await star.createImportJob(file.name);
        if ("error" in created) {
            error = created.message;
            return;
        }

        view = "upload";
        error = null;
        sourceRead = 0;
        uploaded = 0;
        stopUpload = false;

        const failure = await upload(created.id, file).catch((cause) => `The file could not be read: ${String(cause)}`);
        if (failure) {
            await star.cancelImportJob(created.id);
            error = failure === "cancelled" ? null : failure;
            view = "select";
            await loadJobs();
            return;
        }

        const started = await star.startImportJob(created.id);
        if ("error" in started) {
            error = started.message;
            view = "select";
            return;
        }

        await show(created.id);
    };

    const cancel = async () => {
        if (!job) return;

        busy = true;
        const result = await star.cancelImportJob(job.id);
        busy = false;

        if ("error" in result) {
            error = result.message;
            return;
        }

        await show(job.id);
    };

    const downloadFailures = async () => {
        if (!job) return;

        busy = true;
        const result = await star.downloadImportFailures(job.id);
        busy = false;

        if ("error" in result) {
            error = result.message;
            return;
        }

        downloadFile(result, `${job.file_name.replace(/\.(jsonl|ndjson|json)(\.gz)?$/i, "")}-failures.jsonl`);
    };

    const back = async () => {
        job = null;
        file = null;
        error = null;
        view = "select";
        await loadJobs();
    };

    $effect(() => {
        if (view !== "job" || !job || !isImportActive(job)) return;

        const id = job.id;
        const timer = setInterval(() => show(id), 2000);

        return () => clearInterval(timer);
    });

    $effect(() => {
        if (view !== "upload") return;

        const warn = (event: BeforeUnloadEvent) => event.preventDefault();
        window.addEventListener("beforeunload", warn);

        return () => window.removeEventListener("beforeunload", warn);
    });
</script>

{#snippet progressBar(value: number)}
    <div
        class="h-2 overflow-hidden rounded-full bg-background-200"
        role="progressbar"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.floor(value)}
    >
        <div class="h-full bg-primary transition-[width]" style:width="{value}%"></div>
    </div>
{/snippet}

{#snippet stat(label: string, value: number, danger = false)}
    <div class="flex flex-col gap-0.5 bg-background-100 p-3">
        <span class="text-xs text-muted select-none">{label}</span>
        <span class="font-mono text-lg" class:text-danger={danger && value > 0}>{value.toLocaleString()}</span>
    </div>
{/snippet}

<Modal bind:this={modal} button={view !== "upload"} closable={view !== "upload"}>
    {#if view === "select"}
        <form class="flex flex-col gap-6" onsubmit={start}>
            <div class="flex flex-col gap-1 pr-8">
                <h1 class="text-xl font-semibold">Import users</h1>
                <h2 class="text-sm text-muted">
                    Upload a JSON Lines file with one user per line, it is
                    imported in the background
                </h2>
            </div>

            {#if error}
                <Notice tone="danger" icon="circle-x" title="The import could not start.">
                    {error}
                </Notice>
            {/if}

            <button
                type="button"
                class="flex flex-col items-center gap-2 rounded-lg border border-dashed border-background-200 px-4 py-8 text-center transition-colors hover:bg-hover"
                onclick={() => input?.click()}
                ondragover={(event) => event.preventDefault()}
                ondrop={drop}
            >
                <Icon icon="file-upload" class="text-2xl text-muted" />
                {#if file}
                    <span class="max-w-full truncate font-mono text-sm">{file.name}</span>
                    <span class="text-xs text-muted select-none">{formatBytes(file.size)}, click to pick another file</span>
                {:else}
                    <span class="text-sm">Choose or drop a file</span>
                    <span class="text-xs text-muted select-none">.jsonl, .ndjson or .jsonl.gz</span>
                {/if}
            </button>
            <input
                bind:this={input}
                type="file"
                accept=".jsonl,.ndjson,.gz,application/x-ndjson,application/gzip"
                class="hidden"
                onchange={pick}
            />

            <div class="flex flex-col gap-2">
                <span class="text-sm select-none">Line format</span>
                <pre class="overflow-x-auto rounded-lg border border-background-200 bg-background p-3 font-mono text-xs">{IMPORT_EXAMPLE}</pre>
                <p class="text-xs text-muted select-none">
                    Only <span class="font-mono">id</span> and
                    <span class="font-mono">username</span> are required.
                    Password hashes must be argon2id or bcrypt and are upgraded
                    the next time each user signs in.
                </p>
            </div>

            <Notice tone="info" icon="info-circle" title="Existing users are never changed.">
                Rows whose id, username or verified email already exist are
                skipped and listed as failures, so a file can be imported again
                safely.
            </Notice>

            {#if jobs.length > 0}
                <div class="flex flex-col gap-2">
                    <span class="text-sm select-none">Recent imports</span>
                    <ul class="max-h-56 overflow-y-auto overscroll-contain rounded-lg border border-background-200 text-sm">
                        {#each jobs as recent (recent.id)}
                            <li class="border-b border-background-200 last:border-b-0">
                                <button
                                    type="button"
                                    class="flex w-full items-center gap-3 px-3 py-2 text-left transition-colors hover:bg-hover"
                                    onclick={() => show(recent.id)}
                                >
                                    <span class="min-w-0 flex-1">
                                        <span class="block truncate font-mono">{recent.file_name}</span>
                                        <span class="block text-xs text-muted">
                                            {formatTime(new Date(recent.created_at))} &middot;
                                            {recent.imported.toLocaleString()} imported, {recent.failed.toLocaleString()} failed
                                        </span>
                                    </span>
                                    <Badge tone={IMPORT_STATUS_TONES[recent.status]}>
                                        {IMPORT_STATUS_LABELS[recent.status]}
                                    </Badge>
                                </button>
                            </li>
                        {/each}
                    </ul>
                </div>
            {/if}

            <div class="flex items-center justify-end gap-2">
                <Button type="button" variant="secondary" onclick={() => modal?.close()}>
                    Cancel
                </Button>
                <Button type="submit" disabled={!file}>
                    <Icon icon="upload" />
                    Upload and import
                </Button>
            </div>
        </form>
    {:else if view === "upload"}
        <div class="flex flex-col gap-6">
            <div class="flex flex-col gap-1 pr-8">
                <h1 class="text-xl font-semibold">Uploading</h1>
                <h2 class="truncate text-sm text-muted">
                    <span class="font-mono">{file?.name}</span> &middot; keep
                    this tab open until the upload finishes
                </h2>
            </div>

            {@render progressBar(uploadProgress)}

            <p class="text-sm text-muted">
                {formatBytes(sourceRead)} of {formatBytes(file?.size ?? 0)} read,
                {formatBytes(uploaded)} sent after compression. The import
                continues on the server once the upload finishes, even if you
                close this window.
            </p>

            <div class="flex items-center justify-end gap-2">
                <Button variant="secondary" loading={stopUpload} onclick={() => (stopUpload = true)}>
                    Cancel upload
                </Button>
            </div>
        </div>
    {:else if job}
        <div class="flex flex-col gap-6">
            <div class="flex flex-col gap-1 pr-8">
                <h1 class="text-xl font-semibold">{titles[job.status]}</h1>
                <h2 class="truncate text-sm text-muted">
                    <span class="font-mono">{job.file_name}</span> &middot;
                    {formatTime(new Date(job.created_at))}
                </h2>
            </div>

            {@render progressBar(importProgress(job))}

            <div class="grid grid-cols-3 gap-px overflow-hidden rounded-lg border border-background-200 bg-background-200">
                {@render stat("Imported", job.imported)}
                {@render stat("Failed", job.failed, true)}
                {@render stat("Lines read", Math.max(0, job.next_line - 1))}
            </div>

            {#if job.status === "queued" || job.status === "running"}
                <p class="text-sm text-muted">
                    The import runs on the server, you can close this window
                    and check back here later.
                </p>
            {/if}

            {#if job.error_message || error}
                <Notice tone="danger" icon="circle-x" title="Something went wrong.">
                    {job.error_message ?? error}
                </Notice>
            {/if}

            {#if job.failures.length > 0}
                <div class="flex flex-col gap-2">
                    <div class="flex items-center justify-between gap-2">
                        <span class="text-sm font-medium select-none">Failed rows</span>
                        <Button variant="secondary" loading={busy} onclick={downloadFailures}>
                            <Icon icon="download" />
                            Download all
                        </Button>
                    </div>
                    <ul class="max-h-48 overflow-y-auto overscroll-contain rounded-lg border border-background-200 text-xs">
                        {#each job.failures as failure (failure.line)}
                            <li class="flex gap-3 border-b border-background-200 px-3 py-2 last:border-b-0">
                                <span class="shrink-0 font-mono text-muted">L{failure.line}</span>
                                <span class="min-w-0 flex-1">
                                    {#if failure.id}
                                        <span class="font-mono">{failure.id}</span>:
                                    {/if}
                                    {failure.reason}
                                </span>
                            </li>
                        {/each}
                    </ul>
                    {#if job.failed > job.failures.length}
                        <p class="text-xs text-muted select-none">
                            Showing the first {job.failures.length} of
                            {job.failed.toLocaleString()}, download the list for
                            every failure.
                        </p>
                    {/if}
                </div>
            {/if}

            <div class="flex items-center justify-end gap-2">
                {#if isImportActive(job)}
                    <Button variant="secondary" loading={busy} onclick={cancel}>
                        Cancel import
                    </Button>
                {/if}
                <Button variant="secondary" onclick={back}>New import</Button>
                <Button onclick={() => modal?.close()}>Close</Button>
            </div>
        </div>
    {/if}
</Modal>
