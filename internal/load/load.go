// Package load writes recovered rows to an existing, empty Firebird database.
package load

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/formeo/fbrescue/internal/export"
	"github.com/formeo/fbrescue/internal/meta"
	"github.com/formeo/fbrescue/internal/value"
	_ "github.com/nakagami/firebirdsql"
)

// ErrIncomplete reports that recovery was not complete, so nothing was committed.
var ErrIncomplete = errors.New("recovered data is incomplete; load rolled back")

// Result summarizes a load. Committed is true only after every recovered table
// and row has been written without data-loss warnings.
type Result struct {
	Committed   bool               `json:"committed"`
	Tables      []*TableResult     `json:"tables"`
	Warnings    []string           `json:"warnings"`
	Notes       []string           `json:"notes"`
	Errors      int                `json:"errors"`
	Diagnostics []export.ErrorLine `json:"diagnostics"`
}

// TableResult summarizes one recovered table.
type TableResult struct {
	Name    string   `json:"name"`
	Rows    int      `json:"rows"`
	Skipped int      `json:"skipped"`
	Omitted []string `json:"omitted_columns,omitempty"`
}

// Run loads selected tables through dsn. The target must already exist and
// contain no user relations. Rows share one transaction: any error or
// incomplete recovery rolls them back and drops the newly created empty schema.
func Run(ctx context.Context, cat *meta.Catalog, dsn string, names []string, opt value.Options) (*Result, error) {
	out := &Result{Tables: []*TableResult{}, Warnings: []string{}, Notes: []string{}, Diagnostics: []export.ErrorLine{}}
	tables, err := export.SelectTables(cat, names)
	if err != nil {
		return out, err
	}
	if len(tables) == 0 {
		return out, errors.New("the source has no user tables to load")
	}

	db, err := sql.Open("firebirdsql", dsn)
	if err != nil {
		return out, err
	}
	defer func() { _ = db.Close() }()
	// One connection makes the emptiness check, DDL and row inserts refer to
	// the same attachment and avoids a second connection during a large load.
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		return out, fmt.Errorf("connect to target: %w", err)
	}
	var relations int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM RDB$RELATIONS WHERE COALESCE(RDB$SYSTEM_FLAG, 0) = 0").Scan(&relations); err != nil {
		return out, fmt.Errorf("check target schema: %w", err)
	}
	if relations != 0 {
		return out, fmt.Errorf("target is not empty: it contains %d user relations", relations)
	}

	schemaTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return out, fmt.Errorf("begin schema transaction: %w", err)
	}
	schemaCommitted := false
	defer func() {
		if !schemaCommitted {
			_ = schemaTx.Rollback()
		}
	}()
	for _, t := range tables {
		stmt, err := createTable(t)
		if err != nil {
			return out, fmt.Errorf("table %s: schema: %w", t.Name, err)
		}
		if _, err := schemaTx.ExecContext(ctx, stmt); err != nil {
			return out, fmt.Errorf("table %s: create: %w", t.Name, err)
		}
	}
	// Firebird cannot prepare DML against a table whose metadata exists only
	// in the current, uncommitted transaction. Commit the empty schema first.
	if err := schemaTx.Commit(); err != nil {
		return out, fmt.Errorf("commit target schema: %w", err)
	}
	schemaCommitted = true

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		cleanupErr := dropTables(ctx, db, tables)
		return out, errors.Join(fmt.Errorf("begin row transaction: %w", err), cleanupErr)
	}
	rowsCommitted := false
	defer func() {
		if !rowsCommitted {
			_ = tx.Rollback()
		}
	}()
	inserts := map[uint16]*sql.Stmt{}
	defer func() {
		for _, stmt := range inserts {
			_ = stmt.Close()
		}
	}()
	sink := func(t *meta.Table, cols []*meta.Column, vals []any) error {
		stmt := inserts[t.ID]
		if stmt == nil {
			sqlText := insertStatement(t, cols)
			stmt, err = tx.PrepareContext(ctx, sqlText)
			if err != nil {
				return fmt.Errorf("prepare insert: %w", err)
			}
			inserts[t.ID] = stmt
		}
		args := make([]any, len(vals))
		for i, v := range vals {
			args[i], err = parameter(v, false)
			if err != nil {
				return fmt.Errorf("column %s: %w", cols[i].Name, err)
			}
		}
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			return fmt.Errorf("insert row: %w", err)
		}
		return nil
	}
	recovered, err := export.Stream(cat, names, opt, sink, func(e export.ErrorLine) {
		out.Diagnostics = append(out.Diagnostics, e)
	})
	if recovered != nil {
		copyResult(out, recovered)
	}
	if err != nil || recovered == nil || recovered.Partial() {
		if err == nil {
			if recovered == nil {
				err = errors.New("recovery ended without a result; load rolled back")
			} else {
				err = ErrIncomplete
			}
		}
		_ = tx.Rollback()
		cleanupErr := dropTables(ctx, db, tables)
		return out, errors.Join(err, cleanupErr)
	}
	if err := tx.Commit(); err != nil {
		// A network failure can make the outcome ambiguous. Never issue DROP
		// TABLE after an uncertain commit: the rows may have reached the target.
		return out, fmt.Errorf("commit target (outcome may be uncertain; schema left in place): %w", err)
	}
	rowsCommitted = true
	out.Committed = true
	return out, nil
}

func dropTables(ctx context.Context, db *sql.DB, tables []*meta.Table) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin schema cleanup: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	for i := len(tables) - 1; i >= 0; i-- {
		if _, err := tx.ExecContext(ctx, "DROP TABLE "+quote(tables[i].Name)); err != nil {
			return fmt.Errorf("drop table %s after rollback: %w", tables[i].Name, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit schema cleanup: %w", err)
	}
	committed = true
	return nil
}

func copyResult(out *Result, in *export.Result) {
	out.Warnings = in.Warnings
	out.Notes = in.Notes
	out.Errors = in.Errors
	for _, t := range in.Tables {
		out.Tables = append(out.Tables, &TableResult{Name: t.Name, Rows: t.Rows, Skipped: t.Skipped, Omitted: t.Omitted})
	}
}

func createTable(t *meta.Table) (string, error) {
	var b strings.Builder
	if err := export.WriteSchema(&b, []*meta.Table{t}); err != nil {
		return "", err
	}
	lines := make([]string, 0, len(t.Columns)+2)
	for _, line := range strings.Split(b.String(), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "--") {
			lines = append(lines, line)
		}
	}
	stmt := strings.TrimSpace(strings.Join(lines, "\n"))
	const footer = "\nCOMMIT;"
	if !strings.HasSuffix(stmt, footer) {
		return "", errors.New("could not find the end of CREATE TABLE")
	}
	stmt = strings.TrimSpace(strings.TrimSuffix(stmt, footer))
	stmt = strings.TrimSpace(strings.TrimSuffix(stmt, ";"))
	if !strings.HasPrefix(stmt, "CREATE TABLE ") {
		return "", errors.New("could not generate CREATE TABLE")
	}
	return stmt, nil
}

func insertStatement(t *meta.Table, cols []*meta.Column) string {
	var b strings.Builder
	b.WriteString("INSERT INTO ")
	b.WriteString(quote(t.Name))
	if len(cols) == 0 {
		b.WriteString(" DEFAULT VALUES")
		return b.String()
	}
	b.WriteString(" (")
	placeholders := make([]string, len(cols))
	for i, c := range cols {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(quote(c.Name))
		placeholders[i] = "?"
	}
	b.WriteString(") VALUES (")
	b.WriteString(strings.Join(placeholders, ", "))
	b.WriteString(")")
	return b.String()
}

func quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
