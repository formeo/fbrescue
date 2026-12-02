package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/formeo/fbrescue/internal/fdb"
	"github.com/formeo/fbrescue/internal/scan"
)

type scanJSON struct {
	SchemaVersion int      `json:"schema_version"`
	Warnings      []string `json:"warnings"`
	*scan.Report
}

func runScan(path string, asJSON bool, stdout, stderr io.Writer) int {
	db, err := fdb.Open(path)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "fbrescue scan: %v\n", err)
		return 1
	}
	defer func() { _ = db.Close() }()
	warns := warnings(db)
	var progress io.Writer
	if !asJSON {
		progress = stderr
	}
	r := scan.Run(db, progress)
	if asJSON {
		writeJSON(stdout, scanJSON{SchemaVersion: jsonSchemaVersion, Warnings: warns, Report: r})
	} else {
		printScan(stdout, r, warns)
	}
	if len(r.Problems) > 0 {
		return 2
	}
	return 0
}

func printScan(w io.Writer, r *scan.Report, warns []string) {
	_, _ = fmt.Fprintf(w, "Pages         %d total · %d in use · %d free\n", r.Pages, r.Used, r.Free)
	_, _ = fmt.Fprintf(w, "              %s\n", joinCounts(r.PageTypes, pageTypeOrder))
	if t := r.Transactions; t != nil {
		_, _ = fmt.Fprintf(w, "Transactions  1-%d: committed %d · active %d · dead %d · limbo %d\n",
			t.Next, t.Committed, t.Active, t.Dead, t.Limbo)
	}
	if len(r.Relations) > 0 {
		_, _ = fmt.Fprintf(w, "\n%-24s %13s %10s %10s %9s %9s\n", "Table", "Pointer pages", "Data pages", "Records", "Deleted", "Versions")
		for _, rel := range r.Relations {
			_, _ = fmt.Fprintf(w, "%-24s %13d %10d %10d %9d %9d\n",
				fmt.Sprintf("T%d", rel.ID), rel.PointerPages, rel.DataPages, rel.Records, rel.Deleted, rel.Versions)
		}
	}
	for _, warn := range warns {
		_, _ = fmt.Fprintf(w, "⚠ %s\n", warn)
	}
	if len(r.Problems) == 0 {
		_, _ = fmt.Fprintln(w, "\nNo problems found.")
		return
	}
	_, _ = fmt.Fprintf(w, "\n%d problems found:\n", len(r.Problems))
	for _, p := range r.Problems {
		loc := ""
		if p.Page != 0 {
			loc = fmt.Sprintf("page %d: ", p.Page)
		}
		_, _ = fmt.Fprintf(w, "  %s%s\n", loc, p.Message)
	}
}

var pageTypeOrder = []string{"data", "index", "index root", "pointer", "blob", "generator", "header", "page inventory", "transaction inventory", "type 10", "invalid type"}

func joinCounts(m map[string]int, order []string) string {
	var out []string
	seen := map[string]bool{}
	for _, k := range order {
		if m[k] > 0 {
			out = append(out, fmt.Sprintf("%s %d", k, m[k]))
			seen[k] = true
		}
	}
	for k, v := range m {
		if v > 0 && !seen[k] {
			out = append(out, fmt.Sprintf("%s %d", k, v))
		}
	}
	return strings.Join(out, " · ")
}
