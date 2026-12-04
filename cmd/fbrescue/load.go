package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	loadpkg "github.com/formeo/fbrescue/internal/load"
	"github.com/formeo/fbrescue/internal/value"
)

type loadJSON struct {
	SchemaVersion int `json:"schema_version"`
	*loadpkg.Result
}

func runLoad(a cliArgs, stdout, stderr io.Writer) int {
	dsn, err := loadDSN(a.target, os.Getenv("FBRESCUE_PASSWORD"))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "fbrescue load: %v\n", err)
		return 1
	}
	var opt value.Options
	if a.charset != "" {
		id, ok := value.CharsetByName(a.charset)
		if !ok || !value.Decodable(id) {
			_, _ = fmt.Fprintf(stderr, "fbrescue load: unknown or unsupported character set %q\n", a.charset)
			return 1
		}
		opt.NoneCharset = id
	}
	db, cat, ok := openCatalog("load", a, stderr)
	if !ok {
		return 1
	}
	defer func() { _ = db.Close() }()
	cat.Warnings = append(warnings(db), cat.Warnings...)

	res, err := loadpkg.Run(context.Background(), cat, dsn, a.tables, opt)
	if a.json && res != nil {
		writeJSON(stdout, loadJSON{SchemaVersion: jsonSchemaVersion, Result: res})
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "fbrescue load: %v\n", err)
		if !a.json {
			printLoadResult(stdout, res)
		}
		if errors.Is(err, loadpkg.ErrIncomplete) {
			return 2
		}
		return 1
	}
	if !a.json {
		printLoadResult(stdout, res)
	}
	return 0
}

// loadDSN accepts credentials only through the environment. In particular, a
// password in --target would be exposed in the process list and shell history.
func loadDSN(target, password string) (string, error) {
	target = strings.TrimPrefix(target, "firebird://")
	u, err := url.Parse("firebird://" + target)
	if err != nil {
		return "", fmt.Errorf("invalid --target: %w", err)
	}
	if u.User == nil || u.User.Username() == "" || u.Host == "" || u.Path == "" {
		return "", errors.New("--target must have the form USER@HOST/DB, for example SYSDBA@localhost//var/lib/firebird/recovered.fdb")
	}
	if _, present := u.User.Password(); present {
		return "", errors.New("do not put a password in --target; set FBRESCUE_PASSWORD instead")
	}
	u.User = url.UserPassword(u.User.Username(), password)
	return strings.TrimPrefix(u.String(), "firebird://"), nil
}

func printLoadResult(w io.Writer, res *loadpkg.Result) {
	if res == nil {
		return
	}
	rows := 0
	for _, t := range res.Tables {
		rows += t.Rows
		_, _ = fmt.Fprintf(w, "%-30s %10d rows", t.Name, t.Rows)
		if t.Skipped > 0 {
			_, _ = fmt.Fprintf(w, "  %d skipped", t.Skipped)
		}
		if len(t.Omitted) > 0 {
			_, _ = fmt.Fprintf(w, "  %d columns left out", len(t.Omitted))
		}
		_, _ = fmt.Fprintln(w)
	}
	if res.Committed {
		_, _ = fmt.Fprintf(w, "Loaded %d rows into %d tables; committed.\n", rows, len(res.Tables))
	} else {
		_, _ = fmt.Fprintln(w, "Load was not confirmed committed; inspect the target before retrying.")
	}
	for _, d := range res.Diagnostics {
		at := d.Table
		if d.Page != 0 {
			at += fmt.Sprintf(" page %d", d.Page)
		}
		if d.Line != nil {
			at += fmt.Sprintf(" line %d", *d.Line)
		}
		if d.Column != "" {
			at += "." + d.Column
		}
		_, _ = fmt.Fprintf(w, "  %s: %s\n", at, d.Reason)
	}
	for _, warning := range res.Warnings {
		_, _ = fmt.Fprintf(w, "⚠ %s\n", warning)
	}
	for _, note := range res.Notes {
		_, _ = fmt.Fprintf(w, "  %s\n", note)
	}
}
