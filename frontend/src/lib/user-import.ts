import type { BadgeTone } from "@/components/badge.svelte";
import type { ImportJob, ImportStatus } from "@/star";

export const IMPORT_EXAMPLE = JSON.stringify({
  id: "usr_1a2b3c",
  username: "jane.doe",
  first_name: "Jane",
  last_name: "Doe",
  birthday: "1994-08-21",
  emails: [{ email: "jane@example.com", verified: true, primary: true }],
  password_hash: "$argon2id$v=19$m=65536,t=3,p=4$...",
  password_change_required: false,
  created_at: "2021-03-14T15:09:26Z",
});

export const IMPORT_STATUS_LABELS: Record<ImportStatus, string> = {
  uploading: "Uploading",
  queued: "Queued",
  running: "Importing",
  succeeded: "Finished",
  failed: "Failed",
  cancelled: "Cancelled",
};

export const IMPORT_STATUS_TONES: Record<ImportStatus, BadgeTone> = {
  uploading: "info",
  queued: "info",
  running: "info",
  succeeded: "success",
  failed: "danger",
  cancelled: "warning",
};

export const isImportActive = (job: ImportJob) =>
  job.status === "uploading" ||
  job.status === "queued" ||
  job.status === "running";

export const importProgress = (job: ImportJob) => {
  if (job.status === "succeeded") return 100;
  if (job.uploaded_bytes === 0) return 0;

  return Math.min(100, (job.bytes_read / job.uploaded_bytes) * 100);
};

const isGzip = (file: File) =>
  file.type === "application/gzip" || file.name.toLowerCase().endsWith(".gz");

const countBytes = (counter: { read: number }) =>
  new TransformStream<Uint8Array<ArrayBuffer>, Uint8Array<ArrayBuffer>>({
    transform(chunk, controller) {
      counter.read += chunk.byteLength;
      controller.enqueue(chunk);
    },
  });

const compressed = (file: File, counter: { read: number }) => {
  const counted = file.stream().pipeThrough(countBytes(counter));
  if (isGzip(file)) return counted;

  return counted.pipeThrough(new CompressionStream("gzip"));
};

export async function* readUploadChunks(
  file: File,
  size: number,
  counter: { read: number },
) {
  const reader = compressed(file, counter).getReader();
  let buffer = new Uint8Array(size);
  let filled = 0;

  while (true) {
    const { value, done } = await reader.read();
    if (done) break;

    let offset = 0;
    while (offset < value.byteLength) {
      const taken = Math.min(size - filled, value.byteLength - offset);
      buffer.set(value.subarray(offset, offset + taken), filled);

      filled += taken;
      offset += taken;

      if (filled === size) {
        yield buffer;
        buffer = new Uint8Array(size);
        filled = 0;
      }
    }
  }

  if (filled > 0) yield buffer.slice(0, filled);
}
