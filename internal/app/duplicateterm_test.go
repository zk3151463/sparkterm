package app

import (
	"testing"

	"github.com/zk3151463/sparkterm/internal/assets"
	"github.com/zk3151463/sparkterm/internal/layout"
	"github.com/zk3151463/sparkterm/internal/settings"
	"github.com/zk3151463/sparkterm/locales"
)

// TestDuplicateTerminalLocal: a copy of a local shell starts a second
// terminal in the folder the first one is in, not in its starting folder.
func TestDuplicateTerminalLocal(t *testing.T) {
	withShells(t, threeShells...)
	a, _ := newTestApp(t)
	id, err := a.OpenLocalTerminal()
	src := shellPane(t, a, id, err)
	src.cwd = "/work/project"

	copyID, err := a.duplicateTerminal(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := shellPane(t, a, copyID, err)
	if copyID == id {
		t.Fatal("the duplicate reused the source pane")
	}
	if dst.host.ID != src.host.ID {
		t.Fatalf("copy runs %q, want %q", dst.host.ID, src.host.ID)
	}
	if got := dst.s.Dir(); got != "/work/project" {
		t.Errorf("copy starts in %q, want /work/project", got)
	}
}

// TestDuplicateTerminalProfile: a copy keeps the profile's shell and
// environment, but starts in the folder the open terminal reached.
func TestDuplicateTerminalProfile(t *testing.T) {
	withShells(t, threeShells...)
	a, _ := newTestApp(t)
	p, err := a.SaveProfile(settings.Profile{
		Name: "work", Shell: "gitbash", Dir: "/start", Env: []string{"SPARK=1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	id, err := a.openProfileAt(p, p.Dir, false)
	src := shellPane(t, a, id, err)
	src.cwd = "/work/current"

	copyID, err := a.duplicateTerminal(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := shellPane(t, a, copyID, err)
	if dst.profileID != p.ID {
		t.Errorf("copy remembers profile %q, want %q", dst.profileID, p.ID)
	}
	if dst.host.ID != localID+"gitbash" {
		t.Errorf("copy runs %q, want the profile's shell", dst.host.ID)
	}
	if got := dst.s.Dir(); got != "/work/current" {
		t.Errorf("copy starts in %q, want /work/current", got)
	}
}

// TestDuplicateTerminalSSH: a copy of an SSH terminal is a fresh shell in
// its folder, not an attach to the host's tmux session.
func TestDuplicateTerminalSSH(t *testing.T) {
	a, _ := newTestApp(t)
	h, err := a.store.Add(assets.Host{
		Name: "web", Address: "127.0.0.1", Port: 1, User: "u",
		TerminalDir: "~/start", Tmux: "work", Startup: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	src, err := a.makeConnIn(h.ID, layout.Terminal, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	src.cwd = "/srv/app"

	copyID, err := a.duplicateTerminal(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := shellPane(t, a, copyID, err)
	if dst.host.ID != h.ID {
		t.Errorf("copy runs on %q, want %q", dst.host.ID, h.ID)
	}
	if got := dst.s.Dir(); got != "/srv/app" {
		t.Errorf("copy starts in %q, want /srv/app", got)
	}
	if dst.start == nil || dst.start.dir != "/srv/app" || dst.start.host != "" {
		t.Errorf("copy's shell start is %+v, want dir /srv/app and no tmux", dst.start)
	}
}

// TestDuplicateTerminalFromSidebar: a host's sidebar action copies the
// terminal already open on it; when none is open it opens a normal one.
func TestDuplicateTerminalFromSidebar(t *testing.T) {
	a, _ := newTestApp(t)
	h, err := a.store.Add(assets.Host{Name: "web", Address: "127.0.0.1", Port: 1, User: "u"})
	if err != nil {
		t.Fatal(err)
	}
	src, err := a.makeConnIn(h.ID, layout.Terminal, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	src.cwd = "/srv/here"

	copyID, err := a.DuplicateTerminal(h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := shellPane(t, a, copyID, err).s.Dir(); got != "/srv/here" {
		t.Errorf("sidebar copy starts in %q, want /srv/here", got)
	}
	other, err := a.store.Add(assets.Host{Name: "db", Address: "127.0.0.2", Port: 1, User: "u", TerminalDir: "~/db"})
	if err != nil {
		t.Fatal(err)
	}
	plainID, err := a.DuplicateTerminal(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := shellPane(t, a, plainID, err).s.Dir(); got != "~/db" {
		t.Errorf("copy of a host with no open terminal starts in %q, want ~/db", got)
	}
}

// TestDuplicateProfileTerminalFromSidebar: duplicating a saved local
// terminal from the sidebar saves a copy in the same group, starting in
// the folder of an open one (or the saved folder when none is open), and
// opens that copy.
func TestDuplicateProfileTerminalFromSidebar(t *testing.T) {
	withShells(t, threeShells...)
	a, _ := newTestApp(t)
	dir := t.TempDir()
	p, err := a.SaveProfile(settings.Profile{Name: "work", Group: "proj", Dir: dir, Shell: "gitbash", Run: "echo hi"})
	if err != nil {
		t.Fatal(err)
	}
	m := locales.In("en")
	a.duplicateProfileTerminal(m, p.ID)
	copies := 0
	var first settings.Profile
	for _, q := range a.settings.Profiles {
		if q.ID != p.ID {
			copies++
			first = q
		}
	}
	if copies != 1 {
		t.Fatalf("got %d saved copies, want 1", copies)
	}
	if first.Group != "proj" || first.Dir != dir || first.Shell != "gitbash" || first.Run != "" {
		t.Errorf("copy is %+v, want group proj, dir %q, shell gitbash and no run", first, dir)
	}
	if got := shellPane(t, a, a.profileTerminal(first.ID).id, nil).s.Dir(); got != dir {
		t.Errorf("copy starts in %q, want %q", got, dir)
	}

	// With the original open in a different folder, the next copy inherits
	// that folder and gets a distinct name in the same group.
	origID, err := a.OpenProfile(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	shellPane(t, a, origID, err).cwd = "/work/now"
	a.duplicateProfileTerminal(m, p.ID)
	var second settings.Profile
	n := 0
	for _, q := range a.settings.Profiles {
		if q.ID != p.ID && q.ID != first.ID {
			second = q
			n++
		}
	}
	if n != 1 {
		t.Fatalf("got %d additional copies, want 1", n)
	}
	if second.Group != "proj" || second.Dir != "/work/now" {
		t.Errorf("second copy is %+v, want group proj and dir /work/now", second)
	}
	if second.Name == first.Name || second.Name == p.Name {
		t.Errorf("copy name %q collides with an earlier one", second.Name)
	}
	if got := shellPane(t, a, a.profileTerminal(second.ID).id, nil).s.Dir(); got != "/work/now" {
		t.Errorf("second copy starts in %q, want /work/now", got)
	}
}

// TestDuplicateFocusedTerminalProfile: duplicating a terminal pane opened
// from a saved profile adds a saved copy to the same group in its current
// folder; duplicating a plain local shell adds no saved copy.
func TestDuplicateFocusedTerminalProfile(t *testing.T) {
	withShells(t, threeShells...)
	a, _ := newTestApp(t)
	p, err := a.SaveProfile(settings.Profile{Name: "work", Group: "proj", Env: []string{"SPARK=1"}})
	if err != nil {
		t.Fatal(err)
	}
	id, err := a.OpenProfile(p.ID)
	src := shellPane(t, a, id, err)
	src.cwd = "/work/here"
	m := locales.In("en")
	a.duplicateFocusedTerminal(m, src)
	if len(a.settings.Profiles) != 2 {
		t.Fatalf("got %d profiles, want 2", len(a.settings.Profiles))
	}
	var cp settings.Profile
	for _, q := range a.settings.Profiles {
		if q.ID != p.ID {
			cp = q
		}
	}
	if cp.Group != "proj" || cp.Dir != "/work/here" || len(cp.Env) != 1 || cp.Env[0] != "SPARK=1" {
		t.Errorf("copy is %+v, want group proj, dir /work/here and inherited env", cp)
	}
	if got := shellPane(t, a, a.profileTerminal(cp.ID).id, nil).s.Dir(); got != "/work/here" {
		t.Errorf("copy starts in %q, want /work/here", got)
	}

	plainID, err := a.OpenLocalTerminal()
	plain := shellPane(t, a, plainID, err)
	a.duplicateFocusedTerminal(m, plain)
	if len(a.settings.Profiles) != 2 {
		t.Errorf("duplicating a plain local shell saved a profile: %d profiles", len(a.settings.Profiles))
	}
}
