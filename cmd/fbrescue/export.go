package main

import (
	"fmt"
	"io"
	"path/filepath"

	"github.com/formeo/fbrescue/internal/export"
	"github.com/formeo/fbrescue/internal/fdb"
	"github.com/formeo/fbrescue/internal/meta"
)

type columnJSON struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	NotNull  bool   `json:"not_null"`
	Exported bool   `json:"exported"`
	Note     string `json:"note,omitempty"`
}

type tableJSON struct {
	ID      int          `json:"id"`
	Name    string       `json:"name"`
	Formats int          `json:"formats"`
	Columns []columnJSON `json:"columns"`
}

type tablesJSON struct {
	SchemaVersion int         `json:"schema_version"`
	Tables        []tableJSON `json:"tables"`
	Warnings      []string    `json:"warnings"`
}

type exportJSON struct {
	SchemaVersion int `json:"schema_version"`
	*export.Result
}

func runTables(a cliArgs, stdout, stderr io.Writer) int {
	db, err := fdb.Open(a.path)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "fbrescue tables: %v\n", err)
		return 1
	}
	defer func() { _ = db.Close() }()
	cat, err := meta.Load(db)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "fbrescue tables: %v\n", err)
		return 1
	}
	if a.ddl != "" {
		if err := export.ApplyDDL(cat, a.ddl); err != nil {
			_, _ = fmt.Fprintf(stderr, "fbrescue tables: %v\n", err)
			return 1
		}
	}
	out := tablesJSON{SchemaVersion: jsonSchemaVersion, Tables: []tableJSON{}, Warnings: append(warnings(db), cat.Warnings...)}
	for _, t := range cat.Tables {
		tj := tableJSON{ID: int(t.ID), Name: t.Name, Formats: len(t.Formats), Columns: []columnJSON{}}
		for _, c := range t.Columns {
			typ := c.SQLType()
			if c.Computed {
				typ = "COMPUTED BY"
			}
			note := ""
			switch {
			case c.Computed:
				note = "computed: expression not stored"
			case c.Field.Type == meta.TypeArray:
				note = "array column"
			case !export.Supported(c):
				note = "unsupported type " + typ
			}
			tj.Columns = append(tj.Columns, columnJSON{Name: c.Name, Type: typ, NotNull: c.NotNull,
				Exported: export.Supported(c), Note: note})
		}
		out.Tables = append(out.Tables, tj)
	}
	if a.json {
		writeJSON(stdout, out)
	} else {
		for _, t := range cat.Tables {
			_, _ = fmt.Fprintf(stdout, "%s;\n\n", t.CreateSQL())
		}
	}
	for _, w := range out.Warnings {
		_, _ = fmt.Fprintf(stderr, "⚠ %s\n", w)
	}
	return 0
}

func runExport(a cliArgs, stdout, stderr io.Writer) int {
	db, err := fdb.Open(a.path)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "fbrescue export: %v\n", err)
		return 1
	}
	defer func() { _ = db.Close() }()
	cat, err := meta.Load(db)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "fbrescue export: %v\n", err)
		return 1
	}
	if a.ddl != "" {
		if err := export.ApplyDDL(cat, a.ddl); err != nil {
			_, _ = fmt.Fprintf(stderr, "fbrescue export: %v\n", err)
			return 1
		}
	}
	opts := export.Options{Format: a.format, Dir: a.out, Tables: a.tables, Charset: a.charset,
		IncludeDeleted: a.includeDeleted, Versions: a.versions, Excel: a.excel}
	var progress io.Writer
	if !a.json {
		progress = stderr
	}
	res, err := export.Run(cat, opts, progress)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "fbrescue export: %v\n", err)
		return 1
	}
	res.Warnings = append(warnings(db), res.Warnings...)
	if a.json {
		writeJSON(stdout, exportJSON{SchemaVersion: jsonSchemaVersion, Result: res})
	} else {
		for _, t := range res.Tables {
			mark := "✓"
			if t.Warned || t.Skipped > 0 {
				mark = "⚠"
			}
			_, _ = fmt.Fprintf(stdout, "%-24s %10d rows  %s\n", t.Name, t.Rows, mark)
			for _, col := range t.OmittedColumns {
				_, _ = fmt.Fprintf(stdout, "  omitted column %s\n", col)
			}
			if t.Deleted > 0 {
				_, _ = fmt.Fprintf(stdout, "  %s: %d deleted rows\n", t.DeletedFile, t.Deleted)
			}
			if t.Versions > 0 {
				_, _ = fmt.Fprintf(stdout, "  %s: %d versions\n", t.VersionsFile, t.Versions)
			}
		}
		_, _ = fmt.Fprintf(stdout, "Wrote %s: schema.sql and %d %s files\n", a.out, len(res.Tables), a.format)
	}
	for _, w := range res.Warnings {
		_, _ = fmt.Fprintf(stderr, "⚠ %s\n", w)
	}
	for _, n := range res.Notes {
		_, _ = fmt.Fprintf(stderr, "  %s\n", n)
	}
	if res.Errors > 0 {
		_, _ = fmt.Fprintf(stderr, "%d rows or values could not be recovered; see %s\n", res.Errors, filepath.Join(a.out, "_errors.jsonl"))
	}
	if res.Errors > 0 || res.Skipped() > 0 || len(res.Warnings) > 0 {
		return 2
	}
	return 0
}
