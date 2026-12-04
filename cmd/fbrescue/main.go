// Command fbrescue reads Firebird database files without the Firebird engine
// and recovers data from them. It never modifies the source file.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
)

// version is set by release builds (-ldflags "-X main.version=v1.2.3");
// go install of a tagged version gets it from the module version.
var version = "dev"

// jsonSchemaVersion changes only when a JSON document makes a breaking
// change. See docs/json.md for the compatibility promise and field lists.
const jsonSchemaVersion = 1

func init() {
	if bi, ok := debug.ReadBuildInfo(); ok && version == "dev" && strings.HasPrefix(bi.Main.Version, "v") {
		version = bi.Main.Version
	}
}

const usage = `fbrescue - read-only data recovery for Firebird 2.5-5.0 databases.
The source database file is never modified.

Usage:
  fbrescue <command> [options] <db>

Commands:
  info    <db>                header, ODS version, flags, warnings
  scan    <db>                page map, damage, per-table summary
  tables  <db>                schema of the user tables (CREATE TABLE)
  export  <db> --out <dir>    export the user tables
  load    <db> --target <DSN> load into an existing empty database on a Firebird server
  page    <db> <N>            decode one page: header, pointer slots, records and their values
  report  <db>                JSON report to attach to a bug report: structure and problems
                              found, no data, table and column names replaced by numbers
  version                     print the version

Options:
  --json                      machine-readable output (info, scan, tables, page, export, load)
  --target USER@HOST/DB       load: existing empty target; password comes from FBRESCUE_PASSWORD
  --format csv|sql|jsonl      export: file format (default csv)
  --excel                     export: CSV that Excel opens by double-click where the decimal separator
                              is a comma: UTF-8 BOM, ';' between fields, decimal comma in numbers
  --table NAME                export, load: only this table; repeat for more
  --charset NAME              export, load: decode CHARACTER SET NONE text as NAME, e.g. WIN1251
  --include-deleted           export: also write deleted rows still on disk, to <table>.deleted.<format>
  --versions all              export: also write every record version still on disk, with its
                              transaction and state, to <table>.versions.<format>
  --ddl FILE                  export, tables, load: CREATE TABLE statements for tables whose definition
                              is lost from the database (e.g. a schema.sql of an earlier export)

load does not create or overwrite a database file. Create the empty target first.
All rows commit together only after complete recovery. On an ordinary error the
rows roll back and newly created empty tables are dropped. Never put the target
password in the command line; set FBRESCUE_PASSWORD instead.

Exit status: 0 ok, 1 error, 2 problems found (scan) or data left out (export/load).
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 1
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "-h", "--help", "help":
		_, _ = fmt.Fprint(stdout, usage)
		return 0
	case "version":
		_, _ = fmt.Fprintln(stdout, "fbrescue", version)
		return 0
	case "info", "scan", "tables", "export", "load", "page", "report":
		a, err := parseArgs(cmd, rest)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "fbrescue %s: %v\n", cmd, err)
			return 1
		}
		switch cmd {
		case "info":
			return runInfo(a.path, a.json, stdout, stderr)
		case "scan":
			return runScan(a.path, a.json, stdout, stderr)
		case "tables":
			return runTables(a, stdout, stderr)
		case "page":
			return runPage(a, stdout, stderr)
		case "report":
			return runReport(a, stdout, stderr)
		case "load":
			return runLoad(a, stdout, stderr)
		}
		return runExport(a, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "fbrescue: unknown command %q\n\n%s", cmd, usage)
		return 1
	}
}

type cliArgs struct {
	path           string
	json           bool
	includeDeleted bool
	excel          bool
	out            string
	format         string
	charset        string
	ddl            string
	versions       string
	target         string
	tables         []string
	pageNo         string // page: the page number
}

// parseArgs accepts one database path and options anywhere on the line,
// as --name value or --name=value.
func parseArgs(cmd string, in []string) (cliArgs, error) {
	a := cliArgs{format: "csv"}
	valued := map[string]*string{"out": &a.out, "format": &a.format, "charset": &a.charset, "ddl": &a.ddl, "versions": &a.versions, "target": &a.target, "table": nil}
	var paths []string
	for i := 0; i < len(in); i++ {
		arg := in[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			paths = append(paths, arg)
			continue
		}
		name, val, hasVal := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if name == "json" && !hasVal {
			a.json = true
			continue
		}
		if name == "include-deleted" && !hasVal && cmd == "export" {
			a.includeDeleted = true
			continue
		}
		if name == "excel" && !hasVal && cmd == "export" {
			a.excel = true
			continue
		}
		dst, ok := valued[name]
		if !ok || !valueOptionAllowed(cmd, name) {
			return a, fmt.Errorf("unknown option %s", arg)
		}
		if !hasVal {
			if i+1 >= len(in) {
				return a, fmt.Errorf("option %s needs a value", arg)
			}
			i++
			val = in[i]
		}
		if dst == nil {
			a.tables = append(a.tables, val)
		} else {
			*dst = val
		}
	}
	if cmd == "page" {
		if len(paths) != 2 {
			return a, fmt.Errorf("expected a database file and a page number")
		}
		a.pageNo, paths = paths[1], paths[:1]
	}
	if len(paths) != 1 {
		return a, fmt.Errorf("expected one database file, got %d arguments", len(paths))
	}
	a.path = paths[0]
	if cmd == "export" {
		if a.out == "" {
			return a, fmt.Errorf("--out <directory> is required")
		}
		if a.format != "csv" && a.format != "sql" && a.format != "jsonl" {
			return a, fmt.Errorf("unknown format %q: use csv, sql or jsonl", a.format)
		}
		if a.excel && a.format != "csv" {
			return a, fmt.Errorf("--excel writes CSV; it cannot be combined with --format %s", a.format)
		}
		if a.versions != "" && a.versions != "all" && a.versions != "visible" {
			return a, fmt.Errorf("unknown --versions %q: use all or visible", a.versions)
		}
	}
	if cmd == "load" && a.target == "" {
		return a, fmt.Errorf("--target USER@HOST/DB is required")
	}
	return a, nil
}

func valueOptionAllowed(cmd, name string) bool {
	switch cmd {
	case "export":
		return name != "target"
	case "load":
		return name == "target" || name == "table" || name == "charset" || name == "ddl"
	case "tables":
		return name == "ddl"
	}
	return false
}

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
