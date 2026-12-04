package main

import (
	"strings"
	"testing"
)

func TestLoadDSN(t *testing.T) {
	got, err := loadDSN("SYSDBA@localhost//var/lib/firebird/recovered.fdb", "p@ss/word")
	if err != nil {
		t.Fatal(err)
	}
	want := "SYSDBA:p%40ss%2Fword@localhost//var/lib/firebird/recovered.fdb"
	if got != want {
		t.Errorf("DSN = %q, want %q", got, want)
	}
	withScheme, err := loadDSN("firebird://SYSDBA@localhost:3050/recovered", "")
	if err != nil {
		t.Fatal(err)
	}
	if withScheme != "SYSDBA:@localhost:3050/recovered" {
		t.Errorf("DSN with scheme = %q", withScheme)
	}
	for _, target := range []string{"", "localhost/db", "SYSDBA@localhost", "SYSDBA@/db"} {
		if _, err := loadDSN(target, ""); err == nil {
			t.Errorf("loadDSN(%q) succeeded", target)
		}
	}
}

func TestLoadDSNRejectsPasswordInTarget(t *testing.T) {
	_, err := loadDSN("SYSDBA:do-not-print@localhost/db", "")
	if err == nil || !strings.Contains(err.Error(), "FBRESCUE_PASSWORD") {
		t.Fatalf("error = %v", err)
	}
	if strings.Contains(err.Error(), "do-not-print") {
		t.Errorf("password leaked in error: %v", err)
	}
}

func TestParseLoadArgs(t *testing.T) {
	a, err := parseArgs("load", []string{"--target", "SYSDBA@localhost/db", "--table", "A", "--table=B", "--charset", "WIN1251", "--ddl", "schema.sql", "source.fdb"})
	if err != nil {
		t.Fatal(err)
	}
	if a.path != "source.fdb" || a.target != "SYSDBA@localhost/db" || a.charset != "WIN1251" || a.ddl != "schema.sql" || len(a.tables) != 2 || a.tables[0] != "A" || a.tables[1] != "B" {
		t.Errorf("args = %#v", a)
	}
	if _, err := parseArgs("load", []string{"source.fdb"}); err == nil {
		t.Error("load without --target succeeded")
	}
	if _, err := parseArgs("load", []string{"--target", "SYSDBA@localhost/db", "--format", "sql", "source.fdb"}); err == nil {
		t.Error("load accepted --format")
	}
	for _, option := range [][]string{{"--include-deleted"}, {"--excel"}, {"--versions", "all"}, {"--out", "out"}} {
		args := append([]string{"--target", "SYSDBA@localhost/db"}, option...)
		args = append(args, "source.fdb")
		if _, err := parseArgs("load", args); err == nil {
			t.Errorf("load accepted export-only option %v", option)
		}
	}
	if _, err := parseArgs("export", []string{"--out", "out", "--target", "SYSDBA@localhost/db", "source.fdb"}); err == nil {
		t.Error("export accepted --target")
	}
}
