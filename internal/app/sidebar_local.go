package app

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/manke/sparkterm/internal/assets"
	"github.com/manke/sparkterm/internal/icons"
	"github.com/manke/sparkterm/internal/settings"
	"github.com/manke/sparkterm/internal/theme"
	"github.com/manke/sparkterm/locales"
)

// localTerminalItem is the first item of the sidebar's local terminals
// section: it opens the new local terminal sheet rather than starting a
// shell on a single click, so that a stray click cannot spawn a terminal.
func (a *App) localTerminalItem(c *ui.Context, m locales.Messages) {
	tok := currentTokens(c)
	it := ui.SidebarItem(c.Key("local:new"), "local:new", nil, a.pv(m.NewLocalTerminal())).Reverse()
	it.Children(func() {
		ui.Box(c.Key("avatar")).Shrink(0).Size(20, 20).Center().Radius(theme.RadiusSmall).
			Background(tok.Accent.Alpha(0.14)).Children(func() {
			ui.Icon(c, icons.Add.SVG).Size(14, 14).TextColor(tok.Accent)
		})
	})
	if it.Clicked() {
		a.openProfileForm(nil, "")
	}
}

// sidebarProfiles are the saved local terminals the sidebar shows, by
// group, filtered by the search.
func (a *App) sidebarProfiles(query string) map[string][]settings.Profile {
	out := map[string][]settings.Profile{}
	for _, p := range a.settings.Profiles {
		if !profileMatches(p, query) {
			continue
		}
		out[p.Group] = append(out[p.Group], p)
	}
	return out
}

// mergeProfileGroups adds the groups only local terminal profiles name to
// the groups hosts found, so that a project with only local terminals
// still shows its folder.
func mergeProfileGroups(groups []string, profiles map[string][]settings.Profile) []string {
	seen := make(map[string]bool, len(groups))
	for _, g := range groups {
		seen[g] = true
	}
	var add func(string)
	add = func(g string) {
		g = assets.CleanGroup(g)
		if g == "" || seen[g] {
			return
		}
		if p := assets.GroupParent(g); p != "" {
			add(p)
		}
		seen[g] = true
		groups = append(groups, g)
	}
	keys := make([]string, 0, len(profiles))
	for g := range profiles {
		if g != "" {
			keys = append(keys, g)
		}
	}
	sort.Strings(keys)
	for _, g := range keys {
		add(g)
	}
	return groups
}

// profileTip is a local terminal's tooltip: its folder, and the shell it
// runs.
func (a *App) profileTip(p settings.Profile) string {
	sh := a.profileShell(p)
	if p.Dir != "" {
		return p.Dir
	}
	return sh.Name
}

// profileItem is a saved local terminal in the sidebar: its tile, its
// name, and while the pointer is over it or it is chosen, its menu; a
// double click opens it. It drags into a group as a host does.
func (a *App) profileItem(c *ui.Context, m locales.Messages, p settings.Profile, prefix string) {
	tok := currentTokens(c)
	key := prefix + "p:" + p.ID
	it := ui.SidebarItem(c.Key(key), key, nil, a.pv(p.Name)).Reverse().
		Description(a.pv(a.profileTip(p))).Drag(dragProfile{p.ID})
	chosen := !a.multi.on && a.selected == key
	if chosen {
		it.Background(tok.Press).TextColor(tok.Text)
	}
	more := "pmore:" + p.ID
	shown := chosen || !a.multi.on && it.Hovered() || a.menu.key == more
	if shown {
		it.Padding(theme.Space(1.5), hostActionsWidth, theme.Space(1.5), theme.Space(2))
	}
	it.Children(func() {
		ui.Box(c.Key("avatar")).Shrink(0).Size(20, 20).Center().Radius(theme.RadiusSmall).
			Background(tok.Accent.Alpha(0.14)).Children(func() {
			ui.Icon(c, icons.LocalShell.SVG).Size(14, 14).TextColor(tok.Accent)
		})
		acts := ui.Row(c.Key("acts")).Absolute().Top(0).Bottom(0).Right(4).Gap(2).AlignItems(ui.Center)
		if !shown {
			acts.Invisible()
		}
		acts.Children(func() {
			a.menuButton(c, more, IconButton{Icon: icons.More, Label: m.MoreActions(), Size: Small}, func() []menuEntry {
				return a.profileEntriesFor(m, p)
			})
		})
	})
	if !a.multi.on && it.DoubleClicked() {
		a.openProfileByID(m, p.ID)
	}
	a.contextMenu(it, func() []menuEntry { return a.profileEntriesFor(m, p) })
}

// openProfileByID opens the saved profile, telling the user when it could
// not.
func (a *App) openProfileByID(m locales.Messages, id string) {
	if _, err := a.OpenProfile(id); err != nil {
		a.toastError(m.ErrGeneric(err.Error()))
	}
}

// profileEntriesFor are what can be done with a local terminal profile:
// open it, move it to a project group, edit it or delete it.
func (a *App) profileEntriesFor(m locales.Messages, p settings.Profile) []menuEntry {
	groups := []menuEntry{
		{Icon: icons.Folder, Label: m.NoGroup(), Checked: p.Group == "", Do: func() {
			if p.Group != "" {
				_ = a.SetProfileGroup(p.ID, "")
			}
		}},
	}
	names := a.allGroups()
	if len(names) > 0 {
		groups = append(groups, menuSep)
	}
	for _, g := range names {
		g := g
		groups = append(groups, menuEntry{Icon: icons.Folder, Label: g, Checked: p.Group == g, Do: func() {
			if p.Group != g {
				_ = a.SetProfileGroup(p.ID, g)
			}
		}})
	}
	groups = append(groups, menuSep, menuEntry{Icon: icons.NewFolder, Label: m.NewGroupEllipsis(), Do: func() {
		a.openProfileGroupForm(p.ID)
	}})
	pp := p
	return []menuEntry{
		{Icon: icons.Run, Label: m.LocalTerminalOpen(), Do: func() { a.openProfileByID(m, p.ID) }},
		menuSep,
		{Icon: icons.MoveTo, Label: m.MoveToGroup(), Sub: groups},
		{Icon: icons.Edit, Label: m.Edit(), Do: func() { a.openProfileForm(&pp, pp.Group) }},
		{Icon: icons.Delete, Label: m.Delete(), Danger: true, Do: func() {
			a.profileDelete, a.profileDeleting = p.ID, true
		}},
	}
}

// localSectionMenu is the local terminals section's menu, and takes a
// local terminal dropped on it out of its group.
func (a *App) localSectionMenu(c *ui.Context, m locales.Messages, tok theme.Tokens, sec ui.Element) {
	a.contextMenu(sec, func() []menuEntry {
		return []menuEntry{
			{Icon: icons.LocalShell, Label: m.NewLocalTerminal(), Do: func() { a.openProfileForm(nil, "") }},
			{Icon: icons.NewFolder, Label: m.NewGroup(), Do: func() { a.openGroupForm("", "") }},
		}
	})
	if v, ok := ui.DragOver[sidebarDrop](sec); ok {
		if d, ok := v.(dragProfile); ok {
			if p, ok := a.settings.ProfileByID(d.ID); ok && p.Group != "" {
				sec.Background(tok.Accent.Alpha(0.08))
			}
		}
	}
	if v, ok := ui.Drop[sidebarDrop](sec); ok {
		if d, ok := v.(dragProfile); ok {
			if p, ok := a.settings.ProfileByID(d.ID); ok && p.Group != "" {
				if err := a.SetProfileGroup(d.ID, ""); err != nil {
					c.AddToast(ui.Toast{Title: m.ErrGeneric(err.Error()), Type: "error"})
				}
			}
		}
	}
}

// profileGroupOf returns the group a profile is in, "" for none.
func (a *App) profileGroupOf(id string) string {
	if p, ok := a.settings.ProfileByID(id); ok {
		return strings.TrimSpace(p.Group)
	}
	return ""
}
