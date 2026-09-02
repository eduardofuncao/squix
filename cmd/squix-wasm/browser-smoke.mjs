// Browser smoke test: drives the real website in headless Chromium over
// the DevTools protocol (no puppeteer dependency).
//
//   node cmd/squix-wasm/smoke.mjs            (Node engine smoke)
//   node cmd/squix-wasm/browser-smoke.mjs     (this file, needs preview server)
//
// Usage: PREVIEW_URL=http://127.0.0.1:4321 node cmd/squix-wasm/browser-smoke.mjs [screenshotPath]
import { spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

const url = process.env.PREVIEW_URL ?? "http://127.0.0.1:4321/";
const shotPath = process.argv[2] ?? "";
const log = (...a) => console.error(...a);
let failures = 0;
const check = (label, cond) => {
  log(`${cond ? "ok" : "FAIL"} - ${label}`);
  if (!cond) failures++;
};
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// --- launch chromium -----------------------------------------------------
const userData = fs.mkdtempSync(path.join(os.tmpdir(), "squix-chrome-"));
const port = 9223;
const chrome = spawn(
  "chromium",
  [
    "--headless=new",
    "--disable-gpu",
    "--no-sandbox",
    `--remote-debugging-port=${port}`,
    `--user-data-dir=${userData}`,
    "--window-size=1400,950",
    "about:blank",
  ],
  { stdio: ["ignore", "ignore", "ignore"] },
);

async function waitJson(url, timeout = 20000) {
  const t0 = Date.now();
  while (Date.now() - t0 < timeout) {
    try {
      const r = await fetch(url);
      if (r.ok) return await r.json();
    } catch {}
    await sleep(300);
  }
  throw new Error("devtools endpoint did not come up");
}
const targets = await waitJson(`http://127.0.0.1:${port}/json/list`);
const wsUrl = targets.find((t) => t.type === "page")?.webSocketDebuggerUrl;
if (!wsUrl) throw new Error("no page target");

const ws = new WebSocket(wsUrl);
await new Promise((res, rej) => {
  ws.onopen = res;
  ws.onerror = rej;
});
let seq = 0;
const pending = new Map();
const consoleLines = [];
ws.onmessage = (m) => {
  const msg = JSON.parse(m.data);
  if (msg.id && pending.has(msg.id)) {
    const { resolve, reject } = pending.get(msg.id);
    pending.delete(msg.id);
    if (msg.error) reject(new Error(JSON.stringify(msg.error)));
    else resolve(msg.result);
  } else if (msg.method === "Runtime.consoleAPICalled") {
    consoleLines.push(msg.params.args.map((a) => a.value ?? a.description ?? "").join(" "));
  } else if (msg.method === "Runtime.exceptionThrown") {
    consoleLines.push("EXC: " + JSON.stringify(msg.params.exceptionDetails?.exception?.description ?? msg.params.exceptionDetails?.text));
  }
};
function send(method, params = {}) {
  const id = ++seq;
  ws.send(JSON.stringify({ id, method, params }));
  return new Promise((resolve, reject) => pending.set(id, { resolve, reject }));
}
async function evalJs(expr) {
  const r = await send("Runtime.evaluate", { expression: expr, returnByValue: true, awaitPromise: true });
  if (r.exceptionDetails) throw new Error("eval failed: " + JSON.stringify(r.exceptionDetails).slice(0, 500));
  return r.result?.value;
}
async function waitFor(label, fn, timeout = 45000) {
  const t0 = Date.now();
  while (Date.now() - t0 < timeout) {
    try {
      if (await fn()) return true;
    } catch {}
    await sleep(400);
  }
  log("timeout waiting for:", label);
  return false;
}

// --- drive the page --------------------------------------------------------
await send("Page.enable");
await send("Runtime.enable");
await send("Page.navigate", { url: `${url}?track=first-steps` });

const progress = () =>
  evalJs(`document.getElementById("demo-progress-label")?.textContent ?? ""`);
check("engine boots", await waitFor("boot", async () => (await evalJs(`!!window.__squixApi`)) === true));
log("progress:", await progress());
log("console:", consoleLines.join(" | ").slice(0, 600));

const stepTitle = () => evalJs(`document.getElementById("step-title")?.textContent ?? ""`);
check("track started at step 1", (await stepTitle()) === "Connect a database");

// Type via the engine API (same path show-me uses). The example DB is
// pre-seeded at boot, so init/status are already reachable.
await evalJs(`window.__squixApi.input("squix init example sqlite example.db\\r")`);
check("init step completes", await waitFor("init step", async () => (await stepTitle()) === "Check your connection"));

await evalJs(`window.__squixApi.input("squix status\\r")`);
check("status step completes", await waitFor("status step", async () => (await stepTitle()) === "Open the explorer"));

// Real key events through xterm: focus the terminal, type squix explore.
await evalJs(`document.querySelector(".xterm-helper-textarea")?.focus()`);
await sleep(200);
const focused = await evalJs(`document.activeElement?.className ?? ""`);
log("activeElement:", focused);
async function typeText(text) {
  for (const ch of text) {
    await send("Input.dispatchKeyEvent", { type: "keyDown", text: ch, key: ch });
    await send("Input.dispatchKeyEvent", { type: "keyUp", key: ch });
    await sleep(50);
  }
  await send("Input.dispatchKeyEvent", { type: "keyDown", key: "Enter", code: "Enter", windowsVirtualKeyCode: 13 });
  await send("Input.dispatchKeyEvent", { type: "keyUp", key: "Enter", code: "Enter", windowsVirtualKeyCode: 13 });
}
await typeText("squix explore");
await sleep(1200);
await send("Input.dispatchKeyEvent", { type: "keyDown", text: "j", key: "j" });
await send("Input.dispatchKeyEvent", { type: "keyUp", key: "j" });
check("explore step completes via keyboard", await waitFor("explore step", async () => (await stepTitle()) === "Leave the explorer"));

// Quit the explorer with q, then finish first-steps via the API.
await send("Input.dispatchKeyEvent", { type: "keyDown", text: "q", key: "q" });
await send("Input.dispatchKeyEvent", { type: "keyUp", key: "q" });
check("quit-explorer step completes", await waitFor("quit step", async () => (await stepTitle()) === "List saved queries"));

await evalJs(`window.__squixApi.input("squix list\\r")`);
check("list step completes", await waitFor("list step", async () => (await stepTitle()) === "Run a saved query"));

await evalJs(`window.__squixApi.input("squix run departments\\r")`);
await sleep(1500);
await evalJs(`document.querySelector(".xterm-helper-textarea")?.focus()`);
await send("Input.dispatchKeyEvent", { type: "keyDown", text: "q", key: "q" });
await send("Input.dispatchKeyEvent", { type: "keyUp", key: "q" });
check("first-steps track completes", await waitFor("track complete", async () => (await stepTitle()).startsWith("Track complete")));


// Edit-data track: real keys through xterm -> table TUI -> editor -> DB.
await evalJs(`document.querySelector('[data-track="edit-data"]')?.click()`);
check("edit-data opens", await waitFor("edit track", async () => (await stepTitle()) === "Open employees by id"));
await evalJs(`window.__squixApi.input('squix run "SELECT id, first_name, salary FROM employees ORDER BY id"\\r')`);
const key = async (k, opts = {}) => {
  const text = k.length === 1 && !opts.modifiers ? { text: k, unmodifiedText: k } : {};
  await send("Input.dispatchKeyEvent", { type: "keyDown", key: k, ...text, ...opts });
  await send("Input.dispatchKeyEvent", { type: "keyUp", key: k, ...opts });
  await sleep(180);
};
const termText = () =>
  evalJs(`(() => { const b = window.__squixTerm?.buffer?.active; if (!b) return ""; const lines = []; for (let i = 0; i < b.length; i++) lines.push(b.getLine(i)?.translateToString(true) ?? ""); return lines.join("\\n"); })()`);
await evalJs(`document.querySelector(".xterm-helper-textarea")?.focus()`);
check("table renders in browser", await waitFor("table text", async () => (await termText()).includes("salary")));
await key("g");
check("update step reached", await waitFor("update step", async () => (await stepTitle()) === "Update a cell with u"));
await key("l");
await key("l");
await key("u");
check("editor opens in browser", await waitFor("editor text", async () => (await termText()).includes("ctrl+s: save")));
for (let i = 0; i < 5; i++) await key("Delete", { code: "Delete", windowsVirtualKeyCode: 46 });
await send("Input.insertText", { text: "91000" });
await sleep(300);
await key("s", { modifiers: 2, code: "KeyS", windowsVirtualKeyCode: 83 }); // ctrl+s
check("update verified against DB", await waitFor("abort step", async () => (await stepTitle()) === "Bail out with ctrl+c", 20000));

// Abort: open the editor again and ctrl+c out without saving.
await key("u");
await sleep(400);
await key("c", { modifiers: 2, code: "KeyC", windowsVirtualKeyCode: 67 }); // ctrl+c
check("abort step completes", await waitFor("delete step", async () => (await stepTitle()) === "Delete a row with D", 20000));

// Delete: g to first row, D opens the DELETE editor, ctrl+s executes.
await key("g");
await key("D");
check("delete editor opens", await waitFor("delete editor text", async () => (await termText()).includes("DELETE")));
await key("s", { modifiers: 2, code: "KeyS", windowsVirtualKeyCode: 83 }); // ctrl+s
check("delete step completes", await waitFor("edit step", async () => (await stepTitle()) === "Edit and re-run with e", 20000));

// Edit query with e, save unchanged to re-run.
await key("e");
check("edit editor opens", await waitFor("edit editor text", async () => (await termText()).includes("ctrl+s: save")));
await key("s", { modifiers: 2, code: "KeyS", windowsVirtualKeyCode: 83 }); // ctrl+s
check("edit-query step completes", await waitFor("save step", async () => (await stepTitle()) === "Save this query with ctrl+s", 20000));

// Save the query: ctrl+s in table opens the name editor; arrow to the
// empty last line, type the name, ctrl+s to stash it.
await key("s", { modifiers: 2, code: "KeyS", windowsVirtualKeyCode: 83 }); // ctrl+s
check("save editor opens", await waitFor("save editor text", async () => (await termText()).includes("Enter the name")));
for (let i = 0; i < 6; i++) await key("ArrowDown", { code: "ArrowDown", windowsVirtualKeyCode: 40 });
await send("Input.insertText", { text: "salary-list" });
await sleep(300);
await key("s", { modifiers: 2, code: "KeyS", windowsVirtualKeyCode: 83 }); // ctrl+s
check("save-query step completes", await waitFor("list step", async () => (await stepTitle()) === "See it in the library", 20000));
await key("q");
await sleep(600);
await evalJs(`window.__squixApi.input("squix list\\r")`);
check("list-saved step completes", await waitFor("track complete", async () => (await stepTitle()).startsWith("Track complete"), 20000));

// Query library: add/list/run, then a parameterized query, first with
// the prompt (type the param), then with the --min flag.
await evalJs(`document.querySelector('[data-track="query-library"]')?.click()`);
check("library opens", await waitFor("library track", async () => (await stepTitle()) === "Save a query"));
await evalJs(`window.__squixApi.input('squix add high-earners "SELECT first_name, salary FROM employees WHERE salary>35000"\\r')`);
check("add step completes", await waitFor("list step", async () => (await stepTitle()) === "List the library"));
await evalJs(`window.__squixApi.input("squix list\\r")`);
check("list step completes", await waitFor("ls step", async () => (await stepTitle()) === "List your connections"));
await evalJs(`window.__squixApi.input("squix ls\\r")`);
check("ls step completes", await waitFor("switch step", async () => (await stepTitle()) === "Switch connection"));
await evalJs(`window.__squixApi.input("squix switch example\\r")`);
check("switch step completes", await waitFor("run saved step", async () => (await stepTitle()) === "Run it by name"));
await evalJs(`window.__squixApi.input("squix run high-earners\\r")`);
await sleep(1500);
await evalJs(`document.querySelector(".xterm-helper-textarea")?.focus()`);
await key("q");
check("run-saved step completes", await waitFor("add-param step", async () => (await stepTitle()) === "Save a parameterized query", 20000));
await evalJs(`window.__squixApi.input('squix add earners "SELECT first_name, salary FROM employees WHERE salary>:min"\\r')`);
check("add-param step completes", await waitFor("prompted step", async () => (await stepTitle()) === "Run it and answer the prompt"));
await evalJs(`window.__squixApi.input("squix run earners\\r")`);
check("param prompt opens", await waitFor("param prompt", async () => (await termText()).includes("Enter runtime params") || (await termText()).includes(":min")));
await evalJs(`document.querySelector(".xterm-helper-textarea")?.focus()`);
await sleep(300);
await typeText("60000");
await sleep(1200);
await key("q");
check("prompted run completes", await waitFor("flagged step", async () => (await stepTitle()) === "Or pass it as a flag", 20000));
await evalJs(`window.__squixApi.input("squix run earners --min 60000\\r")`);
await sleep(1500);
await evalJs(`document.querySelector(".xterm-helper-textarea")?.focus()`);
await key("q");
check("flagged run completes", await waitFor("track complete", async () => (await stepTitle()).startsWith("Track complete"), 20000));


if (shotPath) {
  const shot = await send("Page.captureScreenshot", { format: "png" });
  fs.writeFileSync(shotPath, Buffer.from(shot.data, "base64"));
  log("screenshot:", shotPath);
}

log("console tail:", consoleLines.slice(-8).join(" | ").slice(0, 800));
log(failures === 0 ? "BROWSER SMOKE PASS" : `BROWSER SMOKE FAIL (${failures})`);
ws.close();
chrome.kill("SIGKILL");
process.exit(failures === 0 ? 0 : 1);
