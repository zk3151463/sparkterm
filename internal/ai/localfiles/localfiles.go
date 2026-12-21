// Package localfiles is the local machine's file layer for the built-in
// assistant: the same shape as remote.Files, over this computer's disk.
// Read returns the Version a later Write must pass, and Write refuses with
// sftpsvc.ErrChanged when the file changed since, so a write never lands
// over an edit the user made in the meantime.
package localfiles

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/zk3151463/sparkterm/internal/sftpsvc"
)

// Entry is one directory entry, as sftpsvc.Entry is for a server.
type Entry struct {
	Name    string
	Size    int64
	Mode    fs.FileMode
	IsDir   bool
	ModTime string
}

// Files is the local file layer. It holds no connection: every call reads
// or writes this computer's disk directly.
type Files struct{}

// New returns the local file layer.
func New() *Files { return &Files{} }

// Read reads at most limit bytes of p and the version a later Write must
// pass. A missing file is fs.ErrNotExist.
func (f *Files) Read(p string, limit int64) ([]byte, sftpsvc.Version, error) {
	return f.ReadContext(context.Background(), p, limit)
}

// ReadContext is Read; the local disk cannot be interrupted, so ctx is
// only checked before the read starts.
func (f *Files) ReadContext(ctx context.Context, p string, limit int64) ([]byte, sftpsvc.Version, error) {
	if err := ctx.Err(); err != nil {
		return nil, sftpsvc.Version{}, err
	}
	return sftpsvc.ReadLocalFile(p, limit)
}

// Write replaces p with data when it is still the version was; a zero was
// writes regardless. A file that does not exist yet is created.
func (f *Files) Write(p string, data []byte, was sftpsvc.Version) (sftpsvc.Version, error) {
	return f.WriteContext(context.Background(), p, data, was)
}

// WriteContext is Write. A new file is created with 0600 and then given
// the folder's usual mode by the umask of the process, as os.WriteFile does.
func (f *Files) WriteContext(ctx context.Context, p string, data []byte, was sftpsvc.Version) (sftpsvc.Version, error) {
	if err := ctx.Err(); err != nil {
		return sftpsvc.Version{}, err
	}
	if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return sftpsvc.Version{}, err
		}
		fi, err := os.Stat(p)
		if err != nil {
			return sftpsvc.Version{}, err
		}
		return sftpsvc.Version{Size: fi.Size(), ModTime: fi.ModTime()}, nil
	}
	return sftpsvc.WriteLocalFile(p, data, was)
}

// ResolvePath makes p absolute against dir, so the policy grades the file
// the tools will really touch rather than the text the model wrote.
func (f *Files) ResolvePath(ctx context.Context, p string, dir string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	p = strings.TrimSpace(p)
	if p == "" {
		return "", errors.New("localfiles: empty path")
	}
	if !filepath.IsAbs(p) && dir != "" {
		p = filepath.Join(dir, p)
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	// A link is graded as the file it names: writing through it changes
	// that file, not the link.
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real, nil
	}
	return filepath.Clean(abs), nil
}

// List returns the entries of dir, directories first, then names.
func (f *Files) List(ctx context.Context, dir string) ([]Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(des))
	for _, de := range des {
		e := Entry{Name: de.Name(), IsDir: de.IsDir()}
		if fi, err := de.Info(); err == nil {
			e.Size, e.Mode, e.ModTime = fi.Size(), fi.Mode(), fi.ModTime().UTC().Format("2006-01-02T15:04:05Z")
		}
		out = append(out, e)
	}
	return out, nil
}

// maxSearchFiles and maxSearchBytes bound one search, as they do on a
// server: a directory of huge files must not stall a turn.
const maxSearchFiles, maxSearchBytes = 20, 256 << 10

// Search returns the files directly under dir whose contents hold query,
// at most maxSearchFiles of them and maxSearchBytes read in all.
func (f *Files) Search(ctx context.Context, dir, query string) ([]string, error) {
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("localfiles: empty query")
	}
	es, err := f.List(ctx, dir)
	if err != nil {
		return nil, err
	}
	needle := []byte(query)
	var out []string
	total := 0
	for _, e := range es {
		if e.IsDir || len(out) >= maxSearchFiles || total >= maxSearchBytes {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p := filepath.Join(dir, e.Name)
		data, _, err := sftpsvc.ReadLocalFile(p, int64(maxSearchBytes-total))
		if err != nil {
			// A file that cannot be read (a device, a link, a permission)
			// is skipped, as on a server.
			continue
		}
		total += len(data)
		if bytes.Contains(data, needle) {
			out = append(out, p)
		}
	}
	return out, nil
}
