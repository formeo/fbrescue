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
	loadpkg "github.com/formeo/fbrescue/internal/load"
	"github.com/formeo/fbrescue/internal/scan"
)

// TestJSONSchemaFields pins the public JSON field sets, including optional
// fields that a particular database may not emit. docs/json.md describes the
// same contract. Add fields here and there; breaking changes need a new major
// version and a new schema_version.
func TestJSONSchemaFields(t *testing.T) {
	tests := []struct {
		name   string
		typ    reflect.Type
		fields string
	}{
		{"info", reflect.TypeOf(infoJSON{}), `schema_version files page_size pages header warnings`},
		{"info file", reflect.TypeOf(fileJSON{}), `path first_page pages`},
		{"info header", reflect.TypeOf(headerJSON{}), `ods firebird dialect attributes unknown_flags created created_utc oldest_transaction oldest_active oldest_snapshot next_transaction next_attachment`},
		{"scan", reflect.TypeOf(scanJSON{}), `schema_version warnings pages used_pages free_pages page_types transactions relations problems`},
		{"scan report", reflect.TypeOf(scan.Report{}), `pages used_pages free_pages page_types transactions relations problems`},
		{"scan transactions", reflect.TypeOf(scan.Transactions{}), `next committed active dead limbo`},
		{"scan relation", reflect.TypeOf(scan.Relation{}), `id first_pointer_page pointer_pages data_pages records deleted versions`},
		{"scan problem", reflect.TypeOf(scan.Problem{}), `page kind message`},
		{"tables", reflect.TypeOf(tablesJSON{}), `schema_version tables warnings`},
		{"table", reflect.TypeOf(tableJSON{}), `id name formats columns`},
		{"column", reflect.TypeOf(columnJSON{}), `name type not_null exported note`},
		{"export", reflect.TypeOf(exportJSON{}), `schema_version tables warnings notes errors`},
		{"export result", reflect.TypeOf(export.Result{}), `tables warnings notes errors`},
		{"export table", reflect.TypeOf(export.TableResult{}), `name file rows skipped warned omitted_columns deleted deleted_file versions versions_file`},
		{"load", reflect.TypeOf(loadJSON{}), `schema_version committed tables warnings notes errors diagnostics`},
		{"load result", reflect.TypeOf(loadpkg.Result{}), `committed tables warnings notes errors diagnostics`},
		{"load table", reflect.TypeOf(loadpkg.TableResult{}), `name rows skipped omitted_columns`},
		{"load diagnostic", reflect.TypeOf(export.ErrorLine{}), `table page line column reason`},
		{"page", reflect.TypeOf(pageJSON{}), `schema_version page type type_name flags stored_page_number fields records pages problems`},
		{"page record", reflect.TypeOf(recordJSON{}), `line offset length transaction transaction_state flags back_version format values values_error`},
		{"report", reflect.TypeOf(report{}), `schema_version tool file header warnings scan catalog export tables`},
		{"report file", reflect.TypeOf(reportFile{}), `size files page_size pages`},
		{"report header", reflect.TypeOf(reportHeader{}), `ods dialect attributes oldest_transaction oldest_active oldest_snapshot next_transaction`},
		{"report catalog", reflect.TypeOf(reportCatalog{}), `error warnings`},
		{"report export", reflect.TypeOf(reportExport{}), `rows skipped errors reasons warnings notes`},
		{"report table", reflect.TypeOf(reportTable{}), `name formats columns rows skipped deleted_on_disk`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := jsonFields(tt.typ)
			want := strings.Fields(tt.fields)
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("JSON fields changed:\n got: %v\nwant: %v", got, want)
			}
		})
	}
}

// jsonFields returns the names encoding/json writes, flattening embedded
// structs just as it does. Field order and whitespace are not the contract.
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

// TestJSONSchemaVersion runs every command that produces a JSON document and
// checks the version in the actual output, not only in its Go type.
func TestJSONSchemaVersion(t *testing.T) {
	var base string
	for _, db := range corpus.List(t) {
		if db.Engine == "fb50" && db.Name == "arrays" {
			base = db.Path
		}
	}
	if base == "" {
		t.Fatal("fb50/arrays not in corpus")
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
			var document map[string]any
			if err := json.Unmarshal(stdout.Bytes(), &document); err != nil {
				t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
			}
			got, ok := document["schema_version"].(float64)
			if !ok || got != jsonSchemaVersion {
				t.Errorf("schema_version = %#v, want %d", document["schema_version"], jsonSchemaVersion)
			}
		})
	}
}
