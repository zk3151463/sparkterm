package app

import (
	"testing"

	"github.com/zk3151463/sparkterm/internal/assets"
	"github.com/zk3151463/sparkterm/internal/keychain"
	"github.com/zk3151463/sparkterm/internal/session"
	"github.com/zk3151463/sparkterm/locales"
)

func TestWelcomeQuickMigrationStates(t *testing.T) {
	m := locales.In("en")
	for _, saved := range []bool{false, true} {
		a, tt := newTestApp(t)
		if saved {
			if _, err := a.store.Add(assets.Host{Name: "saved", Address: "host.example", User: "root"}); err != nil {
				t.Fatal(err)
			}
		}
		tt.Frame()
		mustClick(t, tt, m.QuickMigration())
		tt.Frame()
		if a.page != pageSettings || a.prefNow() != prefMigration {
			t.Fatalf("saved=%v: quick migration did not open migration settings", saved)
		}
		if a.importing || a.imp != nil || a.migrationOpen || a.unlock.modal || a.unlock.busy {
			t.Fatal("navigation opened an import or authorization dialog")
		}
		mustClick(t, tt, m.Back())
		tt.Frame()
		mustClick(t, tt, m.QuickConnect())
		tt.Frame()
		if !a.quicking {
			t.Fatal("quick connect unavailable")
		}
		mustClick(t, tt, m.Cancel())
		tt.Frame()
		if a.quicking {
			t.Fatal("quick connect cancel did not return to welcome")
		}
		mustClick(t, tt, m.NewHost())
		tt.Frame()
		if !a.editing {
			t.Fatal("new host unavailable")
		}
		mustClick(t, tt, m.Cancel())
		tt.Frame()
		if a.editing {
			t.Fatal("host editor cancel did not return to welcome")
		}
	}
}

// TestWelcomeLocalTerminalActions: the welcome page offers "Open local
// terminal" first to launch the default shell at once, alongside "New
// local terminal…" to create a saved profile.
func TestWelcomeLocalTerminalActions(t *testing.T) {
	withShells(t, session.Shell{ID: "sh", Name: "Shell", Path: "/bin/sh"})
	a, tt := newTestApp(t)
	m := locales.In("en")
	tt.SetSize(1000, 600)
	tt.Frame()
	first := mustFind(t, tt, m.OpenLocalTerminal())
	for _, other := range []string{m.NewLocalTerminal(), m.QuickMigration(), m.QuickConnect(), m.NewHost()} {
		r := mustFind(t, tt, other)
		if first.Y != r.Y || first.X >= r.X {
			t.Fatalf("%q is not first on the welcome row: open local %+v, %q %+v",
				m.OpenLocalTerminal(), first, other, r)
		}
	}
	mustClick(t, tt, m.NewLocalTerminal())
	tt.Frame()
	if !a.profiling || a.profile == nil {
		t.Fatal("new local terminal did not open the profile form")
	}
	mustClick(t, tt, m.Cancel())
	tt.Frame()
	if a.profiling {
		t.Fatal("cancel did not return to the welcome page")
	}
	mustClick(t, tt, m.OpenLocalTerminal())
	tt.Frame()
	if a.profiling || len(a.conns) != 1 {
		t.Fatalf("open local terminal did not launch the default shell: profiling=%v conns=%d", a.profiling, len(a.conns))
	}
	for _, c := range a.conns {
		if c.host.ID != localID+"sh" {
			t.Fatalf("opened %q, want the default shell", c.host.ID)
		}
	}
}

func TestWelcomeMigrationWhileSecretsLocked(t *testing.T) {
	backend := &authorizationBackend{Memory: keychain.NewMemory()}
	backend.fail.Store(true)
	a, tt := lockedTestApp(t, backend)
	if _, err := a.store.Add(assets.Host{Name: "saved", Address: "host.example", User: "root"}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	calls := backend.calls.Load()
	mustClick(t, tt, "Quick Migration")
	tt.Frame()
	if a.page != pageSettings || a.prefNow() != prefMigration || a.importing || a.unlock.busy || a.unlock.modal || a.unlock.after != nil || backend.calls.Load() != calls {
		t.Fatal("migration navigation requested secret authorization")
	}
}
