package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/eduardofuncao/squix/internal/db"
	"github.com/eduardofuncao/squix/internal/explorer"
	"github.com/eduardofuncao/squix/internal/run"
	"github.com/eduardofuncao/squix/internal/spinner"
	"github.com/eduardofuncao/squix/internal/styles"
	"github.com/eduardofuncao/squix/internal/table"
)

const (
	artifactTables    = "tables"
	artifactViews     = "views"
	artifactMatViews  = "matviews"
	artifactSequences = "sequences"
	artifactRoutines  = "routines"
)

var allArtifacts = []string{
	artifactTables,
	artifactViews,
	artifactMatViews,
	artifactSequences,
	artifactRoutines,
}

type exploreFlags struct {
	oneline  bool
	limit    int
	selected map[string]bool
}

func parseExploreFlags() (exploreFlags, []string) {
	flags := exploreFlags{selected: map[string]bool{}}
	remainingArgs := []string{}
	args := os.Args[2:]

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--oneline", "-o":
			flags.oneline = true
		case "--tables", "--views", "--matviews", "--sequences", "--routines":
			flags.selected[strings.TrimPrefix(arg, "--")] = true
		case "--limit", "-l":
			if i+1 < len(args) {
				if parsed, err := strconv.Atoi(args[i+1]); err == nil {
					flags.limit = parsed
				}
				i++
			}
		default:
			if !strings.HasPrefix(arg, "-") {
				remainingArgs = append(remainingArgs, arg)
			}
		}
	}

	return flags, remainingArgs
}

func (f exploreFlags) artifactTypes() []string {
	if len(f.selected) == 0 {
		return allArtifacts
	}
	out := []string{}
	for _, a := range allArtifacts {
		if f.selected[a] {
			out = append(out, a)
		}
	}
	return out
}

func (a *App) handleExplore() {
	flags, args := parseExploreFlags()

	if len(args) > 0 && isSupportedFile(args[0]) {
		if _, err := os.Stat(args[0]); err != nil {
			printError("File not found: %s", args[0])
		}
		if err := a.handleExploreFile(args[0]); err != nil {
			printError("%v", err)
		}
		return
	}

	if a.config.CurrentConnection == "" {
		printError("No active connection. Use 'squix switch <connection>' or 'squix init' first")
	}

	conn := a.config.LiveConnection(a.config.CurrentConnection)

	if err := conn.Open(); err != nil {
		printError(
			"Could not open connection to %s: %v",
			a.config.CurrentConnection,
			err,
		)
	}
	defer conn.Close()

	// Direct table access: squix explore <table> [-l N]
	if len(args) > 0 {
		a.openTableResults(conn, args[0], flags.limit)
		return
	}

	if flags.oneline {
		a.printArtifacts(conn, flags.artifactTypes())
		return
	}

	a.runExplorerLoop(conn, flags.artifactTypes())
}

func (a *App) runExplorerLoop(conn db.DatabaseConnection, artifactTypes []string) {
	done := make(chan struct{})
	go spinner.CircleWaitWithTimer(done)

	want := func(t string) bool { return slices.Contains(artifactTypes, t) }

	artifacts := explorer.Artifacts{}

	if want(artifactTables) {
		tables, err := conn.GetTables()
		if err != nil {
			printError("Could not list tables: %v", err)
		}
		artifacts.Tables = tables
	}
	if want(artifactViews) {
		views, err := conn.GetViews()
		if err != nil {
			printError("Could not list views: %v", err)
		}
		artifacts.Views = views
	}
	if want(artifactMatViews) {
		matViews, err := conn.GetMaterializedViews()
		if err != nil {
			printWarning("Could not list materialized views: %v", err)
		} else {
			artifacts.MatViews = matViews
		}
	}
	if want(artifactSequences) {
		sequences, err := conn.GetSequences()
		if err != nil {
			printWarning("Could not list sequences: %v", err)
		} else {
			artifacts.Sequences = sequences
		}
	}
	if want(artifactRoutines) {
		routines, err := conn.GetRoutines()
		if err != nil {
			printWarning("Could not list routines: %v", err)
		} else {
			for _, r := range routines {
				artifacts.Routines = append(artifacts.Routines, explorer.Routine{
					Name: r.Name,
					Kind: r.Kind,
				})
			}
		}
	}

	spinner.Stop(done)

	model := explorer.New(
		conn,
		artifacts,
		a.config.UIVisibility,
		a.config.KeyMap,
	)

	for {
		next, err := explorer.Render(model)
		if err != nil {
			printError("Error rendering explorer: %v", err)
		}

		name := next.SelectedTable()
		model = next.Reopen()

		switch next.PendingAction() {
		case explorer.ActionSelectAll:
			if a.openTableResults(conn, name, 0) == 0 {
				model.SetStatusMessage(styles.Faint.Render(
					fmt.Sprintf("%s is empty (0 rows)", name),
				))
			}
		case explorer.ActionColumns:
			if !a.openColumnsResults(conn, name) {
				model.SetStatusMessage(styles.Faint.Render(
					fmt.Sprintf("No columns found for %s", name),
				))
			}
		case explorer.ActionIndexes:
			if !a.openIndexesResults(conn, name) {
				model.SetStatusMessage(styles.Faint.Render(
					fmt.Sprintf("No indexes found for %s", name),
				))
			}
		default:
			return
		}
	}
}

// handleReplExplore handles the explore command inside the REPL. With an
// argument it opens the table directly; otherwise it opens the explorer.
func (a *App) handleReplExplore(conn db.DatabaseConnection, args []string) {
	if len(args) > 0 {
		a.openTableResults(conn, args[0], 0)
		return
	}
	a.runExplorerLoop(conn, allArtifacts)
}

func (a *App) printArtifacts(conn db.DatabaseConnection, artifactTypes []string) {
	want := func(t string) bool { return slices.Contains(artifactTypes, t) }

	if want(artifactTables) {
		tables, err := conn.GetTables()
		if err != nil {
			printError("Could not list tables: %v", err)
		}
		for _, t := range tables {
			fmt.Println(strings.TrimSpace(t))
		}
	}

	if want(artifactViews) {
		views, err := conn.GetViews()
		if err != nil {
			printError("Could not list views: %v", err)
		}
		for _, v := range views {
			fmt.Println(strings.TrimSpace(v))
		}
	}

	if want(artifactMatViews) {
		matViews, err := conn.GetMaterializedViews()
		if err != nil {
			printWarning("Could not list materialized views: %v", err)
		}
		for _, v := range matViews {
			fmt.Println(strings.TrimSpace(v))
		}
	}

	if want(artifactSequences) {
		sequences, err := conn.GetSequences()
		if err != nil {
			printWarning("Could not list sequences: %v", err)
		}
		for _, s := range sequences {
			fmt.Println(strings.TrimSpace(s))
		}
	}

	if want(artifactRoutines) {
		routines, err := conn.GetRoutines()
		if err != nil {
			printWarning("Could not list routines: %v", err)
		}
		for _, r := range routines {
			fmt.Println(strings.TrimSpace(r.Name))
		}
	}
}

// openTableResults renders SELECT * for the given table and returns the
// number of rows shown (0 when the table is empty)
func (a *App) openTableResults(conn db.DatabaseConnection, tableName string, limit int) int {
	sqlQuery := fmt.Sprintf("SELECT * FROM %s", tableName)
	if limit <= 0 {
		limit = a.config.DefaultRowLimit
	}
	if limit > 0 {
		sqlQuery = conn.ApplyRowLimit(sqlQuery, limit)
	}

	query := db.Query{
		Name:      tableName,
		SQL:       sqlQuery,
		TableName: tableName,
		Id:        -1,
	}

	if metadata, err := conn.GetTableMetadata(tableName); err == nil && metadata != nil {
		query.PrimaryKeys = metadata.PrimaryKeys
	}

	var onRerun func(string) error
	onRerun = func(newSQL string) error {
		_, err := run.ExecuteSelect(newSQL, tableName, run.ExecutionParams{
			Query:      db.Query{Name: tableName, SQL: newSQL},
			Connection: conn,
			Config:     a.config,
			OnRerun:    onRerun,
		})
		return err
	}

	rowsShown, err := run.ExecuteSelect(sqlQuery, tableName, run.ExecutionParams{
		Query:        query,
		Connection:   conn,
		Config:       a.config,
		SaveCallback: a.saveQueryFromTable,
		OnRerun:      onRerun,
	})
	if err != nil {
		printError("%v", err)
	}
	return rowsShown
}

// openColumnsResults renders column metadata; returns false when nothing
// was found so the caller can show feedback
func (a *App) openColumnsResults(conn db.DatabaseConnection, name string) bool {
	columnsInfo, err := conn.GetColumnsInfo(name)
	if err != nil {
		return a.openColumnsResultsLegacy(conn, name)
	}
	if len(columnsInfo) == 0 {
		return false
	}

	pkSet := map[string]bool{}
	uniqueSet := map[string]bool{}
	fkMap := map[string]string{}
	if metadata, mErr := conn.GetTableMetadata(name); mErr == nil && metadata != nil {
		for _, pk := range metadata.PrimaryKeys {
			pkSet[pk] = true
		}
		for _, uc := range metadata.UniqueConstraints {
			uniqueSet[uc] = true
		}
		for _, fk := range metadata.ForeignKeys {
			fkMap[strings.ToLower(fk.Column)] = fk.ReferencedTable + "." + fk.ReferencedColumn
		}
	}

	columns := []string{"#", "column", "type", "nullable", "default", "constraints"}

	data := make([][]string, 0, len(columnsInfo))
	for i, col := range columnsInfo {
		var parts []string
		if pkSet[col.Name] {
			parts = append(parts, "pk")
		}
		if col.AutoIncrement {
			parts = append(parts, "autoinc")
		}
		if uniqueSet[col.Name] {
			parts = append(parts, "unique")
		}
		if ref := fkMap[strings.ToLower(col.Name)]; ref != "" {
			parts = append(parts, "fk→"+ref)
		}

		nullable := "NO"
		if col.Nullable {
			nullable = "YES"
		}

		data = append(data, []string{
			strconv.Itoa(i + 1),
			col.Name,
			col.Type,
			nullable,
			col.Default,
			strings.Join(parts, ", "),
		})
	}

	vis := a.config.UIVisibility
	vis.QuerySQL = false

	q := db.Query{Name: fmt.Sprintf("%s columns", name)}

	if _, err := table.Render(
		columns,
		nil,
		data,
		0,
		conn,
		"",
		"",
		q,
		a.config.DefaultColumnWidth,
		vis,
		a.config.KeyMap,
		nil,
	); err != nil {
		printError("Error rendering columns: %v", err)
	}
	return true
}

func (a *App) openColumnsResultsLegacy(conn db.DatabaseConnection, name string) bool {
	metadata, err := conn.GetTableMetadata(name)
	if err != nil {
		fmt.Println(styles.Error.Render(fmt.Sprintf("Could not load columns for %s: %v", name, err)))
		return false
	}
	if metadata == nil {
		fmt.Println(styles.Error.Render(fmt.Sprintf("No metadata available for %s", name)))
		return false
	}

	columns := []string{"column", "type", "pk", "fk", "unique"}

	pkSet := make(map[string]bool, len(metadata.PrimaryKeys))
	for _, pk := range metadata.PrimaryKeys {
		pkSet[pk] = true
	}
	uniqueSet := make(map[string]bool, len(metadata.UniqueConstraints))
	for _, uc := range metadata.UniqueConstraints {
		uniqueSet[uc] = true
	}
	fkMap := make(map[string]string, len(metadata.ForeignKeys))
	for _, fk := range metadata.ForeignKeys {
		fkMap[strings.ToLower(fk.Column)] = fk.ReferencedTable + "." + fk.ReferencedColumn
	}

	data := make([][]string, 0, len(metadata.Columns))
	for i, col := range metadata.Columns {
		typ := ""
		if i < len(metadata.ColumnTypes) {
			typ = metadata.ColumnTypes[i]
		}

		pkMark := ""
		if pkSet[col] {
			pkMark = "✓"
		}

		fkRef := fkMap[strings.ToLower(col)]

		uniqueMark := ""
		if uniqueSet[col] {
			uniqueMark = "✓"
		}

		data = append(data, []string{col, typ, pkMark, fkRef, uniqueMark})
	}
	if len(data) == 0 {
		return false
	}

	vis := a.config.UIVisibility
	vis.QuerySQL = false

	q := db.Query{Name: fmt.Sprintf("%s columns", name)}

	if _, err := table.Render(
		columns,
		nil,
		data,
		0,
		conn,
		"",
		"",
		q,
		a.config.DefaultColumnWidth,
		vis,
		a.config.KeyMap,
		nil,
	); err != nil {
		printError("Error rendering columns: %v", err)
	}
	return true
}

// openIndexesResults renders index metadata; returns false when nothing
// was found so the caller can show feedback
func (a *App) openIndexesResults(conn db.DatabaseConnection, name string) bool {
	indexes, err := conn.GetIndexes(name)
	if err != nil {
		fmt.Println(styles.Error.Render(fmt.Sprintf("Could not load indexes for %s: %v", name, err)))
		return false
	}
	if len(indexes) == 0 {
		return false
	}

	columns := []string{"index", "columns", "unique", "definition"}

	data := make([][]string, 0, len(indexes))
	for _, idx := range indexes {
		uniqueMark := ""
		if idx.Unique {
			uniqueMark = "✓"
		}
		data = append(data, []string{idx.Name, strings.Join(idx.Columns, ", "), uniqueMark, idx.Definition})
	}

	vis := a.config.UIVisibility
	vis.QuerySQL = false

	q := db.Query{Name: fmt.Sprintf("%s indexes", name)}

	if _, err := table.Render(
		columns,
		nil,
		data,
		0,
		conn,
		"",
		"",
		q,
		a.config.DefaultColumnWidth,
		vis,
		a.config.KeyMap,
		nil,
	); err != nil {
		printError("Error rendering indexes: %v", err)
	}
	return true
}

var supportedFileTypes = map[string]bool{
	".csv": true,
}

func isSupportedFile(arg string) bool {
	return supportedFileTypes[strings.ToLower(filepath.Ext(arg))]
}

func parseCSV(path string) (columns []string, data [][]string, err error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, fmt.Errorf("could not open CSV file: %w", err)
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = true

	columns, err = reader.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("could not read CSV header: %w", err)
	}

	data, err = reader.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("could not read CSV data: %w", err)
	}

	return columns, data, nil
}

func (a *App) handleExploreFile(path string) error {
	columns, data, err := parseCSV(path)
	if err != nil {
		return err
	}

	columnTypes := make([]string, len(columns))
	_, err = table.Render(
		columns,
		columnTypes,
		data,
		0,
		nil,
		"",
		"",
		db.Query{},
		a.config.DefaultColumnWidth,
		a.config.UIVisibility,
		a.config.KeyMap,
		nil,
	)
	if err != nil {
		return fmt.Errorf("could not render table: %w", err)
	}

	return nil
}
