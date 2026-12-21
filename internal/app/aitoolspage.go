package app

import (
	"context"
	"errors"

	"github.com/egoist/mygo/ui"
	"github.com/zk3151463/sparkterm/internal/ai/acp/detect"
	"github.com/zk3151463/sparkterm/internal/aibrands"
	"github.com/zk3151463/sparkterm/internal/icons"
	"github.com/zk3151463/sparkterm/internal/settings"
	"github.com/zk3151463/sparkterm/internal/theme"
	"github.com/zk3151463/sparkterm/locales"
)

// aiToolsForm is the state of the AI tools page: the catalog with what
// detection found, and the one-click installs running.
type aiToolsForm struct {
	agents     []detect.Agent
	scanned    bool
	scanning   bool
	installing map[string]bool
	installErr map[string]error
}

// newAIToolsForm starts with every catalog agent listed as not yet
// checked, so the page draws its rows before the first scan returns.
func newAIToolsForm() *aiToolsForm {
	cat := detect.Catalog()
	agents := make([]detect.Agent, 0, len(cat))
	for _, e := range cat {
		agents = append(agents, detect.Agent{ID: e.ID, Name: e.Name, Installable: true, InstallPkg: e.InstallPkg})
	}
	return &aiToolsForm{agents: agents, installing: map[string]bool{}, installErr: map[string]error{}}
}

// scanAITools detects the AI tools off the UI thread and lists every
// catalog agent, installed or not, in catalog order.
func (a *App) scanAITools(f *aiToolsForm, refresh bool) {
	if f.scanning {
		return
	}
	f.scanning = true
	a.acpWG.Add(1)
	go func() {
		defer a.acpWG.Done()
		found := scanACPAgents(context.Background(), refresh)
		a.post(func() {
			if a.aiTools != f {
				return
			}
			f.agents, f.scanned, f.scanning = mergeAITools(found), true, false
		})
	}()
}

// mergeAITools lists every catalog agent in catalog order: the detected
// ones as found, the rest as installable with their install package.
func mergeAITools(found []detect.Agent) []detect.Agent {
	byID := make(map[string]detect.Agent, len(found))
	for _, ag := range found {
		byID[ag.ID] = ag
	}
	cat := detect.Catalog()
	out := make([]detect.Agent, 0, len(cat))
	for _, e := range cat {
		if ag, ok := byID[e.ID]; ok {
			out = append(out, ag)
			continue
		}
		out = append(out, detect.Agent{ID: e.ID, Name: e.Name, Installable: true, InstallPkg: e.InstallPkg})
	}
	return out
}

// installAITool installs one tool off the UI thread, then rescans so it
// shows up as installed.
func (a *App) installAITool(f *aiToolsForm, ag detect.Agent) {
	if f.installing[ag.ID] {
		return
	}
	f.installing[ag.ID], f.installErr[ag.ID] = true, nil
	a.acpWG.Add(1)
	go func() {
		defer a.acpWG.Done()
		err := installACPAgent(context.Background(), ag.ID)
		a.post(func() {
			if a.aiTools != f {
				return
			}
			f.installing[ag.ID] = false
			if err != nil {
				f.installErr[ag.ID] = err
				return
			}
			f.installErr[ag.ID] = nil
			a.scanAITools(f, true)
			// The model switching page lists installed tools only; let it
			// detect the newly installed one on its next visit.
			if a.aiSwitch != nil {
				a.aiSwitch.scanned = false
			}
		})
	}()
}

// aiToolsPage lists the AI coding tools the app can install, with one
// click each, and where each one stands on this computer.
func (a *App) aiToolsPage(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	f := a.aiTools
	if f == nil {
		f = newAIToolsForm()
		a.aiTools = f
		a.scanAITools(f, false)
	}
	a.settingsSection(c, tok, icons.Download, m.AiToolsSection(), func(g *settingsGroup) {
		ui.Row(c.Key("aitools:head")).FillWidth().Padding(theme.Space(2), theme.Space(2.5)).
			Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, m.AiToolsInstallNote()).FontSize(theme.Caption).TextColor(tok.TextMuted).Grow(1).Shrink(1)
			if (IconButton{Icon: icons.Refresh, Label: m.AiACPDetectAgain(), Disabled: f.scanning, Size: Small}).Clicked(c, "aitools:rescan") {
				a.scanAITools(f, true)
			}
		})
		for i, ag := range f.agents {
			if i > 0 {
				ui.Box(c).FillWidth().Padding(0, theme.Space(2.5)).Children(func() {
					ui.Box(c).Height(1).FillWidth().Background(tok.Line)
				})
			}
			a.aiToolRow(c, m, tok, f, ag)
		}
	})
}

// aiToolRow is one tool of the AI tools page: its icon, name, how it
// stands and the Install button, a spinner while installing, or Installed.
func (a *App) aiToolRow(c *ui.Context, m locales.Messages, tok theme.Tokens, f *aiToolsForm, ag detect.Agent) {
	installing := f.installing[ag.ID]
	installErr := f.installErr[ag.ID]
	detail, tint := "", tok.TextMuted
	switch {
	case !f.scanned:
		detail = m.AiACPDetecting()
	case installing:
		detail = m.AiToolsInstalling()
	case installErr != nil:
		detail, tint = installErrText(m, installErr), tok.Danger
	case ag.Installable:
		detail, tint = m.AiACPNotInstalled()+" · "+m.AiACPInstallPkg(ag.InstallPkg), tok.Warning
	case ag.Missing:
		detail, tint = m.AiACPNeedsAdapter(ag.Package), tok.Warning
	case ag.Fetch:
		detail = commandLine(ag.Command, ag.Args) + " · " + m.AiACPViaNpx()
	default:
		detail = commandLine(ag.Command, ag.Args)
	}
	row := ui.Row(c.Key("aitool:"+ag.ID)).FillWidth().Padding(theme.Space(2), theme.Space(2.5)).
		Gap(theme.Space(2.5)).AlignItems(ui.Center)
	a.revealRow(c, tok, ag.Name, row, row)
	row.Children(func() {
		if icon := aibrands.Agent(ag.ID); icon != nil {
			brandImage(c, icon, 20)
		} else {
			softTile(c, icons.Robot, tok.TextMuted, 20)
		}
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(theme.Space(0.5)).Children(func() {
			ui.Row(c).Gap(theme.Space(1.5)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, ag.Name).FontSize(theme.Body).FontWeight(600).SingleLine()
				if ag.Version != "" && !ag.Installable && !ag.Missing {
					ui.Text(c, ag.Version).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
				}
			})
			if detail != "" {
				ui.Text(c, detail).FontSize(theme.Caption).TextColor(tint).FillWidth()
			}
		})
		switch {
		case !f.scanned || installing:
			ui.Spinner(c).Size(14, 14)
		case ag.Installable || ag.Missing:
			if pill(c, m.AiACPInstall(), false, false, false) {
				a.installAITool(f, ag)
			}
		default:
			if settings.ValidAITool(ag.ID) {
				if (IconButton{Icon: icons.Switch, Label: m.AiSwitchConfigure(ag.Name), Size: Small}).Clicked(c, "aitool:switch:"+ag.ID) {
					if a.aiSwitch == nil {
						a.aiSwitch = &aiSwitchForm{}
					}
					a.aiSwitch.tab = ag.ID
					a.openSetting(prefAISwitch, "")
				}
			}
			ui.Row(c).Gap(theme.Space(1)).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons.Check.SVG).Size(14, 14).TextColor(tok.Success)
				ui.Text(c, m.AiToolsInstalled()).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
			})
		}
	})
}

// installErrText explains an install failure in the app's language.
func installErrText(m locales.Messages, err error) string {
	if errors.Is(err, detect.ErrNoNpm) {
		return m.AiToolsNeedNpm()
	}
	return err.Error()
}
