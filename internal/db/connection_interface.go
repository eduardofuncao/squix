package db

import (
	"context"
	"database/sql"
)

type DatabaseConnection interface {
	Open() error
	Ping() error
	Close() error
	Query(queryName string, args ...any) (any, error)
	ExecQuery(sql string, args ...any) (*sql.Rows, error)
	Exec(sql string, args ...any) (sql.Result, error)
	GetInfoSQL(infoType string) string
	GetTables() ([]string, error)
	GetViews() ([]string, error)
	GetTableMetadata(tableName string) (*TableMetadata, error)
	GetForeignKeys(tableName string) ([]ForeignKey, error)
	GetForeignKeysReferencingTable(tableName string) ([]ForeignKey, error)
	GetUniqueConstraints(tableName string) ([]string, error)
	GetIndexes(tableName string) ([]IndexInfo, error)
	GetColumnsInfo(tableName string) ([]ColumnInfo, error)
	GetMaterializedViews() ([]string, error)
	GetSequences() ([]string, error)
	GetSequenceInfo(name string) (*SequenceInfo, error)
	GetRoutines() ([]RoutineInfo, error)
	GetArtifactCounts(ctx context.Context) (ArtifactCounts, error)
	GetDefinition(kind, name string) (string, error)
	BuildUpdateStatement(
		tableName, columnName, currentValue, pkColumn, pkValue string,
	) string
	BuildDeleteStatement(tableName, primaryKeyCol, pkValue string) string
	ApplyRowLimit(sql string, limit int) string
	GetPlaceholder(paramIndex int) string

	GetName() string
	GetDbType() string
	GetConnString() string
	GetSchema() string
	GetQueries() map[string]Query

	SetSchema(string)
	SetQueries(map[string]Query)
}
