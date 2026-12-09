//go:build !noracle

package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "github.com/sijms/go-ora/v2"
)

func init() {
	registerDriver(func(name, connStr string) (DatabaseConnection, error) {
		return NewOracleConnection(name, EncodeUserinfo(connStr))
	}, "oracle", "godror")
}

type OracleConnection struct {
	*BaseConnection
	db *sql.DB
}

func NewOracleConnection(name, connStr string) (*OracleConnection, error) {
	bc := &BaseConnection{
		Name:       name,
		DbType:     "oracle",
		ConnString: connStr,
	}
	return &OracleConnection{BaseConnection: bc}, nil
}

func (oc *OracleConnection) Open() error {
	db, err := sql.Open("oracle", oc.ConnString)
	if err != nil {
		return err
	}
	oc.db = db

	if oc.Schema != "" {
		alterSessionSQL := fmt.Sprintf("ALTER SESSION SET CURRENT_SCHEMA = %s", oc.Schema)
		_, err = oc.db.Exec(alterSessionSQL)
		if err != nil {
			oc.db.Close()
			return fmt.Errorf("failed to set schema to '%s': %w", oc.Schema, err)
		}
	}
	return nil
}

func (oc *OracleConnection) Ping() error {
	if oc.db == nil {
		return fmt.Errorf("database is not open")
	}
	return oc.db.Ping()
}

func (oc *OracleConnection) Close() error {
	if oc.db != nil {
		return oc.db.Close()
	}
	return nil
}

func (oc *OracleConnection) Query(queryName string, args ...any) (any, error) {
	query, exists := oc.Queries[queryName]
	if !exists {
		return nil, fmt.Errorf("query not found: %s", queryName)
	}
	return oc.db.Query(query.SQL, args...)
}

func (oc *OracleConnection) ExecQuery(sql string, args ...any) (*sql.Rows, error) {
	return oc.db.Query(sql, args...)
}

func (oc *OracleConnection) Exec(sql string, args ...any) (sql.Result, error) {
	return oc.db.Exec(sql, args...)
}

func (oc *OracleConnection) GetTableMetadata(tableName string) (*TableMetadata, error) {
	if oc.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	upperTableName := strings.ToUpper(tableName)

	var currentOwner string
	ownerQuery := `SELECT SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA') FROM DUAL`
	row := oc.db.QueryRow(ownerQuery)
	if err := row.Scan(&currentOwner); err != nil {
		if oc.Schema != "" {
			currentOwner = strings.ToUpper(oc.Schema)
		} else {
			currentOwner = ""
		}
	}

	pkQuery := `
		SELECT cols.column_name
		FROM all_constraints cons
		JOIN all_cons_columns cols ON cons.constraint_name = cols.constraint_name
			AND cons.owner = cols.owner
		WHERE cons.constraint_type = 'P'
		AND cons.table_name = : 1
		AND ROWNUM = 1
		ORDER BY cols.position
	`

	if currentOwner != "" {
		pkQuery = `
			SELECT cols.column_name
			FROM all_constraints cons
			JOIN all_cons_columns cols ON cons.constraint_name = cols.constraint_name
				AND cons.owner = cols.owner
			WHERE cons.constraint_type = 'P'
			AND cons. table_name = :1
			AND cons.owner = :2
			AND ROWNUM = 1
			ORDER BY cols.position
		`
	}

	metadata := &TableMetadata{
		TableName: tableName,
	}

	var rows *sql.Rows
	var err error
	if currentOwner != "" {
		rows, err = oc.db.Query(pkQuery, upperTableName, currentOwner)
	} else {
		rows, err = oc.db.Query(pkQuery, upperTableName)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to query oracle primary key: %w", err)
	}
	defer rows.Close()

	if rows.Next() {
		var pkColumn string
		if err := rows.Scan(&pkColumn); err == nil {
			metadata.PrimaryKeys = append(metadata.PrimaryKeys, pkColumn)
		}
	}

	colQuery := `
		SELECT column_name, data_type, data_length, data_precision, data_scale
		FROM all_tab_columns
		WHERE table_name = : 1
		ORDER BY column_id
	`

	if currentOwner != "" {
		colQuery = `
			SELECT column_name, data_type, data_length, data_precision, data_scale
			FROM all_tab_columns
			WHERE table_name = :1
			  AND owner = :2
			ORDER BY column_id
		`
	}

	var colRows *sql.Rows
	if currentOwner != "" {
		colRows, err = oc.db.Query(colQuery, upperTableName, currentOwner)
	} else {
		colRows, err = oc.db.Query(colQuery, upperTableName)
	}

	if err != nil {
		return metadata, nil // Return partial metadata
	}
	defer colRows.Close()

	for colRows.Next() {
		var colName, dataType string
		var dataLength, dataPrecision, dataScale sql.NullInt64

		if err := colRows.Scan(&colName, &dataType, &dataLength, &dataPrecision, &dataScale); err != nil {
			continue
		}

		// Build type string
		var fullType string
		switch dataType {
		case "CHAR", "VARCHAR2", "NVARCHAR2", "NCHAR":
			if dataLength.Valid {
				fullType = fmt.Sprintf("%s(%d)", dataType, dataLength.Int64)
			} else {
				fullType = dataType
			}
		case "NUMBER":
			if dataPrecision.Valid && dataScale.Valid {
				fullType = fmt.Sprintf("%s(%d,%d)", dataType, dataPrecision.Int64, dataScale.Int64)
			} else if dataPrecision.Valid {
				fullType = fmt.Sprintf("%s(%d)", dataType, dataPrecision.Int64)
			} else {
				fullType = dataType
			}
		case "BLOB", "CLOB":
			fullType = dataType
		default:
			fullType = dataType
		}

		metadata.Columns = append(metadata.Columns, colName)
		metadata.ColumnTypes = append(metadata.ColumnTypes, fullType)
	}

	// Fetch foreign keys
	fks, err := oc.GetForeignKeys(tableName)
	if err == nil {
		metadata.ForeignKeys = fks
	}

	return metadata, nil
}

func (oc *OracleConnection) GetInfoSQL(infoType string) string {
	schema := strings.ToUpper(oc.Schema)
	if schema == "" {
		schema = "SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA')"
	} else {
		schema = "'" + schema + "'"
	}

	switch infoType {
	case "tables":
		return fmt.Sprintf(`SELECT OWNER as schema,
		       TABLE_NAME as name,
		       OWNER as owner
		FROM ALL_TABLES
		WHERE OWNER = %s`, schema)
	case "views":
		return fmt.Sprintf(`SELECT OWNER as schema,
		       VIEW_NAME as name,
		       OWNER as owner
		FROM ALL_VIEWS
		WHERE OWNER = %s`, schema)
	default:
		return ""
	}
}

func (oc *OracleConnection) GetTables() ([]string, error) {
	if oc.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	// Get the current schema
	var currentSchema string
	schemaQuery := `SELECT SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA') FROM DUAL`
	row := oc.db.QueryRow(schemaQuery)
	if err := row.Scan(&currentSchema); err != nil {
		if oc.Schema != "" {
			currentSchema = oc.Schema
		} else {
			return nil, fmt.Errorf("failed to determine current schema: %w", err)
		}
	}

	query := `
		SELECT TABLE_NAME
		FROM ALL_TABLES
		WHERE OWNER = :1
		ORDER BY TABLE_NAME
	`

	rows, err := oc.db.Query(query, currentSchema)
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

func (oc *OracleConnection) GetViews() ([]string, error) {
	if oc.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	// Get the current schema
	var currentSchema string
	schemaQuery := `SELECT SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA') FROM DUAL`
	row := oc.db.QueryRow(schemaQuery)
	if err := row.Scan(&currentSchema); err != nil {
		if oc.Schema != "" {
			currentSchema = oc.Schema
		} else {
			return nil, fmt.Errorf("failed to determine current schema: %w", err)
		}
	}

	query := `
		SELECT VIEW_NAME
		FROM ALL_VIEWS
		WHERE OWNER = :1
		ORDER BY VIEW_NAME
	`

	rows, err := oc.db.Query(query, currentSchema)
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

func (oc *OracleConnection) GetForeignKeys(tableName string) ([]ForeignKey, error) {
	if oc.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	upperTableName := strings.ToUpper(tableName)

	// Get the current schema
	var currentOwner string
	ownerQuery := `SELECT SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA') FROM DUAL`
	row := oc.db.QueryRow(ownerQuery)
	if err := row.Scan(&currentOwner); err != nil {
		if oc.Schema != "" {
			currentOwner = strings.ToUpper(oc.Schema)
		} else {
			currentOwner = ""
		}
	}

	query := `
		SELECT
			acc.column_name,
			ac2.table_name AS foreign_table_name,
			acc2.column_name AS foreign_column_name
		FROM all_constraints ac
		JOIN all_constraints ac2 ON ac.r_constraint_name = ac2.constraint_name
		JOIN all_cons_columns acc ON ac.constraint_name = acc.constraint_name
		JOIN all_cons_columns acc2 ON ac2.constraint_name = acc2.constraint_name
		WHERE ac.constraint_type = 'R'
		AND ac.table_name = :1
		AND acc.position = 1
		AND acc2.position = 1
	`

	var rows *sql.Rows
	var err error
	if currentOwner != "" {
		query += " AND ac.owner = :2 AND ac2.owner = :3"
		rows, err = oc.db.Query(query, upperTableName, currentOwner, currentOwner)
	} else {
		rows, err = oc.db.Query(query, upperTableName)
	}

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

func (oc *OracleConnection) GetForeignKeysReferencingTable(tableName string) ([]ForeignKey, error) {
	if oc.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	upperTableName := strings.ToUpper(tableName)

	// Get the current schema
	var currentOwner string
	ownerQuery := `SELECT SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA') FROM DUAL`
	row := oc.db.QueryRow(ownerQuery)
	if err := row.Scan(&currentOwner); err != nil {
		if oc.Schema != "" {
			currentOwner = strings.ToUpper(oc.Schema)
		} else {
			currentOwner = ""
		}
	}

	query := `
		SELECT
			acc.column_name,
			ac.table_name AS foreign_table_name,
			acc2.column_name AS foreign_column_name
		FROM all_constraints ac
		JOIN all_constraints ac2 ON ac.r_constraint_name = ac2.constraint_name
		JOIN all_cons_columns acc ON ac.constraint_name = acc.constraint_name
		JOIN all_cons_columns acc2 ON ac2.constraint_name = acc2.constraint_name
		WHERE ac.constraint_type = 'R'
		AND ac2.table_name = :1
		AND acc.position = 1
		AND acc2.position = 1
	`

	var rows *sql.Rows
	var err error
	if currentOwner != "" {
		query += " AND ac.owner = :2 AND ac2.owner = :3"
		rows, err = oc.db.Query(query, upperTableName, currentOwner, currentOwner)
	} else {
		rows, err = oc.db.Query(query, upperTableName)
	}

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

func (oc *OracleConnection) GetUniqueConstraints(tableName string) ([]string, error) {
	if oc.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	upperTableName := strings.ToUpper(tableName)

	// Get the current schema
	var currentOwner string
	ownerQuery := `SELECT SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA') FROM DUAL`
	row := oc.db.QueryRow(ownerQuery)
	if err := row.Scan(&currentOwner); err != nil {
		if oc.Schema != "" {
			currentOwner = strings.ToUpper(oc.Schema)
		} else {
			currentOwner = ""
		}
	}

	query := `
		SELECT DISTINCT cc.COLUMN_NAME
		FROM ALL_CONSTRAINTS ac
		JOIN ALL_CONS_COLUMNS cc
			ON ac.CONSTRAINT_NAME = cc.CONSTRAINT_NAME
			AND ac.OWNER = cc.OWNER
		WHERE ac.CONSTRAINT_TYPE = 'U'
		  AND ac.TABLE_NAME = :1
		  AND cc.OWNER = :2
		ORDER BY cc.POSITION
	`

	var rows *sql.Rows
	var err error

	if currentOwner != "" {
		rows, err = oc.db.Query(query, upperTableName, currentOwner)
	} else {
		// If no schema specified, try without schema filter
		queryWithoutSchema := `
			SELECT DISTINCT cc.COLUMN_NAME
			FROM ALL_CONSTRAINTS ac
			JOIN ALL_CONS_COLUMNS cc
				ON ac.CONSTRAINT_NAME = cc.CONSTRAINT_NAME
				AND ac.OWNER = cc.OWNER
			WHERE ac.CONSTRAINT_TYPE = 'U'
			  AND ac.TABLE_NAME = :1
			ORDER BY cc.POSITION
		`
		rows, err = oc.db.Query(queryWithoutSchema, upperTableName)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to query unique constraints: %w", err)
	}
	defer rows.Close()

	var uniqueColumns []string
	for rows.Next() {
		var column string
		if err := rows.Scan(&column); err == nil {
			uniqueColumns = append(uniqueColumns, strings.TrimSpace(column))
		}
	}

	return uniqueColumns, nil
}

func (oc *OracleConnection) currentSchema() string {
	var schema string
	row := oc.db.QueryRow(`SELECT SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA') FROM DUAL`)
	if err := row.Scan(&schema); err != nil {
		if oc.Schema != "" {
			schema = strings.ToUpper(oc.Schema)
		}
	}
	return schema
}

func (oc *OracleConnection) GetIndexes(tableName string) ([]IndexInfo, error) {
	if oc.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	upperTableName := strings.ToUpper(tableName)
	owner := oc.currentSchema()

	query := `
		SELECT i.index_name,
		       ic.column_name,
		       i.uniqueness
		FROM all_indexes i
		JOIN all_ind_columns ic
			ON ic.index_name = i.index_name AND ic.index_owner = i.owner
		WHERE i.table_name = :1
		  AND NOT EXISTS (
			SELECT 1 FROM all_constraints c
			WHERE c.constraint_type = 'P'
			  AND c.index_name = i.index_name
			  AND c.owner = i.owner
		  )
	`
	args := []any{upperTableName}
	if owner != "" {
		query += ` AND i.owner = :2`
		args = append(args, owner)
	}
	query += ` ORDER BY i.index_name, ic.column_position`

	rows, err := oc.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query indexes: %w", err)
	}
	defer rows.Close()

	var indexes []IndexInfo
	byName := make(map[string]*IndexInfo)
	for rows.Next() {
		var name, col, uniqueness string
		if err := rows.Scan(&name, &col, &uniqueness); err != nil {
			continue
		}
		idx, ok := byName[name]
		if !ok {
			idx = &IndexInfo{Name: name, Unique: uniqueness == "UNIQUE"}
			byName[name] = idx
			indexes = append(indexes, *idx)
		}
		idx.Columns = append(idx.Columns, col)
		indexes[len(indexes)-1] = *idx
	}

	return indexes, nil
}

func (oc *OracleConnection) GetColumnsInfo(tableName string) ([]ColumnInfo, error) {
	if oc.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	upperTableName := strings.ToUpper(tableName)
	owner := oc.currentSchema()

	query := `
		SELECT column_name, data_type, data_length, data_precision, data_scale,
		       nullable, data_default, identity_column
		FROM all_tab_columns
		WHERE table_name = :1
	`
	args := []any{upperTableName}
	if owner != "" {
		query += ` AND owner = :2`
		args = append(args, owner)
	}
	query += ` ORDER BY column_id`

	rows, err := oc.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query columns info: %w", err)
	}
	defer rows.Close()

	var columns []ColumnInfo
	for rows.Next() {
		var colName, dataType string
		var dataLength, dataPrecision, dataScale sql.NullInt64
		var nullable, identity string
		var defaultVal sql.NullString

		if err := rows.Scan(&colName, &dataType, &dataLength, &dataPrecision, &dataScale,
			&nullable, &defaultVal, &identity); err != nil {
			return nil, fmt.Errorf("failed to scan columns info: %w", err)
		}

		var fullType string
		switch dataType {
		case "CHAR", "VARCHAR2", "NVARCHAR2", "NCHAR":
			if dataLength.Valid {
				fullType = fmt.Sprintf("%s(%d)", dataType, dataLength.Int64)
			} else {
				fullType = dataType
			}
		case "NUMBER":
			if dataPrecision.Valid && dataScale.Valid {
				fullType = fmt.Sprintf("%s(%d,%d)", dataType, dataPrecision.Int64, dataScale.Int64)
			} else if dataPrecision.Valid {
				fullType = fmt.Sprintf("%s(%d)", dataType, dataPrecision.Int64)
			} else {
				fullType = dataType
			}
		default:
			fullType = dataType
		}

		col := ColumnInfo{
			Name:          colName,
			Type:          fullType,
			Nullable:      nullable == "Y",
			AutoIncrement: identity == "YES",
		}
		if defaultVal.Valid {
			col.Default = defaultVal.String
		}
		columns = append(columns, col)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to scan columns info: %w", err)
	}

	return columns, nil
}

func (oc *OracleConnection) GetMaterializedViews() ([]string, error) {
	if oc.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	owner := oc.currentSchema()
	query := `SELECT MVIEW_NAME FROM ALL_MVIEWS`
	var rows *sql.Rows
	var err error
	if owner != "" {
		query += ` WHERE OWNER = :1 ORDER BY MVIEW_NAME`
		rows, err = oc.db.Query(query, owner)
	} else {
		query += ` ORDER BY MVIEW_NAME`
		rows, err = oc.db.Query(query)
	}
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

func (oc *OracleConnection) GetSequences() ([]string, error) {
	if oc.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	owner := oc.currentSchema()
	query := `SELECT SEQUENCE_NAME FROM ALL_SEQUENCES`
	var rows *sql.Rows
	var err error
	if owner != "" {
		query += ` WHERE SEQUENCE_OWNER = :1 ORDER BY SEQUENCE_NAME`
		rows, err = oc.db.Query(query, owner)
	} else {
		query += ` ORDER BY SEQUENCE_NAME`
		rows, err = oc.db.Query(query)
	}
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

func (oc *OracleConnection) GetSequenceInfo(name string) (*SequenceInfo, error) {
	if oc.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	query := `
		SELECT TO_CHAR(LAST_NUMBER),
		       TO_CHAR(MIN_VALUE),
		       TO_CHAR(MAX_VALUE),
		       TO_CHAR(INCREMENT_BY),
		       CYCLE_FLAG,
		       CACHE_SIZE
		FROM ALL_SEQUENCES
		WHERE SEQUENCE_NAME = :1
	`
	args := []any{strings.ToUpper(name)}
	if owner := oc.currentSchema(); owner != "" {
		query += ` AND SEQUENCE_OWNER = :2`
		args = append(args, owner)
	}

	var info SequenceInfo
	err := oc.db.QueryRow(query, args...).Scan(
		&info.LastValue,
		&info.MinValue,
		&info.MaxValue,
		&info.Increment,
		&info.Cycle,
		&info.CacheSize,
	)
	if err != nil {
		return nil, fmt.Errorf("no sequence found for %s: %w", name, err)
	}
	if strings.EqualFold(strings.TrimSpace(info.Cycle), "Y") {
		info.Cycle = "true"
	} else {
		info.Cycle = "false"
	}

	return &info, nil
}

func (oc *OracleConnection) GetRoutines() ([]RoutineInfo, error) {
	if oc.db == nil {
		return nil, fmt.Errorf("database is not open")
	}

	owner := oc.currentSchema()
	query := `
		SELECT OBJECT_NAME, LOWER(OBJECT_TYPE)
		FROM ALL_OBJECTS
		WHERE OBJECT_TYPE IN ('PROCEDURE', 'FUNCTION')
	`
	var rows *sql.Rows
	var err error
	if owner != "" {
		query += ` AND OWNER = :1 ORDER BY OBJECT_NAME`
		rows, err = oc.db.Query(query, owner)
	} else {
		query += ` ORDER BY OBJECT_NAME`
		rows, err = oc.db.Query(query)
	}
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

func (oc *OracleConnection) GetArtifactCounts(ctx context.Context) (ArtifactCounts, error) {
	if oc.db == nil {
		return ArtifactCounts{}, fmt.Errorf("database is not open")
	}

	owner := oc.currentSchema()

	// Mirror the list queries: filter by owner when known, count across
	// all owners otherwise (never fail every count over the schema lookup).
	ownerWhere := func(col string) (string, []any) {
		if owner == "" {
			return "", nil
		}
		return " WHERE " + col + " = :1", []any{owner}
	}

	tablesWhere, tablesArgs := ownerWhere("OWNER")
	tables, err := countQuery(ctx, oc.db, `SELECT COUNT(*) FROM ALL_TABLES`+tablesWhere, tablesArgs...)
	if err != nil {
		return ArtifactCounts{}, fmt.Errorf("failed to count tables: %w", err)
	}

	viewsWhere, viewsArgs := ownerWhere("OWNER")
	views, err := countQuery(ctx, oc.db, `SELECT COUNT(*) FROM ALL_VIEWS`+viewsWhere, viewsArgs...)
	if err != nil {
		return ArtifactCounts{}, fmt.Errorf("failed to count views: %w", err)
	}

	matViewsWhere, matViewsArgs := ownerWhere("OWNER")
	matViews, err := countQuery(ctx, oc.db, `SELECT COUNT(*) FROM ALL_MVIEWS`+matViewsWhere, matViewsArgs...)
	if err != nil {
		return ArtifactCounts{}, fmt.Errorf("failed to count materialized views: %w", err)
	}

	seqWhere, seqArgs := ownerWhere("SEQUENCE_OWNER")
	sequences, err := countQuery(ctx, oc.db, `SELECT COUNT(*) FROM ALL_SEQUENCES`+seqWhere, seqArgs...)
	if err != nil {
		return ArtifactCounts{}, fmt.Errorf("failed to count sequences: %w", err)
	}

	routinesQuery := `
		SELECT COUNT(*)
		FROM ALL_OBJECTS
		WHERE OBJECT_TYPE IN ('PROCEDURE', 'FUNCTION')
	`
	var routinesArgs []any
	if owner != "" {
		routinesQuery += ` AND OWNER = :1`
		routinesArgs = append(routinesArgs, owner)
	}
	routines, err := countQuery(ctx, oc.db, routinesQuery, routinesArgs...)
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

func (oc *OracleConnection) GetDefinition(kind, name string) (string, error) {
	if oc.db == nil {
		return "", fmt.Errorf("database is not open")
	}

	upperName := strings.ToUpper(name)

	query := `SELECT OBJECT_TYPE FROM ALL_OBJECTS WHERE OBJECT_NAME = :1`
	args := []any{upperName}
	switch kind {
	case "table":
		query += ` AND OBJECT_TYPE = 'TABLE'`
	case "view":
		query += ` AND OBJECT_TYPE = 'VIEW'`
	case "matview":
		query += ` AND OBJECT_TYPE = 'MATERIALIZED VIEW'`
	case "routine":
		query += ` AND OBJECT_TYPE IN ('PROCEDURE', 'FUNCTION')`
	default:
		return "", fmt.Errorf("unsupported kind: %s", kind)
	}
	if owner := oc.currentSchema(); owner != "" {
		query += ` AND OWNER = :2`
		args = append(args, owner)
	}

	var objType string
	if err := oc.db.QueryRow(query, args...).Scan(&objType); err != nil {
		return "", fmt.Errorf("object not found: %w", err)
	}

	// ALL_OBJECTS reports 'MATERIALIZED VIEW' (space) but DBMS_METADATA
	// expects 'MATERIALIZED_VIEW' (underscore).
	ddlType := strings.ReplaceAll(objType, " ", "_")

	var def string
	if err := oc.db.QueryRow(
		`SELECT DBMS_METADATA.GET_DDL(:1, :2) FROM DUAL`,
		ddlType, upperName,
	).Scan(&def); err != nil {
		return "", fmt.Errorf("failed to generate DDL: %w", err)
	}
	return def, nil
}

func (oc *OracleConnection) BuildUpdateStatement(tableName, columnName, currentValue, pkColumn, pkValue string) string {
	escapedValue := strings.ReplaceAll(currentValue, "'", "''")

	if pkColumn != "" && pkValue != "" {
		escapedPkValue := strings.ReplaceAll(pkValue, "'", "''")
		return fmt.Sprintf(
			"-- Oracle UPDATE statement\nUPDATE %s\nSET %s = '%s'\nWHERE %s = '%s';",
			tableName,
			columnName,
			escapedValue,
			pkColumn,
			escapedPkValue,
		)
	}

	return fmt.Sprintf(
		"-- Oracle UPDATE statement\n-- No primary key specified. Edit WHERE clause manually.\nUPDATE %s\nSET %s = '%s'\nWHERE <condition>;\n-- COMMIT;",
		tableName,
		columnName,
		escapedValue,
	)
}

func (oc *OracleConnection) ApplyRowLimit(sql string, limit int) string {
	trimmedSQL := strings.ToUpper(strings.TrimSpace(sql))
	if !strings.HasPrefix(trimmedSQL, "SELECT") && !strings.HasPrefix(trimmedSQL, "WITH") {
		return sql
	}

	upperSQL := strings.ToUpper(sql)
	if strings.Contains(upperSQL, "FETCH FIRST") || strings.Contains(upperSQL, "ROWNUM") {
		return sql
	}

	return fmt.Sprintf("%s\nFETCH FIRST %d ROWS ONLY", strings.TrimRight(sql, ";"), limit)
}

func (oc *OracleConnection) BuildDeleteStatement(tableName, primaryKeyCol, pkValue string) string {
	escapedPkValue := strings.ReplaceAll(pkValue, "'", "''")

	return fmt.Sprintf(
		"-- Oracle DELETE statement\n-- WARNING: This will permanently delete data!\n-- Ensure the WHERE clause is correct.\n\nDELETE FROM %s\nWHERE %s = '%s';\n-- COMMIT;",
		tableName,
		primaryKeyCol,
		escapedPkValue,
	)
}

func (oc *OracleConnection) GetPlaceholder(paramIndex int) string {
	return fmt.Sprintf(":%d", paramIndex)
}
