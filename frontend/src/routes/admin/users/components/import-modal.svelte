<script lang="ts">
    import { formatBytes } from "@/backups";
    import Button from "@/components/button.svelte";
    import Icon from "@/components/icon.svelte";
    import Modal from "@/components/modal.svelte";
    import Notice from "@/components/notice.svelte";
    import * as star from "@/star";
    import {
        IMPORT_EXAMPLE,
        problemsFile,
        readImportBatches,
        type ImportBatch,
        type ImportProblem,
    } from "@/user-import";
    import { downloadFile } from "@/utils";

    const {
        onfinished,
    }: {
        onfinished: () => void;
    } = $props();

    let modal = $state<Modal>();
    let input = $state<HTMLInputElement>();
    let file = $state<File | null>(null);
    let stage = $state<"select" | "running" | "stopped" | "finished">("select");
    let bytesRead = $state(0);
    let imported = $state(0);
    let failed = $state(0);
    let problems = $state.raw<ImportProblem[]>([]);
    let nextLine = $state(1);
    let error = $state<string | null>(null);
    let stopRequested = $state(false);

    const progress = $derived(
        file && file.size > 0 ? Math.min(100, (bytesRead / file.size) * 100) : 0,
    );

    export const open = () => {
        file = null;
        stage = "select";
        reset();
        modal?.open();
    };

    const reset = () => {
        bytesRead = 0;
        imported = 0;
        failed = 0;
        problems = [];
        nextLine = 1;
        error = null;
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

    const wait = (ms: number) => new Promise((done) => setTimeout(done, ms));

    const upload = async (batch: ImportBatch) => {
        for (let attempt = 1; ; attempt++) {
            const result = await star.importUsers(batch.rows);
            const retryable =
                "error" in result &&
                (result.status === 0 || result.status === 429 || result.status >= 500);

            if (!retryable || attempt >= 4) return result;

            await wait(attempt * 2000);
        }
    };

    const record = (batch: ImportBatch, result: star.ImportResult) => {
        const rejected = result.failed.map((failure) => ({
            line: batch.lines[failure.index],
            id: failure.id,
            reason: failure.reason,
        }));

        const merged = [...batch.invalid, ...rejected].sort((a, b) => a.line - b.line);

        imported += result.imported;
        failed += merged.length;
        problems = problems.concat(merged);
        bytesRead = batch.bytesRead;
        nextLine = batch.lastLine + 1;
    };

    const run = async () => {
        if (!file) return;

        stage = "running";
        error = null;
        stopRequested = false;

        try {
            for await (const batch of readImportBatches(file, 1000, nextLine)) {
                if (batch.rows.length === 0) {
                    record(batch, { imported: 0, failed: [] });
                    continue;
                }

                const result = await upload(batch);
                if ("error" in result) {
                    error = result.message;
                    stage = "stopped";
                    return;
                }

                record(batch, result);

                if (stopRequested) {
                    stage = "stopped";
                    return;
                }
            }
        } catch (cause) {
            error = `The file could not be read: ${String(cause)}`;
            stage = "stopped";
            return;
        }

        bytesRead = file.size;
        stage = "finished";
        onfinished();
    };

    const start = (event: Event) => {
        event.preventDefault();
        reset();
        run();
    };

    const downloadProblems = () => {
        const name = file?.name.replace(/\.(jsonl|ndjson|json)(\.gz)?$/i, "") ?? "users";
        downloadFile(problemsFile(problems), `${name}-failures.jsonl`);
    };

    $effect(() => {
        if (stage !== "running") return;

        const warn = (event: BeforeUnloadEvent) => event.preventDefault();
        window.addEventListener("beforeunload", warn);

        return () => window.removeEventListener("beforeunload", warn);
    });
</script>

{#snippet summary()}
    <div class="grid grid-cols-3 gap-px overflow-hidden rounded-lg border border-background-200 bg-background-200">
        <div class="flex flex-col gap-0.5 bg-background-100 p-3">
            <span class="text-xs text-muted select-none">Imported</span>
            <span class="font-mono text-lg">{imported.toLocaleString()}</span>
        </div>
        <div class="flex flex-col gap-0.5 bg-background-100 p-3">
            <span class="text-xs text-muted select-none">Failed</span>
            <span class="font-mono text-lg" class:text-danger={failed > 0}>
                {failed.toLocaleString()}
            </span>
        </div>
        <div class="flex flex-col gap-0.5 bg-background-100 p-3">
            <span class="text-xs text-muted select-none">Lines read</span>
            <span class="font-mono text-lg">{(nextLine - 1).toLocaleString()}</span>
        </div>
    </div>
{/snippet}

{#snippet problemList()}
    {#if problems.length > 0}
        <div class="flex flex-col gap-2">
            <div class="flex items-center justify-between gap-2">
                <span class="text-sm font-medium select-none">Failed rows</span>
                <Button variant="secondary" onclick={downloadProblems}>
                    <Icon icon="download" />
                    Download all
                </Button>
            </div>
            <ul class="max-h-48 overflow-y-auto overscroll-contain rounded-lg border border-background-200 text-xs">
                {#each problems.slice(0, 50) as problem (problem.line)}
                    <li class="flex gap-3 border-b border-background-200 px-3 py-2 last:border-b-0">
                        <span class="shrink-0 font-mono text-muted">L{problem.line}</span>
                        <span class="min-w-0 flex-1">
                            {#if problem.id}
                                <span class="font-mono">{problem.id}</span>:
                            {/if}
                            {problem.reason}
                        </span>
                    </li>
                {/each}
            </ul>
            {#if problems.length > 50}
                <p class="text-xs text-muted select-none">
                    Showing the first 50 of {problems.length.toLocaleString()}, download the list for every failure.
                </p>
            {/if}
        </div>
    {/if}
{/snippet}

<Modal bind:this={modal} button={stage !== "running"} closable={stage !== "running"}>
    {#if stage === "select"}
        <form class="flex flex-col gap-6" onsubmit={start}>
            <div class="flex flex-col gap-1 pr-8">
                <h1 class="text-xl font-semibold">Import users</h1>
                <h2 class="text-sm text-muted">
                    Upload a JSON Lines file with one user per line, gzip
                    compressed files are supported
                </h2>
            </div>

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
                skipped and listed as failures, so an interrupted import can be
                run again safely.
            </Notice>

            <div class="flex items-center justify-end gap-2">
                <Button type="button" variant="secondary" onclick={() => modal?.close()}>
                    Cancel
                </Button>
                <Button type="submit" disabled={!file}>
                    <Icon icon="upload" />
                    Start import
                </Button>
            </div>
        </form>
    {:else}
        <div class="flex flex-col gap-6">
            <div class="flex flex-col gap-1 pr-8">
                <h1 class="text-xl font-semibold">
                    {#if stage === "running"}
                        Importing users
                    {:else if stage === "stopped"}
                        Import paused
                    {:else}
                        Import finished
                    {/if}
                </h1>
                <h2 class="truncate text-sm text-muted">
                    <span class="font-mono">{file?.name}</span>
                    {#if stage === "running"}
                        &middot; keep this tab open until it finishes
                    {/if}
                </h2>
            </div>

            <div
                class="h-2 overflow-hidden rounded-full bg-background-200"
                role="progressbar"
                aria-valuemin={0}
                aria-valuemax={100}
                aria-valuenow={Math.floor(progress)}
            >
                <div class="h-full bg-primary transition-[width]" style:width="{progress}%"></div>
            </div>

            {@render summary()}

            {#if error}
                <Notice tone="danger" icon="circle-x" title="The import stopped.">
                    {error}. Resuming continues from line {nextLine.toLocaleString()}.
                </Notice>
            {/if}

            {@render problemList()}

            <div class="flex items-center justify-end gap-2">
                {#if stage === "running"}
                    <Button variant="secondary" loading={stopRequested} onclick={() => (stopRequested = true)}>
                        Pause
                    </Button>
                {:else if stage === "stopped"}
                    <Button variant="secondary" onclick={() => modal?.close()}>Close</Button>
                    <Button onclick={run}>
                        <Icon icon="player-play" />
                        Resume
                    </Button>
                {:else}
                    <Button onclick={() => modal?.close()}>Done</Button>
                {/if}
            </div>
        </div>
    {/if}
</Modal>
