package main

import (
	"os"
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
	os.Exit(m.Run())
}
