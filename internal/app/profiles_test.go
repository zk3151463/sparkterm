package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zk3151463/sparkterm/internal/layout"
	"github.com/zk3151463/sparkterm/internal/settings"
)

// TestProfilesSaveAndDelete: a profile is saved with an ID, listed, and
// dropped again; one without a name is refused.
func TestProfilesSaveAndDelete(t *testing.T) {
	a, _ := newTestApp(t)

	if _, err := a.SaveProfile(settings.Profile{Name: "  "}); err != settings.ErrProfileName {
		t.Fatalf("a profile without a name: %v", err)
	}
	p, err := a.SaveProfile(settings.Profile{Name: "work", Dir: t.TempDir()})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if p.ID == "" {
		t.Fatal("no ID given")
	}
	if len(a.Profiles()) != 1 || a.Profiles()[0].Name != "work" {
		t.Fatalf("profiles %+v", a.Profiles())
	}

	// Saving again with the same ID replaces it rather than adding one.
	p.Name = "work 2"
	if _, err := a.SaveProfile(p); err != nil {
		t.Fatalf("replace: %v", err)
	}
	if len(a.Profiles()) != 1 || a.Profiles()[0].Name != "work 2" {
		t.Fatalf("after replace %+v", a.Profiles())
	}

	if err := a.DeleteProfile(p.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(a.Profiles()) != 0 {
		t.Fatalf("after delete %+v", a.Profiles())
	}
	// Deleting one that is not there is not an error.
	if err := a.DeleteProfile("nope"); err != nil {
		t.Fatalf("delete missing: %v", err)
	}
}

// TestOpenProfileOpensItsShell: a profile opens a terminal of its own shell
// in its folder, and one that is not saved is refused.
func TestOpenProfileOpensItsShell(t *testing.T) {
	dir := t.TempDir()
	a, tt := newTestApp(t)
	p, err := a.SaveProfile(settings.Profile{Name: "proj", Dir: dir, Shell: a.shell(localID).ID})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	id, err := a.OpenProfile(p.ID)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	tt.Frame()
	c := a.conns[id]
	if c == nil || c.kind != layout.Terminal || !isLocal(c.host.ID) {
		t.Fatalf("pane %v", c)
	}
	if got := a.settings.LastProfile; got != p.ID {
		t.Fatalf("last profile %q", got)
	}
	if _, err := a.OpenProfile("missing"); err != errNoProfile {
		t.Fatalf("open missing: %v", err)
	}
	// On Windows the shell is a real process working in dir. Let it print
	// its prompt (so it is settled, not mid-startup) before the app closes
	// the pane, and let it end, so the test's TempDir cleanup never races a
	// shell that still holds the folder.
	waitFor(t, tt, "the profile's shell prompt", func() bool {
		return c.s != nil && !c.s.LastOutput().IsZero()
	})
	time.Sleep(300 * time.Millisecond)
	c.s.Close()
	select {
	case <-c.s.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the profile's shell did not end")
	}
}

// TestProfileDirFallsBack: a profile whose folder is gone opens anyway, in
// the shell's own start folder.
func TestProfileDirFallsBack(t *testing.T) {
	a, _ := newTestApp(t)
	gone := filepath.Join(t.TempDir(), "not-there")
	if err := os.MkdirAll(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	p := settings.Profile{Name: "gone", Dir: gone}
	if got := a.profileDir(p); got != "" {
		t.Fatalf("a missing folder resolved to %q", got)
	}
	// A relative folder is under the user's home.
	if got := a.profileDir(settings.Profile{Name: "rel", Dir: "definitely-not-a-folder-xyz"}); got != "" {
		t.Fatalf("a missing relative folder resolved to %q", got)
	}
}

// TestProfileFromPane: a profile made from a pane names its shell and the
// folder it is in.
func TestProfileFromPane(t *testing.T) {
	a, tt := newTestApp(t)
	id, err := a.OpenLocalTerminal()
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	p := a.ProfileFromPane(id)
	if p.Shell == "" {
		t.Fatal("no shell in the profile")
	}
	if p.Name == "" {
		t.Fatal("no name in the profile")
	}
	if got := a.ProfileFromPane(99999); got.Shell != "" {
		t.Fatalf("a pane that is not there gave %+v", got)
	}
}

// TestProfileShellFallsBack: a profile naming a shell that is not installed
// opens the default one.
func TestProfileShellFallsBack(t *testing.T) {
	a, _ := newTestApp(t)
	want := a.shell(localID).ID
	if got := a.profileShell(settings.Profile{Shell: "no-such-shell"}); got.ID != want {
		t.Fatalf("shell %q, want %q", got.ID, want)
	}
	if got := a.profileShell(settings.Profile{}); got.ID != want {
		t.Fatalf("default shell %q, want %q", got.ID, want)
	}
}

// TestRunWhenReadyTypesOnce: a profile's Run command is typed exactly once
// once its shell is connected. Posting the command is asynchronous, so a
// polling loop that checks a local flag right after post would resubmit the
// command on every tick.
func TestRunWhenReadyTypesOnce(t *testing.T) {
	srv, sh := startScript(t, "\x1b[?2004hready")
	a, tt := newTestApp(t)
	c := connected(t, a, tt, srv)
	waitFor(t, tt, "bracketed paste", func() bool { return c.s.Term.Modes().BracketedPaste })
	sh.take()

	want, err := snippetBytes("opencode", true, c.s.Term.Modes())
	if err != nil {
		t.Fatal(err)
	}
	a.runWhenReady(c.id, "opencode")

	// Drive frames for longer than a few profileWaitEvery ticks: a repeat
	// would show up as another copy of the command in the shell's input.
	var got strings.Builder
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		got.WriteString(sh.take())
		time.Sleep(20 * time.Millisecond)
	}
	got.WriteString(sh.take())
	if s := got.String(); s != string(want) {
		t.Fatalf("typed %q, want %q (once)", s, want)
	}
}

// TestProfileEntriesInNewTabMenu: the saved profiles are offered in the
// local build's "+" menu, and none are when none are saved.
func TestProfileEntriesInNewTabMenu(t *testing.T) {
	a, _ := newTestApp(t)
	if got := a.profileEntries(); len(got) != 0 {
		t.Fatalf("entries with no profiles: %d", len(got))
	}
	if _, err := a.SaveProfile(settings.Profile{Name: "work"}); err != nil {
		t.Fatal(err)
	}
	entries := a.profileEntries()
	if len(entries) != 1 || !strings.Contains(entries[0].Label, "work") {
		t.Fatalf("entries %+v", entries)
	}
}
