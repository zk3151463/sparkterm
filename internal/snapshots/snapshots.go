// Package snapshots keeps the files changed by one assistant turn as they
// were before the turn changed them, so the turn can be rolled back. A
// snapshot is a manifest of the files it captured and a content-addressed
// copy of each one, in a directory of its own under the data folder.
package snapshots

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// MaxFileBytes is the most of one file a snapshot keeps. A larger file
	// is recorded as omitted: its change cannot be rolled back.
	MaxFileBytes = 8 << 20
	// MaxFiles is the most files one snapshot records.
	MaxFiles = 500
	// defaultKeep is how many snapshots a store keeps, newest first.
	defaultKeep = 30
	// maxLabel is the most runes a snapshot label keeps.
	maxLabel = 120
)

// ErrChanged means a file's current content or a saved blob no longer
// matches what the manifest recorded.
var ErrChanged = errors.New("snapshots: content changed")

// File is one file a turn changed. Existed is false when the turn created
// the file, so a rollback deletes it. Omitted is set when the original was
// not kept (too large, unreadable or not a regular file) and the file is
// skipped by a rollback.
type File struct {
	Path    string `json:"path"`
	Existed bool   `json:"existed"`
	Mode    uint32 `json:"mode,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Digest  string `json:"digest,omitempty"`
	Omitted string `json:"omitted,omitempty"`
}

// Snapshot is what one turn changed, as the files were before it. Label is
// the question the turn answered; Root is the directory the turn ran in.
type Snapshot struct {
	ID    string    `json:"id"`
	At    time.Time `json:"at"`
	Label string    `json:"label,omitempty"`
	Root  string    `json:"root,omitempty"`
	Files []File    `json:"files"`
}

// Result counts what a rollback did. Files that the turn never changed,
// were omitted from the snapshot or are already at their saved content are
// skipped.
type Result struct {
	Restored int
	Removed  int
	Skipped  int
}

// Store is a directory of snapshots. It is safe for concurrent use.
type Store struct {
	dir  string
	keep int
	mu   sync.Mutex
}

// New returns the store in dir. The directory is created by the first
// snapshot.
func New(dir string) *Store { return &Store{dir: dir, keep: defaultKeep} }

// Dir is the directory the store writes.
func (s *Store) Dir() string { return s.dir }

// Builder records the files of one turn. Capture is called before each
// change; Commit writes the snapshot once the turn ends.
type Builder struct {
	store *Store
	snap  Snapshot
	dir   string
	seen  map[string]struct{}
	done  bool
	mu    sync.Mutex
}

// Begin starts a snapshot labelled label for a turn in root.
func (s *Store) Begin(label, root string) (*Builder, error) {
	if s == nil || s.dir == "" {
		return nil, errors.New("snapshots: no store directory")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id, err := s.newIDLocked()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(s.dir, id)
	if err := os.MkdirAll(filepath.Join(dir, "blobs"), 0o700); err != nil {
		return nil, err
	}
	return &Builder{
		store: s,
		snap:  Snapshot{ID: id, At: time.Now().UTC(), Label: clipLabel(label), Root: filepath.Clean(root)},
		dir:   dir,
		seen:  map[string]struct{}{},
	}, nil
}

// Capture records path as it is now, once per snapshot. A path that does
// not exist is still recorded, so a rollback deletes the file the turn
// creates. Nothing changes on disk: the original content is copied beside
// the manifest.
func (b *Builder) Capture(path string) error {
	if b == nil {
		return nil
	}
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) {
		return errors.New("snapshots: path is not absolute")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done {
		return errors.New("snapshots: snapshot already committed")
	}
	if _, ok := b.seen[path]; ok {
		return nil
	}
	if len(b.snap.Files) >= MaxFiles {
		return fmt.Errorf("snapshots: more than %d files", MaxFiles)
	}
	b.seen[path] = struct{}{}
	rec := File{Path: path}
	fi, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// Created by the turn: only the path is recorded.
	case err != nil:
		rec.Existed, rec.Omitted = true, "unreadable"
	default:
		rec.Existed = true
		if !fi.Mode().IsRegular() {
			rec.Omitted = "not a regular file"
			break
		}
		rec.Mode, rec.Size = uint32(fi.Mode().Perm()), fi.Size()
		if fi.Size() > MaxFileBytes {
			rec.Omitted = "too large"
			break
		}
		data, err := os.ReadFile(path)
		if err != nil {
			rec.Omitted = "unreadable"
			break
		}
		sum := sha256.Sum256(data)
		rec.Digest = hex.EncodeToString(sum[:])
		if err := os.WriteFile(filepath.Join(b.dir, "blobs", rec.Digest), data, 0o600); err != nil {
			rec.Digest, rec.Omitted = "", "not stored"
		}
	}
	b.snap.Files = append(b.snap.Files, rec)
	return nil
}

// Commit writes the snapshot and returns it. A snapshot that captured no
// file writes nothing and returns nil. Older snapshots past the store's
// keep limit are pruned.
func (b *Builder) Commit() (*Snapshot, error) {
	if b == nil {
		return nil, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done {
		return nil, errors.New("snapshots: snapshot already committed")
	}
	b.done = true
	if len(b.snap.Files) == 0 {
		_ = os.RemoveAll(b.dir)
		return nil, nil
	}
	data, err := json.MarshalIndent(b.snap, "", "  ")
	if err != nil {
		return nil, err
	}
	manifest := filepath.Join(b.dir, "manifest.json")
	if err := writeFileAtomic(manifest, data); err != nil {
		return nil, err
	}
	out := b.snap
	out.Files = append([]File(nil), b.snap.Files...)
	b.store.prune()
	return &out, nil
}

// Discard removes a snapshot that was begun and never committed.
func (b *Builder) Discard() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done {
		return
	}
	b.done = true
	_ = os.RemoveAll(b.dir)
}

// List returns the store's snapshots, newest first.
func (s *Store) List() ([]Snapshot, error) {
	if s == nil || s.dir == "" {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listLocked(), nil
}

// Latest returns the newest snapshot, or nil when there is none.
func (s *Store) Latest() (*Snapshot, error) {
	list, err := s.List()
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// Restore puts the files of snapshot id back as they were: a file the turn
// changed gets its saved content and mode back, and a file the turn
// created is removed. A file already at its saved content is skipped, so
// restoring twice is harmless. Other files are still rolled back when one
// fails; the errors are joined.
func (s *Store) Restore(id string) (Result, error) {
	if s == nil || s.dir == "" {
		return Result{}, errors.New("snapshots: no store directory")
	}
	if !validID(id) {
		return Result{}, errors.New("snapshots: invalid snapshot id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.load(id)
	if err != nil {
		return Result{}, err
	}
	blobs := filepath.Join(s.dir, id, "blobs")
	var res Result
	var errs []error
	for _, f := range snap.Files {
		if !filepath.IsAbs(f.Path) || f.Omitted != "" {
			res.Skipped++
			continue
		}
		if !f.Existed {
			removed, err := removeChanged(f.Path)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if removed {
				res.Removed++
			} else {
				res.Skipped++
			}
			continue
		}
		if f.Digest == "" {
			res.Skipped++
			continue
		}
		data, err := os.ReadFile(filepath.Join(blobs, f.Digest))
		if err != nil {
			errs = append(errs, fmt.Errorf("snapshots: %s: %w", f.Path, err))
			continue
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != f.Digest {
			errs = append(errs, fmt.Errorf("snapshots: %s: %w", f.Path, ErrChanged))
			continue
		}
		changed, err := restoreFile(f.Path, data, fs.FileMode(f.Mode), f.Digest)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if changed {
			res.Restored++
		} else {
			res.Skipped++
		}
	}
	return res, errors.Join(errs...)
}

// Remove deletes snapshot id and its blobs. Removing one that is already
// gone is not an error.
func (s *Store) Remove(id string) error {
	if s == nil || s.dir == "" {
		return errors.New("snapshots: no store directory")
	}
	if !validID(id) {
		return errors.New("snapshots: invalid snapshot id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return os.RemoveAll(filepath.Join(s.dir, id))
}

// removeChanged deletes path when the turn created it. A path that is gone
// or is not a regular file is left alone.
func removeChanged(path string) (bool, error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !fi.Mode().IsRegular() {
		return false, fmt.Errorf("snapshots: %s: not a regular file", path)
	}
	if err := os.Remove(path); err != nil {
		return false, err
	}
	return true, nil
}

// restoreFile writes saved content back to path when its content differs.
// It refuses to write through a symbolic link: the file is replaced, not
// the link's target.
func restoreFile(path string, data []byte, mode fs.FileMode, digest string) (bool, error) {
	fi, err := os.Lstat(path)
	switch {
	case err == nil:
		if fi.Mode()&fs.ModeSymlink != 0 {
			return false, fmt.Errorf("snapshots: %s: is a symbolic link", path)
		}
		if fi.Mode().IsRegular() {
			cur, err := os.ReadFile(path)
			if err == nil {
				sum := sha256.Sum256(cur)
				if hex.EncodeToString(sum[:]) == digest {
					return false, nil
				}
			}
		}
	case !errors.Is(err, fs.ErrNotExist):
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	perm := mode.Perm()
	if perm == 0 {
		perm = 0o644
	}
	if err := os.WriteFile(path, data, perm); err != nil {
		return false, err
	}
	if err := os.Chmod(path, perm); err != nil {
		return false, err
	}
	return true, nil
}

// load reads snapshot id, under the store lock.
func (s *Store) load(id string) (*Snapshot, error) {
	data, err := os.ReadFile(filepath.Join(s.dir, id, "manifest.json"))
	if err != nil {
		return nil, err
	}
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, err
	}
	if snap.ID != id {
		return nil, errors.New("snapshots: manifest id does not match its folder")
	}
	return &snap, nil
}

// listLocked returns the snapshots newest first, skipping folders that
// have no readable manifest.
func (s *Store) listLocked() []Snapshot {
	des, err := os.ReadDir(s.dir)
	if err != nil {
		return nil
	}
	out := make([]Snapshot, 0, len(des))
	for _, de := range des {
		if !de.IsDir() || !validID(de.Name()) {
			continue
		}
		snap, err := s.load(de.Name())
		if err != nil {
			continue
		}
		out = append(out, *snap)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.After(out[j].At)
		}
		return out[i].ID > out[j].ID
	})
	return out
}

// prune removes the snapshots past the keep limit, oldest first.
func (s *Store) prune() {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.listLocked()
	for i := s.keep; i < len(list); i++ {
		_ = os.RemoveAll(filepath.Join(s.dir, list[i].ID))
	}
}

// newIDLocked makes a sortable ID, with random bits so two snapshots in
// the same second never share a folder.
func (s *Store) newIDLocked() (string, error) {
	var suffix [4]byte
	for range 8 {
		if _, err := rand.Read(suffix[:]); err != nil {
			return "", err
		}
		id := time.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(suffix[:])
		if _, err := os.Stat(filepath.Join(s.dir, id)); errors.Is(err, fs.ErrNotExist) {
			return id, nil
		}
	}
	return "", errors.New("snapshots: could not allocate a snapshot id")
}

// validID reports whether id names a snapshot folder: lowercase letters,
// digits and hyphens only.
func validID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// clipLabel keeps the label on one line and within maxLabel runes.
func clipLabel(label string) string {
	label = strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\t':
			return ' '
		}
		return r
	}, label)
	if r := []rune(label); len(r) > maxLabel {
		label = string(r[:maxLabel]) + "…"
	}
	return label
}

// writeFileAtomic writes data through a temporary file in the same folder,
// so a crash never leaves a half-written manifest.
func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
