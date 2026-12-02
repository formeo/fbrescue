package main

import (
	"fmt"
	"io"
	"os"

	"github.com/formeo/fbrescue/internal/fdb"
)

type infoJSON struct {
	SchemaVersion int         `json:"schema_version"`
	Files         []fileJSON  `json:"files"`
	PageSize      int         `json:"page_size"`
	Pages         uint32      `json:"pages"`
	Header        *headerJSON `json:"header"`
	Warnings      []string    `json:"warnings"`
}

type fileJSON struct {
	Path  string `json:"path"`
	First uint32 `json:"first_page"`
	Pages uint32 `json:"pages"`
}

type headerJSON struct {
	ODS        string   `json:"ods"`
	Firebird   string   `json:"firebird,omitempty"`
	Dialect    int      `json:"dialect"`
	Attributes []string `json:"attributes"`
	Unknown    uint16   `json:"unknown_flags,omitempty"`
	Created    string   `json:"created"`
	CreatedUTC bool     `json:"created_utc"`
	OIT        uint64   `json:"oldest_transaction"`
	OAT        uint64   `json:"oldest_active"`
	OST        uint64   `json:"oldest_snapshot"`
	Next       uint64   `json:"next_transaction"`
	NextAtt    int64    `json:"next_attachment"`
}

func runInfo(path string, asJSON bool, stdout, stderr io.Writer) int {
	db, err := fdb.Open(path)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "fbrescue info: %v\n", err)
		return 1
	}
	defer func() { _ = db.Close() }()

	out := infoJSON{SchemaVersion: jsonSchemaVersion, PageSize: db.PageSize, Pages: db.Pages, Warnings: warnings(db)}
	for _, f := range db.Files {
		out.Files = append(out.Files, fileJSON{Path: f.Path, First: f.FirstPage, Pages: f.Pages})
	}
	if h := db.Header; h != nil {
		attrs, unknown := h.Attributes()
		out.Header = &headerJSON{
			ODS: fmt.Sprintf("%d.%d", h.ODSMajor, h.ODSMinor), Firebird: h.Firebird(),
			Dialect: h.Dialect(), Attributes: attrs, Unknown: unknown,
			Created: h.Created(), CreatedUTC: h.CreatedUTC(),
			OIT: h.OIT, OAT: h.OAT, OST: h.OST, Next: h.NextTx, NextAtt: h.NextAttachment,
		}
		if out.Header.Attributes == nil {
			out.Header.Attributes = []string{}
		}
	}
	if asJSON {
		writeJSON(stdout, out)
		return 0
	}
	var size int64
	for _, f := range db.Files {
		if st, err := os.Stat(f.Path); err == nil {
			size += st.Size()
		}
	}
	_, _ = fmt.Fprintf(stdout, "File        %s · %s · %d pages × %s\n", path, humanSize(size), db.Pages, humanSize(int64(db.PageSize)))
	if h := out.Header; h != nil {
		zone := "server local time"
		if h.CreatedUTC {
			zone = "UTC"
		}
		engine := fmt.Sprintf("ODS %s", h.ODS)
		if h.Firebird != "" {
			engine += " (Firebird " + h.Firebird + ")"
		}
		_, _ = fmt.Fprintf(stdout, "Engine      %s · dialect %d\n", engine, h.Dialect)
		_, _ = fmt.Fprintf(stdout, "Created     %s (%s)\n", h.Created, zone)
		_, _ = fmt.Fprintf(stdout, "Tx          OIT %d · OAT %d · OST %d · next %d\n", h.OIT, h.OAT, h.OST, h.Next)
		if len(h.Attributes) > 0 {
			_, _ = fmt.Fprintf(stdout, "Attributes  %s\n", joinComma(h.Attributes))
		}
		if h.Unknown != 0 {
			_, _ = fmt.Fprintf(stdout, "            unknown header flags %#04x\n", h.Unknown)
		}
	}
	for _, w := range out.Warnings {
		_, _ = fmt.Fprintf(stdout, "⚠ %s\n", w)
	}
	if len(out.Files) > 1 {
		_, _ = fmt.Fprintln(stdout, "Files:")
		for _, f := range out.Files {
			_, _ = fmt.Fprintf(stdout, "  %s: pages %d–%d\n", f.Path, f.First, f.First+f.Pages-1)
		}
	}
	return 0
}

func warnings(db *fdb.File) []string {
	w := db.Warnings
	if db.Header == nil {
		w = append(w, "header page damaged: ODS, dialect and flags unavailable")
	}
	return w
}

func joinComma(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += ", "
		}
		out += v
	}
	return out
}
