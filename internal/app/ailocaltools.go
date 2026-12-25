package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/zk3151463/sparkterm/internal/ai/agent"
	"github.com/zk3151463/sparkterm/internal/ai/localfiles"
	"github.com/zk3151463/sparkterm/internal/layout"
	"github.com/zk3151463/sparkterm/internal/sftpsvc"
)

// localTools runs one pane's tools on this computer: the file tools over
// the local disk, and the terminal tools by typing into the linked
// terminal. It is termTools with a file layer, so a local assistant can
// read and change files instead of shelling out to cat and sed.
type localTools struct {
	*termTools
	files *localfiles.Files
	// vers is the version each file was read at, so a write never lands
	// over a change made since.
	vers map[string]sftpsvc.Version
	// dir is the terminal's working directory, which relative paths are
	// resolved against; read on the UI thread when a turn starts.
	dir string
}

func newLocalTools(a *App, c *conn) *localTools {
	return &localTools{termTools: newTermTools(a, c), files: localfiles.New(), vers: map[string]sftpsvc.Version{}}
}

// snap reads what the tools need from the UI thread before a turn starts:
// the terminal's working directory, which relative paths resolve against.
func (l *localTools) snap() { l.dir = l.a.localCwd(l.c) }

// end drops the versions read this turn.
func (l *localTools) end() { l.vers = map[string]sftpsvc.Version{} }

// OutputBytes is what the last terminal line printed, negative when the
// last call was not a terminal one.
func (l *localTools) OutputBytes() int64 { return l.termTools.OutputBytes() }

// ReadFile reads a file on this computer so write_file can build a diff.
func (l *localTools) ReadFile(ctx context.Context, p string) (string, bool, error) {
	data, ver, err := l.files.ReadContext(ctx, p, sftpsvc.DefaultReadLimit)
	if errors.Is(err, fs.ErrNotExist) {
		delete(l.vers, p)
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	l.vers[p] = ver
	return string(data), true, nil
}

// ResolvePath makes p absolute against the terminal's directory, so the
// policy grades the file the tools will really touch.
func (l *localTools) ResolvePath(ctx context.Context, p string) (string, error) {
	return l.files.ResolvePath(ctx, p, l.dir)
}

func (l *localTools) Call(ctx context.Context, name string, raw json.RawMessage) (string, int, error) {
	switch name {
	case "list_dir", "read_file", "search_files", "write_file":
	default:
		return l.termTools.Call(ctx, name, raw)
	}
	l.counted = false
	var args toolArgs
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return "invalid tool arguments", 1, err
		}
	}
	switch name {
	case "list_dir":
		return l.list(ctx, args.Path)
	case "read_file":
		text, ok, err := l.ReadFile(ctx, args.Path)
		if err != nil {
			return toolErr(ctx, err)
		}
		if !ok {
			return "no such file", 1, nil
		}
		return text, 0, nil
	case "search_files":
		return l.search(ctx, args.Path, args.Query)
	default:
		return l.write(ctx, args.Path, args.Content)
	}
}

func (l *localTools) list(ctx context.Context, dir string) (string, int, error) {
	es, err := l.files.List(ctx, dir)
	if err != nil {
		return toolErr(ctx, err)
	}
	var b strings.Builder
	for _, e := range es {
		b.WriteString(e.Name)
		if e.IsDir {
			b.WriteByte('/')
		}
		b.WriteByte('\n')
	}
	if b.Len() == 0 {
		return "(empty)", 0, nil
	}
	return b.String(), 0, nil
}

func (l *localTools) search(ctx context.Context, dir, query string) (string, int, error) {
	if strings.TrimSpace(query) == "" {
		return "empty query", 1, nil
	}
	paths, err := l.files.Search(ctx, dir, query)
	if err != nil {
		return toolErr(ctx, err)
	}
	if len(paths) == 0 {
		return "no matches", 0, nil
	}
	return strings.Join(paths, "\n") + "\n", 0, nil
}

func (l *localTools) write(ctx context.Context, p, content string) (string, int, error) {
	if l.a != nil && l.c != nil {
		// Keep the file as it is, so the turn can be rolled back.
		l.a.captureAISnapshot(l.c.id, p)
	}
	was := l.vers[p]
	if _, err := l.files.WriteContext(ctx, p, []byte(content), was); err != nil {
		if errors.Is(err, sftpsvc.ErrChanged) {
			return "the file changed on this computer; read it again before writing", 1, nil
		}
		return toolErr(ctx, err)
	}
	delete(l.vers, p)
	return "wrote " + p, 0, nil
}

// localCwd is the working directory of the terminal c's assistant is
// linked to, read on the UI thread: where the shell is now (OSC 7), else
// where it started, else the user's home.
func (a *App) localCwd(c *conn) string {
	if c != nil && c.ai != nil {
		if l := a.conns[c.ai.link]; l != nil && l.kind == layout.Terminal && l.s != nil {
			if l.s.Term != nil {
				if dir := followDir(l.s.Term.Cwd()); dir != "" {
					return dir
				}
			}
			if dir := l.s.Dir(); dir != "" {
				return dir
			}
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

// localToolsFor is the tool layer of a local terminal's assistant.
func (a *App) localToolsFor(c *conn) agent.Tools { return newLocalTools(a, c) }
