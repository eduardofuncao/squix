// Ambient types for sql.js (ships no TS types) and Vite ?url asset imports.
declare module "sql.js" {
  const initSqlJs: (config?: {
    locateFile?: (file: string) => string;
  }) => Promise<{
    Database: new () => {
      exec(sql: string): { columns: string[]; values: unknown[][] }[];
      prepare(sql: string): {
        bind(values: unknown[]): boolean;
        step(): boolean;
        get(): unknown[];
        getColumnNames(): string[];
        free(): void;
      };
      getRowsModified(): number;
    };
  }>;
  export default initSqlJs;
}

declare module "*.wasm?url" {
  const src: string;
  export default src;
}
