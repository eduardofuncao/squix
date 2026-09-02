// In-memory filesystem for the squix-wasm engine.
//
// Go's js/wasm syscall layer talks to a Node-style `fs` global with
// callback APIs (open/read/write/fstat/readdir/…); wasm_exec.js installs
// a stub that fails everything except stdio. This module replaces it
// with a small tree-structured memfs so squix can keep its real on-disk
// config (config.yaml + queries/*.sql) and temp files inside the page.
// Nothing persists beyond the page load: reload = factory reset, which
// is exactly what the live demo wants.

export interface Memfs {
  seedFile(path: string, content: string): void;
}

type Node =
  | { type: "file"; data: Uint8Array; ino: number }
  | { type: "dir"; children: Map<string, Node>; ino: number }
  | { type: "link"; target: string; ino: number };

interface FdEntry {
  node: Node;
  path: string;
  pos: number;
  flags: number;
}

const CWD = "/home/guest";
const O_RDONLY = 0;
const O_WRONLY = 1;
const O_RDWR = 2;
const O_CREAT = 64;
const O_EXCL = 128;
const O_TRUNC = 512;
const O_APPEND = 1024;

type Cb = (...args: unknown[]) => void;

function fsError(code: string, message: string): Error {
  const e = new Error(message) as Error & { code: string };
  e.code = code;
  return e;
}
const enoent = (p: string) => fsError("ENOENT", `no such file or directory, open '${p}'`);
const eisdir = (p: string) => fsError("EISDIR", `illegal operation on a directory, open '${p}'`);
const enotdir = (p: string) => fsError("ENOTDIR", `not a directory, open '${p}'`);
const eexist = (p: string) => fsError("EEXIST", `file already exists, open '${p}'`);

// Normalize to an absolute POSIX path (resolving ., .., duplicate /).
function normalize(p: string): string {
  const abs = p.startsWith("/") ? p : `${CWD}/${p}`;
  const parts: string[] = [];
  for (const seg of abs.split("/")) {
    if (seg === "" || seg === ".") continue;
    if (seg === "..") parts.pop();
    else parts.push(seg);
  }
  return "/" + parts.join("/");
}

let nextIno = 1;
const mkDir = (): Extract<Node, { type: "dir" }> => ({ type: "dir", children: new Map(), ino: nextIno++ });
const mkFile = (data = new Uint8Array(0)): Extract<Node, { type: "file" }> => ({ type: "file", data, ino: nextIno++ });

function statsOf(node: Node) {
  const isDir = node.type === "dir";
  const size =
    node.type === "file" ? node.data.length : node.type === "link" ? node.target.length : 0;
  return {
    dev: 1,
    ino: node.ino,
    // 0100644 regular file, 040755 directory, 0120777 symlink.
    mode: isDir ? 16877 : node.type === "link" ? 41471 : 33188,
    nlink: 1,
    uid: 1000,
    gid: 1000,
    rdev: 0,
    size,
    blksize: 4096,
    blocks: Math.ceil(size / 512),
    atimeMs: 0,
    mtimeMs: 0,
    ctimeMs: 0,
    isDirectory: () => isDir,
    isFile: () => node.type === "file",
    isSymbolicLink: () => node.type === "link",
  };
}

export function installMemfs(onStdio: (fd: number, bytes: Uint8Array) => void): Memfs {
  const root = mkDir();
  const rootDir = root as Extract<Node, { type: "dir" }>;
  const homeDir = mkDir();
  const guestDir = mkDir();
  homeDir.children.set("guest", guestDir);
  rootDir.children.set("home", homeDir);
  rootDir.children.set("tmp", mkDir());

  const fds = new Map<number, FdEntry>();
  let nextFd = 10;

  function lookup(path: string, follow = true): Node | null {
    const abs = normalize(path);
    if (abs === "/") return root;
    const segs = abs.slice(1).split("/");
    let cur: Node = root;
    for (let i = 0; i < segs.length; i++) {
      if (cur.type === "link") {
        const target = normalize(cur.target.startsWith("/") ? cur.target : "/" + segs.slice(0, i).join("/") + "/" + cur.target);
        return lookup(target + (i < segs.length ? "/" + segs.slice(i).join("/") : ""), follow);
      }
      if (cur.type !== "dir") return null;
      const next = cur.children.get(segs[i]);
      if (!next) return null;
      cur = next;
    }
    if (follow && cur.type === "link") {
      const parentPath = abs.slice(0, abs.lastIndexOf("/"));
      const target = cur.target.startsWith("/")
        ? normalize(cur.target)
        : normalize(parentPath + "/" + cur.target);
      return lookup(target, true);
    }
    return cur;
  }

  function lookupParent(path: string): { parent: Extract<Node, { type: "dir" }> | null; name: string } {
    const abs = normalize(path);
    const idx = abs.lastIndexOf("/");
    const parentPath = abs.slice(0, idx) || "/";
    const parent = lookup(parentPath);
    return {
      parent: parent && parent.type === "dir" ? parent : null,
      name: abs.slice(idx + 1),
    };
  }

  function seedFile(path: string, content: string): void {
    const abs = normalize(path);
    const segs = abs.slice(1).split("/");
    let cur = root as Extract<Node, { type: "dir" }>;
    for (let i = 0; i < segs.length - 1; i++) {
      let next = cur.children.get(segs[i]);
      if (!next || next.type !== "dir") {
        next = mkDir();
        cur.children.set(segs[i], next);
      }
      cur = next as Extract<Node, { type: "dir" }>;
    }
    cur.children.set(segs[segs.length - 1], mkFile(new TextEncoder().encode(content)));
  }

  const accMode = (flags: number) => flags & 3;

  const fsImpl = {
    constants: {
      O_RDONLY,
      O_WRONLY,
      O_RDWR,
      O_CREAT,
      O_EXCL,
      O_TRUNC,
      O_APPEND,
      O_DIRECTORY: 65536,
    },
    writeSync(fd: number, buf: Uint8Array): number {
      if (fd === 1 || fd === 2) {
        onStdio(fd, buf);
        return buf.length;
      }
      const e = fds.get(fd);
      if (!e || e.node.type !== "file") return 0;
      writeAt(e, buf, 0, buf.length, null);
      return buf.length;
    },
    write(fd: number, buf: Uint8Array, offset: number, length: number, position: number | null, cb: Cb) {
      if (fd === 1 || fd === 2) {
        onStdio(fd, buf.subarray(offset, offset + length));
        cb(null, length);
        return;
      }
      const e = fds.get(fd);
      if (!e) return cb(fsError("EBADF", "bad file descriptor, write"));
      if (e.node.type === "dir") return cb(eisdir(e.path));
      if (accMode(e.flags) === O_RDONLY) return cb(fsError("EBADF", "bad file descriptor, write"));
      const bytes = buf.subarray(offset, offset + length);
      writeAt(e, bytes, 0, bytes.length, position);
      cb(null, length);
    },
    read(fd: number, buf: Uint8Array, offset: number, length: number, position: number | null, cb: Cb) {
      if (fd === 0) return cb(fsError("ENOSYS", "stdin reads go through the input pipe"));
      const e = fds.get(fd);
      if (!e) return cb(fsError("EBADF", "bad file descriptor, read"));
      if (e.node.type === "dir") return cb(eisdir(e.path));
      if (accMode(e.flags) === O_WRONLY) return cb(fsError("EBADF", "bad file descriptor, read"));
      const file = e.node as Extract<Node, { type: "file" }>;
      const start = position === null ? e.pos : position;
      const n = Math.max(0, Math.min(length, file.data.length - start));
      if (n > 0) buf.set(file.data.subarray(start, start + n), offset);
      if (position === null) e.pos = start + n;
      cb(null, n, buf);
    },
    open(path: string, flags: number, _mode: number, cb: Cb) {
      const abs = normalize(path);
      let node = lookup(abs);
      if (!node) {
        if (!(flags & O_CREAT)) return cb(enoent(abs));
        const { parent, name } = lookupParent(abs);
        if (!parent) return cb(enoent(abs));
        node = mkFile();
        parent.children.set(name, node);
      } else if ((flags & O_CREAT) && (flags & O_EXCL)) {
        return cb(eexist(abs));
      }
      if (node.type === "dir") {
        if (accMode(flags) !== O_RDONLY) return cb(eisdir(abs));
      } else if (flags & O_TRUNC) {
        (node as Extract<Node, { type: "file" }>).data = new Uint8Array(0);
      }
      const fd = nextFd++;
      fds.set(fd, { node, path: abs, pos: 0, flags });
      cb(null, fd);
    },
    close(fd: number, cb: Cb) {
      if (fd >= 3) {
        if (!fds.delete(fd)) return cb(fsError("EBADF", "bad file descriptor, close"));
      }
      cb(null);
    },
    fstat(fd: number, cb: Cb) {
      if (fd === 1 || fd === 2) {
        return cb(null, {
          dev: 1, ino: 0, mode: 8596, nlink: 1, uid: 1000, gid: 1000, rdev: 0, size: 0,
          blksize: 4096, blocks: 0, atimeMs: 0, mtimeMs: 0, ctimeMs: 0,
          isDirectory: () => false,
          isFile: () => false,
          isSymbolicLink: () => false,
        });
      }
      const e = fds.get(fd);
      if (!e) return cb(fsError("EBADF", "bad file descriptor, fstat"));
      cb(null, statsOf(e.node));
    },
    stat(path: string, cb: Cb) {
      const n = lookup(path);
      if (!n) return cb(enoent(normalize(path)));
      cb(null, statsOf(n));
    },
    lstat(path: string, cb: Cb) {
      const n = lookup(path, false);
      if (!n) return cb(enoent(normalize(path)));
      cb(null, statsOf(n));
    },
    readdir(path: string, cb: Cb) {
      const n = lookup(path);
      if (!n) return cb(enoent(normalize(path)));
      if (n.type !== "dir") return cb(enotdir(normalize(path)));
      cb(null, [...n.children.keys()]);
    },
    mkdir(path: string, _mode: number, cb: Cb) {
      const abs = normalize(path);
      if (lookup(abs)) return cb(eexist(abs));
      const { parent, name } = lookupParent(abs);
      if (!parent) return cb(enoent(abs));
      parent.children.set(name, mkDir());
      cb(null);
    },
    rmdir(path: string, cb: Cb) {
      const abs = normalize(path);
      const n = lookup(abs);
      if (!n) return cb(enoent(abs));
      if (n.type !== "dir") return cb(enotdir(abs));
      if (n.children.size > 0) return cb(fsError("ENOTEMPTY", `directory not empty, rmdir '${abs}'`));
      const { parent, name } = lookupParent(abs);
      parent?.children.delete(name);
      cb(null);
    },
    unlink(path: string, cb: Cb) {
      const abs = normalize(path);
      const n = lookup(abs, false);
      if (!n) return cb(enoent(abs));
      if (n.type === "dir") return cb(eisdir(abs));
      const { parent, name } = lookupParent(abs);
      parent?.children.delete(name);
      cb(null);
    },
    rename(from: string, to: string, cb: Cb) {
      const absFrom = normalize(from);
      const absTo = normalize(to);
      const node = lookup(absFrom, false);
      if (!node) return cb(enoent(absFrom));
      const { parent: fromParent, name: fromName } = lookupParent(absFrom);
      const { parent: toParent, name: toName } = lookupParent(absTo);
      if (!toParent) return cb(enoent(absTo));
      toParent.children.set(toName, node);
      fromParent?.children.delete(fromName);
      cb(null);
    },
    truncate(path: string, len: number, cb: Cb) {
      const n = lookup(path);
      if (!n) return cb(enoent(normalize(path)));
      if (n.type !== "file") return cb(eisdir(normalize(path)));
      resizeFile(n, len);
      cb(null);
    },
    ftruncate(fd: number, len: number, cb: Cb) {
      const e = fds.get(fd);
      if (!e || e.node.type !== "file") return cb(fsError("EBADF", "bad file descriptor, ftruncate"));
      resizeFile(e.node, len);
      cb(null);
    },
    fsync(_fd: number, cb: Cb) {
      cb(null);
    },
    chmod(path: string, _mode: number, cb: Cb) {
      if (!lookup(path)) return cb(enoent(normalize(path)));
      cb(null);
    },
    fchmod(fd: number, _mode: number, cb: Cb) {
      if (!fds.has(fd) && fd > 2) return cb(fsError("EBADF", "bad file descriptor, fchmod"));
      cb(null);
    },
    chown(path: string, _uid: number, _gid: number, cb: Cb) {
      if (!lookup(path)) return cb(enoent(normalize(path)));
      cb(null);
    },
    fchown(fd: number, _uid: number, _gid: number, cb: Cb) {
      if (!fds.has(fd) && fd > 2) return cb(fsError("EBADF", "bad file descriptor, fchown"));
      cb(null);
    },
    lchown(path: string, _uid: number, _gid: number, cb: Cb) {
      if (!lookup(path, false)) return cb(enoent(normalize(path)));
      cb(null);
    },
    utimes(path: string, _atime: number, _mtime: number, cb: Cb) {
      if (!lookup(path)) return cb(enoent(normalize(path)));
      cb(null);
    },
    readlink(path: string, cb: Cb) {
      const n = lookup(path, false);
      if (!n) return cb(enoent(normalize(path)));
      if (n.type !== "link") return cb(fsError("EINVAL", `invalid argument, readlink '${normalize(path)}'`));
      cb(null, n.target);
    },
    link(src: string, dst: string, cb: Cb) {
      const n = lookup(src);
      if (!n) return cb(enoent(normalize(src)));
      const { parent, name } = lookupParent(dst);
      if (!parent) return cb(enoent(normalize(dst)));
      const copy: Node =
        n.type === "file"
          ? { type: "file", data: new Uint8Array(n.data), ino: nextIno++ }
          : n;
      parent.children.set(name, copy);
      cb(null);
    },
    symlink(target: string, path: string, cb: Cb) {
      const { parent, name } = lookupParent(path);
      if (!parent) return cb(enoent(normalize(path)));
      parent.children.set(name, { type: "link", target, ino: nextIno++ });
      cb(null);
    },
  };

  function resizeFile(file: Extract<Node, { type: "file" }>, len: number) {
    if (len < file.data.length) {
      file.data = file.data.slice(0, len);
    } else if (len > file.data.length) {
      const grown = new Uint8Array(len);
      grown.set(file.data);
      file.data = grown;
    }
  }

  function writeAt(e: FdEntry, bytes: Uint8Array, offset: number, length: number, position: number | null) {
    const file = e.node as Extract<Node, { type: "file" }>;
    const append = (e.flags & O_APPEND) !== 0;
    const start = position === null ? (append ? file.data.length : e.pos) : position;
    const end = start + length;
    if (end > file.data.length) {
      const grown = new Uint8Array(end);
      grown.set(file.data);
      file.data = grown;
    }
    file.data.set(bytes.subarray(offset, offset + length), start);
    if (position === null) e.pos = end;
  }

  const g = globalThis as Record<string, unknown>;
  g.fs = fsImpl;
  g.path = {
    resolve: (...segs: string[]) => {
      let out = "";
      for (const s of segs) {
        if (s.startsWith("/")) out = s;
        else out = out ? out + "/" + s : s;
      }
      return normalize(out || CWD);
    },
  };
  g.process = {
    env: {},
    pid: 1,
    ppid: 0,
    getuid: () => 1000,
    getgid: () => 1000,
    geteuid: () => 1000,
    getegid: () => 1000,
    getgroups: () => [1000],
    umask: () => 0o022,
    cwd: () => CWD,
    chdir: () => {},
  };

  return { seedFile };
}
