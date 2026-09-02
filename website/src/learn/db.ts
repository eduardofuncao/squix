// SQLite engine bridge for the squix-wasm driver (see cmd/squix/sqlite_js.go).
//
// Real SQLite (the canonical C amalgamation via sql.js) runs in the page;
// the Go side forwards every statement here synchronously. One Database
// per DSN path, normalized so config's relative "example.db" and
// `squix example`'s absolute path land on the same instance.
import initSqlJs from "sql.js";
import wasmUrl from "sql.js/dist/sql-wasm.wasm?url";

type SqlDatabase = InstanceType<
  Awaited<ReturnType<typeof initSqlJs>>["Database"]
>;
type SqlStatement = ReturnType<SqlDatabase["prepare"]>;

export const GUEST_HOME = "/home/guest";
const dbs = new Map<string, SqlDatabase>();
let SQL: Awaited<ReturnType<typeof initSqlJs>> | null = null;

function normalizePath(p: string): string {
  let s = String(p);
  if (!s.startsWith("/")) s = `${GUEST_HOME}/${s.replace(/^\.\//, "")}`;
  const parts: string[] = [];
  for (const seg of s.split("/")) {
    if (seg === "" || seg === ".") continue;
    if (seg === "..") parts.pop();
    else parts.push(seg);
  }
  return "/" + parts.join("/");
}

export function getDb(path: string): SqlDatabase {
  if (!SQL) throw new Error("sql.js not initialized");
  const key = normalizePath(path);
  let db = dbs.get(key);
  if (!db) {
    db = new SQL.Database();
    dbs.set(key, db);
  }
  return db;
}

function inferTypes(columns: string[], rows: unknown[][]): string[] {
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

function lastInsertRowid(db: SqlDatabase): number {
  const r = db.exec("SELECT last_insert_rowid() AS id");
  const v = r[0]?.values[0]?.[0];
  return typeof v === "number" ? v : 0;
}

export interface QueryResult {
  columns: string[];
  types: string[];
  rows: unknown[][];
}

export function bridgeQuery(path: string, sql: string, params: unknown[] = []): QueryResult {
  const db = getDb(path);
  const stmt: SqlStatement = db.prepare(sql);
  try {
    if (params.length) stmt.bind(params);
    const columns = stmt.getColumnNames();
    const rows: unknown[][] = [];
    while (stmt.step()) rows.push(stmt.get());
    return { columns, types: inferTypes(columns, rows), rows };
  } finally {
    stmt.free();
  }
}

export function bridgeExec(
  path: string,
  sql: string,
  params: unknown[] = [],
): { changes: number; lastInsertRowid: number } {
  const db = getDb(path);
  // Native squix connections (modernc) default to foreign_keys OFF per
  // connection; the seed/example scripts turn it ON for their own
  // session. sql.js is one persistent connection, so reset it after
  // every exec to match native delete/update semantics.
  const fkOff = () => db.exec("PRAGMA foreign_keys = OFF");
  if (!params.length) {
    db.exec(sql);
    fkOff();
    return { changes: db.getRowsModified(), lastInsertRowid: lastInsertRowid(db) };
  }
  const stmt: SqlStatement = db.prepare(sql);
  try {
    stmt.bind(params);
    while (stmt.step()) {}
    const out = { changes: db.getRowsModified(), lastInsertRowid: lastInsertRowid(db) };
    stmt.free();
    fkOff();
    return out;
  } catch (e) {
    stmt.free();
    throw e;
  }
}

/** Run a read query against a bridge DB (learn-track verification). */
export function queryDb(path: string, sql: string): unknown[][] {
  return bridgeQuery(path, sql).rows;
}

/** Initialize sql.js, install window.__squixDB for the Go driver, and
 *  optionally seed the example database (the `squix example` office DB)
 *  so every track works from a cold start. */
export async function initDBBridge(seedSql = ""): Promise<void> {
  SQL = await initSqlJs({ locateFile: () => wasmUrl });
  (globalThis as Record<string, unknown>).__squixDB = {
    query: bridgeQuery,
    exec: bridgeExec,
  };
  if (seedSql.trim()) {
    try {
      const db = getDb("example.db");
      db.exec(seedSql);
      db.exec("PRAGMA foreign_keys = OFF");
    } catch (e) {
      console.warn("[squix] example DB seed failed", e);
    }
  }
}
