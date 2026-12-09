package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

type BaseConnection struct {
	Name       string
	DbType     string
	ConnString string
	Schema     string
	Queries    map[string]Query
}

func (b *BaseConnection) Open() error {
	return errors.New("Open() not implemented for base connection")
}
func (b *BaseConnection) Ping() error {
	return errors.New("Ping() not implemented for base connection")
}
func (b *BaseConnection) Close() error {
	return errors.New("Close() not implemented for base connection")
}
func (b *BaseConnection) Query(name string, args ...any) (any, error) {
	return struct{}{}, errors.New("Close() not implemented for base connection")
}
func (b *BaseConnection) ExecQuery(sql string, args ...any) (*sql.Rows, error) {
	return nil, errors.New("ExecQuery() not implemented for base connection")
}
func (b *BaseConnection) Exec(sql string, args ...any) (sql.Result, error) {
	return nil, errors.New("Exec() not implemented for base connection")
}

func (b *BaseConnection) GetTableMetadata(
	tableName string,
) (*TableMetadata, error) {
	return nil, errors.New(
		"GetTableMetadata() not implemented for base connection",
	)
}

func (b *BaseConnection) GetInfoSQL(infoType string) string {
	return ""
}

func (b *BaseConnection) GetTables() ([]string, error) {
	return nil, errors.New("GetTables() not implemented for base connection")
}

func (b *BaseConnection) GetViews() ([]string, error) {
	return nil, errors.New("GetViews() not implemented for base connection")
}

func (b *BaseConnection) GetForeignKeys(tableName string) ([]ForeignKey, error) {
	return nil, errors.New("GetForeignKeys() not implemented for base connection")
}

func (b *BaseConnection) GetForeignKeysReferencingTable(tableName string) ([]ForeignKey, error) {
	return []ForeignKey{}, errors.New("GetForeignKeysReferencingTable() not implemented for base connection")
}

func (b *BaseConnection) GetUniqueConstraints(tableName string) ([]string, error) {
	return nil, errors.New("GetUniqueConstraints() not implemented for base connection")
}

func (b *BaseConnection) GetIndexes(tableName string) ([]IndexInfo, error) {
	return nil, errors.New("GetIndexes() not implemented for base connection")
}

func (b *BaseConnection) GetColumnsInfo(tableName string) ([]ColumnInfo, error) {
	return nil, errors.New("GetColumnsInfo() not implemented for base connection")
}

func (b *BaseConnection) GetMaterializedViews() ([]string, error) {
	return nil, errors.New("GetMaterializedViews() not implemented for base connection")
}

func (b *BaseConnection) GetSequences() ([]string, error) {
	return nil, errors.New("GetSequences() not implemented for base connection")
}

func (b *BaseConnection) GetSequenceInfo(name string) (*SequenceInfo, error) {
	return nil, errors.New("GetSequenceInfo() not implemented for base connection")
}

func (b *BaseConnection) GetRoutines() ([]RoutineInfo, error) {
	return nil, errors.New("GetRoutines() not implemented for base connection")
}

func (b *BaseConnection) GetArtifactCounts(ctx context.Context) (ArtifactCounts, error) {
	return ArtifactCounts{}, errors.New("GetArtifactCounts() not implemented for base connection")
}

func (b *BaseConnection) GetDefinition(kind, name string) (string, error) {
	return "", errors.New("GetDefinition() not implemented for base connection")
}

func (b *BaseConnection) BuildUpdateStatement(
	tableName, columnName, currentValue, pkColumn, pkValue string,
) string {
	escapedValue := strings.ReplaceAll(currentValue, "'", "''")

	if pkColumn != "" && pkValue != "" {
		escapedPkValue := strings.ReplaceAll(pkValue, "'", "''")
		return fmt.Sprintf(
			"UPDATE %s\nSET %s = '%s'\nWHERE %s = '%s';",
			tableName,
			columnName,
			escapedValue,
			pkColumn,
			escapedPkValue,
		)
	}

	return fmt.Sprintf(
		"-- No primary key specified. Edit WHERE clause manually.\nUPDATE %s\nSET %s = '%s'\nWHERE <condition>;",
		tableName,
		columnName,
		escapedValue,
	)
}

func (b *BaseConnection) BuildDeleteStatement(tableName, primaryKeyCol, pkValue string) string {
	escapedPkValue := strings.ReplaceAll(pkValue, "'", "''")

	return fmt.Sprintf(
		"DELETE FROM %s\nWHERE %s = '%s';",
		tableName,
		primaryKeyCol,
		escapedPkValue,
	)
}

func (b *BaseConnection) GetPlaceholder(paramIndex int) string {
	return "?"
}

func (b *BaseConnection) ApplyRowLimit(sql string, limit int) string {
	trimmedSQL := strings.ToUpper(strings.TrimSpace(sql))
	if !strings.HasPrefix(trimmedSQL, "SELECT") &&
		!strings.HasPrefix(trimmedSQL, "WITH") {
		return sql
	}

	cleanSQL := strings.TrimRight(strings.TrimSpace(sql), ";")

	limitPattern := regexp.MustCompile(`(?i)\bLIMIT\s+\d+\s*(?:OFFSET\s+\d+)?$`)
	if limitPattern.MatchString(cleanSQL) {
		return sql
	}

	return fmt.Sprintf("%s\nLIMIT %d", cleanSQL, limit)
}

func (b *BaseConnection) GetName() string { return b.Name }

func (b *BaseConnection) GetDbType() string { return b.DbType }

func (b *BaseConnection) GetConnString() string { return b.ConnString }

func (b *BaseConnection) GetQueries() map[string]Query { return b.Queries }

func (b *BaseConnection) SetQueries(
	queries map[string]Query,
) {
	b.Queries = queries
}

func (b *BaseConnection) GetSchema() string { return b.Schema }

func (b *BaseConnection) SetSchema(
	schema string,
) {
	b.Schema = schema
}

// countQuery runs a single-value COUNT query and returns the number.
func countQuery(ctx context.Context, db *sql.DB, query string, args ...any) (int, error) {
	var n int
	if err := db.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}
