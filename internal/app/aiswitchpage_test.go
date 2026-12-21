package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/zk3151463/sparkterm/internal/aiswitch"
	"github.com/zk3151463/sparkterm/internal/keychain"
	"github.com/zk3151463/sparkterm/internal/settings"
	"github.com/zk3151463/sparkterm/locales"
)

// fakeToolConfigured replaces which tools have a configuration file, which
// is what decides if a tool is available on this computer, for one test.
func fakeToolConfigured(t *testing.T, tools ...string) {
	t.Helper()
	old, oldImport, oldPlatforms := toolConfigured, toolConfigImport, toolConfigPlatforms
	set := make(map[string]bool, len(tools))
	for _, id := range tools {
		set[id] = true
	}
	toolConfigured = func(tool string) bool { return set[tool] }
	// Tests use their own configuration files; do not read this computer's
	// live configuration unless a test opts in with fakeCurrentConfig.
	toolConfigImport = func(string) (settings.ToolProfile, string, bool, error) {
		return settings.ToolProfile{}, "", false, nil
	}
	toolConfigPlatforms = func(string) []aiswitch.Platform { return nil }
	t.Cleanup(func() { toolConfigured, toolConfigImport, toolConfigPlatforms = old, oldImport, oldPlatforms })
}

// fakeAdditiveWrites stubs the additive config operations so tests never
// write this computer's tool configuration files.
func fakeAdditiveWrites(t *testing.T) {
	t.Helper()
	oldAdd, oldRemove, oldDefault := toolAddProvider, toolRemoveProvider, toolSetDefault
	toolAddProvider = func(settings.ToolProfile, string) (string, error) { return "", nil }
	toolRemoveProvider = func(string, string) (string, error) { return "", nil }
	toolSetDefault = func(settings.ToolProfile) (string, error) { return "", nil }
	t.Cleanup(func() {
		toolAddProvider, toolRemoveProvider, toolSetDefault = oldAdd, oldRemove, oldDefault
	})
}

// fakeCurrentConfig stubs the tool's live configuration read from its file.
func fakeCurrentConfig(t *testing.T, p settings.ToolProfile, key string) {
	t.Helper()
	old, oldPlatforms := toolConfigImport, toolConfigPlatforms
	toolConfigImport = func(tool string) (settings.ToolProfile, string, bool, error) {
		if tool == p.Tool {
			return p, key, true, nil
		}
		return settings.ToolProfile{}, "", false, nil
	}
	toolConfigPlatforms = func(tool string) []aiswitch.Platform {
		if tool != p.Tool {
			return nil
		}
		return []aiswitch.Platform{{
			ConfigID: "default", Tool: p.Tool, Name: p.Name, BaseURL: p.BaseURL,
			Secret: key, Models: []aiswitch.Model{{ID: p.Model, Role: "Default"}},
			Current: true, Live: true,
		}}
	}
	t.Cleanup(func() { toolConfigImport, toolConfigPlatforms = old, oldPlatforms })
}

// openSwitchPage opens the model switching page and waits for detection.
func openSwitchPage(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	a.openSettings(prefAISwitch)
	tt.Frame()
	waitFor(t, tt, "installed tools detected", func() bool {
		return a.aiSwitch != nil && a.aiSwitch.scanned && !a.aiSwitch.scanning
	})
	tt.Frame()
}

// fakeToolModels replaces the models read from the tools' configuration
// files, which are this computer's, for one test.
func fakeToolModels(t *testing.T, byTool map[string][]string) {
	t.Helper()
	old, oldList, oldGroups, oldPlatforms := toolConfigModels, toolConfigModelList, toolConfigModelGroups, toolConfigPlatforms
	toolConfigModels = func(tool string) []string { return byTool[tool] }
	toolConfigModelList = func(tool string) []aiswitch.Model {
		var out []aiswitch.Model
		for _, id := range byTool[tool] {
			out = append(out, aiswitch.Model{ID: id})
		}
		return out
	}
	toolConfigModelGroups = func(tool string) []aiswitch.ModelGroup {
		var out []aiswitch.ModelGroup
		for _, id := range byTool[tool] {
			out = append(out, aiswitch.ModelGroup{Model: aiswitch.Model{ID: id}})
		}
		return out
	}
	toolConfigPlatforms = func(string) []aiswitch.Platform { return nil }
	t.Cleanup(func() {
		toolConfigModels, toolConfigModelList, toolConfigModelGroups, toolConfigPlatforms = old, oldList, oldGroups, oldPlatforms
	})
}

// typeIntoField clicks the input under the caption label, clears it and types
// text.
func typeIntoField(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	r := mustFind(t, tt, label)
	tt.ClickAt(r.X+r.W/2, r.Y+r.H-14)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Command("selectAll")
	if text == "" {
		tt.Key(0, ui.KeyBackspace)
	} else {
		tt.Type(text)
	}
	tt.Frame()
}

// TestAISwitchOnlyInstalledTools: the page lists one block per installed
// tool, with that tool's configuration file, and leaves out tools that are
// not installed; with none installed it points to the AI tools page.
func TestAISwitchOnlyInstalledTools(t *testing.T) {
	m := locales.In("en")
	fakeToolModels(t, nil)
	fakeToolConfigured(t, settings.AIToolClaude, settings.AIToolOpenCode)
	a, tt := newTestApp(t)
	tt.SetSize(1200, 1400)
	openSwitchPage(t, a, tt)
	// Both installed tools have a tab, but only the selected one has its
	// configuration file and providers on screen.
	for _, want := range []string{
		"Claude Code", "OpenCode", m.AiSwitchConfigFile(aiswitch.Path(settings.AIToolClaude)),
		m.AiSwitchModeSwitch(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts %q", want, tt.Texts())
		}
	}
	for _, gone := range []string{
		m.AiSwitchConfigFile(aiswitch.Path(settings.AIToolOpenCode)),
		m.AiSwitchConfigFile(aiswitch.Path(settings.AIToolCodex)),
		m.AiSwitchConfigFile(aiswitch.Path(settings.AIToolGemini)),
		"Import",
	} {
		if tt.HasText(gone) {
			t.Fatalf("unexpected text on the page: %q", gone)
		}
	}
	mustClick(t, tt, "OpenCode")
	tt.Frame()
	if a.aiSwitch.tab != settings.AIToolOpenCode || !tt.HasText(m.AiSwitchConfigFile(aiswitch.Path(settings.AIToolOpenCode))) {
		t.Fatalf("OpenCode tab: %q; texts %q", a.aiSwitch.tab, tt.Texts())
	}
	if tt.HasText(m.AiSwitchConfigFile(aiswitch.Path(settings.AIToolClaude))) {
		t.Fatal("Claude Code's configuration file shown with OpenCode selected")
	}

	// No tool installed: the empty state sends the user to install one.
	fakeToolConfigured(t)
	a2, tt2 := newTestApp(t)
	tt2.SetSize(1200, 1400)
	openSwitchPage(t, a2, tt2)
	if !tt2.HasText(m.AiSwitchNoTools()) {
		t.Fatalf("empty state missing; texts %q", tt2.Texts())
	}
	mustClick(t, tt2, m.AiSwitchGoInstall())
	tt2.Frame()
	if a2.prefNow() != prefAITools {
		t.Fatalf("page %q after opening AI tools", a2.prefNow())
	}
}

// TestAISwitchAddAndApply: the model switching page saves a configuration
// for an installed tool, writes it to the tool's configuration file on
// Switch and marks it in use.
func TestAISwitchAddAndApply(t *testing.T) {
	fakeToolModels(t, nil)
	fakeToolConfigured(t, settings.AIToolClaude)
	a, tt := newTestApp(t)
	tt.SetSize(1200, 1200)
	m := locales.In("en")

	var applied settings.ToolProfile
	var appliedKey string
	applyCalls := 0
	oldApply := applyToolConfig
	applyToolConfig = func(p settings.ToolProfile, key string) (string, error) {
		applied, appliedKey = p, key
		applyCalls++
		return toolConfigPath(p.Tool), nil
	}
	t.Cleanup(func() { applyToolConfig = oldApply })

	openSwitchPage(t, a, tt)
	if a.prefNow() != prefAISwitch {
		t.Fatalf("pref %q, want %q", a.prefNow(), prefAISwitch)
	}
	for _, want := range []string{m.AiSwitchSection(), m.AiSwitchEmpty(), m.AiSwitchAdd(),
		m.AiSwitchConfigFile(aiswitch.Path(settings.AIToolClaude))} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts %q", want, tt.Texts())
		}
	}

	// Add a configuration through the sheet.
	mustClick(t, tt, m.AiSwitchAdd())
	tt.Advance(time.Second)
	tt.Frame()
	if a.aiSwitch == nil || !a.aiSwitch.editOpen || a.aiSwitch.editing == nil {
		t.Fatal("Add did not open the sheet")
	}
	if a.aiSwitch.editing.tool != settings.AIToolClaude {
		t.Fatalf("sheet tool %q", a.aiSwitch.editing.tool)
	}
	if !tt.HasText(m.AiSwitchRuleClaude()) {
		t.Fatalf("Claude Code rule not shown; texts %q", tt.Texts())
	}
	urlLabel, modelLabel, keyLabel := toolFieldLabels(m, settings.AIToolClaude, "ANTHROPIC_AUTH_TOKEN")
	typeIntoField(t, tt, m.FieldName(), "Work")
	typeIntoField(t, tt, urlLabel, "https://api.anthropic.com")
	typeIntoField(t, tt, modelLabel, "claude-sonnet-4-5")
	typeIntoField(t, tt, keyLabel, "sk-test-not-real")
	if f := a.aiSwitch.editing; f.name != "Work" || f.base != "https://api.anthropic.com" || f.model != "claude-sonnet-4-5" || f.key != "sk-test-not-real" {
		t.Fatalf("form %+v after typing", *f)
	}
	mustClick(t, tt, m.AiSwitchAddAction())
	tt.Frame()
	if a.aiSwitch.editOpen {
		t.Fatalf("sheet stayed open: err %q warn %q", a.aiSwitch.editing.err, a.aiSwitch.editing.warn)
	}
	profs := a.Settings().AIToolProfiles
	if len(profs) != 1 {
		t.Fatalf("profiles %+v", profs)
	}
	p := profs[0]
	if p.Tool != settings.AIToolClaude || p.Name != "Work" || p.BaseURL != "https://api.anthropic.com" || p.Model != "claude-sonnet-4-5" || p.ID == "" {
		t.Fatalf("saved %+v", p)
	}
	key, err := a.kc.Get(keychain.ToolKey(p.ID))
	if err != nil || string(key) != "sk-test-not-real" {
		t.Fatalf("key %q, %v", key, err)
	}
	tt.Frame()
	if !tt.HasText("Work") || !tt.HasText(m.AiSwitchApply()) {
		t.Fatalf("row not shown; texts %q", tt.Texts())
	}

	// Switch writes the configuration and marks it in use.
	mustClick(t, tt, m.AiSwitchApply())
	tt.Frame()
	if applyCalls != 1 || applied.ID != p.ID || appliedKey != "sk-test-not-real" {
		t.Fatalf("apply calls %d, %+v, key %q", applyCalls, applied, appliedKey)
	}
	if got := a.Settings().AIToolActive[settings.AIToolClaude]; got != p.ID {
		t.Fatalf("active %q, want %q", got, p.ID)
	}
	if !tt.HasText(m.AiSwitchActive()) || !tt.HasText(m.AiSwitchApplied("Work")) {
		t.Fatalf("active mark or toast missing; texts %q", tt.Texts())
	}
}

// TestAISwitchToolSheets: each tool's sheet follows that tool's own
// configuration rules, naming the fields after what they write and
// offering only the options that tool has.
func TestAISwitchToolSheets(t *testing.T) {
	fakeToolModels(t, nil)
	fakeToolConfigured(t, settings.AIToolClaude, settings.AIToolCodex, settings.AIToolOpenCode, settings.AIToolGemini)
	a, tt := newTestApp(t)
	tt.SetSize(1200, 1400)
	m := locales.In("en")
	openSwitchPage(t, a, tt)
	for _, tc := range []struct {
		tool    string
		rule    string
		extras  []string
		keyName string
	}{
		{settings.AIToolClaude, m.AiSwitchRuleClaude(), []string{m.AiSwitchAuthField()}, "ANTHROPIC_AUTH_TOKEN"},
		{settings.AIToolCodex, m.AiSwitchRuleCodex(), []string{m.AiSwitchWireAPI()}, "OPENAI_API_KEY"},
		{settings.AIToolOpenCode, m.AiSwitchRuleOpenCode(), []string{m.AiSwitchEntry(), m.AiSwitchNPM()}, "options.apiKey"},
		{settings.AIToolGemini, m.AiSwitchRuleGemini(), nil, "GEMINI_API_KEY"},
	} {
		a.openToolProfile(nil, tc.tool)
		tt.Advance(time.Second)
		tt.Frame()
		if !tt.HasText(tc.rule) {
			t.Errorf("%s: rule not shown; texts %q", tc.tool, tt.Texts())
		}
		urlLabel, modelLabel, keyLabel := toolFieldLabels(m, tc.tool, "")
		for _, want := range append([]string{urlLabel, modelLabel, keyLabel}, tc.extras...) {
			if !tt.HasText(want) {
				t.Errorf("%s: missing %q; texts %q", tc.tool, want, tt.Texts())
			}
		}
		if !tt.HasText(tc.keyName) {
			t.Errorf("%s: key name %q not in labels", tc.tool, tc.keyName)
		}
		a.aiSwitch.editOpen, a.aiSwitch.editing = false, nil
		tt.Frame()
	}
}

// TestAISwitchOpenCodeRules: an OpenCode configuration writes the provider
// entry the user chose (or one derived from the name) and rejects an ID
// that would break the "<provider>/<model>" reference.
func TestAISwitchOpenCodeRules(t *testing.T) {
	fakeToolModels(t, nil)
	fakeToolConfigured(t, settings.AIToolOpenCode)
	a, tt := newTestApp(t)
	tt.SetSize(1200, 1200)
	m := locales.In("en")
	openSwitchPage(t, a, tt)

	a.openToolProfile(nil, settings.AIToolOpenCode)
	f := a.aiSwitch.editing
	f.name, f.base, f.model, f.key = "My Provider", "https://api.example.com/v1", "model-a", "sk-oc-not-real"
	a.saveToolProfile(m)
	if a.aiSwitch.editOpen {
		t.Fatalf("sheet stayed open: err %q", f.err)
	}
	profs := a.Settings().AIToolProfiles
	if len(profs) != 1 || profs[0].Tool != settings.AIToolOpenCode || profs[0].Entry != "my-provider" ||
		profs[0].NPM != "@ai-sdk/openai-compatible" {
		t.Fatalf("profiles %+v", profs)
	}

	// An explicit provider ID is kept; an invalid one is refused.
	a.openToolProfile(nil, settings.AIToolOpenCode)
	f = a.aiSwitch.editing
	f.name, f.base, f.model, f.key, f.entry = "Custom", "https://api.example.com/v1", "model-b", "sk-oc-not-real", "bad id"
	a.saveToolProfile(m)
	if f.err != m.AiSwitchEntryInvalid() || len(a.Settings().AIToolProfiles) != 1 {
		t.Fatalf("invalid entry: err %q, profiles %+v", f.err, a.Settings().AIToolProfiles)
	}
	f.entry = "custom-id"
	a.saveToolProfile(m)
	if a.aiSwitch.editOpen {
		t.Fatalf("sheet stayed open: err %q", f.err)
	}
	profs = a.Settings().AIToolProfiles
	if len(profs) != 2 || profs[1].Entry != "custom-id" || profs[1].NPM != "@ai-sdk/openai-compatible" {
		t.Fatalf("profiles %+v", profs)
	}
}

// TestAISwitchSwitchFailureAndDelete: a failed Switch shows the error and
// marks nothing active, and Delete removes the configuration and its key
// after confirmation.
func TestAISwitchSwitchFailureAndDelete(t *testing.T) {
	fakeToolModels(t, nil)
	fakeToolConfigured(t, settings.AIToolClaude)
	a, tt := newTestApp(t)
	tt.SetSize(1200, 1200)
	m := locales.In("en")

	oldApply := applyToolConfig
	applyToolConfig = func(p settings.ToolProfile, key string) (string, error) {
		if p.Name == "Broken" {
			return "", errors.New("disk full")
		}
		return toolConfigPath(p.Tool), nil
	}
	t.Cleanup(func() { applyToolConfig = oldApply })

	// A saved configuration with its key.
	s := a.Settings()
	s.AIToolProfiles = []settings.ToolProfile{{ID: "t1", Tool: settings.AIToolClaude, Name: "Broken", BaseURL: "https://api.deepseek.com/v1", Model: "deepseek-chat"}}
	if err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	if err := a.kc.Set(keychain.ToolKey("t1"), []byte("sk-saved-not-real")); err != nil {
		t.Fatal(err)
	}

	openSwitchPage(t, a, tt)
	if !tt.HasText("Broken") || !tt.HasText(m.AiSwitchApply()) {
		t.Fatalf("row not shown; texts %q", tt.Texts())
	}
	mustClick(t, tt, m.AiSwitchApply())
	tt.Frame()
	if !tt.HasText(m.AiSwitchApplyFailed("disk full")) {
		t.Fatalf("apply failure toast missing; texts %q", tt.Texts())
	}
	if len(a.Settings().AIToolActive) != 0 {
		t.Fatalf("failed switch marked active: %+v", a.Settings().AIToolActive)
	}

	// Delete lives in the card's More Actions menu, asks first, then removes
	// the profile and its key.
	mustClick(t, tt, m.MoreActions())
	tt.Frame()
	mustClick(t, tt, m.Delete())
	tt.Frame()
	if !a.aiSwitch.deleting || !tt.HasText(m.AiSwitchDeleteConfirm("Broken")) {
		t.Fatalf("delete confirmation missing; texts %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(a.Settings().AIToolProfiles) != 0 {
		t.Fatalf("profiles after delete %+v", a.Settings().AIToolProfiles)
	}
	if _, err := a.kc.Get(keychain.ToolKey("t1")); !errors.Is(err, keychain.ErrNotFound) {
		t.Fatalf("key after delete: %v", err)
	}
	if !tt.HasText(m.AiSwitchEmpty()) {
		t.Fatalf("empty state missing; texts %q", tt.Texts())
	}
}

// TestAISwitchShowsPreviousModels: the configuration sheet lists the models
// already configured for the tool (from its saved configurations and from
// the tool's own configuration file) as chips and in the Model field's list,
// and clicking a chip fills the field.
func TestAISwitchShowsPreviousModels(t *testing.T) {
	fakeToolModels(t, map[string][]string{settings.AIToolClaude: {"claude-from-file"}})
	fakeToolConfigured(t, settings.AIToolClaude)
	a, tt := newTestApp(t)
	tt.SetSize(1200, 1400)
	m := locales.In("en")
	s := a.Settings()
	s.AIToolProfiles = []settings.ToolProfile{{ID: "old", Tool: settings.AIToolClaude, Name: "Old", BaseURL: "https://api.anthropic.com", Model: "claude-saved"}}
	if err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	openSwitchPage(t, a, tt)

	mustClick(t, tt, m.AiSwitchAdd())
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText(m.AiSwitchPrevModels()) {
		t.Fatalf("previous models label missing; texts %q", tt.Texts())
	}
	for _, model := range []string{"claude-saved", "claude-from-file"} {
		mustClick(t, tt, model)
		tt.Frame()
		if got := a.aiSwitch.editing.model; got != model {
			t.Fatalf("model %q after clicking %q", got, model)
		}
	}
	// A new model can still be typed into the field.
	_, modelLabel, _ := toolFieldLabels(m, settings.AIToolClaude, "ANTHROPIC_AUTH_TOKEN")
	typeIntoField(t, tt, modelLabel, "claude-new")
	if got := a.aiSwitch.editing.model; got != "claude-new" {
		t.Fatalf("typed model %q", got)
	}

	// Editing a saved configuration shows its own model and the same chips.
	a.aiSwitch.editOpen, a.aiSwitch.editing = false, nil
	tt.Frame()
	pp := a.Settings().AIToolProfiles[0]
	a.openToolProfile(&pp, pp.Tool)
	tt.Advance(time.Second)
	tt.Frame()
	if a.aiSwitch.editing.model != "claude-saved" || !tt.HasText(m.AiSwitchPrevModels()) {
		t.Fatalf("edit sheet model %q; texts %q", a.aiSwitch.editing.model, tt.Texts())
	}
	mustClick(t, tt, "claude-from-file")
	tt.Frame()
	if got := a.aiSwitch.editing.model; got != "claude-from-file" {
		t.Fatalf("edit model %q after clicking chip", got)
	}

	// Another tool does not see Claude Code's models.
	a.aiSwitch.editOpen, a.aiSwitch.editing = false, nil
	tt.Frame()
	a.openToolProfile(nil, settings.AIToolCodex)
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasText(m.AiSwitchPrevModels()) {
		t.Fatalf("Claude Code's models shown for Codex; texts %q", tt.Texts())
	}
}

// TestAISwitchPresetCards: the recommended providers are shown as cards
// with links to their site and key page; configuring one fills its form
// with that provider's settings and saving switches straight to it.
func TestAISwitchPresetCards(t *testing.T) {
	fakeToolModels(t, nil)
	fakeToolConfigured(t, settings.AIToolClaude)
	a, tt := newTestApp(t)
	tt.SetSize(1200, 1600)
	m := locales.In("en")

	var applied settings.ToolProfile
	var appliedKey string
	oldApply := applyToolConfig
	applyToolConfig = func(p settings.ToolProfile, key string) (string, error) {
		applied, appliedKey = p, key
		return toolConfigPath(p.Tool), nil
	}
	t.Cleanup(func() { applyToolConfig = oldApply })

	openSwitchPage(t, a, tt)
	// The main list shows only saved configurations; presets are in the
	// add sheet. Add one via the round add button.
	if tt.HasText("Claude Official") || tt.HasText("OpenRouter") {
		t.Fatalf("presets shown in the main list; texts %q", tt.Texts())
	}
	mustClick(t, tt, m.AiSwitchAdd())
	tt.Advance(time.Second)
	tt.Frame()
	for _, want := range []string{m.AiSwitchRecommended(), "Claude Official", "Kimi For Coding",
		"DeepSeek", "OpenRouter"} {
		if !tt.HasText(want) {
			t.Fatalf("preset %q missing in add sheet; texts %q", want, tt.Texts())
		}
	}
	mustClick(t, tt, "DeepSeek")
	tt.Frame()
	for _, want := range []string{m.AiSwitchWebsite(), m.AiSwitchGetKey()} {
		if !tt.HasText(want) {
			t.Fatalf("preset link %q missing in add sheet; texts %q", want, tt.Texts())
		}
	}
	f := a.aiSwitch.editing
	if f == nil || f.base != "https://api.deepseek.com/anthropic" ||
		f.model != "deepseek-flash" || f.authField != "ANTHROPIC_AUTH_TOKEN" {
		t.Fatalf("preset form %+v", f)
	}
	_, _, keyLabel := toolFieldLabels(m, settings.AIToolClaude, f.authField)
	typeIntoField(t, tt, keyLabel, "sk-preset-test")
	mustClick(t, tt, m.AiSwitchAddAction())
	tt.Frame()
	if a.aiSwitch.editOpen {
		t.Fatalf("sheet stayed open: err %q", a.aiSwitch.editing.err)
	}
	profs := a.Settings().AIToolProfiles
	if len(profs) != 1 || profs[0].ID != "preset-claude-deepseek" || profs[0].Name != "DeepSeek" {
		t.Fatalf("saved profiles %+v", profs)
	}
	// Adding from the sheet saves the provider; switching is a separate
	// action on its row, as in CC-Switch.
	if applied.ID != "" {
		t.Fatalf("unexpected switch on add: %+v", applied)
	}
	if !tt.HasText("DeepSeek") || !tt.HasText(m.AiSwitchApply()) {
		t.Fatalf("saved preset not in list; texts %q", tt.Texts())
	}
	// Switching from its row marks it in use.
	mustClick(t, tt, m.AiSwitchApply())
	tt.Frame()
	if applied.ID != profs[0].ID || appliedKey != "sk-preset-test" {
		t.Fatalf("switch %+v, key %q", applied, appliedKey)
	}
	if got := a.Settings().AIToolActive[settings.AIToolClaude]; got != profs[0].ID {
		t.Fatalf("active %q, want %q", got, profs[0].ID)
	}
	if !tt.HasText(m.AiSwitchActive()) || !tt.HasText(m.AiSwitchApplied("DeepSeek")) {
		t.Fatalf("active mark or toast missing; texts %q", tt.Texts())
	}
}

// TestAISwitchCCSwitchStyle: the page follows CC-Switch's layout - a
// centred capsule selects the installed tools, a round add button opens a
// sheet, and the sheet offers preset capsules before the fields.
func TestAISwitchCCSwitchStyle(t *testing.T) {
	fakeToolModels(t, nil)
	fakeToolConfigured(t, settings.AIToolClaude, settings.AIToolCodex)
	a, tt := newTestApp(t)
	tt.SetSize(1200, 1200)
	m := locales.In("en")
	openSwitchPage(t, a, tt)

	// Both installed tools are segments of one selector.
	for _, name := range []string{"Claude Code", "Codex"} {
		if !tt.HasText(name) {
			t.Fatalf("tool segment %q missing; texts %q", name, tt.Texts())
		}
	}
	// The round add button carries the Add configuration label.
	if !tt.HasText(m.AiSwitchAdd()) {
		t.Fatalf("add button missing; texts %q", tt.Texts())
	}

	// Opening the sheet shows the preset capsules and the hint.
	mustClick(t, tt, m.AiSwitchAdd())
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText(m.AiSwitchAddTitle("Claude Code")) || !tt.HasText(m.AiSwitchPresetHint()) ||
		!tt.HasText(m.AiSwitchCustomOption()) {
		t.Fatalf("add sheet header missing; texts %q", tt.Texts())
	}
	for _, name := range []string{"Claude Official", "Kimi For Coding", "DeepSeek", "OpenRouter"} {
		if !tt.HasText(name) {
			t.Fatalf("preset capsule %q missing; texts %q", name, tt.Texts())
		}
	}
	// Selecting a preset fills its endpoint and switches the icon.
	mustClick(t, tt, "DeepSeek")
	tt.Frame()
	f := a.aiSwitch.editing
	if f == nil || f.name != "DeepSeek" || f.base != "https://api.deepseek.com/anthropic" || f.presetID != "preset-claude-deepseek" {
		t.Fatalf("preset selection form %+v", f)
	}
}

// TestAISwitchConfiguredNotCLI: a tool appears only when its configuration
// file exists. CLI detection is irrelevant here, so OpenCode and Codex with
// a config are shown even if their launcher is not discoverable.
func TestAISwitchConfiguredNotCLI(t *testing.T) {
	fakeToolModels(t, nil)
	fakeToolConfigured(t, settings.AIToolCodex, settings.AIToolOpenCode)
	a, tt := newTestApp(t)
	tt.SetSize(1200, 1200)
	m := locales.In("en")
	openSwitchPage(t, a, tt)

	if !tt.HasText("Codex") || !tt.HasText("OpenCode") {
		t.Fatalf("configured tools missing; texts %q", tt.Texts())
	}
	// Tools without a config have no segment; their config paths never
	// appear (the page description mentions tool names, so check paths).
	for _, tool := range []string{settings.AIToolClaude, settings.AIToolGemini} {
		if tt.HasText(m.AiSwitchConfigFile(aiswitch.Path(tool))) {
			t.Fatalf("unconfigured tool %s shown; texts %q", tool, tt.Texts())
		}
	}
	// The selected tool's config path is that of a configured tool.
	if !tt.HasText(m.AiSwitchConfigFile(aiswitch.Path(settings.AIToolCodex))) {
		t.Fatalf("Codex config path missing; texts %q", tt.Texts())
	}
	// Rescan re-reads the config files; no CLI scan is involved.
	mustClick(t, tt, m.AiACPDetectAgain())
	tt.Frame()
	if a.prefNow() != prefAISwitch {
		t.Fatalf("page changed after rescan: %q", a.prefNow())
	}
}

// TestAISwitchShowsCurrentConfig: the tool's live configuration from its
// own file is shown in the list with its model, even without a saved
// configuration, and can be saved so it can be switched back to later.
func TestAISwitchShowsCurrentConfig(t *testing.T) {
	fakeToolModels(t, nil)
	fakeToolConfigured(t, settings.AIToolClaude)
	cur := settings.ToolProfile{Tool: settings.AIToolClaude, Name: "relay.example", BaseURL: "https://relay.example", Model: "claude-sonnet-5"}
	fakeCurrentConfig(t, cur, "sk-current")
	a, tt := newTestApp(t)
	tt.SetSize(1200, 1200)
	m := locales.In("en")
	openSwitchPage(t, a, tt)

	if !tt.HasText(m.AiSwitchCurrent()) || !tt.HasText("claude-sonnet-5") || !tt.HasText("relay.example") {
		t.Fatalf("current config not shown; texts %q", tt.Texts())
	}
	if tt.HasText(m.AiSwitchEmpty()) {
		t.Fatalf("empty state shown despite a live config; texts %q", tt.Texts())
	}

	// Saving it keeps the live configuration, model and key as a profile.
	mustClick(t, tt, m.AiSwitchSaveCurrent())
	tt.Frame()
	profs := a.Settings().AIToolProfiles
	if len(profs) != 1 || profs[0].Model != "claude-sonnet-5" || profs[0].BaseURL != "https://relay.example" {
		t.Fatalf("saved profiles %+v", profs)
	}
	key, err := a.kc.Get(keychain.ToolKey(profs[0].ID))
	if err != nil || string(key) != "sk-current" {
		t.Fatalf("saved key %q, %v", key, err)
	}
	if got := a.Settings().AIToolActive[settings.AIToolClaude]; got != profs[0].ID {
		t.Fatalf("active %q, want %q", got, profs[0].ID)
	}
	// Once saved it is no longer duplicated as a separate current row.
	if !tt.HasText(m.AiSwitchActive()) {
		t.Fatalf("saved current config not marked in use; texts %q", tt.Texts())
	}
}

// TestAISwitchRendersEachPlatformSeparately: OpenCode's provider map can
// contain several suppliers. CC-Switch draws one card per supplier, each
// with its own endpoint and models, rather than one card holding all of the
// tool's models.
func TestAISwitchRendersEachPlatformSeparately(t *testing.T) {
	fakeToolModels(t, nil)
	fakeToolConfigured(t, settings.AIToolOpenCode)
	old := toolConfigPlatforms
	toolConfigPlatforms = func(tool string) []aiswitch.Platform {
		if tool != settings.AIToolOpenCode {
			return nil
		}
		return []aiswitch.Platform{
			{
				ConfigID: "deepseek", Tool: settings.AIToolOpenCode, Name: "DeepSeek",
				BaseURL: "https://api.deepseek.com/v1", Secret: "sk-deepseek",
				Models: []aiswitch.Model{{ID: "deepseek-chat", Role: "Default"}},
				Entry:  "deepseek", Current: true, Live: true,
			},
			{
				ConfigID: "kimi", Tool: settings.AIToolOpenCode, Name: "Kimi For Coding",
				BaseURL: "https://api.kimi.com/coding/v1", Secret: "sk-kimi",
				Models: []aiswitch.Model{{ID: "kimi-for-coding", Role: "Default"}},
				Entry:  "kimi", Live: true,
			},
		}
	}
	t.Cleanup(func() { toolConfigPlatforms = old })

	a, tt := newTestApp(t)
	tt.SetSize(1200, 1400)
	m := locales.In("en")
	openSwitchPage(t, a, tt)

	for _, want := range []string{
		"DeepSeek", "https://api.deepseek.com/v1", "deepseek-chat",
		"Kimi For Coding", "https://api.kimi.com/coding/v1", "kimi-for-coding",
		m.AiSwitchDefaultBadge(), m.AiSwitchRemoveFromConfig(), m.AiSwitchSetDefault(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("platform card text %q missing; texts %q", want, tt.Texts())
		}
	}
	// Only the default platform has the badge; the other is removable.
	platforms := a.switchPlatforms(settings.AIToolOpenCode)
	if len(platforms) != 2 || !platforms[0].Current || platforms[1].Current {
		t.Fatalf("platforms %+v", platforms)
	}
}

// TestAISwitchModesDifferByTool: additive tools (OpenCode) show the added
// and available sections with add/remove/set-default actions, while switch
// tools (Claude Code) show a single in-use configuration with a Switch
// action. This is CC-Switch's AppSpec::additive difference.
func TestAISwitchModesDifferByTool(t *testing.T) {
	fakeToolModels(t, nil)
	fakeAdditiveWrites(t)
	fakeToolConfigured(t, settings.AIToolClaude, settings.AIToolOpenCode)
	old := toolConfigPlatforms
	toolConfigPlatforms = func(tool string) []aiswitch.Platform {
		if tool != settings.AIToolOpenCode {
			return nil
		}
		return []aiswitch.Platform{{
			ConfigID: "deepseek", Tool: settings.AIToolOpenCode, Name: "DeepSeek",
			BaseURL: "https://api.deepseek.com/v1",
			Models:  []aiswitch.Model{{ID: "deepseek-chat", Role: "Default"}},
			Entry:   "deepseek", Current: true, Live: true,
		}}
	}
	t.Cleanup(func() { toolConfigPlatforms = old })

	a, tt := newTestApp(t)
	tt.SetSize(1200, 1400)
	m := locales.In("en")
	// Additive tools are first in display order (Claude before OpenCode), so
	// start on Claude to see switch mode, then move to OpenCode.
	openSwitchPage(t, a, tt)
	if !tt.HasText(m.AiSwitchModeSwitch()) {
		t.Fatalf("switch mode hint missing; texts %q", tt.Texts())
	}
	if tt.HasText(m.AiSwitchAddedSection(1)) || tt.HasText(m.AiSwitchSetDefault()) {
		t.Fatalf("additive actions shown for a switch tool; texts %q", tt.Texts())
	}

	mustClick(t, tt, "OpenCode")
	tt.Frame()
	if a.aiSwitch.tab != settings.AIToolOpenCode {
		t.Fatalf("tab %q", a.aiSwitch.tab)
	}
	for _, want := range []string{
		m.AiSwitchModeAdditive(), m.AiSwitchDefaultBadge(),
		m.AiSwitchRemoveFromConfig(), m.AiSwitchAvailableSection(0),
	} {
		if !tt.HasText(want) {
			t.Fatalf("additive text %q missing; texts %q", want, tt.Texts())
		}
	}
	if tt.HasText(m.AiSwitchModeSwitch()) {
		t.Fatalf("switch mode hint shown for additive tool; texts %q", tt.Texts())
	}
}

// TestAISwitchAdditiveActions: on an additive tool a saved configuration is
// added to the config without switching the default, a provider can be
// removed, and one can be made the default.
func TestAISwitchAdditiveActions(t *testing.T) {
	fakeToolModels(t, nil)
	fakeToolConfigured(t, settings.AIToolOpenCode)
	a, tt := newTestApp(t)
	tt.SetSize(1200, 1400)
	a.kc.Set(keychain.ToolKey("saved-oc"), []byte("k"))
	st := a.Settings()
	st.AIToolProfiles = []settings.ToolProfile{{
		ID: "saved-oc", Tool: settings.AIToolOpenCode, Name: "Saved Relay",
		BaseURL: "https://relay.example/v1", Model: "relay-model", Entry: "relay",
	}}
	if err := a.ApplySettings(st); err != nil {
		t.Fatal(err)
	}
	old := toolConfigPlatforms
	toolConfigPlatforms = func(tool string) []aiswitch.Platform {
		if tool != settings.AIToolOpenCode {
			return nil
		}
		return []aiswitch.Platform{{
			ConfigID: "deepseek", Tool: settings.AIToolOpenCode, Name: "DeepSeek",
			BaseURL: "https://api.deepseek.com/v1",
			Models:  []aiswitch.Model{{ID: "deepseek-chat", Role: "Default"}},
			Entry:   "deepseek", Current: true, Live: true,
		}}
	}
	t.Cleanup(func() { toolConfigPlatforms = old })

	var added settings.ToolProfile
	var removedTool, removedID string
	var defaulted settings.ToolProfile
	oldAdd, oldRemove, oldDefault := toolAddProvider, toolRemoveProvider, toolSetDefault
	toolAddProvider = func(p settings.ToolProfile, key string) (string, error) {
		added, _ = p, key
		return "", nil
	}
	toolRemoveProvider = func(tool, id string) (string, error) {
		removedTool, removedID = tool, id
		return "", nil
	}
	toolSetDefault = func(p settings.ToolProfile) (string, error) {
		defaulted = p
		return "", nil
	}
	t.Cleanup(func() {
		toolAddProvider, toolRemoveProvider, toolSetDefault = oldAdd, oldRemove, oldDefault
	})

	m := locales.In("en")
	openSwitchPage(t, a, tt)
	if !tt.HasText(m.AiSwitchAddedSection(1)) || !tt.HasText(m.AiSwitchAvailableSection(1)) {
		t.Fatalf("sections missing; texts %q", tt.Texts())
	}

	// Add the saved configuration to the config.
	mustClick(t, tt, m.AiSwitchAddToConfig())
	tt.Frame()
	if added.ID != "saved-oc" || added.Entry != "relay" {
		t.Fatalf("added profile %+v", added)
	}

	// Remove the live provider (not the default-changing action).
	mustClick(t, tt, m.AiSwitchRemoveFromConfig())
	tt.Frame()
	if removedTool != settings.AIToolOpenCode || removedID != "deepseek" {
		t.Fatalf("remove %q %q", removedTool, removedID)
	}

	// Set the saved configuration as the default via the edit sheet's
	// separate action is not exposed; the default badge marks DeepSeek now,
	// so verify the setter through a direct call with the live profile.
	if got := a.switchPlatforms(settings.AIToolOpenCode); len(got) != 2 {
		t.Fatalf("platforms %+v", got)
	}
	live := a.switchPlatforms(settings.AIToolOpenCode)[0]
	a.setPlatformDefault(m, live)
	if defaulted.Entry != "deepseek" {
		t.Fatalf("defaulted %+v", defaulted)
	}
}
