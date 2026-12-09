//go:build !nosqlserver

package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "github.com/microsoft/go-mssqldb"
)

func init() {
	registerDriver(func(name, connStr string) (DatabaseConnection, error) {
		return NewSQLServerConnection(name, EncodeUserinfo(connStr))
	}, "sqlserver", "mssql")
}

type SQLServerConnection struct {
	*BaseConnection
	db *sql.DB
}

func NewSQLServerConnection(name, connStr string) (*SQLServerConnection, error) {
	bc := &BaseConnection{
		Name:       name,
		DbType:     "sqlserver",
		ConnString: connStr,
	}
	return &SQLServerConnection{BaseConnection: bc}, nil
}

func (s *SQLServerConnection) Open() error {
	db, err := sql.Open("sqlserver", s.ConnString)
	if err != nil {
		return err
	}
	s.db = db

	return nil
}

func (s *SQLServerConnection) Ping() error {
	if s.db == nil {
		return fmt.Errorf("database is not open")
	}
	return s.db.Ping()
}

func (s *SQLServerConnection) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *SQLServerConnection) Query(queryName string, args ...any) (any, error) {
	query, exists := s.Queries[queryName]
	if !exists {
		return nil, fmt.Errorf("query not found: %s", queryName)
	}
	return s.db.Query(query.SQL, args...)
}

func (s *SQLServerConnection) ExecQuery(sql string, args ...any) (*sql.Rows, error) {
	return s.db.Query(sql, args...)
}

func (s *SQLServerConnection) Exec(sql string, args ...any) (sql.Result, error) {
	return s.db.Exec(sql, args...)
}

func (s *SQLServerConnection) GetTableMetadata(tableName string) (*TableMetadata, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	var currentSchema string
	schemaQuery := `SELECT SCHEMA_NAME()`
	row := s.db.QueryRow(schemaQuery)
	if err := row.Scan(&currentSchema); err != nil {
		// Fallback to configured schema or 'dbo'
		if s.Schema != "" {
			currentSchema = s.Schema
		} else {
			currentSchema = "dbo"
		}
	}

	pkQuery := `
		SELECT kcu.COLUMN_NAME
		FROM INFORMATION_SCHEMA.KEY_COLUMN_USAGE kcu
		JOIN INFORMATION_SCHEMA.TABLE_CONSTRAINTS tc
			ON kcu.CONSTRAINT_NAME = tc.CONSTRAINT_NAME
			AND kcu.TABLE_SCHEMA = tc.TABLE_SCHEMA
			AND kcu.TABLE_NAME = tc.TABLE_NAME
		WHERE kcu.TABLE_NAME = @p1
			AND tc.CONSTRAINT_TYPE = 'PRIMARY KEY'
			AND kcu.TABLE_SCHEMA = @p2
		ORDER BY kcu.ORDINAL_POSITION
	`

	rows, err := s.db.Query(pkQuery, tableName, currentSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to query sqlserver primary key: %w", err)
	}
	defer rows.Close()

	metadata := &TableMetadata{
		TableName: tableName,
	}

	if rows.Next() {
		var pkColumn string
		if err := rows.Scan(&pkColumn); err == nil {
			metadata.PrimaryKeys = append(metadata.PrimaryKeys, pkColumn)
		}
	}

	colQuery := `
		SELECT COLUMN_NAME,
		       DATA_TYPE +
		       CASE
			       WHEN CHARACTER_MAXIMUM_LENGTH IS NOT NULL
			       THEN '(' + CAST(CHARACTER_MAXIMUM_LENGTH AS VARCHAR) + ')'
			       WHEN NUMERIC_PRECISION IS NOT NULL AND NUMERIC_SCALE IS NOT NULL
			       THEN '(' + CAST(NUMERIC_PRECISION AS VARCHAR) + ',' + CAST(NUMERIC_SCALE AS VARCHAR) + ')'
			       WHEN NUMERIC_PRECISION IS NOT NULL
			       THEN '(' + CAST(NUMERIC_PRECISION AS VARCHAR) + ')'
			       ELSE ''
		       END as FULL_TYPE
		FROM INFORMATION_SCHEMA.COLUMNS
		WHERE TABLE_NAME = @p1
		  AND TABLE_SCHEMA = @p2
		ORDER BY ORDINAL_POSITION
	`

	colRows, err := s.db.Query(colQuery, tableName, currentSchema)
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
	fks, err := s.GetForeignKeys(tableName)
	if err == nil {
		metadata.ForeignKeys = fks
	}

	return metadata, nil
}

func (s *SQLServerConnection) GetForeignKeys(tableName string) ([]ForeignKey, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	var currentSchema string
	schemaQuery := `SELECT SCHEMA_NAME()`
	row := s.db.QueryRow(schemaQuery)
	if err := row.Scan(&currentSchema); err != nil {
		if s.Schema != "" {
			currentSchema = s.Schema
		} else {
			currentSchema = "dbo"
		}
	}

	query := `
		SELECT
			kcu.COLUMN_NAME,
			rcu.TABLE_NAME AS FOREIGN_TABLE_NAME,
			rcu.COLUMN_NAME AS FOREIGN_COLUMN_NAME
		FROM INFORMATION_SCHEMA.KEY_COLUMN_USAGE kcu
		JOIN INFORMATION_SCHEMA.REFERENTIAL_CONSTRAINTS rc
			ON kcu.CONSTRAINT_NAME = rc.CONSTRAINT_NAME
		JOIN INFORMATION_SCHEMA.KEY_COLUMN_USAGE rcu
			ON rc.UNIQUE_CONSTRAINT_NAME = rcu.CONSTRAINT_NAME
		WHERE kcu.TABLE_NAME = @p1
		  AND kcu.TABLE_SCHEMA = @p2
		  AND rc.CONSTRAINT_SCHEMA = @p2
		ORDER BY kcu.COLUMN_NAME
	`

	rows, err := s.db.Query(query, tableName, currentSchema)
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

func (s *SQLServerConnection) GetForeignKeysReferencingTable(tableName string) ([]ForeignKey, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	var currentSchema string
	schemaQuery := `SELECT SCHEMA_NAME()`
	row := s.db.QueryRow(schemaQuery)
	if err := row.Scan(&currentSchema); err != nil {
		if s.Schema != "" {
			currentSchema = s.Schema
		} else {
			currentSchema = "dbo"
		}
	}

	query := `
		SELECT
			kcu.COLUMN_NAME,
			kcu.TABLE_NAME AS FOREIGN_TABLE_NAME,
			rcu.COLUMN_NAME AS FOREIGN_COLUMN_NAME
		FROM INFORMATION_SCHEMA.KEY_COLUMN_USAGE kcu
		JOIN INFORMATION_SCHEMA.REFERENTIAL_CONSTRAINTS rc
			ON kcu.CONSTRAINT_NAME = rc.CONSTRAINT_NAME
		JOIN INFORMATION_SCHEMA.KEY_COLUMN_USAGE rcu
			ON rc.UNIQUE_CONSTRAINT_NAME = rcu.CONSTRAINT_NAME
		WHERE rcu.TABLE_NAME = @p1
		  AND rcu.TABLE_SCHEMA = @p2
		  AND rc.CONSTRAINT_SCHEMA = @p2
		ORDER BY kcu.TABLE_NAME, kcu.COLUMN_NAME
	`

	rows, err := s.db.Query(query, tableName, currentSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to query referencing foreign keys: %w", err)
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

func (s *SQLServerConnection) GetUniqueConstraints(tableName string) ([]string, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	var currentSchema string
	schemaQuery := `SELECT SCHEMA_NAME()`
	row := s.db.QueryRow(schemaQuery)
	if err := row.Scan(&currentSchema); err != nil {
		if s.Schema != "" {
			currentSchema = s.Schema
		} else {
			currentSchema = "dbo"
		}
	}

	query := `
		SELECT kcu.COLUMN_NAME
		FROM INFORMATION_SCHEMA.TABLE_CONSTRAINTS tc
		JOIN INFORMATION_SCHEMA.KEY_COLUMN_USAGE kcu
			ON tc.CONSTRAINT_NAME = kcu.CONSTRAINT_NAME
			AND tc.TABLE_SCHEMA = kcu.TABLE_SCHEMA
		WHERE tc.CONSTRAINT_TYPE = 'UNIQUE'
		  AND tc.TABLE_NAME = @p1
		  AND tc.TABLE_SCHEMA = @p2
		ORDER BY kcu.COLUMN_NAME
	`

	rows, err := s.db.Query(query, tableName, currentSchema)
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

func (s *SQLServerConnection) currentSchema() string {
	var schema string
	row := s.db.QueryRow(`SELECT SCHEMA_NAME()`)
	if err := row.Scan(&schema); err != nil {
		if s.Schema != "" {
			schema = s.Schema
		} else {
			schema = "dbo"
		}
	}
	return schema
}

func (s *SQLServerConnection) GetIndexes(tableName string) ([]IndexInfo, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	query := `
		SELECT i.name,
		       c.name,
		       i.is_unique
		FROM sys.indexes i
		JOIN sys.index_columns ic
			ON ic.object_id = i.object_id AND ic.index_id = i.index_id
		JOIN sys.columns c
			ON c.object_id = ic.object_id AND c.column_id = ic.column_id
		JOIN sys.tables t ON t.object_id = i.object_id
		JOIN sys.schemas s ON s.schema_id = t.schema_id
		WHERE t.name = @p1
		  AND s.name = @p2
		  AND i.name IS NOT NULL
		  AND i.is_primary_key = 0
		ORDER BY i.name, ic.key_ordinal
	`

	rows, err := s.db.Query(query, tableName, s.currentSchema())
	if err != nil {
		return nil, fmt.Errorf("failed to query indexes: %w", err)
	}
	defer rows.Close()

	var indexes []IndexInfo
	byName := make(map[string]*IndexInfo)
	for rows.Next() {
		var name, col string
		var unique bool
		if err := rows.Scan(&name, &col, &unique); err != nil {
			continue
		}
		idx, ok := byName[name]
		if !ok {
			idx = &IndexInfo{Name: name, Unique: unique}
			byName[name] = idx
			indexes = append(indexes, *idx)
		}
		idx.Columns = append(idx.Columns, col)
		indexes[len(indexes)-1] = *idx
	}

	return indexes, nil
}

func (s *SQLServerConnection) GetColumnsInfo(tableName string) ([]ColumnInfo, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	query := `
		SELECT ic.COLUMN_NAME,
		       ic.DATA_TYPE +
		       CASE
			       WHEN ic.CHARACTER_MAXIMUM_LENGTH IS NOT NULL
			       THEN '(' + CAST(ic.CHARACTER_MAXIMUM_LENGTH AS VARCHAR) + ')'
			       WHEN ic.NUMERIC_PRECISION IS NOT NULL AND ic.NUMERIC_SCALE IS NOT NULL
			       THEN '(' + CAST(ic.NUMERIC_PRECISION AS VARCHAR) + ',' + CAST(ic.NUMERIC_SCALE AS VARCHAR) + ')'
			       WHEN ic.NUMERIC_PRECISION IS NOT NULL
			       THEN '(' + CAST(ic.NUMERIC_PRECISION AS VARCHAR) + ')'
			       ELSE ''
		       END,
		       ic.IS_NULLABLE = 'YES',
		       ISNULL(dc.definition, ''),
		       sc.is_identity
		FROM INFORMATION_SCHEMA.COLUMNS ic
		JOIN sys.columns sc
			ON sc.name = ic.COLUMN_NAME
			AND sc.object_id = OBJECT_ID(ic.TABLE_SCHEMA + '.' + ic.TABLE_NAME)
		LEFT JOIN sys.default_constraints dc
			ON dc.parent_object_id = sc.object_id
			AND dc.parent_column_id = sc.column_id
		WHERE ic.TABLE_NAME = @p1
		  AND ic.TABLE_SCHEMA = @p2
		ORDER BY ic.ORDINAL_POSITION
	`

	rows, err := s.db.Query(query, tableName, s.currentSchema())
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

func (s *SQLServerConnection) GetMaterializedViews() ([]string, error) {
	return nil, nil
}

func (s *SQLServerConnection) GetSequences() ([]string, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	rows, err := s.db.Query(`
		SELECT SEQUENCE_NAME
		FROM INFORMATION_SCHEMA.SEQUENCES
		WHERE SEQUENCE_SCHEMA = SCHEMA_NAME()
		ORDER BY SEQUENCE_NAME
	`)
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

func (s *SQLServerConnection) GetSequenceInfo(name string) (*SequenceInfo, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	var info SequenceInfo
	err := s.db.QueryRow(`
		SELECT CAST(current_value AS nvarchar(max)),
		       CAST(start_value AS nvarchar(max)),
		       CAST(increment AS nvarchar(max)),
		       CAST(minimum_value AS nvarchar(max)),
		       CAST(maximum_value AS nvarchar(max)),
		       CAST(cache_size AS nvarchar(max)),
		       CASE WHEN is_cycling = 1 THEN 'true' ELSE 'false' END
		FROM sys.sequences
		WHERE name = @p1 AND schema_id = SCHEMA_ID()
	`, name).Scan(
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

	return &info, nil
}

func (s *SQLServerConnection) GetRoutines() ([]RoutineInfo, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	rows, err := s.db.Query(`
		SELECT name, N'procedure' FROM sys.procedures WHERE schema_id = SCHEMA_ID()
		UNION ALL
		SELECT name, N'function' FROM sys.objects
		WHERE type IN ('FN', 'IF', 'TF') AND schema_id = SCHEMA_ID()
		ORDER BY name
	`)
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

func (s *SQLServerConnection) GetArtifactCounts(ctx context.Context) (ArtifactCounts, error) {
	if s.db == nil {
		return ArtifactCounts{}, fmt.Errorf("database is not open")
	}

	tables, err := countQuery(ctx, s.db, `
		SELECT COUNT(*)
		FROM sys.tables t
		INNER JOIN sys.schemas sc ON t.schema_id = sc.schema_id
		WHERE sc.name = SCHEMA_NAME()
	`)
	if err != nil {
		return ArtifactCounts{}, fmt.Errorf("failed to count tables: %w", err)
	}

	views, err := countQuery(ctx, s.db, `
		SELECT COUNT(*)
		FROM sys.views v
		INNER JOIN sys.schemas sc ON v.schema_id = sc.schema_id
		WHERE sc.name = SCHEMA_NAME()
	`)
	if err != nil {
		return ArtifactCounts{}, fmt.Errorf("failed to count views: %w", err)
	}

	sequences, err := countQuery(ctx, s.db, `
		SELECT COUNT(*)
		FROM INFORMATION_SCHEMA.SEQUENCES
		WHERE SEQUENCE_SCHEMA = SCHEMA_NAME()
	`)
	if err != nil {
		return ArtifactCounts{}, fmt.Errorf("failed to count sequences: %w", err)
	}

	routines, err := countQuery(ctx, s.db, `
		SELECT
			(SELECT COUNT(*) FROM sys.procedures WHERE schema_id = SCHEMA_ID())
			+ (SELECT COUNT(*) FROM sys.objects
			   WHERE type IN ('FN', 'IF', 'TF') AND schema_id = SCHEMA_ID())
	`)
	if err != nil {
		return ArtifactCounts{}, fmt.Errorf("failed to count routines: %w", err)
	}

	return ArtifactCounts{
		Tables:    tables,
		Views:     views,
		Sequences: sequences,
		Routines:  routines,
	}, nil
}

func (s *SQLServerConnection) GetDefinition(kind, name string) (string, error) {
	if s.db == nil {
		return "", fmt.Errorf("database is not open")
	}

	if kind == "table" {
		return "", fmt.Errorf("table DDL is not supported on sql server")
	}

	var def sql.NullString
	err := s.db.QueryRow(`SELECT OBJECT_DEFINITION(OBJECT_ID(@p1))`, name).Scan(&def)
	if err != nil {
		return "", fmt.Errorf("failed to query definition: %w", err)
	}
	if !def.Valid {
		return "", fmt.Errorf("no definition found for %s", name)
	}
	return def.String, nil
}

func (s *SQLServerConnection) GetInfoSQL(infoType string) string {
	schema := s.Schema
	if schema == "" {
		schema = "dbo"
	}
	schema = "'" + schema + "'"

	switch infoType {
	case "tables":
		return fmt.Sprintf(`SELECT
			s.NAME as [schema],
			t.NAME as name,
			s.NAME as owner
		FROM sys.tables t
		INNER JOIN sys.schemas s ON t.schema_id = s.schema_id
		WHERE s.NAME = %s`, schema)
	case "views":
		return fmt.Sprintf(`SELECT
			s.NAME as [schema],
			v.NAME as name,
			s.NAME as owner
		FROM sys.views v
		INNER JOIN sys.schemas s ON v.schema_id = s.schema_id
		WHERE s.NAME = %s`, schema)
	default:
		return ""
	}
}

func (s *SQLServerConnection) GetTables() ([]string, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not open")
	}

	query := `
		SELECT t.NAME
		FROM sys.tables t
		INNER JOIN sys.schemas s ON t.schema_id = s.schema_id
		WHERE s.NAME = SCHEMA_NAME()
		ORDER BY t.NAME
	`

	rows, err := s.db.Query(query)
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

func (s *SQLServerConnection) GetViews() ([]string, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not open")
	}

	query := `
		SELECT v.NAME
		FROM sys.views v
		INNER JOIN sys.schemas s ON v.schema_id = s.schema_id
		WHERE s.NAME = SCHEMA_NAME()
		ORDER BY v.NAME
	`

	rows, err := s.db.Query(query)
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

func (s *SQLServerConnection) BuildUpdateStatement(tableName, columnName, currentValue, pkColumn, pkValue string) string {
	quotedTableName := tableName
	quotedColumnName := columnName

	escapedValue := strings.ReplaceAll(currentValue, "'", "''")

	if pkColumn != "" && pkValue != "" {
		quotedPkColumn := pkColumn
		escapedPkValue := strings.ReplaceAll(pkValue, "'", "''")
		return fmt.Sprintf(
			"-- SQL Server UPDATE statement\nUPDATE %s\nSET %s = '%s'\nWHERE %s = '%s';",
			quotedTableName,
			quotedColumnName,
			escapedValue,
			quotedPkColumn,
			escapedPkValue,
		)
	}

	return fmt.Sprintf(
		"-- SQL Server UPDATE statement\n-- No primary key specified. Edit WHERE clause manually.\nUPDATE %s\nSET %s = '%s'\nWHERE <condition>;",
		quotedTableName,
		quotedColumnName,
		escapedValue,
	)
}

func (s *SQLServerConnection) BuildDeleteStatement(tableName, primaryKeyCol, pkValue string) string {
	quotedTableName := tableName
	quotedPkColumn := primaryKeyCol
	escapedPkValue := strings.ReplaceAll(pkValue, "'", "''")

	return fmt.Sprintf(
		"-- SQL Server DELETE statement\n-- WARNING:  This will permanently delete data!\n-- Ensure the WHERE clause is correct.\n\nDELETE FROM %s\nWHERE %s = '%s';",
		quotedTableName,
		quotedPkColumn,
		escapedPkValue,
	)
}

func (s *SQLServerConnection) GetPlaceholder(paramIndex int) string {
	return "@p" + fmt.Sprintf("%d", paramIndex)
}

func (s *SQLServerConnection) ApplyRowLimit(sql string, limit int) string {
	trimmedSQL := strings.ToUpper(strings.TrimSpace(sql))

	if !strings.HasPrefix(trimmedSQL, "SELECT") && !strings.HasPrefix(trimmedSQL, "WITH") {
		return sql
	}

	// Don't apply row limit if select-statement contains distinct
	if strings.Contains(trimmedSQL, "DISTINCT") {
		return sql
	}

	upperSQL := strings.ToUpper(sql)

	if strings.Contains(upperSQL, " TOP ") {
		return sql
	}

	if strings.Contains(upperSQL, "OFFSET") && strings.Contains(upperSQL, "FETCH") {
		return sql
	}

	// Use TOP clause for SQL Server
	if strings.HasPrefix(trimmedSQL, "SELECT") {
		trimmed := strings.TrimLeft(sql, " \t")
		upperTrimmed := strings.ToUpper(trimmed)

		if strings.HasPrefix(upperTrimmed, "SELECT") {
			restOfSQL := trimmed[6:]                       // Remove "SELECT" (6 characters)
			restOfSQL = strings.TrimLeft(restOfSQL, " \t") // Remove any remaining whitespace after SELECT

			return fmt.Sprintf("SELECT TOP %d %s", limit, restOfSQL)
		}
	}

	return fmt.Sprintf("%s\nOFFSET 0 ROWS FETCH NEXT %d ROWS ONLY",
		strings.TrimRight(sql, ";"),
		limit)
}
