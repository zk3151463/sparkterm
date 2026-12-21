package app

import (
	"testing"

	"github.com/manke/sparkterm/internal/settings"
	"github.com/manke/sparkterm/locales"
)

// TestSidebarLocalTerminalsFirst: the sidebar starts with the local
// terminals section, its new-terminal item above every host and group.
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
	if _, ok := tt.Find("New local terminal…"); !ok {
		t.Fatalf("no new local terminal item: %q", tt.Texts())
	}
	prod := mustFind(t, tt, "Prod")
	web := mustFind(t, tt, "web")
	if loc.Y > prod.Y || loc.Y > web.Y {
		t.Errorf("local terminals at %v, not first: Prod %v, web %v", loc, prod, web)
	}
	// Within a project group, its local terminal comes before its hosts.
	app := mustFind(t, tt, "app")
	if app.Y > web.Y {
		t.Errorf("local terminal at %v after host at %v in the group", app, web)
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

// TestSidebarNewLocalTerminalActions: the top item opens the profile
// sheet instead of spawning a terminal on one click, and a group's
// hover add button opens the same sheet in that group.
func TestSidebarNewLocalTerminalActions(t *testing.T) {
	a, tt := newTestApp(t)
	addGroupedHost(t, a, "web", "Prod")
	tt.Frame()
	mustClick(t, tt, "New local terminal…")
	tt.Frame()
	if a.profile == nil || a.profiling == false {
		t.Fatalf("top item did not open the sheet: %q", tt.Texts())
	}
	if len(a.conns) != 0 {
		t.Fatalf("top item spawned a terminal: %d panes", len(a.conns))
	}
	a.profiling, a.profile = false, nil
	tt.Frame()

	// Hovering the group header shows its add button, which opens the
	// sheet in that group without toggling the group.
	head := mustFind(t, tt, "Prod")
	tt.Move(head.X+head.W/2, head.Y+head.H/2)
	tt.Frame()
	mustClick(t, tt, "New local terminal in this group")
	tt.Frame()
	if a.profile == nil || a.profile.group != "Prod" {
		t.Fatalf("group add opened %+v", a.profile)
	}
	if !*a.section("g:Prod") {
		t.Fatal("clicking the add button collapsed the group")
	}
}
