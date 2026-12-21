package app

import (
	"testing"

	"github.com/manke/sparkterm/internal/settings"
	"github.com/manke/sparkterm/locales"
)

// TestSidebarLocalTerminalsFirst: the sidebar defaults to the local
// terminals view, with its project groups and no pinned new-terminal
// button at the top.
func TestSidebarLocalTerminalsFirst(t *testing.T) {
	a, tt := newTestApp(t)
	a.sideMode = sideLocal
	addGroupedHost(t, a, "web", "Prod")
	if _, err := a.SaveProfile(settings.Profile{Name: "loose"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveProfile(settings.Profile{Name: "app", Group: "Prod"}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	loc := mustFind(t, tt, "Local terminals")
	prod := mustFind(t, tt, "Prod")
	app := mustFind(t, tt, "app")
	loose := mustFind(t, tt, "loose")
	if loc.Y > prod.Y || loc.Y > app.Y || loc.Y > loose.Y {
		t.Errorf("local terminals at %v, not first: Prod %v, app %v, loose %v", loc, prod, app, loose)
	}
	if row, ok := tt.Find("New local terminal…"); !ok || row.Y < prod.Y {
		t.Errorf("a new local terminal row is pinned at the top: %v, Prod at %v", row, prod)
	}
	if tt.HasText("web") {
		t.Errorf("the local terminals view shows a host: %q", tt.Texts())
	}
	if !tt.HasText("SSH") {
		t.Errorf("the secondary SSH view switch is missing: %q", tt.Texts())
	}
}

// TestSidebarModeSwitch: local terminals are the default view; SSH is the
// secondary view that brings back hosts, groups and creating hosts.
func TestSidebarModeSwitch(t *testing.T) {
	a, tt := newTestApp(t)
	a.sideMode = sideLocal
	addGroupedHost(t, a, "web", "Prod")
	if _, err := a.SaveProfile(settings.Profile{Name: "app", Group: "Prod"}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("app") || tt.HasText("web") {
		t.Fatalf("local view: %q", tt.Texts())
	}
	mustClick(t, tt, "SSH")
	tt.Frame()
	if a.sideMode != sideSSH {
		t.Fatal("did not switch to SSH")
	}
	if !tt.HasText("web") || tt.HasText("app") {
		t.Fatalf("SSH view: %q", tt.Texts())
	}
	mustClick(t, tt, "Add")
	tt.Frame()
	if !tt.HasText("New Host") || !tt.HasText("New group") {
		t.Fatalf("SSH add menu lost creating hosts or groups: %q", tt.Texts())
	}
	tt.CloseMenu()
	mustClick(t, tt, "Local terminals")
	tt.Frame()
	if a.sideMode != sideLocal || !tt.HasText("app") {
		t.Fatalf("back to local view: mode %v, %q", a.sideMode, tt.Texts())
	}
}

// TestSidebarProfileGroupsFollowGroups: creating, moving, renaming and
// deleting a project group keeps its local terminals in step with it.
func TestSidebarProfileGroupsFollowGroups(t *testing.T) {
	a, tt := newTestApp(t)
	a.sideMode = sideLocal
	addGroupedHost(t, a, "web", "Prod")
	p, err := a.SaveProfile(settings.Profile{Name: "api", Group: "Prod"})
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Prod") || !tt.HasText("api") {
		t.Fatalf("profile not in its group: %q", tt.Texts())
	}
	if err := a.SetProfileGroup(p.ID, "Dev"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got, _ := a.settings.ProfileByID(p.ID); got.Group != "Dev" {
		t.Fatalf("group %q, want Dev", got.Group)
	}
	if !tt.HasText("Dev") {
		t.Fatalf("new group not shown: %q", tt.Texts())
	}
	if err := a.SetProfileGroup(p.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.settings.ProfileByID(p.ID); got.Group != "" {
		t.Fatalf("group %q, want ungrouped", got.Group)
	}

	// A group rename carries the profile along.
	if _, err := a.SaveProfile(settings.Profile{ID: p.ID, Name: "api", Group: "Prod"}); err != nil {
		t.Fatal(err)
	}
	a.openGroupForm("Prod", "")
	tt.Frame()
	a.group.name = "Live"
	if !a.SaveGroup(locales.In("en")) {
		t.Fatalf("rename: %q", a.group.err)
	}
	if got, _ := a.settings.ProfileByID(p.ID); got.Group != "Live" {
		t.Fatalf("after rename group %q, want Live", got.Group)
	}
	// Deleting the group leaves the profile without one, as hosts are.
	if err := a.deleteGroup("Live"); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.settings.ProfileByID(p.ID); got.Group != "" {
		t.Fatalf("after delete group %q, want none", got.Group)
	}
}

// TestProfileFormCreatesInGroup: the profile sheet saves a local terminal
// into the group it was opened from, and the sidebar shows it there.
func TestProfileFormCreatesInGroup(t *testing.T) {
	a, tt := newTestApp(t)
	a.sideMode = sideLocal
	addGroupedHost(t, a, "web", "Prod")
	a.openProfileForm(nil, "Prod")
	tt.Frame()
	if a.profile == nil || !tt.HasText("New local terminal") {
		t.Fatalf("no profile sheet: %q", tt.Texts())
	}
	a.profile.name = "front"
	if !a.SaveProfileForm(locales.In("en")) {
		t.Fatalf("save: %q", a.profile.err)
	}
	tt.Frame()
	if len(a.Profiles()) != 1 || a.Profiles()[0].Group != "Prod" {
		t.Fatalf("profiles %+v", a.Profiles())
	}
	if !tt.HasText("front") {
		t.Fatalf("saved profile not in sidebar: %q", tt.Texts())
	}
}

// TestSidebarGroupCreatesLocalTerminal: inside an open project group a
// clickable row creates a local terminal in that group.
func TestSidebarGroupCreatesLocalTerminal(t *testing.T) {
	a, tt := newTestApp(t)
	a.sideMode = sideLocal
	addGroupedHost(t, a, "web", "Prod")
	tt.Frame()
	// The row sits inside the group, below the group's header.
	prod := mustFind(t, tt, "Prod")
	row := mustFind(t, tt, "New local terminal…")
	if row.Y < prod.Y {
		t.Fatalf("new local terminal row at %v, not inside the group at %v", row, prod)
	}
	mustClick(t, tt, "New local terminal…")
	tt.Frame()
	if a.profile == nil || a.profile.group != "Prod" {
		t.Fatalf("row opened %+v", a.profile)
	}
	if len(a.conns) != 0 {
		t.Fatalf("row spawned a terminal: %d panes", len(a.conns))
	}
}
