// Guided learning tracks for the live squix terminal.
//
// Each step is matched against engine events (commands run at the prompt,
// keys inside TUI programs) and, where it matters, the actual SQLite
// database state, so steps like "update a cell" complete only when the
// row really changed. `showMe` tokens are typed into the terminal for
// the user: {text} is sent verbatim, {key} is a named key.

export interface StepCtx {
  /** Last event fields (command or key). */
  args?: string[];
  code?: number;
  key?: string;
  kind?: string;
  /** Keys since step start, as "kind:key" (e.g. "table:j"). */
  keys: string[];
  /** Single-character keys typed since step start, concatenated. */
  typed: string;
  /** Run a read query against the demo database; returns rows. */
  db(sql: string): unknown[][];
}

export type Token = { text: string } | { key: string };

export interface Step {
  id: string;
  title: string;
  body: string;
  /** The command this step practices, shown as a chip. */
  cmd?: string;
  done: (ctx: StepCtx) => boolean;
  showMe?: Token[];
}

export interface Track {
  id: string;
  title: string;
  blurb: string;
  minutes: number;
  steps: Step[];
}

const ran =
  (name: string, pred?: (args: string[]) => boolean, code = 0) =>
  (c: StepCtx): boolean =>
    c.args?.[0] === name && c.code === code && (!pred || pred(c.args));

const has = (c: StepCtx, kind: string, key: string): boolean =>
  c.keys.includes(`${kind}:${key}`);

const anyKey = (kind: string) => (c: StepCtx): boolean =>
  c.kind === kind && c.key !== undefined;

const type = (text: string): Token[] => [{ text: text + "\r" }];

// Seed values (id, first_name, salary) from example.sql, for detecting
// whether any cell was actually updated and saved, whatever it now holds.
const ORIGINAL_EMPLOYEES: [number, string, number][] = [
  [1, "Michael", 75000],
  [2, "Dwight", 55000],
  [3, "Jim", 48000],
  [4, "Pam", 42000],
  [5, "Angela", 60000],
  [6, "Oscar", 49000],
  [7, "Kevin", 47000],
  [8, "Toby", 53000],
  [9, "Darryl", 52000],
  [10, "Stanley", 48500],
  [11, "Phyllis", 48200],
  [12, "Creed", 48300],
  [13, "Meredith", 42100],
  [14, "Kelly", 42000],
  [15, "Ryan", 41000],
  [16, "Erin", 40000],
  [17, "Andy", 47500],
  [18, "Gabe", 55000],
  [19, "David", 210000],
  [20, "Jan", 175000],
  [21, "Holly", 54000],
  [22, "Todd", 58000],
  [23, "Roy", 36000],
  [24, "Nate", 34000],
  [25, "Hank", 38000],
  [26, "Bob", 62000],
];

const anyCellUpdated = (c: StepCtx): boolean => {
  const rows = c.db("SELECT id, first_name, salary FROM employees ORDER BY id");
  if (rows.length !== ORIGINAL_EMPLOYEES.length) return false;
  return rows.some((r, i) => {
    const [id, name, salary] = ORIGINAL_EMPLOYEES[i];
    return Number(r[0]) !== id || String(r[1]) !== name || Number(r[2]) !== salary;
  });
};

export const tracks: Track[] = [
  {
    id: "first-steps",
    title: "First steps",
    blurb: "Connect to a database, open the explorer, and run a saved query",
    minutes: 5,
    steps: [
      {
        id: "init",
        title: "Connect a database",
        body: "<code>squix init</code> saves a named connection and checks it can ping the database. Run it for the office example SQLite file here. In real use you would pass your own host, user and database.",
        cmd: "squix init example sqlite example.db",
        done: ran("init"),
        showMe: type("squix init example sqlite example.db"),
      },
      {
        id: "status",
        title: "Check your connection",
        body: "That init saved and selected that database as the connection. All the next commands will run against this database.",
        cmd: "squix status",
        done: ran("status"),
        showMe: type("squix status"),
      },
      {
        id: "explore",
        title: "Open the explorer",
        body: "<code>squix explore</code> opens a keyboard driven schema browser, including tables, views and more. Press <kbd>j</kbd> or <kbd>k</kbd> to move once you're in.",
        cmd: "squix explore",
        done: anyKey("explore"),
        showMe: [{ text: "squix explore\r" }, { key: "j" }],
      },
      {
        id: "quit-explorer",
        title: "Leave the explorer",
        body: "Press <kbd>q</kbd> to close the explorer after you get more familiar with it.",
        done: (c) => has(c, "explore", "q"),
        showMe: [{ key: "q" }],
      },
      {
        id: "list",
        title: "List saved queries",
        body: "<code>squix list</code> shows what's stashed in this connection's library, a few queries are preloaded. <code>squix list &lt;term&gt;</code> searches by name.",
        cmd: "squix list",
        done: ran("list"),
        showMe: type("squix list"),
      },
      {
        id: "run-saved",
        title: "Run a saved query",
        body: "<code>squix run departments</code> executes a saved query by name. Navigate in the table using the arrow keys (or hjkl - some vim keybinds will also work) Press <kbd>q</kbd> when you're done.",
        cmd: "squix run departments",
        done: ran("run", (a) => a[1] === "departments"),
        showMe: [{ text: "squix run departments\r" }, { text: "" }, { text: "" }, { key: "q" }],
      },
    ],
  },
  {
    id: "query-library",
    title: "The query stash",
    blurb: "Save queries once, run them by name, and switch between databases",
    minutes: 6,
    steps: [
      {
        id: "add",
        title: "Save a query",
        body: "<code>squix add &lt;name&gt; \"SQL\"</code> stashes a query in the current connection's library.",
        cmd: 'squix add high-earners "SELECT first_name, salary FROM employees WHERE salary>35000"',
        done: ran("add", (a) => a[1] === "high-earners"),
        showMe: type('squix add high-earners "SELECT first_name, salary FROM employees WHERE salary>35000"'),
      },
      {
        id: "list",
        title: "List the library",
        body: "<code>squix list</code> shows saved queries (with ids). <code>squix list &lt;term&gt;</code> searches them.",
        cmd: "squix list",
        done: ran("list"),
        showMe: type("squix list"),
      },
      {
        id: "list-connections",
        title: "List your connections",
        body: "<code>squix ls</code> is the short form of <code>squix list connections</code>. It shows every saved connection, with the current one highlighted.",
        cmd: "squix ls",
        done: ran("ls"),
        showMe: type("squix ls"),
      },
      {
        id: "switch",
        title: "Switch connection",
        body: "<code>squix switch &lt;name&gt;</code> selects a connection as active, so queries run against that database. Switch to <code>example</code> here (you are already on it). Each connection holds its own query library.",
        cmd: "squix switch example",
        done: ran("switch", (a) => a[1] === "example"),
        showMe: type("squix switch example"),
      },
      {
        id: "run-saved",
        title: "Run it by name",
        body: "<code>squix run high-earners</code> executes the saved SQL in the table view. Query names can be auto completed using tab.",
        cmd: "squix run high-earners",
        done: ran("run", (a) => a[1] === "high-earners"),
        showMe: [{ text: "squix run high-earners\r" }, { text: "" }, { text: "" }, { key: "q" }],
      },
      {
        id: "add-param",
        title: "Save a parameterized query",
        body: "A <code>:name</code> placeholder becomes a parameter you supply at run time.",
        cmd: 'squix add earners "SELECT first_name, salary FROM employees WHERE salary>:min"',
        done: ran("add", (a) => a[1] === "earners"),
        showMe: type('squix add earners "SELECT first_name, salary FROM employees WHERE salary>:min"'),
      },
      {
        id: "run-prompted",
        title: "Run it and answer the prompt",
        body: "Run <code>earners</code> with no flag and squix stops to ask for <code>:min</code>, type <code>60000</code> and press enter, then q in the table to finish.",
        cmd: "squix run earners",
        done: ran("run", (a) => a[1] === "earners" && !a.includes("--min")),
        showMe: [{ text: "squix run earners\r" }, { text: "60000" }, { key: "enter" }, { key: "q" }],
      },
      {
        id: "run-flagged",
        title: "Or pass it as a flag",
        body: "Using the same saved query, the flag <code>--min 60000</code> substitutes <code>:min</code> inline before running.",
        cmd: "squix run earners --min 60000",
        done: ran("run", (a) => a.includes("--min")),
        showMe: [{ text: "squix run earners --min 60000\r" }, { text: "" }, { text: "" }, { key: "q" }],
      },
    ],
  },
  {
    id: "table-tui",
    title: "Select queries",
    blurb: "hjkl navigation, search, yank and export",
    minutes: 4,
    steps: [
      {
        id: "open",
        title: "Open a table",
        body: "Run the saved <code>all-employees</code> query (employees ordered by id)",
        cmd: "squix run all-employees",
        done: anyKey("table"),
        showMe: [{ text: "squix run all-employees\r" }, { text: "" }, { key: "j" }],
      },
      {
        id: "move",
        title: "Move with hjkl",
        body: "<kbd>h</kbd><kbd>j</kbd><kbd>k</kbd><kbd>l</kbd> (or arrows) moves cell by cell, <kbd>g</kbd>/<kbd>G</kbd> jumps to first/last row.",
        done: (c) => ["j", "k", "down", "up"].some((k) => has(c, "table", k)),
        showMe: [{ key: "j" }, { key: "j" }, { key: "k" }],
      },
      {
        id: "jump",
        title: "Jump to start and to the end",
        body: "<kbd>G</kbd> goes to the last row, <kbd>g</kbd> back to the first.",
        done: (c) => has(c, "table", "G") && has(c, "table", "g"),
        showMe: [{ key: "G" }, { key: "g" }],
      },
      {
        id: "search",
        title: "Search cells",
        body: "<kbd>/</kbd> searches cell contents; <kbd>n</kbd>/<kbd>N</kbd> cycle matches. Try searching any text, e.g. <code>Michael</code>.",
        done: (c) => {
          const slash = c.keys.indexOf("table:/");
          const enter = c.keys.lastIndexOf("table:enter");
          if (slash < 0 || enter <= slash) return false;
          return c.keys.slice(slash + 1, enter).some((k) => /^table:.$/s.test(k) && k !== "table:/");
        },
        showMe: [{ key: "/" }, { text: "Michael" }, { key: "enter" }],
      },
      {
        id: "yank",
        title: "Yank a cell",
        body: "<kbd>y</kbd> copies the current cell (the footer shows what's selected).",
        done: (c) => has(c, "table", "y"),
        showMe: [{ key: "y" }],
      },
      {
        id: "visual-export",
        title: "Select and export",
        body: "<kbd>v</kbd> starts a visual selection, <kbd>x</kbd> opens the export menu, pick a format letter like <kbd>c</kbd> for CSV.",
        done: (c) =>
          has(c, "table", "v") &&
          has(c, "table", "x") &&
          ["c", "j", "t", "h", "s", "m"].some((k) => has(c, "table", k)),
        showMe: [{ key: "v" }, { key: "j" }, { key: "x" }, { key: "c" }],
      },
      {
        id: "help",
        title: "The help overlay",
        body: "<kbd>H</kbd> opens the full keybinding reference; press <kbd>H</kbd> again to close it, then <kbd>q</kbd> to leave the table.",
        done: (c) => has(c, "table", "H") && has(c, "table", "q"),
        showMe: [{ key: "H" }, { key: "H" }, { key: "q" }],
      },
    ],
  },
  {
    id: "explore",
    title: "Explore the database",
    blurb: "Open the interactive db schema and scroll through tables, views and more",
    minutes: 4,
    steps: [
      {
        id: "open",
        title: "Open the explorer",
        body: "Plain <code>squix explore</code> opens a keyboard-driven schema browser with foldable sections for tables, views and more.",
        cmd: "squix explore",
        done: anyKey("explore"),
        showMe: [{ text: "squix explore\r" }, { text: "" }, { key: "j" }],
      },
      {
        id: "navigate",
        title: "Move around",
        body: "Move with <kbd>j</kbd>/<kbd>k</kbd> or arrows. <kbd>Tab</kbd> folds a section, <kbd>/</kbd> searches inside it, <kbd>c</kbd> shows columns for the selected table.",
        done: (c) =>
          ["j", "k", "down", "up"].some((k) => has(c, "explore", k)),
        showMe: [{ key: "j" }, { key: "j" }, { key: "k" }],
      },
      {
        id: "quit-explorer",
        title: "Leave the explorer",
        body: "Press <kbd>q</kbd> to close the explorer and return to the prompt.",
        done: (c) => has(c, "explore", "q"),
        showMe: [{ key: "q" }],
      },
      {
        id: "explore-table",
        title: "Query a table directly",
        body: "<code>squix explore employees</code> skips the schema explorer and opens the table right away.",
        cmd: "squix explore employees",
        done: anyKey("table"),
        showMe: [{ text: "squix explore employees\r" }, { text: "" }, { key: "j" }],
      },
      {
        id: "quit-table",
        title: "Back to the prompt",
        body: "Press <kbd>q</kbd> to leave the table view.",
        done: ran("explore"),
        showMe: [{ key: "q" }],
      },
    ],
  },
  {
    id: "edit-data",
    title: "Edit data in place",
    blurb: "Update cells and delete rows from the select results",
    minutes: 5,
    steps: [
      {
        id: "open",
        title: "Open employees by id",
        body: "Run this inline (not saved yet, the last step in this track fixes that). It includes <code>id</code> (edits need a primary key), first_name and salary. Start on Michael's row (id 1).",
        cmd: 'squix run "SELECT id, first_name, salary FROM employees ORDER BY id"',
        done: (c) => has(c, "table", "g") || anyKey("table")(c),
        showMe: [
          { text: 'squix run "SELECT id, first_name, salary FROM employees ORDER BY id"\r' },
          { text: "" },
          { key: "g" },
        ],
      },
      {
        id: "update",
        title: "Update a cell with u",
        body: "<kbd>u</kbd> opens the UPDATE statement in an editor (here, squix's built-in one), cursor inside the salary quotes. Press <kbd>Delete</kbd> 5 times to erase <code>75000</code>, type <code>91000</code>, then <kbd>ctrl+s</kbd> to save.",
        done: (c) => anyCellUpdated(c),
        showMe: [
          { key: "l" },
          { key: "l" },
          { key: "u" },
          { key: "delete" },
          { key: "delete" },
          { key: "delete" },
          { key: "delete" },
          { key: "delete" },
          { text: "91000" },
          { key: "ctrl+s" },
        ],
      },
      {
        id: "abort",
        title: "Bail out with ctrl+c",
        body: "Changed your mind? Press <kbd>u</kbd> to open the editor again, then <kbd>ctrl+c</kbd>, it cancels without saving and drops you straight back in the table. Your updated cell stays as you saved it.",
        done: (c) => {
          const openIdx = c.keys.indexOf("table:u");
          const bailIdx = c.keys.lastIndexOf("table:ctrl+c");
          return openIdx >= 0 && bailIdx > openIdx;
        },
        showMe: [{ key: "u" }, { key: "ctrl+c" }],
      },
      {
        id: "delete",
        title: "Delete a row with D",
        body: "<kbd>D</kbd> prepares a DELETE for the current row in the editor. Save it to delete the current row for good, in this demo only; refresh to restore.",
        done: (c) => Number(c.db("SELECT count(*) FROM employees")[0]?.[0] ?? ORIGINAL_EMPLOYEES.length) < ORIGINAL_EMPLOYEES.length,
        showMe: [{ key: "g" }, { key: "D" }, { key: "ctrl+s" }],
      },
      {
        id: "edit-query",
        title: "Edit and re-run with e",
        body: "<kbd>e</kbd> opens the current SQL; saving re-runs it (the table refreshes).",
        done: (c) => {
          const ei = c.keys.indexOf("table:e");
          const si = c.keys.indexOf("table:ctrl+s");
          return ei >= 0 && si > ei;
        },
        showMe: [{ key: "e" }, { key: "ctrl+s" }],
      },
      {
        id: "save-query",
        title: "Save this query with ctrl+s",
        body: "Inline SQL isn't in the library yet. Press <kbd>ctrl+s</kbd> in the table, squix opens the editor asking for a name. Arrow down to the empty last line, type any name you like (e.g. <code>salary-list</code>), and <kbd>ctrl+s</kbd> again to stash it.",
        done: (c) => {
          // Opened the name editor (ctrl+s), typed something, then saved
          // with ctrl+s again. Editor keys arrive as kind "editor", table
          // keys as "table": accept either kind for both ctrl+s presses.
          const isSave = (k: string) => /(^|:)ctrl\+s$/.test(k);
          const openIdx = c.keys.findIndex(isSave);
          if (openIdx < 0) return false;
          let typedAny = false;
          for (let i = openIdx + 1; i < c.keys.length; i++) {
            const k = c.keys[i];
            if (isSave(k)) {
              if (typedAny) return true;
            } else {
              const key = k.split(":")[1];
              if (key && key.length === 1) typedAny = true;
            }
          }
          return false;
        },
        showMe: [
          { key: "ctrl+s" },
          { key: "down" },
          { key: "down" },
          { key: "down" },
          { key: "down" },
          { key: "down" },
          { key: "down" },
          { text: "salary-list" },
          { key: "ctrl+s" },
        ],
      },
      {
        id: "list-saved",
        title: "See it in the library",
        body: "Press <kbd>q</kbd> to leave the table, then run <code>squix list</code> and spot your new query in the library.",
        cmd: "squix list",
        done: ran("list"),
        showMe: [{ key: "q" }, { text: "" }, { text: "squix list\r" }],
      },
    ],
  },
];
