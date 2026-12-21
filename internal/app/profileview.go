package app

import (
	"errors"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/zk3151463/sparkterm/internal/icons"
	"github.com/zk3151463/sparkterm/internal/settings"
	"github.com/zk3151463/sparkterm/internal/theme"
	"github.com/zk3151463/sparkterm/locales"
)

// profileForm is the local terminal profile sheet: a new profile or one
// edited, with the shell, folder, command and project group it opens in.
type profileForm struct {
	id                 string
	name, group, shell string
	dir, run           string
	err                string
}

// openProfileForm opens the sheet for p, or a new one in group when p is
// nil.
func (a *App) openProfileForm(p *settings.Profile, group string) {
	f := &profileForm{group: strings.TrimSpace(group), shell: a.shell(localID).ID}
	if p != nil {
		f.id, f.name, f.group, f.dir, f.run = p.ID, p.Name, p.Group, p.Dir, p.Run
		if p.Shell != "" {
			f.shell = p.Shell
		}
	}
	a.profile, a.profiling = f, true
}

// openProfileGroupForm opens the new group sheet and moves the profile
// into the group once it is made.
func (a *App) openProfileGroupForm(id string) {
	a.group, a.grouping = &groupForm{profile: id}, true
}

// SaveProfileForm saves the profile of the sheet, closing it on success.
func (a *App) SaveProfileForm(m locales.Messages) bool {
	f := a.profile
	if f == nil {
		return false
	}
	_, err := a.SaveProfile(settings.Profile{
		ID: f.id, Name: f.name, Group: f.group, Shell: f.shell, Dir: f.dir, Run: f.run,
	})
	if err != nil {
		switch {
		case errors.Is(err, settings.ErrProfileName):
			f.err = m.LocalTerminalNameRequired()
		default:
			f.err = m.ErrGeneric(err.Error())
		}
		return false
	}
	a.profile, a.profiling = nil, false
	return true
}

// profileFormView draws the local terminal profile sheet and its delete
// confirmation.
func (a *App) profileFormView(c *ui.Context, m locales.Messages) {
	if f := a.profile; f != nil {
		tok := currentTokens(c)
		sheet(ui.Modal(c, &a.profiling, func() {
			ui.Column(c).Gap(18).Width(460).Children(func() {
				title := m.NewLocalTerminal()
				if f.id != "" {
					title = m.EditLocalTerminal()
				}
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(36, 36).Shrink(0).Radius(theme.RadiusControl).Background(tok.Fill).Center().Children(func() {
						ui.Icon(c, icons.LocalShell.SVG).Size(20, 20).TextColor(tok.Accent)
					})
					ui.Column(c).Gap(2).Grow(1).Shrink(1).MinWidth(0).Children(func() {
						sheetTitle(c, title)
						if f.group != "" {
							ui.Text(c, m.SubgroupOf(f.group)).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
						}
					})
				})
				ui.Form(c, func() {
					ui.Field(c, m.FieldName(), func() {
						in := formTextInput(c.Key("pf:name"), &f.name).Placeholder(m.LocalTerminal()).AutoFocus()
						a.profileHold.apply(c, f, in)
						if in.Submitted() {
							a.SaveProfileForm(m)
						}
					})
					ui.Field(c, m.LocalTerminalFolder(), func() {
						formTextInput(c.Key("pf:dir"), &f.dir).Placeholder("~")
					})
					if len(a.shells) > 1 {
						labels := make([]string, 0, len(a.shells))
						cur := ""
						for _, sh := range a.shells {
							labels = append(labels, sh.Name)
							if sh.ID == f.shell {
								cur = sh.Name
							}
						}
						if cur == "" {
							cur = labels[0]
						}
						ui.Field(c, m.LocalTerminalShell(), func() {
							if formSelect(c.Key("pf:shell"), &cur, labels).Label(m.LocalTerminalShell()).Changed() {
								for _, sh := range a.shells {
									if sh.Name == cur {
										f.shell = sh.ID
										break
									}
								}
							}
						})
					}
					ui.Field(c, m.LocalTerminalRun(), func() {
						formTextInput(c.Key("pf:run"), &f.run).Placeholder(m.LocalTerminalRunHint())
					})
					ui.Field(c, m.FieldGroup(), func() {
						formTextInput(c.Key("pf:group"), &f.group).Placeholder(m.GroupPlaceholder())
					})
				})
				if f.err != "" {
					ui.Text(c, f.err).FontSize(theme.Footnote).TextColor(tok.Danger)
				}
				ui.Row(c).Gap(8).Children(func() {
					ui.Spacer(c)
					if pill(c, m.Cancel(), false, false, false) {
						a.profiling = false
					}
					if pill(c, m.Save(), true, false, false) {
						a.SaveProfileForm(m)
					}
				})
			})
		}), tok)
		if !a.profiling {
			a.profile = nil
		}
	}
	if a.profileDeleting {
		name := a.profileDelete
		if p, ok := a.settings.ProfileByID(a.profileDelete); ok {
			name = p.Name
		}
		switch ui.AlertDialog(c, &a.profileDeleting, m.Delete(), m.DeleteLocalTerminalConfirm(name), m.Cancel(), m.Delete()) {
		case 1:
			id := a.profileDelete
			a.profileDelete = ""
			if err := a.DeleteProfile(id); err != nil {
				c.AddToast(ui.Toast{Title: m.ErrGeneric(err.Error()), Type: "error"})
			}
		}
	}
}
