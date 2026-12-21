package localfiles

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zk3151463/sparkterm/internal/sftpsvc"
)

// TestReadWriteRoundTrip: a file is read with its version, written against
// it, and the new content is what a later read returns.
func TestReadWriteRoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(p, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := New()

	data, ver, err := f.Read(p, sftpsvc.DefaultReadLimit)
	if err != nil || string(data) != "old\n" {
		t.Fatalf("read %q %v", data, err)
	}
	if _, err := f.Write(p, []byte("new\n"), ver); err != nil {
		t.Fatalf("write: %v", err)
	}
	got, _, err := f.Read(p, sftpsvc.DefaultReadLimit)
	if err != nil || string(got) != "new\n" {
		t.Fatalf("after write %q %v", got, err)
	}
}

// TestWriteRefusesChangedFile: a file edited after it was read is not
// overwritten, so a write never lands over the user's own edit.
func TestWriteRefusesChangedFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(p, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := New()
	if _, ver, err := f.Read(p, sftpsvc.DefaultReadLimit); err != nil {
		t.Fatal(err)
	} else {
		// The user edits it meanwhile.
		if err := os.WriteFile(p, []byte("mine\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(p, []byte("theirs\n"), ver); err == nil {
			t.Fatal("wrote over a changed file")
		}
	}
	if got, _ := os.ReadFile(p); string(got) != "mine\n" {
		t.Fatalf("the user's edit was lost: %q", got)
	}
}

// TestWriteCreatesMissingFile: a file that does not exist yet is created.
func TestWriteCreatesMissingFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "new.txt")
	f := New()
	if _, err := f.Write(p, []byte("hello\n"), sftpsvc.Version{}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if got, err := os.ReadFile(p); err != nil || string(got) != "hello\n" {
		t.Fatalf("created %q %v", got, err)
	}
}

// TestResolvePath: a relative path resolves against dir, and a link is
// graded as the file it names.
func TestResolvePath(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.txt")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// On Windows t.TempDir may hand back an 8.3 short path while
	// EvalSymlinks returns the long one; grade against the resolved name.
	if real, err := filepath.EvalSymlinks(target); err == nil {
		target = real
	}
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	f := New()

	got, err := f.ResolvePath(t.Context(), "real.txt", dir)
	if err != nil || got != target {
		t.Fatalf("relative %q %v, want %q", got, err, target)
	}
	got, err = f.ResolvePath(t.Context(), link, dir)
	if err != nil || got != target {
		t.Fatalf("link resolved to %q %v, want %q", got, err, target)
	}
	if _, err := f.ResolvePath(t.Context(), "  ", dir); err == nil {
		t.Fatal("an empty path resolved")
	}
}

// TestListAndSearch: a directory lists its entries and a search finds the
// files whose contents hold the query.
func TestListAndSearch(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("needle here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("nothing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	f := New()

	es, err := f.List(t.Context(), dir)
	if err != nil || len(es) != 3 {
		t.Fatalf("list %d %v", len(es), err)
	}
	paths, err := f.Search(t.Context(), dir, "needle")
	if err != nil || len(paths) != 1 || filepath.Base(paths[0]) != "a.txt" {
		t.Fatalf("search %v %v", paths, err)
	}
	if paths, err := f.Search(t.Context(), dir, "absent"); err != nil || len(paths) != 0 {
		t.Fatalf("absent query %v %v", paths, err)
	}
	if _, err := f.Search(t.Context(), dir, "  "); err == nil {
		t.Fatal("an empty query searched")
	}
}
