package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/manke/sparkterm/internal/keychain"
	"github.com/manke/sparkterm/internal/layout"
	"github.com/manke/sparkterm/internal/session"
	"github.com/manke/sparkterm/locales"
)

// localTestApp is a test app with the local-terminal interface in use.
func localTestApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	withShells(t, session.Shell{ID: "sh", Name: "sh", Path: "/bin/sh"})
	dir := t.TempDir()
	a, err := New(Platform{
		DataDir: dir, Secrets: keychain.NewMemory(), HomeDir: dir,
		CacheDir: filepath.Join(dir, "cache"), LocalOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	a.Start()
	a.withSecrets(nil)
	tt := ui.NewTester(a.View, 1200, 760)
	tt.SetLocale("en")
	tt.Frame()
	waitFor(t, tt, "credential store unlocked", a.unlocked)
	return a, tt
}

// TestLocalOnlyOpensShell: a local terminal is ready at launch, without
// any saved host.
func TestLocalOnlyOpensShell(t *testing.T) {
	a, tt := localTestApp(t)
	waitFor(t, tt, "a local terminal", func() bool { return len(a.ws.Tabs) == 1 })
	for _, c := range a.conns {
		if !isLocal(c.host.ID) || c.kind != layout.Terminal {
			t.Fatalf("opened pane %q of kind %v, want a local terminal", c.host.ID, c.kind)
		}
	}
}

// TestLocalOnlyAIBesideShell: the AI assistant opened from the title bar
// attaches to the local terminal, so its commands run on this computer.
func TestLocalOnlyAIBesideShell(t *testing.T) {
	a, tt := localTestApp(t)
	waitFor(t, tt, "a local terminal", func() bool { return len(a.ws.Tabs) == 1 })
	term := a.focused()
	if term == nil || term.kind != layout.Terminal {
		t.Fatalf("focused pane is %v, want a local terminal", term)
	}
	link := term.id
	a.openLocalAI()
	tt.Frame()
	for _, c := range a.conns {
		if c.kind == layout.AI {
			if !isLocal(c.host.ID) || c.ai == nil || c.ai.link != link {
				t.Fatalf("AI on %q links to %d, want local terminal %d", c.host.ID, c.ai.link, link)
			}
			return
		}
	}
	t.Fatal("no AI pane opened")
}

// TestLocalProcSample: the process table of this computer can be read in
// the shape the usage panel expects.
func TestLocalProcSample(t *testing.T) {
	a, _ := localTestApp(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s, err := a.localProcSample(ctx)
	if err != nil {
		t.Skipf("this machine cannot read its processes: %v", err)
	}
	if len(s.Procs) == 0 {
		t.Fatal("no local processes were read")
	}
	if s.CPUTotal == 0 || s.CPUs == 0 || s.MemKB == 0 {
		t.Fatalf("incomplete local sample: CPUs=%d ticks=%d mem=%d", s.CPUs, s.CPUTotal, s.MemKB)
	}
}

// TestLocalOnlyRailPanels: the monitor and the process usage work on a
// local terminal instead of showing the remote-only note.
func TestLocalOnlyRailPanels(t *testing.T) {
	a, tt := localTestApp(t)
	m := locales.In("en")
	a.ShowTool(layout.Monitor)
	tt.Frame()
	if tt.HasText(m.MonitorLocal()) {
		t.Fatal("the system monitor still says metrics are for servers")
	}
	if _, ok := tt.Find("CPU"); !ok {
		t.Fatal("the local system monitor did not render its CPU card")
	}
	a.ShowTool(layout.Usage)
	tt.Frame()
	if tt.HasText(m.MonitorLocal()) {
		t.Fatal("process usage still says metrics are for servers")
	}
}

// TestLocalOnlyNoSidebar: neither the workspace nor the settings keep a
// left sidebar; settings switch pages in a row above the content.
func TestLocalOnlyNoSidebar(t *testing.T) {
	a, tt := localTestApp(t)
	if !a.sidebarHidden() {
		t.Fatal("the local build shows the left sidebar")
	}
	a.openSettings(prefGeneral)
	tt.Frame()
	if !a.sidebarHidden() {
		t.Fatal("the settings page still shows the left sidebar")
	}
	m := locales.In("en")
	if _, ok := tt.Find(m.General()); !ok {
		t.Fatal("settings page tabs are missing without the sidebar")
	}
}

// TestLocalOnlyFilters: the local build hides the host settings and the
// remote rail items, while keeping the AI settings.
func TestLocalOnlyFilters(t *testing.T) {
	a, _ := localTestApp(t)
	m := locales.In("en")
	pages := map[prefPage]bool{}
	for _, g := range a.visiblePrefGroups(m) {
		for _, it := range g.items {
			pages[it.page] = true
		}
	}
	for _, p := range []prefPage{prefFiles, prefCredentials, prefProxies, prefKnownHosts, prefMigration, prefBackup} {
		if pages[p] {
			t.Errorf("settings page %q is visible in the local build", p)
		}
	}
	if !pages[prefAI] || !pages[prefAgents] || !pages[prefTerminal] {
		t.Error("AI, agent or terminal settings are missing from the local build")
	}
	top, bottom := railRows(a.settings.RailHidden)
	top, bottom = filterLocalRail(top), filterLocalRail(bottom)
	ids := map[string]bool{}
	for _, list := range [][]string{top, bottom} {
		for _, id := range list {
			if localRailRemote[id] {
				t.Errorf("remote rail item %q is visible in the local build", id)
			}
			ids[id] = true
		}
	}
	for _, id := range []string{"monitor", "usage", "encoding", "theme", "palette", "shortcuts"} {
		if !ids[id] {
			t.Errorf("rail item %q is missing from the local build", id)
		}
	}
	fullTop0, fullBottom0 := railRows(nil)
	fullTop, fullBottom := filterFullRail(fullTop0), filterFullRail(fullBottom0)
	for _, list := range [][]string{fullTop, fullBottom} {
		for _, id := range list {
			if localRailOnly[id] {
				t.Errorf("local-only rail item %q is visible in the full build", id)
			}
		}
	}
}
