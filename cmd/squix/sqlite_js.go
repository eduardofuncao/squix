//go:build js && wasm

package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"syscall/js"
	"time"
)

// This file registers the "sqlite" database/sql driver for the browser
// build. modernc.org/sqlite has no js/wasm target, so instead of linking
// SQLite into the Go program, each statement is forwarded synchronously
// to a real SQLite engine running in the page (window.__squixDB, backed
// by sql.js, the canonical SQLite C amalgamation compiled to WASM).
// Squix's SQLiteConnection code is untouched: it opens "sqlite" by name
// exactly as on native builds, one JS Database per DSN path.
//
// JS contract (window.__squixDB):
//
//	query(path, sql, params) -> {columns: string[], types: string[], rows: any[][]}
//	exec(path, sql, params)  -> {changes: number, lastInsertRowid: number}
//
// params are JSON-ish values (string | number | null). Values coming
// back are string | number | null | Uint8Array.

func init() {
	sql.Register("sqlite", &bridgeDriver{})
}

type bridgeDriver struct{}

func (d *bridgeDriver) Open(name string) (driver.Conn, error) {
	return &bridgeConn{path: name}, nil
}

type bridgeConn struct{ path string }

func (c *bridgeConn) Prepare(query string) (driver.Stmt, error) {
	return &bridgeStmt{conn: c, query: query}, nil
}

func (c *bridgeConn) Close() error { return nil }

func (c *bridgeConn) Begin() (driver.Tx, error) {
	if _, err := c.execJS("BEGIN", nil); err != nil {
		return nil, err
	}
	return &bridgeTx{conn: c}, nil
}

func (c *bridgeConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	return c.Begin()
}

// Ping implements driver.Pinger.
func (c *bridgeConn) Ping(ctx context.Context) error {
	_, err := c.queryJS("SELECT 1", nil)
	return err
}

// ExecContext implements driver.ExecerContext.
func (c *bridgeConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	vals := make([]driver.Value, len(args))
	for i, a := range args {
		vals[i] = a.Value
	}
	return c.execJS(query, vals)
}

// QueryContext implements driver.QueryerContext.
func (c *bridgeConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	vals := make([]driver.Value, len(args))
	for i, a := range args {
		vals[i] = a.Value
	}
	return c.queryJS(query, vals)
}

type bridgeTx struct{ conn *bridgeConn }

func (t *bridgeTx) Commit() error   { _, err := t.conn.execJS("COMMIT", nil); return err }
func (t *bridgeTx) Rollback() error { _, err := t.conn.execJS("ROLLBACK", nil); return err }

type bridgeStmt struct {
	conn  *bridgeConn
	query string
}

func (s *bridgeStmt) Close() error { return nil }

func (s *bridgeStmt) NumInput() int { return -1 }

func (s *bridgeStmt) Exec(args []driver.Value) (driver.Result, error) {
	return s.conn.execJS(s.query, args)
}

func (s *bridgeStmt) Query(args []driver.Value) (driver.Rows, error) {
	return s.conn.queryJS(s.query, args)
}

type bridgeResult struct {
	changes         int64
	lastInsertRowid int64
}

func (r bridgeResult) LastInsertId() (int64, error) { return r.lastInsertRowid, nil }
func (r bridgeResult) RowsAffected() (int64, error) { return r.changes, nil }

type bridgeRows struct {
	columns []string
	types   []string
	rows    [][]driver.Value
	pos     int
}

func (r *bridgeRows) Columns() []string { return r.columns }

func (r *bridgeRows) Close() error { return nil }

// ColumnTypeDatabaseTypeName implements driver.RowsColumnTypeDatabaseTypeName.
func (r *bridgeRows) ColumnTypeDatabaseTypeName(index int) string {
	if index >= 0 && index < len(r.types) {
		return r.types[index]
	}
	return "TEXT"
}

func (r *bridgeRows) Next(dest []driver.Value) error {
	if r.pos >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.pos])
	r.pos++
	return nil
}

// --- JS bridge plumbing ---

func (c *bridgeConn) dbObject() (js.Value, error) {
	db := js.Global().Get("__squixDB")
	if !db.Truthy() {
		return js.Null(), fmt.Errorf("squix: __squixDB bridge not installed")
	}
	return db, nil
}

// callJS invokes fn, converting JS exceptions into Go errors.
func callJS(this js.Value, fn js.Value, args ...js.Value) (out js.Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			if jerr, ok := r.(js.Error); ok {
				err = fmt.Errorf("%s", jerr.Value.Get("message").String())
				out = js.Null()
				return
			}
			err = fmt.Errorf("%v", r)
			out = js.Null()
		}
	}()
	anyArgs := make([]any, len(args))
	for i, a := range args {
		anyArgs[i] = a
	}
	// Invoke calls the function value; `this` binding is unused because
	// the page-side handlers are closures, not methods relying on this.
	out = fn.Invoke(anyArgs...)
	return out, nil
}

func paramsToJS(args []driver.Value) js.Value {
	arr := js.Global().Get("Array").New()
	for i, a := range args {
		arr.SetIndex(i, valueToJS(a))
	}
	return arr
}

func valueToJS(v driver.Value) js.Value {
	switch v := v.(type) {
	case nil:
		return js.Null()
	case string:
		return js.ValueOf(v)
	case []byte:
		return js.ValueOf(string(v))
	case int64:
		return js.ValueOf(float64(v))
	case float64:
		return js.ValueOf(v)
	case bool:
		if v {
			return js.ValueOf(1)
		}
		return js.ValueOf(0)
	case time.Time:
		return js.ValueOf(v.Format(time.RFC3339Nano))
	default:
		return js.ValueOf(fmt.Sprintf("%v", v))
	}
}

func jsToValue(v js.Value) driver.Value {
	if v.IsNull() || v.IsUndefined() {
		return nil
	}
	switch v.Type() {
	case js.TypeString:
		return v.String()
	case js.TypeNumber:
		f := v.Float()
		if f == float64(int64(f)) {
			return int64(f)
		}
		return f
	case js.TypeBoolean:
		if v.Bool() {
			return int64(1)
		}
		return int64(0)
	case js.TypeObject:
		// Uint8Array (BLOB), copy out.
		if v.InstanceOf(js.Global().Get("Uint8Array")) {
			n := v.Length()
			buf := make([]byte, n)
			js.CopyBytesToGo(buf, v)
			return buf
		}
		return v.String()
	default:
		return v.String()
	}
}

func (c *bridgeConn) execJS(query string, args []driver.Value) (driver.Result, error) {
	db, err := c.dbObject()
	if err != nil {
		return nil, err
	}
	res, err := callJS(db, db.Get("exec"), js.ValueOf(c.path), js.ValueOf(query), paramsToJS(args))
	if err != nil {
		return nil, err
	}
	return bridgeResult{
		changes:         int64(res.Get("changes").Float()),
		lastInsertRowid: int64(res.Get("lastInsertRowid").Float()),
	}, nil
}

func (c *bridgeConn) queryJS(query string, args []driver.Value) (driver.Rows, error) {
	db, err := c.dbObject()
	if err != nil {
		return nil, err
	}
	res, err := callJS(db, db.Get("query"), js.ValueOf(c.path), js.ValueOf(query), paramsToJS(args))
	if err != nil {
		return nil, err
	}
	colsJS := res.Get("columns")
	typesJS := res.Get("types")
	rowsJS := res.Get("rows")
	rows := &bridgeRows{
		columns: make([]string, colsJS.Length()),
		types:   make([]string, typesJS.Length()),
	}
	for i := range rows.columns {
		rows.columns[i] = colsJS.Index(i).String()
	}
	for i := range rows.types {
		rows.types[i] = typesJS.Index(i).String()
	}
	for r := 0; r < rowsJS.Length(); r++ {
		rowJS := rowsJS.Index(r)
		row := make([]driver.Value, len(rows.columns))
		for i := range row {
			row[i] = jsToValue(rowJS.Index(i))
		}
		rows.rows = append(rows.rows, row)
	}
	return rows, nil
}
