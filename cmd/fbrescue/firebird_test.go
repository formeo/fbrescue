package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

// TestMain gives Firebird's isql a valid terminal definition. GitHub Actions
// uses TERM=dumb, which makes Firebird 4 write a warning to stderr; fbTool
// treats any stderr output as a failed command.
func TestMain(m *testing.M) {
	if err := os.Setenv("TERM", "xterm"); err != nil {
		panic(err)
	}
	if err := os.Setenv("TERMINFO", "/lib/terminfo"); err != nil {
		panic(err)
	}
	stdout, stderr := os.Stdout, os.Stderr
	log, err := os.CreateTemp("", "fbrescue-test-*.log")
	if err != nil {
		panic(err)
	}
	os.Stdout, os.Stderr = log, log
	code := m.Run()
	os.Stdout, os.Stderr = stdout, stderr
	if _, err := log.Seek(0, 0); err != nil {
		panic(err)
	}
	raw, err := io.ReadAll(log)
	if err != nil {
		panic(err)
	}
	if _, err := stdout.Write(raw); err != nil {
		panic(err)
	}
	if err := log.Close(); err != nil {
		panic(err)
	}
	if err := os.Remove(log.Name()); err != nil {
		panic(err)
	}
	if code != 0 {
		reportTestFailures(raw)
	}
	os.Exit(code)
}

// reportTestFailures exposes the failing blocks through Actions annotations
// while public job logs are unavailable. This diagnostic is temporary.
func reportTestFailures(raw []byte) {
	lines := strings.Split(string(raw), "\n")
	reported := 0
	for i, line := range lines {
		if !strings.Contains(line, "--- FAIL:") {
			continue
		}
		start, end := max(0, i-40), min(len(lines), i+10)
		message := strings.Join(lines[start:end], "\n")
		message = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(message)
		fmt.Printf("::error::%s\n", message)
		reported++
		if reported == 10 {
			return
		}
	}
}
