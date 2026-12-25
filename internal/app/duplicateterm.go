package app

import (
	"errors"
	"strconv"
	"strings"

	"github.com/zk3151463/sparkterm/internal/layout"
	"github.com/zk3151463/sparkterm/internal/settings"
	"github.com/zk3151463/sparkterm/locales"
)

// errNoTerminalToDuplicate is a duplicate asked of a pane that has no
// terminal behind it.
var errNoTerminalToDuplicate = errors.New("app: no terminal to duplicate")

// terminalDir is the folder a terminal is in, as last reported by its
// shell, or the one read from the server when it does not report it.
func terminalDir(cn *conn) string {
	if cn == nil || cn.s == nil {
		return ""
	}
	if dir := followDir(cn.s.Term.Cwd()); dir != "" {
		return dir
	}
	if cn.cwd != "" {
		return cn.cwd
	}
	return cn.s.Dir()
}

// hostTerminal is a terminal pane open on host id, the one in focus when
// there is one, else the one whose folder was reported most recently.
func (a *App) hostTerminal(id string) *conn {
	var best *conn
	t := a.ws.ActiveTab()
	for _, cn := range a.conns {
		if cn.kind != layout.Terminal || cn.host.ID != id || cn.s == nil {
			continue
		}
		if t != nil && t.Focus == cn.id {
			return cn
		}
		if best == nil || cn.cwdSeq > best.cwdSeq {
			best = cn
		}
	}
	return best
}

// profileTerminal is a terminal pane opened from the saved local terminal
// id, the one in focus when there is one.
func (a *App) profileTerminal(id string) *conn {
	if id == "" {
		return nil
	}
	var best *conn
	t := a.ws.ActiveTab()
	for _, cn := range a.conns {
		if cn.kind != layout.Terminal || cn.profileID != id || cn.s == nil {
			continue
		}
		if t != nil && t.Focus == cn.id {
			return cn
		}
		if best == nil {
			best = cn
		}
	}
	return best
}

// duplicateTerminal opens a second terminal like cn, starting in the
// folder cn is in. Local shells keep the profile's shell and environment;
// SSH terminals get a fresh shell in the folder rather than the host's
// tmux session, which would start in its own folder.
func (a *App) duplicateTerminal(cn *conn) (int, error) {
	if cn == nil || cn.kind != layout.Terminal || cn.s == nil {
		return 0, errNoTerminalToDuplicate
	}
	dir := terminalDir(cn)
	if isLocal(cn.host.ID) {
		if p, ok := a.settings.ProfileByID(cn.profileID); ok && cn.profileID != "" {
			return a.openProfileAt(p, dir, false)
		}
		return a.openShellAt(strings.TrimPrefix(cn.host.ID, localID), dir, false)
	}
	if hasSSH(cn.host) {
		return a.openTerminalAt(cn.host.ID, dir, func(c *conn) {
			if c.start != nil {
				// A copy is a fresh shell in dir, not the host's tmux
				// session starting in its own folder.
				c.start.host = ""
			}
		})
	}
	// Telnet and serial terminals have no shell folder to carry over.
	return a.Connect(cn.host.ID, openAt{})
}

// DuplicateTerminal opens a terminal on host id from the sidebar: when a
// terminal on that host is already in a folder, the new one starts there
// too, so there is no need to open a shell and change to the folder.
func (a *App) DuplicateTerminal(hostID string) (int, error) {
	if src := a.hostTerminal(hostID); src != nil {
		return a.duplicateTerminal(src)
	}
	return a.Connect(hostID, openAt{})
}

// duplicateHostTerminal is DuplicateTerminal with the error shown to the
// user, as the sidebar's menus use it.
func (a *App) duplicateHostTerminal(m locales.Messages, hostID string) {
	if _, err := a.DuplicateTerminal(hostID); err != nil {
		a.toastError(m.ErrGeneric(err.Error()))
	}
}

// copyProfileName is a name for a copy of p that fits the name limit and
// does not collide with another local terminal in the same group.
func (a *App) copyProfileName(m locales.Messages, p settings.Profile) string {
	clamp := func(s string) string {
		if r := []rune(s); len(r) > settings.MaxProfileName {
			return string(r[:settings.MaxProfileName])
		}
		return s
	}
	base := clamp(m.DuplicateTerminalCopy(p.Name))
	taken := func(name string) bool {
		for _, q := range a.settings.Profiles {
			if q.Group == p.Group && strings.EqualFold(q.Name, name) {
				return true
			}
		}
		return false
	}
	name := base
	for n := 2; taken(name); n++ {
		suffix := " " + strconv.Itoa(n)
		head := []rune(base)
		if len(head)+len([]rune(suffix)) > settings.MaxProfileName {
			head = head[:settings.MaxProfileName-len([]rune(suffix))]
		}
		name = string(head) + suffix
	}
	return name
}

// duplicateProfileCopy saves a copy of p in the same group, starting in
// dir, and opens it. The copy is a real sidebar entry, so the duplicated
// terminal can be reopened from the group later without changing to the
// folder again. Its Run command is dropped so opening it stays in dir.
func (a *App) duplicateProfileCopy(m locales.Messages, p settings.Profile, dir string) (int, error) {
	cp := settings.Profile{
		Name:  a.copyProfileName(m, p),
		Group: p.Group,
		Shell: p.Shell,
		Dir:   dir,
		Env:   append([]string(nil), p.Env...),
	}
	saved, err := a.SaveProfile(cp)
	if err != nil {
		return 0, err
	}
	return a.openProfileAt(saved, dir, false)
}

// duplicateProfileTerminal copies a saved local terminal from the sidebar
// into a new saved terminal in the same group: the folder of an open one
// when there is one, else the folder the profile saves.
func (a *App) duplicateProfileTerminal(m locales.Messages, id string) {
	p, ok := a.settings.ProfileByID(id)
	if !ok {
		return
	}
	dir := p.Dir
	if src := a.profileTerminal(id); src != nil {
		if d := terminalDir(src); d != "" {
			dir = d
		}
	}
	if _, err := a.duplicateProfileCopy(m, p, dir); err != nil {
		a.toastError(m.ErrGeneric(err.Error()))
	}
}

// duplicateFocusedTerminal copies the terminal of a pane, with the error
// shown to the user, as the terminal's context menu uses it. A terminal
// opened from a saved profile becomes a new saved copy in the same group;
// other terminals open a fresh one in the same folder.
func (a *App) duplicateFocusedTerminal(m locales.Messages, cn *conn) {
	if cn != nil && cn.profileID != "" {
		if p, ok := a.settings.ProfileByID(cn.profileID); ok {
			dir := terminalDir(cn)
			if dir == "" {
				dir = p.Dir
			}
			if _, err := a.duplicateProfileCopy(m, p, dir); err != nil {
				a.toastError(m.ErrGeneric(err.Error()))
			}
			return
		}
	}
	if _, err := a.duplicateTerminal(cn); err != nil {
		a.toastError(m.ErrGeneric(err.Error()))
	}
}

// openTerminalAt opens a terminal on host id in dir, letting the caller
// adjust its shell start before it begins.
func (a *App) openTerminalAt(hostID, dir string, prep func(*conn)) (int, error) {
	c, err := a.makeConnIn(hostID, layout.Terminal, 0, dir)
	if err != nil {
		return 0, err
	}
	if prep != nil {
		prep(c)
	}
	a.place(c, openAt{})
	return c.id, nil
}

// openProfileAt opens profile p in dir, remembering where it came from so
// that it can be duplicated. run is false for a duplicate: the profile's
// command would move it away from the folder copied.
func (a *App) openProfileAt(p settings.Profile, dir string, run bool) (int, error) {
	paneID, err := a.openProfileShell(a.profileShell(p), dir, p.Env)
	if err != nil {
		return 0, err
	}
	if c := a.conns[paneID]; c != nil {
		c.profileID = p.ID
		// The terminal is known by its profile's name in the sidebar, tab
		// and pane header, rather than by the shell it runs.
		c.host.Name = p.Name
	}
	if run {
		if line := strings.TrimSpace(p.Run); line != "" {
			a.runWhenReady(paneID, line)
		}
	}
	return paneID, nil
}
