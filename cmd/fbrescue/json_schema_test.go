package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/formeo/fbrescue/internal/corpus"
	"github.com/formeo/fbrescue/internal/export"
	"github.com/formeo/fbrescue/internal/scan"
)

// The complete field sets are part of the compatibility promise. Order is not:
// encoding/json sorts map keys, and struct field order is not an API guarantee.
func TestJSONSchemaFields(t *testing.T) {
	tests := []struct {
		name string
		typ  reflect.Type
		want []string
	}{
		{"info", reflect.TypeOf(infoJSON{}), []string{"schema_version", "files", "page_size", "pages", "header", "warnings"}},
		{"info file", reflect.TypeOf(fileJSON{}), []string{"path", "first_page", "pages"}},
		{"info header", reflect.TypeOf(headerJSON{}), []string{"ods", "firebird", "dialect", "attributes", "unknown_flags", "created", "created_utc", "oldest_transaction", "oldest_active", "oldest_snapshot", "next_transaction", "next_attachment"}},
		{"scan", reflect.TypeOf(scanJSON{}), []string{"schema_version", "warnings", "pages", "used_pages", "free_pages", "page_types", "transactions", "relations", "problems"}},
		{"scan report", reflect.TypeOf(scan.Report{}), []string{"pages", "used_pages", "free_pages", "page_types", "transactions", "relations", "problems"}},
		{"scan transactions", reflect.TypeOf(scan.Transactions{}), []string{"next", "committed", "active", "dead", "limbo"}},
		{"scan relation", reflect.TypeOf(scan.Relation{}), []string{"id", "first_pointer_page", "pointer_pages", "data_pages", "records", "deleted", "versions"}},
		{"scan problem", reflect.TypeOf(scan.Problem{}), []string{"page", "kind", "message"}},
		{"tables", reflect.TypeOf(tablesJSON{}), []string{"schema_version", "tables", "warnings"}},
		{"tables table", reflect.TypeOf(tableJSON{}), []string{"id", "name", "formats", "columns"}},
		{"tables column", reflect.TypeOf(columnJSON{}), []string{"name", "type", "not_null", "exported", "note"}},
		{"export", reflect.TypeOf(exportJSON{}), []string{"schema_version", "tables", "warnings", "notes", "errors"}},
		{"export result", reflect.TypeOf(export.Result{}), []string{"tables", "warnings", "notes", "errors"}},
		{"export table", reflect.TypeOf(export.TableResult{}), []string{"name", "file", "rows", "skipped", "warned", "omitted_columns", "deleted", "deleted_file", "versions", "versions_file"}},
		{"page", reflect.TypeOf(pageJSON{}), []string{"schema_version", "page", "type", "type_name", "flags", "stored_page_number", "fields", "records", "pages", "problems"}},
		{"page record", reflect.TypeOf(recordJSON{}), []string{"line", "offset", "length", "transaction", "transaction_state", "flags", "back_version", "format", "values", "values_error"}},
		{"report", reflect.TypeOf(report{}), []string{"schema_version", "tool", "file", "header", "warnings", "scan", "catalog", "export", "tables"}},
		{"report file", reflect.TypeOf(reportFile{}), []string{"size", "files", "page_size", "pages"}},
		{"report header", reflect.TypeOf(reportHeader{}), []string{"ods", "dialect", "attributes", "oldest_transaction", "oldest_active", "oldest_snapshot", "next_transaction"}},
		{"report catalog", reflect.TypeOf(reportCatalog{}), []string{"error", "warnings"}},
		{"report export", reflect.TypeOf(reportExport{}), []string{"rows", "skipped", "errors", "reasons", "warnings", "notes"}},
		{"report table", reflect.TypeOf(reportTable{}), []string{"name", "formats", "columns", "rows", "skipped", "deleted_on_disk"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := jsonFields(tt.typ)
			slices.Sort(got)
			slices.Sort(tt.want)
			if !slices.Equal(got, tt.want) {
				t.Errorf("fields = %v, want %v", got, tt.want)
			}
		})
	}
}

func jsonFields(typ reflect.Type) []string {
	var out []string
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if f.Anonymous {
			embedded := f.Type
			if embedded.Kind() == reflect.Pointer {
				embedded = embedded.Elem()
			}
			out = append(out, jsonFields(embedded)...)
			continue
		}
		if !f.IsExported() {
			continue
		}
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if name == "" {
			name = f.Name
		}
		out = append(out, name)
	}
	return out
}

func TestJSONSchemaVersion(t *testing.T) {
	base := ""
	for _, db := range corpus.List(t) {
		if strings.HasSuffix(filepath.ToSlash(db), "fb50/arrays") {
			base = db
			break
		}
	}
	if base == "" {
		t.Fatal("fb50/arrays not found")
	}
	tests := []struct {
		name string
		args []string
	}{
		{"info", []string{"info", "--json", base}},
		{"scan", []string{"scan", "--json", base}},
		{"tables", []string{"tables", "--json", base}},
		{"page", []string{"page", "--json", base, "0"}},
		{"export", []string{"export", "--json", "--out", filepath.Join(t.TempDir(), "export"), base}},
		{"report", []string{"report", base}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(tt.args, &stdout, &stderr); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr.String())
			}
			var doc map[string]any
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
			}
			if got := doc["schema_version"]; got != float64(jsonSchemaVersion) {
				t.Errorf("schema_version = %#v, want %d", got, jsonSchemaVersion)
			}
		})
	}
}
