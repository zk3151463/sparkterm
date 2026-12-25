package app

import (
	"testing"

	"github.com/zk3151463/sparkterm/internal/session"
	"github.com/zk3151463/sparkterm/internal/settings"
	"github.com/zk3151463/sparkterm/internal/sshtest"
)

// TestSidebarClickSwitchesRightPane: one click on a host in the sidebar
// shows the session it already has, and opens one when it has none;
// clicking back and forth never creates extra tabs.
func TestSidebarClickSwitchesRightPane(t *testing.T) {
	srv1, err := sshtest.Start("127.0.0.1:0", "demo", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer srv1.Close()
	srv2, err := sshtest.Start("127.0.0.1:0", "demo", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer srv2.Close()
	a, tt := newTestApp(t)
	tt.SetSize(1400, 900)
	h1 := addHost(t, a, srv1, "alpha", "secret")
	h2 := addHost(t, a, srv2, "beta", "secret")
	a.known.Add(srv1.Addr, srv1.HostKey.PublicKey())
	a.known.Add(srv2.Addr, srv2.HostKey.PublicKey())
	c1ID, err := a.Connect(h1.ID, openAt{})
	if err != nil {
		t.Fatal(err)
	}
	c2ID, err := a.Connect(h2.ID, openAt{})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "connected", func() bool {
		return a.conns[c1ID].s.Status().State == session.Connected && a.conns[c2ID].s.Status().State == session.Connected
	})
	tabs := len(a.ws.Tabs)

	// Click alpha on the left: the right shows alpha's existing terminal.
	mustClick(t, tt, "alpha")
	tt.Frame()
	if c := a.focused(); c != a.conns[c1ID] {
		t.Fatalf("click alpha focused %v, want %d", c, c1ID)
	}
	if len(a.ws.Tabs) != tabs {
		t.Fatalf("click alpha opened a tab: %d, want %d", len(a.ws.Tabs), tabs)
	}

	// Click beta, then alpha again: neither opens a new session.
	mustClick(t, tt, "beta")
	tt.Frame()
	if c := a.focused(); c != a.conns[c2ID] {
		t.Fatalf("click beta focused %v, want %d", c, c2ID)
	}
	mustClick(t, tt, "alpha")
	tt.Frame()
	if c := a.focused(); c != a.conns[c1ID] || len(a.ws.Tabs) != tabs {
		t.Fatalf("click alpha focused %v, tabs %d, want %d and %d", c, len(a.ws.Tabs), c1ID, tabs)
	}
}

// TestSidebarClickConnectsUnopenedHost: clicking a host with no open pane
// connects it, so a single click is enough to start working.
func TestSidebarClickConnectsUnopenedHost(t *testing.T) {
	srv, err := sshtest.Start("127.0.0.1:0", "demo", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	a, tt := newTestApp(t)
	tt.SetSize(1400, 900)
	h := addHost(t, a, srv, "gamma", "secret")
	a.known.Add(srv.Addr, srv.HostKey.PublicKey())
	tt.Frame()
	mustClick(t, tt, "gamma")
	waitFor(t, tt, "connected", func() bool {
		c := a.focused()
		return c != nil && c.host.ID == h.ID && c.s != nil && c.s.Status().State == session.Connected
	})
}

// TestSidebarClickSwitchesLocalProfile: a saved local terminal profile
// opens on one click and switches back to its terminal on later clicks.
func TestSidebarClickSwitchesLocalProfile(t *testing.T) {
	a, tt := newTestApp(t)
	tt.SetSize(1400, 900)
	p, err := a.SaveProfile(settings.Profile{Name: "devbox"})
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	mustClick(t, tt, "devbox")
	waitFor(t, tt, "profile terminal", func() bool {
		c := a.focused()
		return c != nil && c.profileID == p.ID
	})
	if c := a.focused(); c == nil || c.host.Label() != "devbox" {
		t.Fatalf("profile terminal is named %+v, want its profile name", c.host)
	}
	if tab := a.ws.ActiveTab(); tab == nil || a.tabLabel(tab) != "devbox" {
		t.Fatalf("tab label is %q, want the profile name", a.tabLabel(tab))
	}
	// Renaming the profile renames the tab and pane of an open terminal.
	if _, err := a.SaveProfile(settings.Profile{ID: p.ID, Name: "workbench"}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if c := a.focused(); c == nil || c.host.Label() != "workbench" {
		t.Fatalf("renamed profile terminal is named %+v, want workbench", c.host)
	}
	if tab := a.ws.ActiveTab(); tab == nil || a.tabLabel(tab) != "workbench" {
		t.Fatalf("renamed tab label is %q, want workbench", a.tabLabel(tab))
	}
	tabs := len(a.ws.Tabs)
	mustClick(t, tt, "workbench")
	tt.Frame()
	if c := a.focused(); c == nil || c.profileID != p.ID || len(a.ws.Tabs) != tabs {
		t.Fatalf("click again focused %+v, tabs %d (want %d)", c, len(a.ws.Tabs), tabs)
	}
}
