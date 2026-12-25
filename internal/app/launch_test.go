package app

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/zk3151463/sparkterm/internal/keychain"
	"github.com/zk3151463/sparkterm/internal/session"
	"github.com/zk3151463/sparkterm/internal/settings"
)

func newLaunchTestApp(t *testing.T, p Platform) (*App, *dispatchPump) {
	t.Helper()
	withShells(t, session.Shell{ID: "sh", Name: "sh", Path: "/bin/sh"})
	pump := newDispatchPump()
	p.Post, p.Secrets = pump.post, keychain.NewMemory()
	p.HomeDir, p.CacheDir = p.DataDir, filepath.Join(p.DataDir, "cache")
	a, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return a, pump
}

func launchTabDirs(t *testing.T, a *App) []string {
	t.Helper()
	if len(a.conns) != len(a.ws.Tabs) {
		t.Fatalf("%d panes for %d tabs", len(a.conns), len(a.ws.Tabs))
	}
	var dirs []string
	for _, tab := range a.ws.Tabs {
		c := a.conns[tab.Root.Item.ID]
		if !tab.Root.Leaf() || c == nil || !isLocal(c.host.ID) || c.s == nil {
			t.Fatal("expected one local terminal in each tab")
		}
		dirs = append(dirs, c.s.Dir())
	}
	return dirs
}

func requireLaunchTabDirs(t *testing.T, a *App, want ...string) {
	t.Helper()
	if got := launchTabDirs(t, a); !slices.Equal(got, want) {
		t.Fatalf("local terminal directories = %q, want %q", got, want)
	}
}

func TestEarlyLaunchDirsSuppressDefaultLocalTerminal(t *testing.T) {
	data := t.TempDir()
	s := settings.Default()
	s.OpenLocalOnStart = true
	if err := settings.Save(filepath.Join(data, "settings.json"), s); err != nil {
		t.Fatal(err)
	}
	a, pump := newLaunchTestApp(t, Platform{DataDir: data})
	first, second := t.TempDir(), t.TempDir()
	a.SetLaunchDir(first)
	a.SetLaunchDir(second)
	a.Start()
	pump.next(t)
	requireLaunchTabDirs(t, a, first, second)
}

func TestLaunchDirsPreserveLayoutAcrossConcurrentStartup(t *testing.T) {
	data := t.TempDir()
	s := settings.Default()
	s.OpenLocalOnStart, s.RememberLayout = true, true
	if err := settings.Save(filepath.Join(data, "settings.json"), s); err != nil {
		t.Fatal(err)
	}
	const savedLayout = `{"version":1,"tabs":[{"title":"Restored","focus":1,"root":{"id":1,"kind":"terminal","host":"local:sh"}}]}`
	if err := os.WriteFile(filepath.Join(data, "layout.json"), []byte(savedLayout), 0o600); err != nil {
		t.Fatal(err)
	}

	var callers sync.WaitGroup
	starting := make(chan struct{})
	a, pump := newLaunchTestApp(t, Platform{DataDir: data, WatchSleep: func(func()) func() {
		// startIndependent has started but has yet to restore the layout.
		close(starting)
		callers.Wait()
		return func() {}
	}})
	first, last := t.TempDir(), t.TempDir()
	a.SetLaunchDir(first)
	pump.next(t)
	requireLaunchTabDirs(t, a)

	const concurrent = 8
	dirs := make([]string, 0, concurrent)
	for range concurrent {
		dir := t.TempDir()
		dirs = append(dirs, dir)
		callers.Go(func() {
			<-starting
			a.SetLaunchDir(dir)
		})
	}
	a.Start()
	requireLaunchTabDirs(t, a, "")
	a.SetLaunchDir(last)
	pump.next(t)
	got := launchTabDirs(t, a)
	if len(got) != concurrent+3 || got[0] != "" || got[1] != first || got[len(got)-1] != last || a.ws.Tabs[0].Title != "Restored" {
		t.Fatalf("restoration and sequential launches: directories %q, %d tabs", got, len(a.ws.Tabs))
	}
	// Unordered concurrent calls must each open exactly one terminal.
	expected := slices.Sorted(slices.Values(dirs))
	actual := slices.Sorted(slices.Values(got[2 : len(got)-1]))
	if !slices.Equal(actual, expected) {
		t.Fatalf("concurrent directories = %q, want %q", actual, expected)
	}
}
