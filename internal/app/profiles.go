package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/manke/sparkterm/internal/layout"
	"github.com/manke/sparkterm/internal/session"
	"github.com/manke/sparkterm/internal/settings"
	"github.com/manke/sparkterm/internal/vt"
)

// errNoProfile is opening a profile that is not saved.
var errNoProfile = errors.New("app: no such profile")

// newProfileID is a random ID for a profile the user has just saved.
func newProfileID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "p"
	}
	return hex.EncodeToString(b[:])
}

// SaveProfile adds p to the saved profiles, or replaces the one of the same
// ID, and returns the profile as it was saved. A profile without a name is
// refused. The settings are saved before the list is changed, so a failed
// save leaves the list as it was.
func (a *App) SaveProfile(p settings.Profile) (settings.Profile, error) {
	p, err := p.Normalize()
	if err != nil {
		return p, err
	}
	if p.ID == "" {
		p.ID = newProfileID()
	}
	s := a.settings
	next := append([]settings.Profile(nil), s.Profiles...)
	found := false
	for i, old := range next {
		if old.ID == p.ID {
			next[i], found = p, true
			break
		}
	}
	if !found {
		next = append(next, p)
	}
	s.Profiles = next
	if err := a.ApplySettings(s); err != nil {
		return p, err
	}
	return p, nil
}

// DeleteProfile drops the profile of id. Deleting one that is not there is
// not an error.
func (a *App) DeleteProfile(id string) error {
	s := a.settings
	next := make([]settings.Profile, 0, len(s.Profiles))
	for _, p := range s.Profiles {
		if p.ID != id {
			next = append(next, p)
		}
	}
	s.Profiles = next
	if s.LastProfile == id {
		s.LastProfile = ""
	}
	return a.ApplySettings(s)
}

// Profiles are the saved profiles.
func (a *App) Profiles() []settings.Profile { return a.settings.Profiles }

// OpenProfile opens the profile of id: its shell, in its folder, with its
// environment, in a new tab. Its command is typed once the shell is up.
func (a *App) OpenProfile(id string) (int, error) {
	p, ok := a.settings.ProfileByID(id)
	if !ok {
		return 0, errNoProfile
	}
	shell := a.profileShell(p)
	dir := a.profileDir(p)
	paneID, err := a.openProfileShell(shell, dir, p.Env)
	if err != nil {
		return 0, err
	}
	if run := strings.TrimSpace(p.Run); run != "" {
		a.runWhenReady(paneID, run)
	}
	s := a.settings
	s.LastProfile = id
	if err := a.ApplySettings(s); err != nil {
		// The terminal is open; remembering which profile it was is not
		// worth failing over.
		log.Printf("sparkterm: remembering the last profile failed: %v", err)
	}
	return paneID, nil
}

// profileShell is the shell a profile names: the default one when it names
// none or one that is no longer installed.
func (a *App) profileShell(p settings.Profile) session.Shell {
	if p.Shell == "" {
		return a.shell(localID)
	}
	for _, sh := range a.shells {
		if sh.ID == p.Shell {
			return sh
		}
	}
	return a.shell(localID)
}

// profileDir is the folder a profile starts in: its own when it is a
// folder, else none (the shell's own start folder). A profile whose folder
// is gone opens in the default folder rather than failing to open.
func (a *App) profileDir(p settings.Profile) string {
	if p.Dir == "" {
		return ""
	}
	dir := p.Dir
	if !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, dir)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return ""
	}
	return dir
}

// openProfileShell opens shell in dir with env over the app's environment,
// in a new tab. The shell's own entries stay; the profile's come last so
// they win. The shell is handed to the session as it is made, through the
// one-shot override the next local terminal takes.
func (a *App) openProfileShell(shell session.Shell, dir string, env []string) (int, error) {
	if len(env) > 0 {
		shell.Env = append(append([]string(nil), shell.Env...), env...)
	}
	a.shellOverride = &shell
	defer func() { a.shellOverride = nil }()
	return a.openShellAt(shell.ID, dir, false)
}

// runWhenReady types line into pane id once its shell is connected, then
// presses Enter. It waits for the session to come up, so a profile's
// command is not typed into a terminal that is not there yet.
func (a *App) runWhenReady(id int, line string) {
	go func() {
		deadline := time.Now().Add(profileWaitFor)
		for time.Now().Before(deadline) {
			time.Sleep(profileWaitEvery)
			done := false
			a.post(func() {
				c := a.conns[id]
				if c == nil || c.s == nil {
					done = true // the pane is gone
					return
				}
				if c.s.Status().State != session.Connected {
					return
				}
				done = true
				if err := a.typeLine(c, line); err != nil {
					log.Printf("sparkterm: profile command not typed: %v", err)
				}
			})
			if done {
				return
			}
		}
		log.Printf("sparkterm: profile command not typed: the shell did not come up in %s", profileWaitFor)
	}()
}

// profileWaitEvery is how often a profile's command looks for its shell;
// profileWaitFor is how long it waits in all.
const (
	profileWaitEvery = 200 * time.Millisecond
	profileWaitFor   = 10 * time.Second
)

// typeLine writes line and Enter into c's terminal.
func (a *App) typeLine(c *conn, line string) error {
	if c.kind != layout.Terminal || c.s == nil {
		return errSnippetNoTerminal
	}
	w, err := c.s.CaptureInput()
	if err != nil {
		return err
	}
	var modes vt.Modes
	if c.s.Term != nil {
		modes = c.s.Term.Modes()
	}
	payload, err := snippetBytes(line, true, modes)
	if err != nil {
		return err
	}
	return writeSnippet(w, payload)
}

// ProfileFromPane is a profile naming what pane id is: its shell and the
// folder it is in. It is what "save this terminal as a profile" starts from.
func (a *App) ProfileFromPane(id int) settings.Profile {
	c := a.conns[id]
	if c == nil || !isLocal(c.host.ID) || c.s == nil {
		return settings.Profile{}
	}
	sh := a.shell(c.host.ID)
	p := settings.Profile{Shell: sh.ID, Name: sh.Name}
	if c.s.Term != nil {
		if dir := followDir(c.s.Term.Cwd()); dir != "" {
			p.Dir = dir
		}
	}
	if p.Dir == "" {
		p.Dir = c.s.Dir()
	}
	return p
}

// profileLabel is how a profile is shown in a menu: its name, and its
// folder when it has one.
func profileLabel(p settings.Profile) string {
	if p.Dir == "" {
		return p.Name
	}
	return fmt.Sprintf("%s — %s", p.Name, p.Dir)
}
