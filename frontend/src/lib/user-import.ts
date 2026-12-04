export type ImportProblem = {
  line: number;
  id: string;
  reason: string;
};

export type ImportBatch = {
  rows: unknown[];
  lines: number[];
  invalid: ImportProblem[];
  bytesRead: number;
  lastLine: number;
};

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

const isGzip = (file: File) =>
  file.type === "application/gzip" || file.name.toLowerCase().endsWith(".gz");

const countBytes = (counter: { read: number }) =>
  new TransformStream<Uint8Array<ArrayBuffer>, BufferSource>({
    transform(chunk, controller) {
      counter.read += chunk.byteLength;
      controller.enqueue(chunk);
    },
  });

const openText = (file: File, counter: { read: number }) => {
  const counted = file.stream().pipeThrough(countBytes(counter));
  const decompressed: ReadableStream<BufferSource> = isGzip(file)
    ? counted.pipeThrough(new DecompressionStream("gzip"))
    : counted;

  return decompressed.pipeThrough(new TextDecoderStream());
};

async function* readLines(stream: ReadableStream<string>) {
  const reader = stream.getReader();
  let buffer = "";

  while (true) {
    const { value, done } = await reader.read();
    if (done) break;

    buffer += value;
    const lines = buffer.split("\n");
    buffer = lines.pop() ?? "";

    yield* lines;
  }

  if (buffer.length > 0) yield buffer;
}

const emptyBatch = (): ImportBatch => ({
  rows: [],
  lines: [],
  invalid: [],
  bytesRead: 0,
  lastLine: 0,
});

export async function* readImportBatches(
  file: File,
  size: number,
  startLine = 1,
) {
  const counter = { read: 0 };
  const encoder = new TextEncoder();
  const gzip = isGzip(file);
  let consumed = 0;
  let batch = emptyBatch();
  let line = 0;

  const position = () => (gzip ? counter.read : consumed);

  for await (const text of readLines(openText(file, counter))) {
    line++;
    consumed += encoder.encode(text).byteLength + 1;

    const trimmed = text.trim();
    if (line < startLine || trimmed.length === 0) continue;

    try {
      batch.rows.push(JSON.parse(trimmed));
      batch.lines.push(line);
    } catch {
      batch.invalid.push({ line, id: "", reason: "line is not valid JSON" });
    }

    if (batch.rows.length >= size) {
      batch.bytesRead = position();
      batch.lastLine = line;
      yield batch;
      batch = emptyBatch();
    }
  }

  batch.bytesRead = position();
  batch.lastLine = line;
  if (batch.rows.length > 0 || batch.invalid.length > 0) yield batch;
}

export const problemsFile = (problems: ImportProblem[]) => {
  const lines = problems.map((problem) => JSON.stringify(problem));
  return new Blob([lines.join("\n") + "\n"], { type: "application/x-ndjson" });
};
