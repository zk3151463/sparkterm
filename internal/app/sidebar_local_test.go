package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/zk3151463/sparkterm/internal/settings"
	"github.com/zk3151463/sparkterm/locales"
)

// menuItem finds a menu entry by label among the menu items of the last
// frame, so a same-named button elsewhere in the window (such as the
// welcome page's "New local terminal…") does not shadow it.
func menuItem(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleMenuItem && a.Name == label {
			return a.Bounds
		}
	}
	t.Fatalf("no menu item %q in %q", label, tt.Texts())
	return ui.Rect{}
}

// sidebarHasText reports whether the sidebar (left of the drag line at
// a.sbWidth) shows text s. The welcome page and the rest of the content
// live to the right of that line.
func sidebarHasText(t *testing.T, tt *ui.Tester, a *App, s string) bool {
	t.Helper()
	for _, n := range tt.AccessAll() {
		if n.Name == s && n.Bounds.X+n.Bounds.W <= a.sbWidth {
			return true
		}
	}
	return false
}

// TestSidebarLocalTerminalsFirst: the sidebar keeps local terminals and
// hosts in the same project groups, with local terminals first and no
// pinned new-terminal button at the top.
func TestSidebarLocalTerminalsFirst(t *testing.T) {
	a, tt := newTestApp(t)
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
	web := mustFind(t, tt, "web")
	loose := mustFind(t, tt, "loose")
	if loc.Y > prod.Y || loc.Y > loose.Y {
		t.Errorf("local terminals at %v, not first: Prod %v, loose %v", loc, prod, loose)
	}
	// No new-local-terminal row is pinned at the top; creation lives in
	// the group's "+" popup. The welcome page's "New local terminal…"
	// button is in the content area, not the sidebar.
	if sidebarHasText(t, tt, a, "New local terminal…") {
		t.Errorf("a new local terminal row is pinned in the sidebar: %q", tt.Texts())
	}
	if !tt.HasText("Add to group") {
		t.Errorf("no add button beside the group name: %q", tt.Texts())
	}
	// Within a project group, its local terminal comes before its hosts.
	if app.Y > web.Y {
		t.Errorf("local terminal at %v after host at %v in the group", app, web)
	}
	if !tt.HasText("web") {
		t.Errorf("hosts are hidden with local terminals: %q", tt.Texts())
	}
}

// TestSidebarAddMenuCreatesLocalTerminalFirst: the sidebar "+" creates
// both local terminals and SSH hosts, with the local terminal first.
func TestSidebarAddMenuCreatesLocalTerminalFirst(t *testing.T) {
	a, tt := newTestApp(t)
	addGroupedHost(t, a, "web", "")
	tt.Frame()
	mustClick(t, tt, "Add")
	tt.Frame()
	nt := menuItem(t, tt, "New local terminal…")
	ng := menuItem(t, tt, "New group")
	if nt.Y >= ng.Y {
		t.Errorf("add menu order: local terminal %v, group %v", nt, ng)
	}
	if !tt.HasText("New Host") {
		t.Errorf("add menu has no SSH host creation: %q", tt.Texts())
	}
	tt.ClickAt(nt.X+nt.W/2, nt.Y+nt.H/2)
	tt.Frame()
	if a.profile == nil || a.profiling == false {
		t.Fatalf("add menu did not open the profile sheet: %q", tt.Texts())
	}
	if len(a.conns) != 0 {
		t.Fatalf("add menu spawned a terminal: %d panes", len(a.conns))
	}
}

// TestSidebarProfileGroupsFollowGroups: creating, moving, renaming and
// deleting a project group keeps its local terminals in step with it.
func TestSidebarProfileGroupsFollowGroups(t *testing.T) {
	a, tt := newTestApp(t)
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

// TestSidebarGroupAddMenu: the "+" beside a group's name opens a popup
// that creates either a local terminal or an SSH host in the group, with
// the local terminal first, and the group stays open.
func TestSidebarGroupAddMenu(t *testing.T) {
	a, tt := newTestApp(t)
	addGroupedHost(t, a, "web", "Prod")
	tt.Frame()
	mustClick(t, tt, "Add to group")
	tt.Frame()
	lt := mustFind(t, tt, "New local terminal in this group")
	host := mustFind(t, tt, "New host in this group")
	if lt.Y >= host.Y {
		t.Errorf("group add menu order: local terminal %v, host %v", lt, host)
	}
	if !tt.HasText("web") {
		t.Errorf("opening the group add menu collapsed the group: %q", tt.Texts())
	}
	mustClick(t, tt, "New local terminal in this group")
	tt.Frame()
	if a.profile == nil || a.profile.group != "Prod" {
		t.Fatalf("local terminal entry opened %+v", a.profile)
	}
	if len(a.conns) != 0 {
		t.Fatalf("local terminal entry spawned a terminal: %d panes", len(a.conns))
	}

	// The host entry opens the editor with the group prefilled.
	a.profile = nil
	tt.Frame()
	mustClick(t, tt, "Add to group")
	tt.Frame()
	mustClick(t, tt, "New host in this group")
	tt.Frame()
	if !a.editing || a.form == nil || a.form.group != "Prod" {
		t.Fatalf("host entry: editing %v form %+v", a.editing, a.form)
	}
}
