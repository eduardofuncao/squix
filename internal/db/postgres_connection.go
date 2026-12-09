//go:build !nopostgres

package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/lib/pq"
	_ "github.com/lib/pq"
)

func init() {
	registerDriver(func(name, connStr string) (DatabaseConnection, error) {
		return NewPostgresConnection(name, EncodeUserinfo(connStr))
	}, "postgres", "postgresql")
}

type PostgresConnection struct {
	*BaseConnection
	db *sql.DB
}

func NewPostgresConnection(name, connStr string) (*PostgresConnection, error) {
	bc := &BaseConnection{
		Name:       name,
		DbType:     "postgres",
		ConnString: connStr,
	}
	return &PostgresConnection{BaseConnection: bc}, nil
}

func (p *PostgresConnection) Open() error {
	db, err := sql.Open("postgres", p.ConnString)
	if err != nil {
		return err
	}
	p.db = db

	if p.Schema != "" {
		setSchemaSQL := fmt.Sprintf("SET search_path TO %s", p.Schema)
		_, err = p.db.Exec(setSchemaSQL)
		if err != nil {
			p.db.Close()
			return fmt.Errorf("failed to set schema to '%s': %w", p.Schema, err)
		}
	}

	return nil
}

func (oc *PostgresConnection) Ping() error {
	if oc.db == nil {
		return fmt.Errorf("database is not open")
	}
	return oc.db.Ping()
}

func (p *PostgresConnection) Close() error {
	if p.db != nil {
		return p.db.Close()
	}
	return nil
}

func (p *PostgresConnection) Query(queryName string, args ...any) (any, error) {
	query, exists := p.Queries[queryName]
	if !exists {
		return nil, fmt.Errorf("query not found: %s", queryName)
	}
	return p.db.Query(query.SQL, args...)
}

func (p *PostgresConnection) ExecQuery(
	sql string,
	args ...any,
) (*sql.Rows, error) {
	return p.db.Query(sql, args...)
}

func (p *PostgresConnection) Exec(sql string, args ...any) (sql.Result, error) {
	return p.db.Exec(sql, args...)
}

func (p *PostgresConnection) GetTableMetadata(
	tableName string,
) (*TableMetadata, error) {
	if p.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	var currentSchema string
	schemaQuery := `SELECT current_schema()`
	row := p.db.QueryRow(schemaQuery)
	if err := row.Scan(&currentSchema); err != nil {
		// Fallback to configured schema or 'public'
		if p.Schema != "" {
			currentSchema = p.Schema
		} else {
			currentSchema = "public"
		}
	}

	pkQuery := `
		SELECT a.attname
		FROM pg_index i
		JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY(i.indkey)
		JOIN pg_class c ON c. oid = i.indrelid
		JOIN pg_namespace n ON n. oid = c.relnamespace
		WHERE c.relname = $1
		AND n.nspname = $2
		AND i.indisprimary
		ORDER BY a.attnum
	`

	rows, err := p.db.Query(pkQuery, tableName, currentSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to query postgres primary key: %w", err)
	}
	defer rows.Close()

	metadata := &TableMetadata{
		TableName: tableName,
	}

	for rows.Next() {
		var pkColumn string
		if err := rows.Scan(&pkColumn); err == nil {
			metadata.PrimaryKeys = append(metadata.PrimaryKeys, pkColumn)
		}
	}

	colQuery := `
		SELECT column_name,
		       CASE
		           WHEN character_maximum_length IS NOT NULL
		           THEN data_type || '(' || character_maximum_length || ')'
		           WHEN numeric_precision IS NOT NULL
		           THEN data_type || '(' || numeric_precision || ',' || numeric_scale || ')'
		           ELSE data_type
		       END as full_type
		FROM information_schema.columns
		WHERE table_name = $1
		AND table_schema = $2
		ORDER BY ordinal_position
	`

	colRows, err := p.db.Query(colQuery, tableName, currentSchema)
	if err == nil {
		defer colRows.Close()
		for colRows.Next() {
			var colName, colType string
			if err := colRows.Scan(&colName, &colType); err == nil {
				metadata.Columns = append(metadata.Columns, colName)
				metadata.ColumnTypes = append(metadata.ColumnTypes, colType)
			}
		}
	}

	// Fetch foreign keys
	fks, err := p.GetForeignKeys(tableName)
	if err == nil {
		metadata.ForeignKeys = fks
	}

	return metadata, nil
}

func (p *PostgresConnection) GetInfoSQL(infoType string) string {
	schema := p.Schema
	if schema == "" {
		schema = "current_schema()"
	} else {
		schema = "'" + schema + "'"
	}

	switch infoType {
	case "tables":
		return fmt.Sprintf(`SELECT
			t.table_schema as schema,
			t.table_name as name,
			pg_get_userbyid(c.relowner) as owner
		FROM information_schema.tables t
		JOIN pg_class c ON c.relname = t.table_name
		WHERE t.table_schema = %s
		  AND t.table_type = 'BASE TABLE'
		ORDER BY t.table_schema, t.table_name`, schema)
	case "views":
		return fmt.Sprintf(`SELECT
			table_schema as schema,
			table_name as name,
			pg_get_userbyid(c.relowner) as owner
		FROM information_schema.views v
		JOIN pg_class c ON c.relname = v.table_name
		WHERE table_schema = %s
		ORDER BY table_schema, table_name`, schema)
	default:
		return ""
	}
}

func (p *PostgresConnection) GetTables() ([]string, error) {
	if p.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	var currentSchema string
	schemaQuery := `SELECT current_schema()`
	row := p.db.QueryRow(schemaQuery)
	if err := row.Scan(&currentSchema); err != nil {
		if p.Schema != "" {
			currentSchema = p.Schema
		} else {
			currentSchema = "public"
		}
	}

	query := `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = $1
		  AND table_type = 'BASE TABLE'
		ORDER BY table_name
	`

	rows, err := p.db.Query(query, currentSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to query tables: %w", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err == nil {
			tables = append(tables, tableName)
		}
	}

	return tables, nil
}

func (p *PostgresConnection) GetViews() ([]string, error) {
	if p.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	var currentSchema string
	schemaQuery := `SELECT current_schema()`
	row := p.db.QueryRow(schemaQuery)
	if err := row.Scan(&currentSchema); err != nil {
		if p.Schema != "" {
			currentSchema = p.Schema
		} else {
			currentSchema = "public"
		}
	}

	query := `
		SELECT table_name
		FROM information_schema.views
		WHERE table_schema = $1
		ORDER BY table_name
	`

	rows, err := p.db.Query(query, currentSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to query views: %w", err)
	}
	defer rows.Close()

	var views []string
	for rows.Next() {
		var viewName string
		if err := rows.Scan(&viewName); err == nil {
			views = append(views, viewName)
		}
	}

	return views, nil
}

func (p *PostgresConnection) GetForeignKeys(tableName string) ([]ForeignKey, error) {
	if p.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	var currentSchema string
	schemaQuery := `SELECT current_schema()`
	row := p.db.QueryRow(schemaQuery)
	if err := row.Scan(&currentSchema); err != nil {
		if p.Schema != "" {
			currentSchema = p.Schema
		} else {
			currentSchema = "public"
		}
	}

	query := `
		SELECT
			kcu.column_name,
			ccu.table_name AS foreign_table_name,
			ccu.column_name AS foreign_column_name
		FROM information_schema.table_constraints AS tc
		JOIN information_schema.key_column_usage AS kcu
			ON tc.constraint_name = kcu.constraint_name
			AND tc.table_schema = kcu.table_schema
		JOIN information_schema.constraint_column_usage AS ccu
			ON ccu.constraint_name = tc.constraint_name
			AND ccu.table_schema = tc.table_schema
		WHERE tc.constraint_type = 'FOREIGN KEY'
		  AND tc.table_name = $1
		  AND tc.table_schema = $2
		ORDER BY kcu.column_name
	`

	rows, err := p.db.Query(query, tableName, currentSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to query foreign keys: %w", err)
	}
	defer rows.Close()

	var foreignKeys []ForeignKey
	for rows.Next() {
		var fk ForeignKey
		if err := rows.Scan(&fk.Column, &fk.ReferencedTable, &fk.ReferencedColumn); err == nil {
			foreignKeys = append(foreignKeys, fk)
		}
	}

	return foreignKeys, nil
}

func (p *PostgresConnection) GetForeignKeysReferencingTable(tableName string) ([]ForeignKey, error) {
	if p.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	var currentSchema string
	schemaQuery := `SELECT current_schema()`
	row := p.db.QueryRow(schemaQuery)
	if err := row.Scan(&currentSchema); err != nil {
		if p.Schema != "" {
			currentSchema = p.Schema
		} else {
			currentSchema = "public"
		}
	}

	// Find all foreign keys that reference this table (reverse direction)
	query := `
		SELECT
			kcu.column_name,
			tc.table_name AS foreign_table_name,
			ccu.column_name AS foreign_column_name
		FROM information_schema.table_constraints AS tc
		JOIN information_schema.key_column_usage AS kcu
			ON tc.constraint_name = kcu.constraint_name
			AND tc.table_schema = kcu.table_schema
		JOIN information_schema.constraint_column_usage AS ccu
			ON ccu.constraint_name = tc.constraint_name
			AND ccu.table_schema = tc.table_schema
		WHERE tc.constraint_type = 'FOREIGN KEY'
		  AND ccu.table_name = $1
		  AND tc.table_schema = $2
		ORDER BY tc.table_name, kcu.column_name
	`

	rows, err := p.db.Query(query, tableName, currentSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to query referencing foreign keys: %w", err)
	}
	defer rows.Close()

	var foreignKeys []ForeignKey
	for rows.Next() {
		var fk ForeignKey
		// Note: We swap the meaning here
		// fk.Column = the FK column in the other table
		// fk.ReferencedTable = the other table (that has the FK)
		// fk.ReferencedColumn = the PK column in this table being referenced
		var otherColumn string
		if err := rows.Scan(&otherColumn, &fk.ReferencedTable, &fk.ReferencedColumn); err == nil {
			fk.Column = otherColumn
			foreignKeys = append(foreignKeys, fk)
		}
	}

	return foreignKeys, nil
}

func (p *PostgresConnection) GetUniqueConstraints(tableName string) ([]string, error) {
	if p.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	var currentSchema string
	schemaQuery := `SELECT current_schema()`
	row := p.db.QueryRow(schemaQuery)
	if err := row.Scan(&currentSchema); err != nil {
		if p.Schema != "" {
			currentSchema = p.Schema
		} else {
			currentSchema = "public"
		}
	}

	query := `
		SELECT kcu.column_name
		FROM information_schema.table_constraints AS tc
		JOIN information_schema.key_column_usage AS kcu
			ON tc.constraint_name = kcu.constraint_name
			AND tc.table_schema = kcu.table_schema
		WHERE tc.constraint_type = 'UNIQUE'
		  AND tc.table_name = $1
		  AND tc.table_schema = $2
		ORDER BY kcu.column_name
	`

	rows, err := p.db.Query(query, tableName, currentSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to query unique constraints: %w", err)
	}
	defer rows.Close()

	var uniqueColumns []string
	for rows.Next() {
		var column string
		if err := rows.Scan(&column); err == nil {
			uniqueColumns = append(uniqueColumns, column)
		}
	}

	return uniqueColumns, nil
}

func (p *PostgresConnection) currentSchema() string {
	var schema string
	row := p.db.QueryRow(`SELECT current_schema()`)
	if err := row.Scan(&schema); err != nil {
		if p.Schema != "" {
			schema = p.Schema
		} else {
			schema = "public"
		}
	}
	return schema
}

func (p *PostgresConnection) GetIndexes(tableName string) ([]IndexInfo, error) {
	if p.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	query := `
		SELECT ic.relname,
		       ix.indisunique,
		       array_agg(a.attname ORDER BY k.ord),
		       pg_get_indexdef(ix.indexrelid)
		FROM pg_index ix
		JOIN pg_class tc ON tc.oid = ix.indrelid
		JOIN pg_namespace tn ON tn.oid = tc.relnamespace
		JOIN pg_class ic ON ic.oid = ix.indexrelid
		JOIN LATERAL unnest(ix.indkey) WITH ORDINALITY AS k(attnum, ord) ON true
		JOIN pg_attribute a ON a.attrelid = tc.oid AND a.attnum = k.attnum
		WHERE tc.relname = $1
		  AND tn.nspname = $2
		  AND NOT ix.indisprimary
		GROUP BY ic.relname, ix.indisunique, ix.indexrelid
		ORDER BY ic.relname
	`

	rows, err := p.db.Query(query, tableName, p.currentSchema())
	if err != nil {
		return nil, fmt.Errorf("failed to query indexes: %w", err)
	}
	defer rows.Close()

	var indexes []IndexInfo
	for rows.Next() {
		var idx IndexInfo
		if err := rows.Scan(&idx.Name, &idx.Unique, pq.Array(&idx.Columns), &idx.Definition); err == nil {
			indexes = append(indexes, idx)
		}
	}

	return indexes, nil
}

func (p *PostgresConnection) GetColumnsInfo(tableName string) ([]ColumnInfo, error) {
	if p.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	query := `
		SELECT column_name,
		       CASE
		           WHEN character_maximum_length IS NOT NULL
		           THEN data_type || '(' || character_maximum_length || ')'
		           WHEN numeric_precision IS NOT NULL
		           THEN data_type || '(' || numeric_precision || ',' || numeric_scale || ')'
		           ELSE data_type
		       END,
		       is_nullable = 'YES',
		       COALESCE(column_default, ''),
	       COALESCE(is_identity = 'YES' OR column_default LIKE 'nextval%', false)
	FROM information_schema.columns
	WHERE table_name = $1
	  AND table_schema = $2
	ORDER BY ordinal_position
`

	rows, err := p.db.Query(query, tableName, p.currentSchema())
	if err != nil {
		return nil, fmt.Errorf("failed to query columns info: %w", err)
	}
	defer rows.Close()

	var columns []ColumnInfo
	for rows.Next() {
		var col ColumnInfo
		if err := rows.Scan(&col.Name, &col.Type, &col.Nullable, &col.Default, &col.AutoIncrement); err != nil {
			return nil, fmt.Errorf("failed to scan columns info: %w", err)
		}
		columns = append(columns, col)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to scan columns info: %w", err)
	}

	return columns, nil
}

func (p *PostgresConnection) GetMaterializedViews() ([]string, error) {
	if p.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	rows, err := p.db.Query(
		`SELECT matviewname FROM pg_matviews WHERE schemaname = $1 ORDER BY matviewname`,
		p.currentSchema(),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query materialized views: %w", err)
	}
	defer rows.Close()

	var views []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err == nil {
			views = append(views, name)
		}
	}

	return views, nil
}

func (p *PostgresConnection) GetSequences() ([]string, error) {
	if p.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	rows, err := p.db.Query(
		`SELECT sequence_name FROM information_schema.sequences WHERE sequence_schema = $1 ORDER BY sequence_name`,
		p.currentSchema(),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query sequences: %w", err)
	}
	defer rows.Close()

	var sequences []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err == nil {
			sequences = append(sequences, name)
		}
	}

	return sequences, nil
}

func (p *PostgresConnection) GetSequenceInfo(name string) (*SequenceInfo, error) {
	if p.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	var info SequenceInfo
	err := p.db.QueryRow(`
		SELECT COALESCE(last_value::text, ''),
		       start_value::text,
		       increment_by::text,
		       min_value::text,
		       max_value::text,
		       cache_size::text,
		       CASE WHEN cycle THEN 'true' ELSE 'false' END
		FROM pg_sequences
		WHERE schemaname = $1 AND sequencename = $2
	`, p.currentSchema(), name).Scan(
		&info.LastValue,
		&info.StartValue,
		&info.Increment,
		&info.MinValue,
		&info.MaxValue,
		&info.CacheSize,
		&info.Cycle,
	)
	if err != nil {
		return nil, fmt.Errorf("no sequence found for %s: %w", name, err)
	}

	var ownerTable, ownerColumn sql.NullString
	err = p.db.QueryRow(`
		SELECT t.relname, a.attname
		FROM pg_depend d
		JOIN pg_class s ON s.oid = d.objid AND s.relkind = 'S'
		JOIN pg_class t ON t.oid = d.refobjid
		JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = d.refobjsubid
		WHERE d.deptype = 'a'
		  AND s.relname = $1
		  AND t.relnamespace = (SELECT oid FROM pg_namespace WHERE nspname = $2)
	`, name, p.currentSchema()).Scan(&ownerTable, &ownerColumn)
	if err == nil {
		info.OwnerTable = ownerTable.String
		info.OwnerColumn = ownerColumn.String
	}

	return &info, nil
}

func (p *PostgresConnection) GetRoutines() ([]RoutineInfo, error) {
	if p.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	rows, err := p.db.Query(`
		SELECT p.proname,
		       CASE p.prokind WHEN 'p' THEN 'procedure' ELSE 'function' END
		FROM pg_proc p
		JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname = $1
		  AND p.prokind IN ('p', 'f')
		ORDER BY p.proname
	`, p.currentSchema())
	if err != nil {
		return nil, fmt.Errorf("failed to query routines: %w", err)
	}
	defer rows.Close()

	var routines []RoutineInfo
	for rows.Next() {
		var r RoutineInfo
		if err := rows.Scan(&r.Name, &r.Kind); err == nil {
			routines = append(routines, r)
		}
	}

	return routines, nil
}

func (p *PostgresConnection) GetArtifactCounts(ctx context.Context) (ArtifactCounts, error) {
	if p.db == nil {
		return ArtifactCounts{}, fmt.Errorf("database is not open")
	}

	schema := p.currentSchema()

	tables, err := countQuery(ctx, p.db, `
		SELECT COUNT(*)
		FROM information_schema.tables
		WHERE table_schema = $1
		  AND table_type = 'BASE TABLE'
	`, schema)
	if err != nil {
		return ArtifactCounts{}, fmt.Errorf("failed to count tables: %w", err)
	}

	views, err := countQuery(ctx, p.db, `
		SELECT COUNT(*)
		FROM information_schema.views
		WHERE table_schema = $1
	`, schema)
	if err != nil {
		return ArtifactCounts{}, fmt.Errorf("failed to count views: %w", err)
	}

	matViews, err := countQuery(ctx, p.db, `
		SELECT COUNT(*)
		FROM pg_matviews
		WHERE schemaname = $1
	`, schema)
	if err != nil {
		return ArtifactCounts{}, fmt.Errorf("failed to count materialized views: %w", err)
	}

	sequences, err := countQuery(ctx, p.db, `
		SELECT COUNT(*)
		FROM information_schema.sequences
		WHERE sequence_schema = $1
	`, schema)
	if err != nil {
		return ArtifactCounts{}, fmt.Errorf("failed to count sequences: %w", err)
	}

	routines, err := countQuery(ctx, p.db, `
		SELECT COUNT(*)
		FROM pg_proc p
		JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname = $1
		  AND p.prokind IN ('p', 'f')
	`, schema)
	if err != nil {
		return ArtifactCounts{}, fmt.Errorf("failed to count routines: %w", err)
	}

	return ArtifactCounts{
		Tables:    tables,
		Views:     views,
		MatViews:  matViews,
		Sequences: sequences,
		Routines:  routines,
	}, nil
}

func (p *PostgresConnection) GetDefinition(kind, name string) (string, error) {
	if p.db == nil {
		return "", fmt.Errorf("database is not open")
	}

	switch kind {
	case "table":
		return "", fmt.Errorf("table DDL is not supported on postgres; use pg_dump")
	case "view", "matview":
		var def string
		err := p.db.QueryRow(`SELECT pg_get_viewdef(to_regclass($1))`, name).Scan(&def)
		if err != nil {
			return "", fmt.Errorf("no definition found for %s: %w", name, err)
		}
		return def, nil
	case "routine":
		rows, err := p.db.Query(`
			SELECT pg_get_functiondef(p.oid)
			FROM pg_proc p
			JOIN pg_namespace n ON n.oid = p.pronamespace
			WHERE p.proname = $1
			  AND n.nspname = $2
			  AND p.prokind IN ('p', 'f')
			ORDER BY p.oid
		`, name, p.currentSchema())
		if err != nil {
			return "", fmt.Errorf("failed to query routine definition: %w", err)
		}
		defer rows.Close()

		var defs []string
		for rows.Next() {
			var def string
			if err := rows.Scan(&def); err == nil {
				defs = append(defs, def)
			}
		}
		if len(defs) == 0 {
			return "", fmt.Errorf("no definition found for %s", name)
		}
		return strings.Join(defs, "\n\n"), nil
	}
	return "", fmt.Errorf("unsupported kind: %s", kind)
}

func (p *PostgresConnection) BuildUpdateStatement(
	tableName, columnName, currentValue, pkColumn, pkValue string,
) string {
	escapedValue := strings.ReplaceAll(currentValue, "'", "''")

	if pkColumn != "" && pkValue != "" {
		escapedPkValue := strings.ReplaceAll(pkValue, "'", "''")
		return fmt.Sprintf(
			"-- PostgreSQL UPDATE statement\nUPDATE %s\nSET %s = '%s'\nWHERE %s = '%s';",
			tableName,
			columnName,
			escapedValue,
			pkColumn,
			escapedPkValue,
		)
	}

	return fmt.Sprintf(
		"-- PostgreSQL UPDATE statement\n-- No primary key specified. Edit WHERE clause manually.\nUPDATE %s\nSET %s = '%s'\nWHERE <condition>;",
		tableName,
		columnName,
		escapedValue,
	)
}

func (c *PostgresConnection) BuildDeleteStatement(
	tableName, primaryKeyCol, pkValue string,
) string {
	return fmt.Sprintf(
		"DELETE FROM %s\nWHERE %s = '%s';",
		tableName,
		primaryKeyCol,
		pkValue,
	)
}

func (p *PostgresConnection) GetPlaceholder(paramIndex int) string {
	return fmt.Sprintf("$%d", paramIndex)
}
