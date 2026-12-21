package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/manke/sparkterm/internal/assets"
	"github.com/manke/sparkterm/internal/icons"
	"github.com/manke/sparkterm/internal/settings"
	"github.com/manke/sparkterm/internal/theme"
	"github.com/manke/sparkterm/locales"
)

// sidebarMode is the sidebar's view: local terminals (the default) or
// the hosts, SSH and the other remote features, as the secondary choice.
type sidebarMode int

const (
	sideLocal sidebarMode = iota
	sideSSH
)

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

// localSidebarGroups are the project groups the local view shows: every
// group of the sidebar, or while searching only those holding a matching
// local terminal.
func (a *App) localSidebarGroups(profiles map[string][]settings.Profile, query string) []string {
	all := a.allGroups()
	if query == "" {
		return all
	}
	keep := map[string]bool{}
	for g := range profiles {
		for ; g != "" && !keep[g]; g = assets.GroupParent(g) {
			keep[g] = true
		}
	}
	out := make([]string, 0, len(all))
	for _, g := range all {
		if keep[g] {
			out = append(out, g)
		}
	}
	return out
}

// localGroupTree is a project group of the local view: its header, then
// while it is open its subgroups, its local terminals and a last row
// that creates another local terminal in the group.
func (a *App) localGroupTree(c *ui.Context, m locales.Messages, tok theme.Tokens, g string, groups []string, profiles map[string][]settings.Profile, gap bool) {
	var subs []string
	count := 0
	for _, sub := range groups {
		if assets.GroupParent(sub) == g {
			subs = append(subs, sub)
		}
		if assets.InGroupTree(sub, g) {
			count += len(profiles[sub])
		}
	}
	open := a.section("g:" + g)
	sec := ui.Column(c.Key("s:g:"+g)).Gap(theme.Space(0.5)).Shrink(0)
	if gap {
		sec.Margin(theme.Space(3), 0, 0, 0)
	}
	sec.Children(func() {
		a.groupHead(c, m, tok, g, count, open, m.NewLocalTerminalInGroup(), func() {
			a.openProfileForm(nil, g)
		})
		if !*open {
			return
		}
		locals := profiles[g]
		n, i := len(subs)+len(locals)+1, 0
		branch := func(key string, fn func()) {
			i++
			first, last := i == 1, i == n
			ui.Column(c.Key(key)).PaddingStart(groupIndent).Shrink(0).
				DrawOver(func(p *ui.Painter, r ui.Rect) { groupGuide(p, r, tok, first, last) }).Children(fn)
		}
		for _, sub := range subs {
			branch("b:g:"+sub, func() { a.localGroupTree(c, m, tok, sub, groups, profiles, false) })
		}
		for _, p := range locals {
			branch("b:p:"+p.ID, func() { a.profileItem(c, m, p, "") })
		}
		// A clickable row inside the group creates a local terminal in it.
		branch("b:pnew", func() {
			key := "pnew:" + g
			it := ui.SidebarItem(c.Key(key), key, icons.Add.SVG, a.pv(m.NewLocalTerminal()))
			it.TextColor(tok.TextMuted)
			if it.Clicked() {
				a.openProfileForm(nil, g)
			}
		})
	})
	a.groupMenu(c, m, tok, sec, g)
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
