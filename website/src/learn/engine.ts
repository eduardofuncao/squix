// Boots the squix-wasm engine: installs the memfs + SQLite bridge,
// fetches and compiles squix.wasm, wire stdio/events to the page
// terminal, and hands back a tiny input/resize API. Lazily called on
// first expand (and preloaded on hover): the wasm is ~2.7 MB gzipped,
// so the hero stays instant until the visitor asks for the real thing.
import { installMemfs } from "./memfs";
import { initDBBridge, GUEST_HOME } from "./db";

export interface EngineEvent {
  type: string;
  args?: string[];
  code?: number;
  key?: string;
  kind?: string;
}

export interface EngineHandle {
  input(data: string | Uint8Array): void;
  resize(cols: number, rows: number): void;
}

interface BootOptions {
  write(bytes: Uint8Array): void;
  onEvent(ev: EngineEvent): void;
  onProgress(frac: number, label: string): void;
  onCrash(): void;
  size: [number, number];
}

interface Manifest {
  base: string;
  wasm: string;
  wasmBytes: number;
  wasmRawBytes: number;
  wasmHash?: string;
  ref?: string;
}

// Versioned WASM URL: content hash in the query busts any poisoned/stale
// immutable-cache entry for the plain filename (e.g. a cached 404).
const wasmUrl = (m: Manifest) => `${m.base}${m.wasm}?v=${m.wasmHash ?? m.wasmBytes}`;

interface SquixGlobals {
  Go?: new () => {
    importObject: WebAssembly.Imports;
    env: Record<string, string>;
    argv: string[];
    run(instance: WebAssembly.Instance): Promise<void>;
  };
  __squixApi?: { input(data: string | Uint8Array): void; resize(c: number, r: number): void };
  __squixOut?: (bytes: Uint8Array) => void;
  __squixEvent?: (ev: EngineEvent) => void;
  __squixClipboard?: (text: string) => Promise<boolean>;
  __squixDB?: unknown;
  __squixInitialSize?: [number, number];
  __squixNarrow?: boolean;
  onSquixReady?: () => void;
}

const g = globalThis as unknown as SquixGlobals;

const SEED_CONFIG = `current_connection: example
connections:
  example:
    name: example
    db_type: sqlite
    conn_string: ${GUEST_HOME}/example.db
color_scheme: default
default_row_limit: 1000
default_column_width: 15
`;

// Saved queries preloaded into the example connection's library
// (queries/<group>.sql, see squix docs/configuration.md). Names avoid
// colliding with the ones the query-library track teaches adding.
const SEED_QUERIES = `-- @query all-employees
SELECT * FROM employees ORDER BY id;

-- @query employee-salaries
SELECT id, first_name, salary FROM employees ORDER BY id;

-- @query departments
SELECT * FROM departments;

-- @query well-paid
SELECT first_name, salary FROM employees WHERE salary > :min|50000;
`;

let manifestPromise: Promise<Manifest> | null = null;
let wasmPromise: Promise<ArrayBuffer> | null = null;
let bootPromise: Promise<EngineHandle> | null = null;

function fetchManifest(): Promise<Manifest> {
  manifestPromise ??= fetch("/learn/engine.json", { cache: "no-cache" }).then(async (r) => {
    if (!r.ok) throw new Error(`engine.json HTTP ${r.status}`);
    return (await r.json()) as Manifest;
  });
  return manifestPromise;
}

// Download + decompress the squix WASM. Some static servers (astro
// preview/sirv) send .gz with Content-Encoding: gzip, so fetch hands us
// raw wasm; nginx serves the gzipped bytes as-is. Branch on the gzip
// magic instead of assuming either. Always resolves to RAW wasm bytes,
// whichever path (preload or boot) started the download.
async function loadWasm(
  manifest: Manifest,
  opts?: { onProgress: (frac: number, label: string) => void },
): Promise<ArrayBuffer> {
  const resp = await fetch(wasmUrl(manifest));
  if (!resp.ok || !resp.body) throw new Error(`wasm HTTP ${resp.status}`);
  const total = manifest.wasmBytes || Number(resp.headers.get("content-length") || 0);
  const reader = resp.body.getReader();
  const chunks: Uint8Array[] = [];
  let loaded = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    chunks.push(value);
    loaded += value.length;
    if (total > 0) opts?.onProgress(Math.min(0.65, 0.05 + (loaded / total) * 0.6), "downloading squix");
  }
  const size = chunks.reduce((a, c) => a + c.length, 0);
  const all = new Uint8Array(size);
  let off = 0;
  for (const c of chunks) {
    all.set(c, off);
    off += c.length;
  }
  if (all[0] === 0x1f && all[1] === 0x8b) {
    return await new Response(
      new Blob([all as BlobPart]).stream().pipeThrough(new DecompressionStream("gzip")),
    ).arrayBuffer();
  }
  return all.buffer;
}

/** Start (but don't await) downloading the engine bundle. */
export function preloadEngine(): void {
  void fetchManifest()
    .then((m) => {
      wasmPromise ??= loadWasm(m);
      return wasmPromise;
    })
    .catch(() => {
      manifestPromise = null;
      wasmPromise = null;
    });
}

function loadScript(src: string): Promise<void> {
  return new Promise((resolve, reject) => {
    if (g.Go) return resolve();
    const s = document.createElement("script");
    s.src = src;
    s.onload = () => resolve();
    s.onerror = () => reject(new Error(`failed to load ${src}`));
    document.head.appendChild(s);
  });
}

/** Insert \r before \n not already preceded by it (byte-wise, chunk-safe enough). */
function mapNewlinesMarkov(): (bytes: Uint8Array) => Uint8Array {
  let prev = 0;
  return (bytes: Uint8Array) => {
    const out: number[] = [];
    for (const b of bytes) {
      if (b === 0x0a && prev !== 0x0d) out.push(0x0d);
      out.push(b);
      prev = b;
    }
    return Uint8Array.from(out);
  };
}

export function bootEngine(opts: BootOptions): Promise<EngineHandle> {
  bootPromise ??= boot(opts).catch((e: unknown) => {
    bootPromise = null;
    throw e;
  });
  return bootPromise;
}

async function boot(opts: BootOptions): Promise<EngineHandle> {
  const mapNL = mapNewlinesMarkov();
  const write = (bytes: Uint8Array) => opts.write(mapNL(bytes));

  // Filesystem + seed config, before Go starts.
  const memfs = installMemfs((_fd, bytes) => write(bytes));
  memfs.seedFile(`${GUEST_HOME}/.config/squix/config.yaml`, SEED_CONFIG);
  memfs.seedFile(`${GUEST_HOME}/.config/squix/queries/example.sql`, SEED_QUERIES);

  opts.onProgress(0.02, "loading sqlite");
  console.info("[squix-engine] init sqlite bridge");
  const seedP = fetch("/learn/example.sql")
    .then((r) => (r.ok ? r.text() : ""))
    .catch(() => "");
  await initDBBridge(await seedP);
  console.info("[squix-engine] sqlite ready");

  const manifest = await fetchManifest().catch((e) => {
    throw new Error(`engine manifest missing (${e instanceof Error ? e.message : e}), run cmd/squix-wasm/build.sh`);
  });

  opts.onProgress(0.05, "loading squix-wasm");
  await loadScript(`${manifest.base}wasm_exec.js`);
  if (!g.Go) throw new Error("Go runtime missing after wasm_exec.js load");

  wasmPromise ??= loadWasm(manifest, opts);
  const rawBytes = await wasmPromise;
  console.info("[squix-engine] wasm bytes", rawBytes.byteLength);

  opts.onProgress(0.75, "compiling squix");
  const module = await WebAssembly.compile(rawBytes);

  // Bridge globals the Go program calls into.
  g.__squixOut = write;
  g.__squixEvent = (ev) => opts.onEvent(ev);
  g.__squixClipboard = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      return false;
    }
  };
  g.__squixInitialSize = opts.size;
  g.__squixNarrow =
    typeof window !== "undefined" &&
    (window.matchMedia("(pointer: coarse)").matches || window.innerWidth < 640);

  const go = new g.Go();
  go.env = {
    HOME: GUEST_HOME,
    USER: "guest",
    TERM: "xterm-256color",
    COLORTERM: "truecolor",
    CLICOLOR_FORCE: "1",
  };
  go.argv = ["squix"];

  const instance = await WebAssembly.instantiate(module, go.importObject);
  const ready = new Promise<void>((resolve) => {
    g.onSquixReady = () => resolve();
  });
  const runPromise = go.run(instance);
  runPromise.then(
    () => opts.onCrash(),
    () => opts.onCrash(),
  );

  await ready;
  console.info("[squix-engine] ready");
  opts.onProgress(1, "ready");
  const api = g.__squixApi;
  if (!api) throw new Error("engine did not expose __squixApi");
  return {
    input: (d) => api.input(d),
    resize: (c, r) => api.resize(c, r),
  };
}
