package policy

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLocalFileToolsGraded: the built-in assistant's file tools on this
// computer are graded as the local actions they are. A write is never
// graded as a read, which the default branch of gradeLocal would do for
// any tool that carries a path.
func TestLocalFileToolsGraded(t *testing.T) {
	eng := NewEngine()
	home := t.TempDir()
	// t.TempDir on Linux lives under /tmp, where write_file is deliberately
	// graded Low for a new file. Use a home outside it, as a real home is,
	// so the write is graded for what it is. os.CreateTemp would put it
	// under /tmp again on Linux (TMPDIR), so make it under the user's home.
	if withinPOSIX("/tmp", toSlash(home)) {
		if base, err := os.UserHomeDir(); err == nil && !withinPOSIX("/tmp", toSlash(base)) {
			if dir, err := os.MkdirTemp(base, "sparkterm-home-"); err == nil {
				home = dir
				t.Cleanup(func() { _ = os.RemoveAll(dir) })
			}
		}
		if withinPOSIX("/tmp", toSlash(home)) && filepath.IsAbs("/var/tmp") {
			if dir, err := os.MkdirTemp("/var/tmp", "sparkterm-home-"); err == nil {
				home = dir
				t.Cleanup(func() { _ = os.RemoveAll(dir) })
			}
		}
	}
	proj := filepath.Join(home, "proj")
	scope := Scope{Home: home, Sandbox: proj, WritableRoots: []string{home}}
	inside := filepath.Join(proj, "a.txt")
	outside := filepath.Join(home, "other.txt")

	for _, c := range []struct {
		tool, path string
		cat        Category
		risk       Risk
	}{
		{"read_file", inside, "local-read", RiskReadOnly},
		{"list_dir", proj, "local-read", RiskReadOnly},
		{"search_files", proj, "sensitive-read", RiskMedium},
		{"write_file", inside, "write", RiskMedium},
		{"read_file", outside, "local", RiskLow},
	} {
		g := eng.Classify(Action{Where: Local, Tool: c.tool, Path: c.path}, scope)
		if g.Category != c.cat || g.Risk != c.risk {
			t.Errorf("%s %s: got %s/%v, want %s/%v", c.tool, filepath.Base(c.path), g.Category, g.Risk, c.cat, c.risk)
		}
	}

	// The invariant that matters: nothing that writes is ever read-only.
	for _, tool := range []string{"write_file"} {
		for _, p := range []string{inside, outside} {
			if g := eng.Classify(Action{Where: Local, Tool: tool, Path: p}, scope); g.Risk == RiskReadOnly || g.Category == "local-read" {
				t.Fatalf("%s %s graded as a read: %+v", tool, filepath.Base(p), g)
			}
		}
	}

	// An empty or unresolvable path is not silently allowed.
	if g := eng.Classify(Action{Where: Local, Tool: "read_file", Path: "  "}, scope); g.Risk != RiskUnknown {
		t.Fatalf("empty path graded %v", g.Risk)
	}
}
