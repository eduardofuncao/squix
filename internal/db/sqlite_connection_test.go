package db

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func newSQLiteTestConn(t *testing.T) *SQLiteConnection {
	t.Helper()
	conn, err := NewSQLiteConnection("test", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("new connection: %v", err)
	}
	if err := conn.Open(); err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	schema := `
		CREATE TABLE users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			email TEXT NOT NULL UNIQUE DEFAULT 'unknown',
			age INTEGER
		);
		CREATE INDEX idx_users_name ON users(name);
		CREATE UNIQUE INDEX idx_users_email ON users(email);
		CREATE VIEW adult_users AS SELECT id, name FROM users WHERE age >= 18;
	`
	if _, err := conn.db.Exec(schema); err != nil {
		t.Fatalf("seed schema: %v", err)
	}
	return conn
}

func TestGetIndexes(t *testing.T) {
	conn := newSQLiteTestConn(t)

	indexes, err := conn.GetIndexes("users")
	if err != nil {
		t.Fatalf("GetIndexes: %v", err)
	}

	byName := map[string]IndexInfo{}
	for _, idx := range indexes {
		byName[idx.Name] = idx
	}

	idx, ok := byName["idx_users_name"]
	if !ok {
		t.Fatalf("expected idx_users_name in %v", indexes)
	}
	if idx.Unique {
		t.Errorf("idx_users_name should not be unique")
	}
	if len(idx.Columns) != 1 || idx.Columns[0] != "name" {
		t.Errorf("idx_users_name columns = %v, want [name]", idx.Columns)
	}
	if !strings.Contains(idx.Definition, "CREATE INDEX") || !strings.Contains(idx.Definition, "users") {
		t.Errorf("idx_users_name definition = %q, want CREATE INDEX on users", idx.Definition)
	}

	idx, ok = byName["idx_users_email"]
	if !ok {
		t.Fatalf("expected idx_users_email in %v", indexes)
	}
	if !idx.Unique {
		t.Errorf("idx_users_email should be unique")
	}

	// The UNIQUE constraint on email creates sqlite_autoindex_users_1
	// (origin 'u'); it must not surface as a user index.
	for _, got := range indexes {
		if strings.HasPrefix(got.Name, "sqlite_autoindex") {
			t.Errorf("autoindex %q leaked into GetIndexes", got.Name)
		}
	}
}

func TestGetColumnsInfo(t *testing.T) {
	conn := newSQLiteTestConn(t)

	columns, err := conn.GetColumnsInfo("users")
	if err != nil {
		t.Fatalf("GetColumnsInfo: %v", err)
	}

	if len(columns) != 4 {
		t.Fatalf("got %d columns, want 4", len(columns))
	}

	byName := map[string]ColumnInfo{}
	for _, col := range columns {
		byName[col.Name] = col
	}

	id := byName["id"]
	if !id.AutoIncrement {
		t.Errorf("id should be autoincrement")
	}
	if id.Nullable {
		t.Errorf("id should not be nullable")
	}

	name := byName["name"]
	if name.Nullable {
		t.Errorf("name should not be nullable")
	}

	email := byName["email"]
	if email.Nullable {
		t.Errorf("email should not be nullable")
	}
	if email.Default != "'unknown'" {
		t.Errorf("email default = %q, want \"'unknown'\"", email.Default)
	}

	age := byName["age"]
	if !age.Nullable {
		t.Errorf("age should be nullable")
	}
}

func TestSQLiteUnsupportedArtifacts(t *testing.T) {
	conn := newSQLiteTestConn(t)

	if views, err := conn.GetMaterializedViews(); err != nil || len(views) != 0 {
		t.Errorf("GetMaterializedViews = %v, %v; want empty", views, err)
	}
	if seqs, err := conn.GetSequences(); err != nil || len(seqs) != 0 {
		t.Errorf("GetSequences = %v, %v; want empty", seqs, err)
	}
	if routines, err := conn.GetRoutines(); err != nil || len(routines) != 0 {
		t.Errorf("GetRoutines = %v, %v; want empty", routines, err)
	}
}

func TestGetDefinition(t *testing.T) {
	conn := newSQLiteTestConn(t)

	def, err := conn.GetDefinition("table", "users")
	if err != nil {
		t.Fatalf("GetDefinition table: %v", err)
	}
	if !strings.Contains(def, "CREATE TABLE users") {
		t.Errorf("table definition = %q, want CREATE TABLE users", def)
	}

	def, err = conn.GetDefinition("view", "adult_users")
	if err != nil {
		t.Fatalf("GetDefinition view: %v", err)
	}
	if !strings.Contains(def, "CREATE VIEW") {
		t.Errorf("view definition = %q, want CREATE VIEW", def)
	}

	if _, err := conn.GetDefinition("routine", "x"); err == nil {
		t.Errorf("routine definition should error on sqlite")
	}
}

func TestGetArtifactCounts(t *testing.T) {
	conn := newSQLiteTestConn(t)

	counts, err := conn.GetArtifactCounts(context.Background())
	if err != nil {
		t.Fatalf("GetArtifactCounts: %v", err)
	}
	if counts.Tables != 1 {
		t.Errorf("Tables = %d, want 1", counts.Tables)
	}
	if counts.Views != 1 {
		t.Errorf("Views = %d, want 1", counts.Views)
	}
	if counts.MatViews != 0 || counts.Sequences != 0 || counts.Routines != 0 {
		t.Errorf("sqlite should have no matviews/sequences/routines: %+v", counts)
	}

	tables, err := conn.GetTables()
	if err != nil {
		t.Fatalf("GetTables: %v", err)
	}
	if counts.Tables != len(tables) {
		t.Errorf("count %d != list length %d", counts.Tables, len(tables))
	}
}
