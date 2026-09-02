// Headless smoke test for the squix-wasm engine, mirroring what the
// website page does: install the __squixDB SQLite bridge (sql.js),
// capture stdio, instantiate the Go WASM, then drive the prompt:
//   squix example -> run -f json -> table TUI -> u (editor) -> q
// and assert on captured output, command events, and the database.
//
// Usage:
//   node cmd/squix-wasm/smoke.mjs [engineDir]   (default website/public/learn)
// Requires website/node_modules (sql.js). Exits non-zero on failure.
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import vm from "node:vm";
import zlib from "node:zlib";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, "../..");
const engineDir = process.argv[2] ? path.resolve(process.argv[2]) : path.join(root, "website/public/learn");
const require2 = createRequire(path.join(root, "website/package.json"));

const log = (...a) => console.error(...a);
let failures = 0;
function check(label, cond) {
  log(`${cond ? "ok" : "FAIL"} - ${label}`);
  if (!cond) failures++;
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
async function waitFor(label, fn, timeout = 15000) {
  const t0 = Date.now();
  while (Date.now() - t0 < timeout) {
    if (fn()) return true;
    await sleep(100);
  }
  log(`timeout waiting for: ${label}`);
  return false;
}

// --- environment -------------------------------------------------------
const home = fs.mkdtempSync(path.join(os.tmpdir(), "squix-smoke-"));
process.env.HOME = home;
process.env.TERM = "xterm-256color";
process.env.COLORTERM = "truecolor";
const cfgDir = path.join(home, ".config/squix");
fs.mkdirSync(cfgDir, { recursive: true });
fs.writeFileSync(
  path.join(cfgDir, "config.yaml"),
  "current_connection: example\nconnections:\n  example:\n    name: example\n    db_type: sqlite\n    conn_string: example.db\n",
);
log("HOME=" + home);
process.chdir(home);
globalThis.__squixCwd = home;

// --- captured output ---------------------------------------------------
const captured = { out: "", err: "", tui: "" };
process.on("uncaughtException", (e) => {
  log("UNCAUGHT:", e.message);
  log("ERRTAIL:", captured.err.slice(-3000));
  log("OUTTAIL:", captured.out.slice(-1200));
  process.exit(2);
});
const realFs = fs;
globalThis.fs = Object.create(realFs);
globalThis.fs.write = (fd, buf, offset, length, position, cb) => {
  const bytes = Buffer.from(buf.subarray(offset, offset + length));
  if (fd === 1) captured.out += bytes.toString();
  if (fd === 2) captured.err += bytes.toString();
  return realFs.write(fd, buf, offset, length, position, cb);
};
globalThis.fs.writeSync = (fd, buf) => {
  const bytes = Buffer.from(buf);
  if (fd === 1) captured.out += bytes.toString();
  if (fd === 2) captured.err += bytes.toString();
  return buf.length;
};

// --- SQLite bridge (mirrors website/src/learn/db.ts) -------------------
const initSqlJs = require2("sql.js");
const SQL = await initSqlJs({
  locateFile: (f) => path.join(path.dirname(require2.resolve("sql.js/dist/sql-wasm.js")), f),
});
const dbs = new Map();
const normalizePath = (p) => {
  // Go passes DSNs verbatim ("example.db" from config, absolute path from
  // `squix example`'s filepath.Abs). Resolve relative paths against the
  // same cwd the Go process sees so both collapse onto one Database.
  let s = String(p);
  if (!s.startsWith("/")) s = (globalThis.__squixCwd || "/home/guest") + "/" + s.replace(/^\.\//, "");
  return s;
};
const getDb = (p) => {
  const key = normalizePath(p);
  if (!dbs.has(key)) dbs.set(key, new SQL.Database());
  return dbs.get(key);
};
// Harness-only: find the example DB regardless of key form.
const exampleDb = () => getDb("example.db");
function inferTypes(columns, rows) {
  return columns.map((_, i) => {
    for (const r of rows) {
      const v = r[i];
      if (v !== null && v !== undefined) {
        if (typeof v === "number") return Number.isInteger(v) ? "INTEGER" : "REAL";
        if (v instanceof Uint8Array) return "BLOB";
        return "TEXT";
      }
    }
    return "TEXT";
  });
}
function lastInsert(db) {
  const r = db.exec("SELECT last_insert_rowid() AS id");
  return r[0]?.values[0]?.[0] ?? 0;
}
globalThis.__squixDB = {
  query(p, sql, params = []) {
    const db = getDb(p);
    const stmt = db.prepare(sql);
    try {
      if (params.length) stmt.bind(params);
      const columns = stmt.getColumnNames();
      const rows = [];
      while (stmt.step()) rows.push(stmt.get());
      return { columns, types: inferTypes(columns, rows), rows };
    } finally {
      stmt.free();
    }
  },
  exec(p, sql, params = []) {
    const db = getDb(p);
    const fkOff = () => db.exec("PRAGMA foreign_keys = OFF");
    if (!params.length) {
      db.exec(sql);
      fkOff();
      return { changes: db.getRowsModified(), lastInsertRowid: lastInsert(db) };
    }
    const stmt = db.prepare(sql);
    try {
      stmt.bind(params);
      while (stmt.step()) {}
      const out = { changes: db.getRowsModified(), lastInsertRowid: lastInsert(db) };
      stmt.free();
      fkOff();
      return out;
    } catch (e) {
      stmt.free();
      throw e;
    }
  },
};

// --- terminal sinks ------------------------------------------------------
globalThis.window = globalThis;
globalThis.__squixOut = (arr) => {
  captured.tui += Buffer.from(arr).toString();
};
globalThis.__squixClipboard = () => true;
const events = [];
globalThis.__squixEvent = (ev) => {
  events.push(ev);
  log("event:", JSON.stringify(ev));
};
globalThis.__squixInitialSize = [100, 30];

// --- boot wasm -----------------------------------------------------------
vm.runInThisContext(fs.readFileSync(path.join(engineDir, "wasm_exec.js"), "utf8"), { filename: "wasm_exec.js" });
const wasmBytes = zlib.gunzipSync(fs.readFileSync(path.join(engineDir, "squix.wasm.gz")));
const go = new globalThis.Go();
// wasm_exec defaults env to {}; the browser page sets the same fields.
go.env = { HOME: home, USER: "guest", TERM: "xterm-256color", COLORTERM: "truecolor", CLICOLOR_FORCE: "1" };
go.argv = ["squix"];
let readyResolve;
const readyP = new Promise((r) => (readyResolve = r));
globalThis.onSquixReady = () => readyResolve();
const { instance } = await WebAssembly.instantiate(wasmBytes, go.importObject);
let exited = false;
go.run(instance).then(() => {
  exited = true;
});
await readyP;
const api = globalThis.__squixApi;
check("api exposed", !!api);
const input = (s) => api.input(s);

await waitFor("boot init", () => captured.out.includes("Connection created"));
if (!captured.out.includes("Connection created")) {
  log("DEBUG captured.out len", captured.out.length, JSON.stringify(captured.out.slice(0, 400)));
  log("DEBUG captured.err", JSON.stringify(captured.err.slice(0, 400)));
}

const waitCommand = (name, code = 0) =>
  waitFor(`command ${name} code=${code}`, () =>
    events.some((e) => e.type === "command" && e.args?.[0] === name && e.code === code),
  );

// Bare command words (no `squix` prefix) are rejected, except `clear`,
// the one builtin the demo prompt supports.
input("status\r");
check("bare `status` rejected 127", await waitFor("bare reject", () =>
  events.some((e) => e.type === "command" && e.args?.[0] === "status" && e.code === 127)));
input("ls\r");
check("bare `ls` rejected 127", await waitFor("ls reject", () =>
  events.some((e) => e.type === "command" && e.args?.[0] === "ls" && e.code === 127)));
input("cd /\r");
check("bare `cd` rejected 127", await waitFor("cd reject", () =>
  events.some((e) => e.type === "command" && e.args?.[0] === "cd" && e.code === 127)));
input("clear\r");
check("builtin clear works", await waitFor("clear builtin", () =>
  events.some((e) => e.type === "command" && e.args?.[0] === "clear" && e.code === 0)));
input("frobnicate-xyz\r");
check("unknown bare command 127", await waitFor("unknown reject", () =>
  events.some((e) => e.type === "command" && e.args?.[0] === "frobnicate-xyz" && e.code === 127)));

// 1. squix example (creates the office DB through the bridge driver)
input("squix example\r");
check("example command", await waitCommand("example"));
check("example lands in db", getDb("example.db").exec("SELECT count(*) FROM employees")[0].values[0][0] > 5);

// 2. squix run -f json (plain stdout through fs capture)
captured.out = "";
input('squix run "SELECT first_name, salary FROM employees WHERE salary > 35000 ORDER BY salary DESC" -f json\r');
check("run -f json command", await waitCommand("run"));
await sleep(300);
check("json has Michael/75000", captured.out.includes("Michael") && captured.out.includes("75000"));

// 3. Table TUI + editor update
captured.tui = "";
const salaryBefore = getDb("example.db").exec("SELECT salary FROM employees WHERE id=1")[0].values[0][0];
input('squix run "SELECT id, first_name, salary FROM employees ORDER BY id"\r');
check("table TUI renders", await waitFor("table render", () => captured.tui.includes("salary") && captured.tui.includes("Michael")));
input("j"); // move down
await sleep(300);
input("u"); // open editor on UPDATE statement
check("editor opens", await waitFor("editor open", () => captured.tui.includes("ctrl+s")));
input("\x13"); // ctrl+s save unchanged
await sleep(500);
input("q"); // quit table
check("table run exits 0", await waitFor("run exit event (1)", () =>
  events.filter((e) => e.type === "command" && e.args?.[0] === "run" && e.code === 0).length >= 2));

// 4. Editor actually edits: reopen, delete the old value in the UPDATE,
// type a new salary, save, quit, and verify the database row changed.
await sleep(800); // let the previous TUI's input goroutine fully stop
captured.tui = "";
input('squix run "SELECT id, first_name, salary FROM employees ORDER BY id"\r');
check("table renders again", await waitFor("table render 2", () => captured.tui.includes("salary")));
input("l");
input("l");
input("u");
check("editor opens 2", await waitFor("editor open 2", () => captured.tui.includes("ctrl+s")));
// Cursor sits inside the salary quotes before "75000": forward-delete
// the 5 digits, then type the new value.
for (let i = 0; i < 5; i++) input("\x1b[3~");
await sleep(200);
input("91000");
await sleep(400);
input("\x13"); // ctrl+s
check("editor save updates row", await waitFor("update status", () => captured.tui.includes("Updated")));
input("q");
await sleep(600);
const salaryAfter = getDb("example.db").exec("SELECT salary FROM employees WHERE id=1")[0].values[0][0];
check(`salary1 updated 75000 -> ${salaryAfter}`, salaryAfter === 91000 || salaryAfter === "91000");
check("engine still alive", !exited);

// 4b. Delete flow: reopen table, g (first row), D opens DELETE editor,
// ctrl+s saves and removes the row.
captured.tui = "";
input('squix run "SELECT id, first_name, salary FROM employees ORDER BY id"\r');
check("table renders round3", await waitFor("table render 3", () => captured.tui.includes("salary")));
input("g");
await sleep(300);
input("D");
check("delete editor opens", await waitFor("delete editor", () => captured.tui.includes("DELETE")));
input("\x13"); // ctrl+s
check("delete executes", await waitFor("delete status", () => captured.tui.includes("Deleted")));
input("q");
await sleep(600);
const gone = getDb("example.db").exec("SELECT count(*) FROM employees WHERE id=1")[0].values[0][0];
check(`row id=1 deleted (count=${gone})`, gone === 0);

// 5. Explore: --oneline (plain stdout) then the interactive explorer TUI.
captured.out = "";
input("squix explore --oneline\r");
check("explore --oneline", await waitFor("oneshot explore", () => events.some((e) => e.type === "command" && e.args?.[0] === "explore" && e.code === 0)));
await sleep(300);
check("oneline lists employees", captured.out.includes("employees"));

captured.tui = "";
const exploreEvents = events.filter((e) => e.type === "command" && e.args?.[0] === "explore").length;
input("squix explore\r");
check("explorer TUI renders", await waitFor("explorer render", () => captured.tui.includes("employees") || captured.tui.includes("Tables")));
input("q");
check("explorer exits", await waitFor("explorer quit", () =>
  events.filter((e) => e.type === "command" && e.args?.[0] === "explore").length > exploreEvents));

// 6. REPL shell: banner, a query (opens table TUI), q, then quit.
captured.out = "";
captured.tui = "";
input("squix shell\r");
check("repl banner", await waitFor("repl banner", () => captured.out.includes("squix@")));
input("SELECT count(*) AS n FROM employees;\r");
check("repl query opens table", await waitFor("repl table", () => captured.tui.includes("count")));
await sleep(300);
const outMark = captured.out.length;
input("q"); // quit the table view the REPL opened
check("repl prompt returns", await waitFor("repl prompt again", () =>
  captured.out.slice(outMark).includes("squix@")));
input("quit\r");
check("repl exits", await waitFor("repl quit", () => events.some((e) => e.type === "command" && e.args?.[0] === "shell" && e.code === 0)));
check("engine still alive after repl", !exited);

log(failures === 0 ? "SMOKE PASS" : `SMOKE FAIL (${failures})`);
if (failures > 0) {
  log("DEBUG captured.err tail:", JSON.stringify(captured.err.slice(-1500)));
  log("DEBUG captured.tui tail:", JSON.stringify(captured.tui.slice(-1500)));
  log("DEBUG captured.out tail:", JSON.stringify(captured.out.slice(-800)));
}
process.exit(failures === 0 ? 0 : 1);
