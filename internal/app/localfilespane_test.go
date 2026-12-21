package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zk3151463/sparkterm/internal/layout"
)

// TestLocalFilesPaneListsDisk: a local host's files pane opens on this
// computer, lists a folder of its disk, and opens no remote client.
func TestLocalFilesPaneListsDisk(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, tt := newTestApp(t)
	id, err := a.OpenFiles(localID, openAt{}, nil)
	if err != nil {
		t.Fatalf("open files on this computer: %v", err)
	}
	cn := a.conns[id]
	if cn == nil || cn.kind != layout.Files {
		t.Fatalf("pane %v", cn)
	}
	a.listLocal(&cn.fs.local, dir)
	tt.Frame()

	if cn.fs.local.dir != dir {
		t.Fatalf("local side in %q, want %q", cn.fs.local.dir, dir)
	}
	if len(cn.fs.local.entries) == 0 {
		t.Fatal("no entries listed")
	}
	if cn.fs.remote.client != nil {
		t.Error("a local pane opened a remote client")
	}
	if cn.fs.local.err != "" {
		t.Errorf("listing error: %s", cn.fs.local.err)
	}
}
