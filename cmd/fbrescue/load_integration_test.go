package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/formeo/fbrescue/internal/corpus"
)

var loadPorts = map[string]string{
	"fb25": "3250",
	"fb30": "3300",
	"fb40": "3400",
	"fb50": "3500",
}

// TestLoadRoundTrip restores typed rows through the public CLI and compares
// JSON Lines from the source and target byte for byte. The same engine that
// created the source database runs the server and creates the empty target.
func TestLoadRoundTrip(t *testing.T) {
	dbs := corpus.List(t)
	t.Setenv("FBRESCUE_PASSWORD", "masterkey")
	checked := map[string]int{}
	for _, engine := range []string{"fb25", "fb30", "fb40", "fb50"} {
		var selected []corpus.DB
		for _, db := range dbs {
			if db.Engine != engine {
				continue
			}
			if db.Name == "base" || db.Name == "types" || db.Name == "arrays" ||
				(db.Name == "fb4types" && (engine == "fb40" || engine == "fb50")) {
				selected = append(selected, db)
			}
		}
		if len(selected) == 0 {
			t.Errorf("%s: no load round-trip databases in the corpus", engine)
			continue
		}
		t.Run(engine, func(t *testing.T) {
			startLoadServer(t, engine, loadPorts[engine])
			for _, db := range selected {
				t.Run(db.Name, func(t *testing.T) {
					dir := t.TempDir()
					target := filepath.Join(dir, "recovered.fdb")
					fbTool(t, engine, "create database '"+target+"' default character set utf8; quit;", "isql", "-q")

					before, err := os.ReadFile(db.Path)
					if err != nil {
						t.Fatal(err)
					}
					sourceSum := sha256.Sum256(before)
					var stdout, stderr bytes.Buffer
					args := []string{"load", "--json", "--target", loadTarget(engine, target), db.Path}
					if code := run(args, &stdout, &stderr); code != 0 {
						t.Fatalf("load: exit %d\n%s%s", code, stdout.String(), stderr.String())
					}
					var result struct {
						SchemaVersion int  `json:"schema_version"`
						Committed     bool `json:"committed"`
						Tables        []struct {
							Name string `json:"name"`
							Rows int    `json:"rows"`
						} `json:"tables"`
					}
					if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
						t.Fatalf("load JSON: %v\n%s", err, stdout.String())
					}
					if result.SchemaVersion != 1 || !result.Committed || len(result.Tables) == 0 {
						t.Errorf("load result: schema_version=%d committed=%v tables=%d", result.SchemaVersion, result.Committed, len(result.Tables))
					}

					sourceExport := filepath.Join(dir, "source")
					targetExport := filepath.Join(dir, "target")
					exportLoadJSONL(t, db.Path, sourceExport)
					exportLoadJSONL(t, target, targetExport)
					compareLoadJSONL(t, sourceExport, targetExport)

					after, err := os.ReadFile(db.Path)
					if err != nil {
						t.Fatal(err)
					}
					if sha256.Sum256(after) != sourceSum {
						t.Error("load changed the source database")
					}

					stdout.Reset()
					stderr.Reset()
					if code := run(args, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "target is not empty") {
						t.Errorf("second load: exit %d, want 1 with nonempty-target error\n%s%s", code, stdout.String(), stderr.String())
					}
					checked[engine]++
				})
			}
		})
	}
	for _, engine := range []string{"fb25", "fb30", "fb40", "fb50"} {
		want := 3
		if engine == "fb40" || engine == "fb50" {
			want = 4
		}
		if checked[engine] != want {
			t.Errorf("%s: checked %d databases, want %d", engine, checked[engine], want)
		}
	}
}

func TestLoadFailureRemovesRowsAndSchema(t *testing.T) {
	dbs := corpus.List(t)
	t.Setenv("FBRESCUE_PASSWORD", "masterkey")
	var source *corpus.DB
	for i := range dbs {
		if dbs[i].Engine == "fb50" && dbs[i].Name == "layout" {
			source = &dbs[i]
		}
	}
	if source == nil {
		t.Fatal("fb50/layout not in corpus")
	}
	startLoadServer(t, "fb50", loadPorts["fb50"])
	target := filepath.Join(t.TempDir(), "recovered.fdb")
	fbTool(t, "fb50", "create database '"+target+"' default character set utf8; quit;", "isql", "-q")

	before, err := os.ReadFile(source.Path)
	if err != nil {
		t.Fatal(err)
	}
	sourceSum := sha256.Sum256(before)
	var stdout, stderr bytes.Buffer
	code := run([]string{"load", "--json", "--target", loadTarget("fb50", target), source.Path}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "not valid UTF-8") {
		t.Fatalf("load with raw CHARACTER SET NONE text: exit %d\n%s%s", code, stdout.String(), stderr.String())
	}
	var result struct {
		Committed bool `json:"committed"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("failure JSON: %v\n%s", err, stdout.String())
	}
	if result.Committed {
		t.Error("failed load reports committed=true")
	}
	if got := loadRelationCount(t, "fb50", target); got != 0 {
		t.Errorf("target contains %d user relations after rollback and cleanup, want 0", got)
	}
	after, err := os.ReadFile(source.Path)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(after) != sourceSum {
		t.Error("failed load changed the source database")
	}
}

func loadTarget(engine, path string) string {
	return fmt.Sprintf("SYSDBA@127.0.0.1:%s%s", loadPorts[engine], path)
}

func exportLoadJSONL(t *testing.T, database, dir string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := run([]string{"export", "--format", "jsonl", "--out", dir, database}, &stdout, &stderr); code != 0 {
		t.Fatalf("export %s: exit %d\n%s%s", database, code, stdout.String(), stderr.String())
	}
}

func compareLoadJSONL(t *testing.T, sourceDir, targetDir string) {
	t.Helper()
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".jsonl") || name == "_errors.jsonl" {
			continue
		}
		want, err := os.ReadFile(filepath.Join(sourceDir, name))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(targetDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs after load:\n%s", name, firstDiff(string(want), string(got)))
		}
		checked++
	}
	if checked == 0 {
		t.Error("no JSON Lines tables compared")
	}
}

func loadRelationCount(t *testing.T, engine, path string) int {
	t.Helper()
	dsn, err := loadDSN(loadTarget(engine, path), "masterkey")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("firebirdsql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM RDB$RELATIONS WHERE COALESCE(RDB$SYSTEM_FLAG, 0) = 0").Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func startLoadServer(t *testing.T, engine, port string) {
	t.Helper()
	cache := os.Getenv("FB_CACHE")
	if cache == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		cache = filepath.Join(home, ".cache", "fbrescue", "firebird")
	}
	root := filepath.Join(cache, strings.TrimPrefix(engine, "fb"), "opt", "firebird")
	if engine != "fb25" {
		// Release archives since Firebird 3 intentionally ship without users.
		// Initialize only the throwaway test engine, before its server caches the
		// security database. Any embedded database accepts CREATE USER; using our
		// own avoids permissions on the optional employee example. Firebird 2.5
		// already has SYSDBA/masterkey.
		t.Setenv("TERM", "xterm") // isql 4 otherwise warns about TERM=dumb
		t.Setenv("TERMINFO", "/lib/terminfo")
		initDB := filepath.Join(t.TempDir(), "security-init.fdb")
		script := "create database '" + initDB + "'; create or alter user SYSDBA password 'masterkey'; commit; quit;"
		fbTool(t, engine, script, "isql", "-q", "-user", "SYSDBA")
	}
	binary := "firebird"
	if engine == "fb25" {
		binary = "fb_smp_server"
	}
	lockDir := filepath.Join(cache, "load-lock"+strings.TrimPrefix(engine, "fb"))
	tmpDir := filepath.Join(cache, "load-tmp"+strings.TrimPrefix(engine, "fb"))
	for _, dir := range []string{lockDir, tmpDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	serverLogPath := filepath.Join(t.TempDir(), engine+"-server.log")
	serverLog, err := os.Create(serverLogPath)
	if err != nil {
		t.Fatal(err)
	}
	serverBinary := filepath.Join(root, "bin", binary)
	serverEnv := []string{
		"FIREBIRD=" + root,
		"FIREBIRD_LOCK=" + lockDir,
		"FIREBIRD_TMP=" + tmpDir,
		"LD_LIBRARY_PATH=" + filepath.Join(root, "lib") + ":" + filepath.Join(cache, "compat") + ":" + os.Getenv("LD_LIBRARY_PATH"),
		"ISC_USER=SYSDBA",
		"ISC_PASSWORD=masterkey",
	}
	useSudo := engine == "fb25" && os.Geteuid() != 0
	var cmd *exec.Cmd
	if useSudo {
		// Firebird 2.5 refuses ordinary users, and GitHub disables user
		// namespaces. Use the runner's passwordless sudo with only server env.
		args := append([]string{"-n", "--", "env"}, serverEnv...)
		args = append(args, serverBinary, "-p", port)
		cmd = exec.Command("sudo", args...)
	} else {
		cmd = exec.Command(serverBinary, "-p", port)
		cmd.Env = append(os.Environ(), serverEnv...)
	}
	cmd.Stdout = serverLog
	cmd.Stderr = serverLog
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s server: %v", engine, err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		if useSudo {
			_ = cmd.Process.Signal(os.Interrupt) // sudo relays it to the server
		} else {
			_ = cmd.Process.Kill()
		}
		if done != nil {
			var shutdownErr error
			if useSudo {
				select {
				case shutdownErr = <-done:
				case <-time.After(5 * time.Second):
					_ = cmd.Process.Kill()
					shutdownErr = <-done
				}
			} else {
				shutdownErr = <-done
			}
			if shutdownErr != nil && !strings.Contains(shutdownErr.Error(), "signal: killed") &&
				!strings.Contains(shutdownErr.Error(), "signal: interrupt") {
				t.Logf("%s server shutdown: %v", engine, shutdownErr)
			}
		}
		_ = serverLog.Close()
		if t.Failed() {
			if raw, err := os.ReadFile(serverLogPath); err == nil && len(raw) > 0 {
				t.Logf("%s server output:\n%s", engine, raw)
			}
		}
	})

	address := net.JoinHostPort("127.0.0.1", port)
	deadline := time.Now().Add(15 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", address, 250*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return
		}
		select {
		case err := <-done:
			done = nil
			raw, _ := os.ReadFile(serverLogPath)
			t.Fatalf("%s server exited before accepting connections: %v\n%s", engine, err, raw)
		default:
		}
		if time.Now().After(deadline) {
			raw, _ := os.ReadFile(serverLogPath)
			t.Fatalf("%s server did not listen on %s: %v\n%s", engine, address, err, raw)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
