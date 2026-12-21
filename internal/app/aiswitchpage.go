package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/zk3151463/sparkterm/internal/ai/acp/detect"
	"github.com/zk3151463/sparkterm/internal/aibrands"
	"github.com/zk3151463/sparkterm/internal/aiswitch"
	"github.com/zk3151463/sparkterm/internal/icons"
	"github.com/zk3151463/sparkterm/internal/keychain"
	"github.com/zk3151463/sparkterm/internal/settings"
	"github.com/zk3151463/sparkterm/internal/theme"
	"github.com/zk3151463/sparkterm/locales"
)

// The configuration functions are variables so tests can replace the
// computer's configuration files.
var (
	applyToolConfig       = aiswitch.Apply
	toolConfigPath        = aiswitch.Path
	toolConfigModels      = aiswitch.Models
	toolConfigured        = aiswitch.Configured
	toolConfigImport      = aiswitch.Import
	toolConfigModelList   = aiswitch.ModelList
	toolConfigModelGroups = aiswitch.ModelGroups
	toolConfigPlatforms   = aiswitch.Platforms
	toolAdditive          = aiswitch.Additive
	toolAddProvider       = aiswitch.AddProvider
	toolRemoveProvider    = aiswitch.RemoveProvider
	toolSetDefault        = aiswitch.SetDefault
)

// aiSwitchForm is the state of the model switching page: which AI tools
// detection found installed, and the add/edit sheet.
type aiSwitchForm struct {
	editing  *toolProfileForm
	editOpen bool
	deleting bool
	deleteID string
	// agents are the AI tools detection found; scanned is set once the
	// first scan returned.
	agents   []detect.Agent
	scanned  bool
	scanning bool
	tab      string
}

// switchPlatform is one supplier/provider card on the model switching page.
// The platform is read from the tool's own configuration; Profile is the
// saved app configuration attached to it, when there is one.
type switchPlatform struct {
	aiswitch.Platform
	Profile *settings.ToolProfile
	Active  bool
}

// toolProfileForm is the add/edit sheet of one saved tool configuration.
type toolProfileForm struct {
	id, tool, name, base, model, key string
	authField, wireAPI, npm, entry   string
	isNew, applyAfterSave            bool
	presetID                         string
	err, warn                        string
	hold                             focusHold
}

func newToolProfileID() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "t" + strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return "t" + hex.EncodeToString(b[:])
}

func toolDisplayName(id string) string {
	for _, t := range aiswitch.Tools() {
		if t.ID == id {
			return t.Name
		}
	}
	return id
}

// configuredSwitchTools lists the tools that have a configuration file on
// this computer, in display order. CC-Switch treats a tool as available by
// its config file, not by whether its CLI is on PATH: OpenCode and Codex
// often have a config while their launcher is not discoverable.
func configuredSwitchTools() []aiswitch.Tool {
	var out []aiswitch.Tool
	for _, t := range aiswitch.Tools() {
		if toolConfigured(t.ID) {
			out = append(out, t)
		}
	}
	return out
}

func toolURLHint(tool string) string {
	switch tool {
	case settings.AIToolClaude:
		return "https://api.anthropic.com"
	case settings.AIToolCodex:
		return "https://api.openai.com/v1"
	case settings.AIToolOpenCode:
		return "https://api.openai.com/v1"
	case settings.AIToolGemini:
		return "https://generativelanguage.googleapis.com"
	}
	return "https://api.example.com/v1"
}

func toolModelHint(tool string) string {
	switch tool {
	case settings.AIToolClaude:
		return "claude-sonnet-4-5"
	case settings.AIToolCodex:
		return "gpt-5.6"
	case settings.AIToolOpenCode:
		return "model-id"
	case settings.AIToolGemini:
		return "gemini-2.5-pro"
	}
	return ""
}

// toolRuleText explains what a switch writes to the tool's own
// configuration files.
func toolRuleText(m locales.Messages, tool string) string {
	switch tool {
	case settings.AIToolClaude:
		return m.AiSwitchRuleClaude()
	case settings.AIToolCodex:
		return m.AiSwitchRuleCodex()
	case settings.AIToolOpenCode:
		return m.AiSwitchRuleOpenCode()
	case settings.AIToolGemini:
		return m.AiSwitchRuleGemini()
	}
	return ""
}

// toolFieldLabels names each field after the setting it writes in the
// tool's configuration, as that tool defines it.
func toolFieldLabels(m locales.Messages, tool, authField string) (urlLabel, modelLabel, keyLabel string) {
	with := func(base, key string) string { return base + " · " + key }
	switch tool {
	case settings.AIToolClaude:
		key := "ANTHROPIC_AUTH_TOKEN"
		if authField == "ANTHROPIC_API_KEY" {
			key = "ANTHROPIC_API_KEY"
		}
		return with(m.AiProviderURL(), "ANTHROPIC_BASE_URL"), with(m.AiModel(), "ANTHROPIC_MODEL"), with(m.AiAPIKey(), key)
	case settings.AIToolCodex:
		return with(m.AiProviderURL(), "base_url"), with(m.AiModel(), "model"), with(m.AiAPIKey(), "OPENAI_API_KEY")
	case settings.AIToolOpenCode:
		return with(m.AiProviderURL(), "options.baseURL"), with(m.AiModel(), "models"), with(m.AiAPIKey(), "options.apiKey")
	case settings.AIToolGemini:
		return with(m.AiProviderURL(), "GOOGLE_GEMINI_BASE_URL"), with(m.AiModel(), "GEMINI_MODEL"), with(m.AiAPIKey(), "GEMINI_API_KEY")
	}
	return m.AiProviderURL(), m.AiModel(), m.AiAPIKey()
}

// validToolEntry reports whether s is usable as an OpenCode provider ID: a
// plain key that does not clash with the "/" of the top-level model.
func validToolEntry(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}

func urlHostOnly(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return u.Host
}

// aiSwitchPage saves provider and model configurations for the external AI
// tools and writes the chosen one to the tool's own configuration file.
// Each installed tool has its own block, with the configurations that
// follow that tool's rules.
func (a *App) aiSwitchPage(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, changed *bool) {
	f := a.aiSwitch
	if f == nil {
		f = &aiSwitchForm{}
		a.aiSwitch = f
	}
	// Which tools are available is decided by their configuration files,
	// not by a CLI scan, so it is read straight away on each frame.
	f.scanned, f.scanning = true, false
	tools := configuredSwitchTools()
	// CC-Switch is a full page of wide cards, not a card of settings rows:
	// render straight onto the canvas with no nested settings box.
	page := ui.Column(c.Key("aiswitch:page")).FillWidth().Gap(theme.Space(2))
	// The page itself is the section indexed by settings search. Registering
	// it keeps search navigation working without adding a second visible
	// heading on top of CC-Switch's header.
	a.revealRow(c, tok, m.AiSwitchSection(), page, page)
	page.Children(func() {
		switch {
		case len(tools) == 0:
			a.switchEmptyCard(c, m, tok, "aiswitch:notools", m.AiSwitchNoTools(), m.AiSwitchGoInstall(), func() {
				a.openSetting(prefAITools, "")
			})
		default:
			if f.tab == "" || !slices.ContainsFunc(tools, func(t aiswitch.Tool) bool { return t.ID == f.tab }) {
				f.tab = tools[0].ID
			}
			sel := tools[0]
			for _, t := range tools {
				if t.ID == f.tab {
					sel = t
					break
				}
			}
			// Top bar: tool tabs centred, refresh and a round add button on
			// the right, as in CC-Switch's header.
			ui.Row(c.Key("aiswitch:toolbar")).FillWidth().Padding(0, 0, theme.Space(1), 0).
				Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Shrink(1)
				a.switchToolSegments(c, tok, f, tools)
				ui.Row(c).Grow(1).Shrink(1).Justify(ui.End).Gap(theme.Space(0.5)).AlignItems(ui.Center).Children(func() {
					if (IconButton{Icon: icons.Refresh, Label: m.AiACPDetectAgain(), Size: Small}).Clicked(c, "aiswitch:rescan") {
						// Config files are re-read on the next frame.
					}
					if roundAddButton(c, tok, "aiswitch:add", m.AiSwitchAdd()) {
						a.openToolProfile(nil, f.tab)
					}
				})
			})
			// A quiet caption for the tool's config file; CC-Switch keeps
			// the header minimal, so this is one muted line.
			if path := toolConfigPath(sel.ID); path != "" {
				ui.Text(c, m.AiSwitchConfigFile(path)).FontSize(theme.Caption).TextColor(tok.TextMuted).
					Padding(0, theme.Space(2.5)).SingleLine()
			}
			a.aiSwitchToolBlock(c, m, tok, s, sel)
		}
	})
	a.toolProfileSheet(c, m, tok)
	a.toolProfileDeleteDialog(c, m)
}

// roundAddButton is the filled round + button in CC-Switch's top-right
// corner: the brand accent at rest, a little deeper on hover and press.
func roundAddButton(c *ui.Context, tok theme.Tokens, key, label string) bool {
	b := ui.ButtonBase(c.Key(key)).Label(label).Size(34, 34).Radius(theme.Capsule).Cursor(ui.CursorPointer)
	switch {
	case b.Pressed():
		b.Background(tok.AccentPressed)
	case b.Hovered():
		b.Background(tok.AccentHover)
	default:
		b.Background(tok.Accent)
	}
	b.Children(func() {
		ui.Icon(c, icons.Add.SVG).Size(18, 18).TextColor(tok.AccentText)
	})
	return b.Clicked()
}

// switchEmptyCard is a full-width card with a message and one action, used
// when a tool has no configurations and when no tool is installed.
func (a *App) switchEmptyCard(c *ui.Context, m locales.Messages, tok theme.Tokens, key, text, action string, do func()) {
	card := ui.Box(c.Key(key)).FillWidth().Padding(theme.Space(3), theme.Space(3.5)).Radius(theme.RadiusCard).
		Background(tok.Surface).Border(1, tok.Line)
	theme.Shadow(tok.Card).On(card)
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, text).FontSize(theme.Body).TextColor(tok.TextMuted).Grow(1).Shrink(1)
			if pill(c, action, false, false, false) {
				do()
			}
		})
	})
}

// switchToolSegments is the centred capsule of installed tools, one
// segment per tool with its brand icon, as CC-Switch shows its tools.
func (a *App) switchToolSegments(c *ui.Context, tok theme.Tokens, f *aiSwitchForm, tools []aiswitch.Tool) {
	sel := 0
	for i, t := range tools {
		if t.ID == f.tab {
			sel = i
			break
		}
	}
	chosen := sel
	segmentedControl(c, &chosen, false, toolNames(tools), theme.Space(3), func(i int, col ui.Color) {
		if icon := aibrands.Agent(tools[i].ID); icon != nil {
			brandImage(c, icon, 16)
		} else {
			softTile(c, icons.Switch, tok.TextMuted, 16)
		}
		ui.Text(c, tools[i].Name).FontSize(theme.Footnote).FontWeight(500).TextColor(col).SingleLine()
	})
	if chosen != sel {
		f.tab = tools[chosen].ID
	}
}

func toolNames(tools []aiswitch.Tool) []string {
	out := make([]string, len(tools))
	for i, t := range tools {
		out[i] = t.Name
	}
	return out
}

// aiSwitchToolBlock lists every configured supplier/provider as its own
// card, the way CC-Switch renders ProviderList: one platform, one row, its
// own endpoint, models and actions. Presets are offered only in the add
// sheet, not in this list. Saved configurations that are no longer in the
// tool's file are still listed so the user can switch back to them.
func (a *App) aiSwitchToolBlock(c *ui.Context, m locales.Messages, tok theme.Tokens, s *settings.Settings, t aiswitch.Tool) {
	platforms := a.switchPlatforms(t.ID)
	if toolAdditive(t.ID) {
		// Additive tools (OpenCode) keep several providers in one config.
		// CC-Switch splits them into "added" and "available" sections, each
		// card with add / remove / set-default actions.
		ui.Text(c, m.AiSwitchModeAdditive()).FontSize(theme.Caption).TextColor(tok.TextMuted).
			Padding(0, theme.Space(2.5))
		a.additiveToolBlock(c, m, tok, t.ID, platforms)
		return
	}
	// Switch tools (Claude Code, Codex, Gemini CLI) keep a single
	// configuration in effect; all saved configurations are switch targets.
	ui.Text(c, m.AiSwitchModeSwitch()).FontSize(theme.Caption).TextColor(tok.TextMuted).
		Padding(0, theme.Space(2.5))
	if len(platforms) == 0 {
		a.switchEmptyRow(c, m, tok, t.ID)
		return
	}
	for i, p := range platforms {
		if i > 0 {
			ui.Box(c).FillWidth().Height(theme.Space(2))
		}
		a.switchPlatformCard(c, m, tok, t.ID, i, p)
	}
}

func (a *App) switchEmptyRow(c *ui.Context, m locales.Messages, tok theme.Tokens, tool string) {
	a.switchEmptyCard(c, m, tok, "aiswitch:empty:"+tool, m.AiSwitchEmpty(), m.AiSwitchAdd(), func() {
		a.openToolProfile(nil, tool)
	})
}

// ccGrip is CC-Switch's six-dot vertical drag handle on each card.
func ccGrip(c *ui.Context, tok theme.Tokens) {
	ui.Column(c).Shrink(0).Gap(3).Padding(0, 1).Children(func() {
		for r := 0; r < 3; r++ {
			ui.Row(c).Gap(3).Children(func() {
				ui.Box(c).Size(3, 3).Radius(1.5).Background(tok.TextMuted.Alpha(0.5))
				ui.Box(c).Size(3, 3).Radius(1.5).Background(tok.TextMuted.Alpha(0.5))
			})
		}
	})
}

// ccBadge is the light capsule sitting beside a provider's name.
func ccBadge(c *ui.Context, tok theme.Tokens, label string, tint ui.Color) {
	ui.Box(c).Padding(2, 8).Radius(theme.Capsule).Background(tint.Alpha(0.12)).Children(func() {
		ui.Text(c, label).FontSize(theme.Footnote).FontWeight(500).TextColor(tint).SingleLine()
	})
}

// ccProviderIcon is the rounded square tile holding the provider's brand.
func ccProviderIcon(c *ui.Context, tok theme.Tokens, tool, name, base string) {
	ui.Box(c).Size(40, 40).Shrink(0).Radius(11).Background(tok.Fill).Center().Children(func() {
		if icon := aibrands.Provider(settings.AIProvider{Name: name, BaseURL: base}); icon != nil {
			brandImage(c, icon, 26)
		} else if icon := aibrands.Agent(tool); icon != nil {
			brandImage(c, icon, 26)
		} else {
			glyph(c, icons.Switch, tok.TextMuted, 22)
		}
	})
}

// ccModelLine is the muted model caption under the URL. CC-Switch keeps
// cards to a name and a subtitle, so the active model is one quiet line
// rather than a wrapping row of chips.
func ccModelLine(c *ui.Context, tok theme.Tokens, models []aiswitch.Model) {
	if len(models) == 0 {
		return
	}
	label := models[0].ID
	if models[0].Name != "" && models[0].Name != label {
		label = models[0].Name + " · " + label
	}
	ui.Text(c, label).FontSize(theme.Caption).TextColor(tok.TextMuted).SingleLine()
}

// ccCardFrame is one full-width CC-Switch provider card: grip, brand tile,
// the name/URL column and the row of actions. highlighted colours the border
// of the provider in effect.
func ccCardFrame(c *ui.Context, tok theme.Tokens, key string, highlighted bool, icon, body, actions func()) {
	card := ui.Box(c.Key(key)).FillWidth().MinHeight(72).Padding(theme.Space(2.5), theme.Space(3.5)).
		Radius(theme.RadiusCard).Background(tok.Surface).Border(1, tok.Line)
	theme.Shadow(tok.Card).On(card)
	if highlighted {
		card.BorderColor(tok.Accent.Alpha(0.5))
	}
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(theme.Space(3)).AlignItems(ui.Center).Children(func() {
			ccGrip(c, tok)
			icon()
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(body)
			ui.Row(c).Shrink(0).Gap(theme.Space(1)).AlignItems(ui.Center).Children(actions)
		})
	})
}

// additiveToolBlock renders the two CC-Switch sections for an additive
// tool: providers already in the config ("added") and saved configurations
// that can be written into it ("available").
func (a *App) additiveToolBlock(c *ui.Context, m locales.Messages, tok theme.Tokens, tool string, platforms []switchPlatform) {
	var added, available []switchPlatform
	for _, p := range platforms {
		if p.Live {
			added = append(added, p)
		} else {
			available = append(available, p)
		}
	}
	// The add button is always available for an additive tool: a provider
	// can be added even while others are already configured.
	ui.Row(c.Key("aiswitch:additive:head:"+tool)).FillWidth().Padding(0, theme.Space(2.5)).
		Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).Children(func() {
			ui.Text(c, m.AiSwitchAddedSection(len(added))).FontSize(theme.Body).FontWeight(600).TextColor(tok.Text).SingleLine()
		})
		if pill(c, m.AiSwitchAdd(), false, false, false) {
			a.openToolProfile(nil, tool)
		}
	})
	a.additiveSection(c, m, tok, tool, "added", added, true)
	if len(added) == 0 {
		ui.Text(c, m.AiSwitchAddedEmpty()).FontSize(theme.Caption).TextColor(tok.TextMuted).
			Padding(theme.Space(1), theme.Space(2.5))
	}
	ui.Text(c, m.AiSwitchAvailableSection(len(available))).FontSize(theme.Body).FontWeight(600).
		TextColor(tok.Text).Padding(theme.Space(3), theme.Space(2.5), theme.Space(1))
	a.additiveSection(c, m, tok, tool, "available", available, false)
	if len(available) == 0 && len(added) == 0 {
		a.switchEmptyRow(c, m, tok, tool)
	}
}

func (a *App) additiveSection(c *ui.Context, m locales.Messages, tok theme.Tokens, tool, section string, platforms []switchPlatform, inConfig bool) {
	for i, p := range platforms {
		if i > 0 {
			ui.Box(c).FillWidth().Height(theme.Space(2))
		}
		a.additivePlatformCard(c, m, tok, tool, section+"-"+strconv.Itoa(i), p, inConfig)
	}
}

// additivePlatformCard is one CC-Switch provider card in additive mode. A
// provider already in the config can be removed or made the default; a
// saved configuration can be added to the config without removing others.
func (a *App) additivePlatformCard(c *ui.Context, m locales.Messages, tok theme.Tokens, tool, index string, p switchPlatform, inConfig bool) {
	key := "aiswitch:addcard:" + tool + ":" + index
	isDefault := inConfig && p.Current
	ccCardFrame(c, tok, key, isDefault,
		func() { ccProviderIcon(c, tok, tool, p.Name, p.BaseURL) },
		func() {
			ui.Row(c).Wrap().Gap(theme.Space(1.5)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, p.Name).FontSize(theme.Title3).FontWeight(600).TextColor(tok.Text).SingleLine()
				if isDefault {
					ccBadge(c, tok, m.AiSwitchDefaultBadge(), tok.Success)
				}
			})
			if p.BaseURL != "" {
				toolURLLink(c, tok, key+":url", p.BaseURL)
			}
			ccModelLine(c, tok, p.Models)
		},
		func() {
			if inConfig {
				if !isDefault {
					if toolActionButton(c, tok, key+":default", m.AiSwitchSetDefault(), false) {
						a.setPlatformDefault(m, p)
					}
				}
				if toolActionButton(c, tok, key+":remove", m.AiSwitchRemoveFromConfig(), false) {
					a.removePlatformFromConfig(m, tool, p.ConfigID)
				}
			} else if toolActionButton(c, tok, key+":add", m.AiSwitchAddToConfig(), true) {
				if p.Profile != nil {
					profile := *p.Profile
					a.addPlatformToConfig(m, profile)
				}
			}
			if p.Profile == nil && inConfig {
				if toolActionButton(c, tok, key+":save", m.AiSwitchSaveCurrent(), false) {
					a.savePlatformProfile(m, p)
				}
			}
			a.ccCardMenu(c, m, tok, key, p)
		})
}

// ccCardMenu is the hover "more" menu of a CC-Switch card: edit and delete
// stay out of the way until asked for.
func (a *App) ccCardMenu(c *ui.Context, m locales.Messages, tok theme.Tokens, key string, p switchPlatform) {
	if p.Profile == nil {
		return
	}
	profile := *p.Profile
	entries := []menuEntry{
		{Icon: icons.Edit, Label: m.Edit(), Do: func() { a.openToolProfile(&profile, profile.Tool) }},
		{Icon: icons.Delete, Label: m.Delete(), Danger: true, Do: func() {
			f := a.aiSwitch
			f.deleteID, f.deleting = profile.ID, true
		}},
	}
	a.menuButton(c, key+":more", IconButton{Icon: icons.More, Label: m.MoreActions(), Size: Small}, func() []menuEntry {
		return entries
	})
}

// switchPlatforms merges the tool's live providers with the configurations
// saved in the app. A live provider and a saved configuration describing the
// same endpoint become one card, so adding a configuration does not duplicate
// the platform already in the tool's file.
func (a *App) switchPlatforms(tool string) []switchPlatform {
	activeID := a.settings.AIToolActive[tool]
	used := map[string]bool{}
	out := make([]switchPlatform, 0, len(a.settings.AIToolProfiles)+4)
	for _, live := range toolConfigPlatforms(tool) {
		sp := switchPlatform{Platform: live, Active: live.Current && activeID == ""}
		for i := range a.settings.AIToolProfiles {
			p := a.settings.AIToolProfiles[i]
			if p.Tool != tool || used[p.ID] || !sameSwitchPlatform(live, p) {
				continue
			}
			sp.Profile = &p
			sp.ID = p.ID
			sp.Active = activeID == p.ID || (activeID == "" && live.Current)
			used[p.ID] = true
			break
		}
		out = append(out, sp)
	}
	for i := range a.settings.AIToolProfiles {
		p := a.settings.AIToolProfiles[i]
		if p.Tool != tool || used[p.ID] {
			continue
		}
		used[p.ID] = true
		sp := switchPlatform{
			Platform: aiswitch.Platform{
				ConfigID: p.Entry, ID: p.ID, Tool: p.Tool, Name: p.Name, BaseURL: p.BaseURL,
				Models: []aiswitch.Model{{ID: p.Model}}, AuthField: p.AuthField,
				WireAPI: p.WireAPI, NPM: p.NPM, Entry: p.Entry,
			},
			Profile: &p,
			Active:  activeID == p.ID,
		}
		out = append(out, sp)
	}
	return out
}

// sameSwitchPlatform reports whether saved p describes the live platform.
// OpenCode and Codex keep a stable provider key, while Claude Code and
// Gemini have only the endpoint to compare.
func sameSwitchPlatform(live aiswitch.Platform, saved settings.ToolProfile) bool {
	if saved.Tool != live.Tool {
		return false
	}
	if live.Entry != "" && saved.Entry != "" && strings.EqualFold(live.Entry, saved.Entry) {
		return true
	}
	if live.ConfigID != "" && saved.Entry != "" && strings.EqualFold(live.ConfigID, saved.Entry) {
		return true
	}
	normalize := func(s string) string { return strings.TrimRight(strings.TrimSpace(s), "/") }
	if normalize(live.BaseURL) != "" && normalize(live.BaseURL) == normalize(saved.BaseURL) {
		return strings.EqualFold(live.Name, saved.Name) ||
			urlHostOnly(live.BaseURL) == urlHostOnly(saved.BaseURL)
	}
	return false
}

// switchPlatformCard is one CC-Switch provider card for a switch tool: the
// provider in effect shows a green "in use" badge, the others a Switch
// button. Models stay out of the list and live in the edit sheet.
func (a *App) switchPlatformCard(c *ui.Context, m locales.Messages, tok theme.Tokens, tool string, index int, p switchPlatform) {
	key := "aiswitch:platform:" + tool + ":" + strconv.Itoa(index)
	ccCardFrame(c, tok, key, p.Active,
		func() { ccProviderIcon(c, tok, tool, p.Name, p.BaseURL) },
		func() {
			ui.Row(c).Wrap().Gap(theme.Space(1.5)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, p.Name).FontSize(theme.Title3).FontWeight(600).TextColor(tok.Text).SingleLine()
				if p.Active {
					ccBadge(c, tok, m.AiSwitchActive(), tok.Success)
				}
				if p.Live && p.Profile == nil {
					ccBadge(c, tok, m.AiSwitchCurrent(), tok.Accent)
				}
			})
			if p.BaseURL != "" {
				toolURLLink(c, tok, key+":url", p.BaseURL)
			}
			ccModelLine(c, tok, p.Models)
		},
		func() {
			if p.Profile == nil {
				if toolActionButton(c, tok, key+":save", m.AiSwitchSaveCurrent(), false) {
					a.savePlatformProfile(m, p)
				}
			} else if !p.Active {
				if toolActionButton(c, tok, key+":apply", m.AiSwitchApply(), true) {
					profile := *p.Profile
					a.applyToolProfile(m, profile)
				}
			}
			a.ccCardMenu(c, m, tok, key, p)
		})
}

// addPlatformToConfig writes a saved configuration into an additive tool's
// config as one more provider. Unlike a switch, the other providers and the
// current default are left untouched, as CC-Switch's "add" does.
func (a *App) addPlatformToConfig(m locales.Messages, p settings.ToolProfile) {
	if !a.unlocked() {
		a.withSecrets(func() { a.addPlatformToConfig(m, p) })
		return
	}
	key, err := a.kc.Get(keychain.ToolKey(p.ID))
	if errors.Is(err, keychain.ErrNotFound) {
		a.toastError(m.AiSwitchKeyMissing())
		return
	}
	if err != nil {
		a.toastError(m.ErrGeneric(secretStoreErrorText(m, err)))
		return
	}
	if _, err := toolAddProvider(p, string(key)); err != nil {
		a.toastError(m.AiSwitchApplyFailed(err.Error()))
		return
	}
	a.toast(func(locales.Messages) ui.Toast {
		return ui.Toast{Title: m.AiSwitchAddedToConfig(p.Name), Type: "success"}
	})
}

// removePlatformFromConfig deletes one provider from an additive tool's
// config. The saved configuration is kept so it can be added back later.
func (a *App) removePlatformFromConfig(m locales.Messages, tool, configID string) {
	if _, err := toolRemoveProvider(tool, configID); err != nil {
		a.toastError(m.AiSwitchApplyFailed(err.Error()))
		return
	}
	a.toast(func(locales.Messages) ui.Toast {
		return ui.Toast{Title: m.AiSwitchRemovedFromConfig(), Type: "success"}
	})
}

// setPlatformDefault points an additive tool's default at one provider,
// leaving the other providers in place.
func (a *App) setPlatformDefault(m locales.Messages, p switchPlatform) {
	profile := p.Platform.Profile()
	if p.Profile != nil {
		profile = *p.Profile
	}
	if _, err := toolSetDefault(profile); err != nil {
		a.toastError(m.AiSwitchApplyFailed(err.Error()))
		return
	}
	a.toast(func(locales.Messages) ui.Toast {
		return ui.Toast{Title: m.AiSwitchDefaultSet(profile.Name), Type: "success"}
	})
}

// savePlatformProfile keeps a live platform as a saved configuration, with
// the key read from the tool's file, so it can be switched back to later.
func (a *App) savePlatformProfile(m locales.Messages, p switchPlatform) {
	done := func() {
		profile := p.Platform.Profile()
		profile.ID = newToolProfileID()
		if err := a.kc.Set(keychain.ToolKey(profile.ID), []byte(p.Secret)); err != nil {
			a.toastError(m.ErrGeneric(secretStoreErrorText(m, err)))
			return
		}
		s := a.settings
		next := slices.Clone(s.AIToolProfiles)
		next = append(next, profile)
		s.AIToolProfiles = next
		active := make(map[string]string, len(s.AIToolActive)+1)
		for k, v := range s.AIToolActive {
			active[k] = v
		}
		active[profile.Tool] = profile.ID
		s.AIToolActive = active
		if err := a.ApplySettings(s); err != nil {
			_ = a.kc.Delete(keychain.ToolKey(profile.ID))
			a.toastError(m.ErrGeneric(secretStoreErrorText(m, err)))
			return
		}
		a.toast(func(locales.Messages) ui.Toast {
			return ui.Toast{Title: m.AiSwitchApplied(profile.Name), Type: "success"}
		})
	}
	if p.Secret != "" && !a.unlocked() {
		a.withSecrets(done)
		return
	}
	done()
}

// toolLinkButton opens the provider's site or key page in the browser.
func toolLinkButton(c *ui.Context, tok theme.Tokens, key, label, address string) {
	b := ui.ButtonBase(c.Key(key)).Label(label).Padding(3, 8).Radius(theme.Capsule).Border(1, tok.Line)
	b.Children(func() {
		ui.Text(c, label).FontSize(theme.Footnote).TextColor(tok.TextMuted).SingleLine()
	})
	if b.Clicked() {
		c.OpenURL(address)
	}
}

// toolURLLink is the endpoint shown as a plain blue link, as CC-Switch
// shows the provider's address under its name.
func toolURLLink(c *ui.Context, tok theme.Tokens, key, address string) {
	b := ui.ButtonBase(c.Key(key)).Label(address).Cursor(ui.CursorPointer)
	b.Children(func() {
		ui.Text(c, address).FontSize(theme.Caption).TextColor(tok.Accent).SingleLine()
	})
	if b.Clicked() {
		c.OpenURL(address)
	}
}

// toolActionButton is the card's Configure or Switch button, with its own
// key so several cards can show the same label.
func toolActionButton(c *ui.Context, tok theme.Tokens, key, label string, primary bool) bool {
	b := ui.ButtonBase(c.Key(key)).Label(label).Padding(5, 12).Radius(theme.Capsule).Cursor(ui.CursorPointer)
	fg := tok.Text
	if primary {
		fg = tok.AccentText
		switch {
		case b.Pressed():
			b.Background(tok.AccentPressed)
		case b.Hovered():
			b.Background(tok.AccentHover)
		default:
			b.Background(tok.Accent)
		}
	} else {
		b.Border(1, tok.Line)
		if b.Hovered() {
			b.Background(tok.Hover)
		}
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(theme.Footnote).FontWeight(500).TextColor(fg).SingleLine()
	})
	return b.Clicked()
}

func (a *App) openPresetProfile(p settings.ToolProfile) {
	for _, saved := range a.settings.AIToolProfiles {
		if saved.ID == p.ID || (saved.Tool == p.Tool && saved.Name == p.Name && saved.BaseURL == p.BaseURL) {
			saved := saved
			a.openToolProfile(&saved, p.Tool)
			a.aiSwitch.editing.isNew, a.aiSwitch.editing.applyAfterSave = true, true
			return
		}
	}
	a.openToolProfile(&p, p.Tool)
	a.aiSwitch.editing.presetID = p.ID
	a.aiSwitch.editing.isNew = true
	a.aiSwitch.editing.applyAfterSave = true
}

func (a *App) openToolProfile(p *settings.ToolProfile, tool string) {
	f := &toolProfileForm{tool: tool, isNew: p == nil}
	switch tool {
	case settings.AIToolClaude:
		f.authField = "ANTHROPIC_AUTH_TOKEN"
	case settings.AIToolCodex:
		f.wireAPI = "responses"
	case settings.AIToolOpenCode:
		f.npm = "@ai-sdk/openai-compatible"
	}
	if p != nil {
		f.id, f.tool, f.name, f.base, f.model, f.entry = p.ID, p.Tool, p.Name, p.BaseURL, p.Model, p.Entry
		if p.AuthField != "" {
			f.authField = p.AuthField
		}
		if p.WireAPI != "" {
			f.wireAPI = p.WireAPI
		}
		if p.NPM != "" {
			f.npm = p.NPM
		}
	}
	if a.aiSwitch == nil {
		a.aiSwitch = &aiSwitchForm{}
	}
	a.aiSwitch.editing, a.aiSwitch.editOpen = f, true
}

// presetDefaults are the tool-specific fields when none is preset.
func presetDefaults(tool string) (authField, wireAPI, npm, entry string) {
	switch tool {
	case settings.AIToolClaude:
		authField = "ANTHROPIC_AUTH_TOKEN"
	case settings.AIToolCodex:
		wireAPI = "responses"
	case settings.AIToolOpenCode:
		npm = "@ai-sdk/openai-compatible"
	}
	return
}

// presetCapsule is one selectable preset in the add sheet.
func (a *App) presetCapsule(c *ui.Context, tok theme.Tokens, prefix, id, selected, label string) bool {
	b := ui.ButtonBase(c.Key(prefix+id)).Label(label).Padding(5, 12).Radius(theme.Capsule).
		Border(1, tok.Line).Cursor(ui.CursorPointer)
	if id == selected {
		b.Background(tok.Accent).BorderColor(tok.Accent)
	} else if b.Hovered() {
		b.Background(tok.Hover)
	}
	fg := tok.Text
	if id == selected {
		fg = tok.AccentText
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(theme.Footnote).FontWeight(500).TextColor(fg).SingleLine()
	})
	return b.Clicked()
}

// selectedPreset is the preset chosen in the form, if any.
func selectedPreset(f *toolProfileForm) *aiswitch.Preset {
	for i := range aiswitch.Presets(f.tool) {
		pr := aiswitch.Presets(f.tool)[i]
		if pr.Profile.ID == f.presetID && pr.Profile.ID != "" {
			return &pr
		}
	}
	return nil
}

// presetBrand is the brand icon of the preset selected in the form, or
// the tool's own brand when no preset is chosen.
func presetBrand(f *toolProfileForm) *aibrands.Icon {
	for _, pr := range aiswitch.Presets(f.tool) {
		if pr.Profile.ID == f.presetID && pr.Profile.ID != "" {
			return aibrands.Provider(settings.AIProvider{Name: pr.Name, BaseURL: pr.Profile.BaseURL})
		}
	}
	return aibrands.Agent(f.tool)
}

// toolProfileSheet edits a saved configuration, with the fields of the
// tool's own configuration rules. The API key is written to the encrypted
// store when Save is pressed.
func (a *App) toolProfileSheet(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	af := a.aiSwitch
	if af == nil || af.editing == nil {
		return
	}
	f := af.editing
	title := m.AiSwitchAddTitle(toolDisplayName(f.tool))
	if !f.isNew {
		title = m.AiSwitchEdit()
	}
	note := func(s string) { ui.Text(c, s).FontSize(theme.Footnote).FillWidth().TextColor(tok.TextMuted) }
	urlLabel, modelLabel, keyLabel := toolFieldLabels(m, f.tool, f.authField)
	sheet(ui.Modal(c.Key("aiswitch:sheet"), &af.editOpen, func() {
		sheetScroll(ui.Scroll(c.Key("ais:scroll")).MaxHeight(760)).Children(func() {
			ui.Column(c).Gap(theme.Space(3)).Width(680).Children(func() {
				sheetTitle(c, title)
				// Preset provider capsules, as on CC-Switch's add page.
				ui.Column(c).Gap(theme.Space(1.5)).Children(func() {
					ui.Text(c, m.AiSwitchRecommended()).FontSize(theme.Caption).TextColor(tok.TextMuted)
					ui.Row(c.Key("ais:presets")).FillWidth().Wrap().Gap(theme.Space(1)).Children(func() {
						custom := ""
						if a.presetCapsule(c, tok, "ais:preset:", custom, f.presetID, m.AiSwitchCustomOption()) {
							f.presetID, f.id = custom, ""
							f.name, f.base, f.model, f.key = "", "", "", ""
							f.authField, f.wireAPI, f.npm, f.entry = presetDefaults(f.tool)
						}
						for _, pr := range aiswitch.Presets(f.tool) {
							if a.presetCapsule(c, tok, "ais:preset:", pr.Profile.ID, f.presetID, pr.Name) {
								f.presetID, f.id = pr.Profile.ID, pr.Profile.ID
								f.name, f.base, f.model = pr.Profile.Name, pr.Profile.BaseURL, pr.Profile.Model
								f.authField, f.wireAPI, f.npm, f.entry = presetDefaults(f.tool)
								if pr.Profile.AuthField != "" {
									f.authField = pr.Profile.AuthField
								}
								if pr.Profile.WireAPI != "" {
									f.wireAPI = pr.Profile.WireAPI
								}
								if pr.Profile.NPM != "" {
									f.npm = pr.Profile.NPM
								}
								if pr.Profile.Entry != "" {
									f.entry = pr.Profile.Entry
								}
							}
						}
					})
					note(m.AiSwitchPresetHint())
				})
				// The chosen provider's brand, centred as CC-Switch shows it.
				ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
					if icon := presetBrand(f); icon != nil {
						brandImage(c, icon, 56)
					} else if icon := aibrands.Agent(f.tool); icon != nil {
						brandImage(c, icon, 56)
					} else {
						softTile(c, icons.Switch, tok.TextMuted, 56)
					}
				})
				// The selected preset's website and key page.
				if pr := selectedPreset(f); pr != nil && (pr.Website != "" || pr.KeyURL != "") {
					ui.Row(c).FillWidth().Justify(ui.Center).Gap(theme.Space(2)).Children(func() {
						if pr.Website != "" {
							toolLinkButton(c, tok, "ais:site", m.AiSwitchWebsite(), pr.Website)
						}
						if pr.KeyURL != "" {
							toolLinkButton(c, tok, "ais:key", m.AiSwitchGetKey(), pr.KeyURL)
						}
					})
				}
				note(toolRuleText(m, f.tool))
				// CC-Switch's add form pairs fields in two columns instead of
				// stacking every input vertically.
				twoColumns := func(left, right func()) {
					ui.Row(c).FillWidth().Gap(theme.Space(3)).Children(func() {
						ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(left)
						ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(right)
					})
				}
				choices := a.toolModelChoices(f.tool)
				modelField := func() {
					ui.Field(c, modelLabel, func() {
						if len(choices) == 0 {
							formTextInput(c.Key("ais:model"), &f.model).Label(modelLabel).Placeholder(toolModelHint(f.tool))
						} else {
							toolModelInput(c, &f.model, choices, modelLabel, toolModelHint(f.tool))
						}
					})
				}
				keyField := func() {
					ui.Field(c, keyLabel, func() {
						hint := m.AiAPIKeyKeep()
						if f.isNew {
							hint = m.AiAPIKeyPlaceholder()
						}
						formTextInput(c.Key("ais:key"), &f.key).Password().Label(keyLabel).Placeholder(hint)
					})
				}
				twoColumns(func() {
					ui.Field(c, m.FieldName(), func() {
						in := formTextInput(c.Key("ais:name"), &f.name).Label(m.FieldName()).AutoFocus()
						f.hold.apply(c, f, in)
					})
				}, modelField)
				if len(choices) > 0 {
					ui.Column(c).Gap(theme.Space(1.5)).Children(func() {
						ui.Text(c, m.AiSwitchPrevModels()).FontSize(theme.Caption).TextColor(tok.TextMuted)
						ui.Row(c.Key("ais:prevmodels")).FillWidth().Wrap().Gap(theme.Space(1.5)).Children(func() {
							for _, model := range choices {
								if toolModelChip(c, tok, "ais:pick:"+model, model, model == f.model) {
									f.model = model
								}
							}
						})
					})
				}
				twoColumns(func() {
					ui.Field(c, urlLabel, func() {
						formTextInput(c.Key("ais:url"), &f.base).Label(urlLabel).Placeholder(toolURLHint(f.tool))
					})
				}, keyField)
				note(m.AiSwitchKeyNote())
				switch f.tool {
				case settings.AIToolClaude:
					twoColumns(func() {
						ui.Field(c, m.AiSwitchAuthField(), func() {
							opts := []string{"ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY"}
							cur := f.authField
							if cur != "ANTHROPIC_API_KEY" {
								cur = "ANTHROPIC_AUTH_TOKEN"
							}
							if formSelect(c.Key("ais:auth"), &cur, opts).Label(m.AiSwitchAuthField()).Changed() {
								f.authField = cur
							}
						})
					}, func() {})
				case settings.AIToolCodex:
					twoColumns(func() {
						ui.Field(c, m.AiSwitchWireAPI(), func() {
							opts := []string{"responses", "chat"}
							cur := f.wireAPI
							if cur != "chat" {
								cur = "responses"
							}
							if formSelect(c.Key("ais:wire"), &cur, opts).Label(m.AiSwitchWireAPI()).Changed() {
								f.wireAPI = cur
							}
						})
					}, func() {})
				case settings.AIToolOpenCode:
					twoColumns(func() {
						ui.Field(c, m.AiSwitchEntry(), func() {
							formTextInput(c.Key("ais:entry"), &f.entry).Label(m.AiSwitchEntry()).Placeholder(m.AiSwitchEntryHint())
						})
					}, func() {
						ui.Field(c, m.AiSwitchNPM(), func() {
							opts := []string{"@ai-sdk/openai-compatible", "@ai-sdk/openai", "@ai-sdk/anthropic", "@ai-sdk/google", "@ai-sdk/amazon-bedrock"}
							cur := f.npm
							if cur == "" {
								cur = opts[0]
							}
							if formSelect(c.Key("ais:npm"), &cur, opts).Label(m.AiSwitchNPM()).Changed() {
								f.npm = cur
							}
						})
					})
				}
				if f.warn != "" {
					ui.Text(c, f.warn).FontSize(theme.Footnote).FillWidth().TextColor(tok.Warning)
				}
				if f.err != "" {
					ui.Text(c, f.err).FontSize(theme.Footnote).FillWidth().TextColor(tok.Danger)
				}
				ui.Row(c).Gap(theme.Space(2)).Children(func() {
					ui.Spacer(c)
					if pill(c, m.Cancel(), false, false, false) {
						af.editOpen = false
					}
					action := m.Save()
					if f.isNew {
						action = m.AiSwitchAddAction()
					}
					if pill(c, action, true, false, false) {
						a.saveToolProfile(m)
					}
				})
			})
		})
	}), tok)
	if !af.editOpen {
		af.editing = nil
	}
}

func (a *App) saveToolProfile(m locales.Messages) {
	af := a.aiSwitch
	if af == nil || af.editing == nil {
		return
	}
	f := af.editing
	if strings.TrimSpace(f.key) != "" && !a.unlocked() {
		draft := f
		a.withSecrets(func() {
			if a.aiSwitch != nil && a.aiSwitch.editing == draft {
				a.saveToolProfile(m)
			}
		})
		return
	}
	f.err, f.warn = "", ""
	name, base, model := strings.TrimSpace(f.name), strings.TrimSpace(f.base), strings.TrimSpace(f.model)
	entry := strings.TrimSpace(f.entry)
	switch {
	case name == "":
		f.err = m.RequiredField(m.FieldName())
		return
	case base == "":
		f.err = m.RequiredField(m.AiProviderURL())
		return
	case model == "":
		f.err = m.RequiredField(m.AiModel())
		return
	case f.tool == settings.AIToolOpenCode && entry != "" && !validToolEntry(entry):
		f.err = m.AiSwitchEntryInvalid()
		return
	}
	warn, err := settings.CheckBaseURL(base)
	if err != nil {
		f.err = m.AiBadURL()
		return
	}
	if warn != nil {
		f.warn = m.AiHTTPWarn()
	}
	id := f.id
	if id == "" {
		id = newToolProfileID()
	}
	var previousKey []byte
	keyChanged := false
	if key := strings.TrimSpace(f.key); key != "" {
		previousKey, err = a.kc.Get(keychain.ToolKey(id))
		if err != nil && !errors.Is(err, keychain.ErrNotFound) {
			f.err = m.ErrGeneric(secretStoreErrorText(m, err))
			return
		}
		if err := a.kc.Set(keychain.ToolKey(id), []byte(key)); err != nil {
			f.err = m.ErrGeneric(secretStoreErrorText(m, err))
			return
		}
		keyChanged = true
	} else if f.isNew {
		f.err = m.AiNoKey()
		return
	}
	p := settings.ToolProfile{ID: id, Tool: f.tool, Name: name, BaseURL: base, Model: model}
	switch f.tool {
	case settings.AIToolClaude:
		if f.authField == "ANTHROPIC_API_KEY" {
			p.AuthField = "ANTHROPIC_API_KEY"
		}
	case settings.AIToolCodex:
		if f.wireAPI == "chat" {
			p.WireAPI = "chat"
		}
	case settings.AIToolOpenCode:
		if entry == "" {
			entry = aiswitch.EntryID(name, id)
		}
		p.NPM = strings.TrimSpace(f.npm)
		p.Entry = entry
	}
	s := a.settings
	next := slices.Clone(s.AIToolProfiles)
	found := false
	for i := range next {
		if next[i].ID == id {
			next[i] = p
			found = true
		}
	}
	if !found {
		next = append(next, p)
	}
	s.AIToolProfiles = next
	if err := a.ApplySettings(s); err != nil {
		f.err = m.AiSettingsSaveFailed()
		if keyChanged {
			var rollback error
			if previousKey == nil {
				rollback = a.kc.Delete(keychain.ToolKey(id))
			} else {
				rollback = a.kc.Set(keychain.ToolKey(id), previousKey)
			}
			if rollback != nil {
				f.err = m.AiSettingsRollbackFailed()
			}
		}
		return
	}
	f.key = ""
	f.id = id
	if warn == nil {
		af.editOpen = false
		if f.applyAfterSave {
			a.applyToolProfile(m, p)
		}
	}
}

// roleLabel localizes a model role's name from CC-Switch's identifiers.
func roleLabel(m locales.Messages, label string) string {
	switch label {
	case "Sonnet":
		return m.AiRoleSonnet()
	case "Opus":
		return m.AiRoleOpus()
	case "Fable":
		return m.AiRoleFable()
	case "Haiku":
		return m.AiRoleHaiku()
	case "Subagent":
		return m.AiRoleSubagent()
	case "Default":
		return m.AiRoleDefault()
	}
	return label
}

// currentModelSlots lists the tool's configured models, separated by the
// slot each belongs to (Claude's roles, Codex's default/subagent, OpenCode's
// providers, Gemini's single model).
func (a *App) currentModelSlots(c *ui.Context, m locales.Messages, tok theme.Tokens, tool string) {
	groups := toolConfigModelGroups(tool)
	if len(groups) == 0 {
		return
	}
	ui.Column(c).Gap(theme.Space(1)).FillWidth().Children(func() {
		for _, g := range groups {
			ui.Row(c).Gap(theme.Space(1.5)).AlignItems(ui.Center).Children(func() {
				if g.Label != "" {
					ui.Text(c, roleLabel(m, g.Label)).FontSize(theme.Footnote).TextColor(tok.TextMuted).Width(64).SingleLine()
				}
				label := g.ID
				if g.Name != "" && g.Name != g.ID {
					label = g.Name + " · " + g.ID
				}
				ui.Box(c).Padding(2, 7).Radius(theme.Capsule).Background(tok.Fill).Children(func() {
					ui.Text(c, label).FontSize(theme.Footnote).TextColor(tok.Text).SingleLine()
				})
			})
		}
	})
}

// toolModelLabel returns the human-readable name of a model when the
// tool's configuration has one, otherwise the model ID.
func toolModelLabel(tool, id string) string {
	for _, m := range toolConfigModelList(tool) {
		if m.ID == id && m.Name != "" {
			return m.Name + " · " + id
		}
	}
	return id
}

// toolModelChoices lists the models already configured for the tool: those
// of its saved configurations first, then those its own configuration file
// names.
func (a *App) toolModelChoices(tool string) []string {
	var out []string
	add := func(m string) {
		m = strings.TrimSpace(m)
		if m != "" && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	for _, p := range a.settings.AIToolProfiles {
		if p.Tool == tool {
			add(p.Model)
		}
	}
	for _, m := range toolConfigModels(tool) {
		add(m)
	}
	return out
}

// toolModelInput is the Model field of the tool sheet: an input that lists
// the models already configured for the tool while it is typed in.
func toolModelInput(c *ui.Context, value *string, models []string, label, placeholder string) {
	tok := currentTokens(c)
	cb := ui.ComboboxBase(c, value)
	in := cb.Input.Padding(theme.Space(1.5), theme.Space(3.5)).Radius(theme.RadiusControl).Background(tok.Fill).
		Border(1, tok.Line).TextColor(tok.Text).Label(label).Placeholder(placeholder)
	cb.Popup(func(panel ui.Element) {
		panel.Padding(theme.Space(1)).Radius(theme.RadiusCard).Background(tok.Inset).Border(1, tok.Line)
		gutterScroll(c, ui.Scroll(c).MaxHeight(240)).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				for _, model := range models {
					if cb.Filtering() && !strings.Contains(strings.ToLower(model), strings.ToLower(strings.TrimSpace(*value))) {
						continue
					}
					c.Key(model)
					item := formPointer(cb.Item(model)).Padding(theme.Space(1.5), theme.Space(2)).Gap(theme.Space(1.5)).Radius(theme.RadiusSmall)
					if item.Highlighted() {
						item.Background(tok.Press)
					}
					item.Children(func() {
						ui.Text(c, model).FontSize(theme.Body).TextColor(tok.Text).SingleLine()
					})
				}
			})
		})
	})
	if chosen, ok := cb.Chosen(); ok {
		*value = chosen
		in.SetChanged()
	}
}

// toolModelChip is one previously configured model in the sheet: a small
// capsule that fills the Model field when clicked; the chosen one is tinted.
func toolModelChip(c *ui.Context, tok theme.Tokens, key, model string, on bool) bool {
	b := ui.ButtonBase(c.Key(key)).Label(model).Padding(4, 10).Radius(theme.Capsule).Cursor(ui.CursorPointer).
		Border(1, tok.Line)
	switch {
	case on:
		b.Background(tok.Accent.Alpha(0.14)).BorderColor(tok.Accent)
	case b.Hovered():
		b.Background(tok.Hover)
	}
	b.Children(func() {
		ui.Text(c, model).FontSize(theme.Footnote).TextColor(tok.Text).SingleLine()
	})
	return b.Clicked()
}

// applyToolProfile writes the saved configuration and its key to the tool's
// own configuration files.
func (a *App) applyToolProfile(m locales.Messages, p settings.ToolProfile) {
	if !a.unlocked() {
		a.withSecrets(func() { a.applyToolProfile(m, p) })
		return
	}
	key, err := a.kc.Get(keychain.ToolKey(p.ID))
	if errors.Is(err, keychain.ErrNotFound) {
		a.toastError(m.AiSwitchKeyMissing())
		return
	}
	if err != nil {
		a.toastError(m.ErrGeneric(secretStoreErrorText(m, err)))
		return
	}
	if _, err := applyToolConfig(p, string(key)); err != nil {
		a.toastError(m.AiSwitchApplyFailed(err.Error()))
		return
	}
	s := a.settings
	active := make(map[string]string, len(s.AIToolActive)+1)
	for k, v := range s.AIToolActive {
		active[k] = v
	}
	active[p.Tool] = p.ID
	s.AIToolActive = active
	if err := a.ApplySettings(s); err != nil {
		a.toastError(m.ErrGeneric(secretStoreErrorText(m, err)))
		return
	}
	a.toast(func(locales.Messages) ui.Toast {
		return ui.Toast{Title: m.AiSwitchApplied(p.Name), Type: "success"}
	})
}

func (a *App) toolProfileDeleteDialog(c *ui.Context, m locales.Messages) {
	f := a.aiSwitch
	if f == nil || !f.deleting {
		return
	}
	name := f.deleteID
	for _, p := range a.settings.AIToolProfiles {
		if p.ID == f.deleteID {
			name = p.Name
			break
		}
	}
	switch ui.AlertDialog(c, &f.deleting, m.Delete(), m.AiSwitchDeleteConfirm(name), m.Cancel(), m.Delete()) {
	case 1:
		id := f.deleteID
		a.runSecretAction(func() error { return a.deleteToolProfileByID(id) },
			func(err error) { a.toastError(m.ErrGeneric(secretStoreErrorText(m, err))) })
	}
	if !f.deleting {
		f.deleteID = ""
	}
}

func (a *App) deleteToolProfileByID(id string) error {
	if err := a.kc.Delete(keychain.ToolKey(id)); err != nil && !errors.Is(err, keychain.ErrNotFound) {
		return err
	}
	s := a.settings
	next := make([]settings.ToolProfile, 0, len(s.AIToolProfiles))
	for _, p := range s.AIToolProfiles {
		if p.ID != id {
			next = append(next, p)
		}
	}
	s.AIToolProfiles = next
	if len(s.AIToolActive) > 0 {
		active := make(map[string]string, len(s.AIToolActive))
		for tool, pid := range s.AIToolActive {
			if pid != id {
				active[tool] = pid
			}
		}
		if len(active) == 0 {
			s.AIToolActive = nil
		} else {
			s.AIToolActive = active
		}
	}
	return a.ApplySettings(s)
}
