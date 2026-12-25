package snapshots

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func write(t *testing.T, path, content string, perm fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestSnapshotRestoresChangedAndCreatedFiles: a modified file gets its
// original content back, and a file the turn created is removed.
func TestSnapshotRestoresChangedAndCreatedFiles(t *testing.T) {
	dir := t.TempDir()
	work := filepath.Join(dir, "work")
	changed := filepath.Join(work, "a.txt")
	created := filepath.Join(work, "new", "b.txt")
	write(t, changed, "before\n", 0o640)

	s := New(filepath.Join(dir, "snaps"))
	b, err := s.Begin("fix the build\nplease", work)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Capture(changed); err != nil {
		t.Fatal(err)
	}
	if err := b.Capture(created); err != nil {
		t.Fatal(err)
	}
	snap, err := b.Commit()
	if err != nil || snap == nil {
		t.Fatalf("commit: %v, %v", snap, err)
	}
	if snap.Label != "fix the build please" {
		t.Fatalf("label %q", snap.Label)
	}
	if len(snap.Files) != 2 || !snap.Files[0].Existed || snap.Files[1].Existed {
		t.Fatalf("files %+v", snap.Files)
	}

	write(t, changed, "after\n", 0o600)
	write(t, created, "created by the turn\n", 0o644)
	res, err := s.Restore(snap.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Restored != 1 || res.Removed != 1 || res.Skipped != 0 {
		t.Fatalf("result %+v", res)
	}
	if got := read(t, changed); got != "before\n" {
		t.Fatalf("changed file is %q", got)
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(changed); err != nil || fi.Mode().Perm()&0o777 != 0o640 {
			t.Fatalf("mode not restored: %v %v", fi, err)
		}
	}
	if _, err := os.Stat(created); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("created file still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(work, "new")); err != nil {
		t.Fatalf("created file's folder was removed: %v", err)
	}

	// Rolling back twice changes nothing more and reports only skips.
	res, err = s.Restore(snap.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Restored != 0 || res.Removed != 0 || res.Skipped != 2 {
		t.Fatalf("second restore %+v", res)
	}
}

// TestSnapshotSkipsOmittedFiles: an original larger than MaxFileBytes is
// recorded but not stored, and a rollback leaves it alone.
func TestSnapshotSkipsOmittedFiles(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "big.bin")
	write(t, big, strings.Repeat("x", MaxFileBytes+1), 0o644)

	s := New(filepath.Join(dir, "snaps"))
	b, err := s.Begin("grow it", dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Capture(big); err != nil {
		t.Fatal(err)
	}
	snap, err := b.Commit()
	if err != nil || snap == nil {
		t.Fatalf("commit: %v, %v", snap, err)
	}
	if snap.Files[0].Omitted != "too large" || snap.Files[0].Digest != "" {
		t.Fatalf("file %+v", snap.Files[0])
	}
	write(t, big, "smaller now", 0o644)
	res, err := s.Restore(snap.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Skipped != 1 || res.Restored != 0 {
		t.Fatalf("result %+v", res)
	}
	if got := read(t, big); got != "smaller now" {
		t.Fatalf("omitted file was changed: %q", got)
	}
}

// TestSnapshotWithNoFilesWritesNothing: a turn that changed nothing leaves
// no snapshot behind.
func TestSnapshotWithNoFilesWritesNothing(t *testing.T) {
	dir := t.TempDir()
	s := New(filepath.Join(dir, "snaps"))
	b, err := s.Begin("nothing", dir)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := b.Commit()
	if err != nil || snap != nil {
		t.Fatalf("commit: %v, %v", snap, err)
	}
	list, err := s.List()
	if err != nil || len(list) != 0 {
		t.Fatalf("list %v, %v", list, err)
	}
	if des, err := os.ReadDir(filepath.Join(dir, "snaps")); err == nil && len(des) != 0 {
		t.Fatalf("left files behind: %v", des)
	}
}

// TestSnapshotListAndPrune: snapshots list newest first and older ones
// beyond the keep limit are pruned when a new one commits.
func TestSnapshotListAndPrune(t *testing.T) {
	dir := t.TempDir()
	s := New(filepath.Join(dir, "snaps"))
	s.keep = 2
	file := filepath.Join(dir, "file.txt")
	write(t, file, "v0", 0o644)
	var ids []string
	for i := 0; i < 3; i++ {
		b, err := s.Begin("turn", dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Capture(file); err != nil {
			t.Fatal(err)
		}
		snap, err := b.Commit()
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, snap.ID)
		write(t, file, fmt.Sprintf("v%d", i+1), 0o644)
	}
	list, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("kept %d snapshots", len(list))
	}
	if list[0].ID != ids[2] || list[1].ID != ids[1] {
		t.Fatalf("order %s, %s want %s, %s", list[0].ID, list[1].ID, ids[2], ids[1])
	}
	if _, err := os.Stat(filepath.Join(s.dir, ids[0])); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("oldest snapshot not pruned: %v", err)
	}
}

// TestSnapshotRejectsBadInput: relative paths are refused, a finished
// builder refuses more work, and Restore refuses IDs that could leave the
// store's folder.
func TestSnapshotRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	s := New(filepath.Join(dir, "snaps"))
	b, err := s.Begin("x", dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Capture("relative.txt"); err == nil {
		t.Fatal("relative path accepted")
	}
	if _, err := b.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := b.Capture(filepath.Join(dir, "file.txt")); err == nil {
		t.Fatal("committed snapshot accepted a capture")
	}
	for _, id := range []string{"", "..", "../x", "a/b", "UPPER"} {
		if _, err := s.Restore(id); err == nil {
			t.Errorf("restore accepted id %q", id)
		}
	}
}

// TestSnapshotDoesNotWriteThroughSymlink: restoring refuses a path that
// became a symbolic link, so the link's target is not overwritten.
func TestSnapshotDoesNotWriteThroughSymlink(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "real.txt")
	target := filepath.Join(dir, "target.txt")
	write(t, file, "original", 0o644)
	s := New(filepath.Join(dir, "snaps"))
	b, err := s.Begin("x", dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Capture(file); err != nil {
		t.Fatal(err)
	}
	snap, err := b.Commit()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	write(t, target, "target", 0o644)
	if err := os.Symlink(target, file); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	res, err := s.Restore(snap.ID)
	if err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("err %v", err)
	}
	if res.Restored != 0 {
		t.Fatalf("result %+v", res)
	}
	if got := read(t, target); got != "target" {
		t.Fatalf("target overwritten: %q", got)
	}
}
