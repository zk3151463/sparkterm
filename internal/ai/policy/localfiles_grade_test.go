package policy

import (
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
