package app

import (
	"context"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/zk3151463/sparkterm/internal/ai/acp/detect"
	"github.com/zk3151463/sparkterm/internal/aiswitch"
	"github.com/zk3151463/sparkterm/internal/settings"
	"github.com/zk3151463/sparkterm/locales"
)

// aiToolsList is a scan result listing every catalog agent: those in
// overrides as given, the rest installed.
func aiToolsList(overrides ...detect.Agent) []detect.Agent {
	byID := map[string]detect.Agent{}
	for _, ag := range overrides {
		byID[ag.ID] = ag
	}
	var out []detect.Agent
	for _, e := range detect.Catalog() {
		if ag, ok := byID[e.ID]; ok {
			out = append(out, ag)
			continue
		}
		out = append(out, detect.Agent{ID: e.ID, Name: e.Name, Command: "/opt/" + e.ID, Version: "1.0.0"})
	}
	return out
}

// TestAIToolsPageInstallsTool: the AI tools page lists every catalog tool,
// shows which are missing, and installs one with a click, then rescans and
// shows it installed.
func TestAIToolsPageInstallsTool(t *testing.T) {
	installed := detect.Agent{ID: "opencode", Name: "OpenCode", Type: "custom",
		Command: "/usr/local/bin/opencode", Args: []string{"acp"}, Version: "0.9.1"}
	scans := new(atomic.Int32)
	old := scanACPAgents
	scanACPAgents = func(_ context.Context, refresh bool) []detect.Agent {
		if scans.Add(1) == 1 {
			return aiToolsList(testOpencode)
		}
		return aiToolsList(installed)
	}
	t.Cleanup(func() { scanACPAgents = old })
	ids := fakeACPInstall(t, nil)
	a, tt := newTestApp(t)
	m := locales.In("en")
	a.openSettings(prefAITools)
	tt.Frame()
	waitFor(t, tt, "tools listed", func() bool { return !a.aiTools.scanning && a.aiTools.scanned })
	tt.Frame()
	for _, name := range []string{"Claude Code", "Codex", "OpenCode"} {
		mustFind(t, tt, name)
	}
	if !tt.HasText(m.AiACPInstallPkg("opencode-ai")) || !tt.HasText(m.AiACPNotInstalled()) {
		t.Fatalf("installable tool not shown as such: %q", tt.Texts())
	}
	mustClick(t, tt, m.AiACPInstall())
	waitFor(t, tt, "install and rescan", func() bool {
		return scans.Load() >= 2 && !a.aiTools.scanning && a.aiTools.scanned
	})
	if !reflect.DeepEqual(*ids, []string{"opencode"}) {
		t.Fatalf("installed %v", *ids)
	}
	tt.Frame()
	if !tt.HasText("0.9.1") || !tt.HasText(m.AiToolsInstalled()) {
		t.Fatalf("installed tool not shown as installed: %q", tt.Texts())
	}
}

func TestAIToolsPageInstallFailure(t *testing.T) {
	fakeACPScan(t, aiToolsList(testOpencode)...)
	fakeACPInstall(t, context.DeadlineExceeded)
	a, tt := newTestApp(t)
	m := locales.In("en")
	a.openSettings(prefAITools)
	tt.Frame()
	waitFor(t, tt, "tools listed", func() bool { return !a.aiTools.scanning && a.aiTools.scanned })
	tt.Frame()
	mustClick(t, tt, m.AiACPInstall())
	waitFor(t, tt, "failed install", func() bool {
		return !a.aiTools.installing["opencode"] && a.aiTools.installErr["opencode"] != nil
	})
	tt.Frame()
	if !tt.HasText(context.DeadlineExceeded.Error()) {
		t.Fatalf("failure not shown: %q", tt.Texts())
	}
}

func TestAIToolsPageNeedsNpm(t *testing.T) {
	fakeACPScan(t, aiToolsList(testOpencode)...)
	fakeACPInstall(t, detect.ErrNoNpm)
	a, tt := newTestApp(t)
	m := locales.In("en")
	a.openSettings(prefAITools)
	tt.Frame()
	waitFor(t, tt, "tools listed", func() bool { return !a.aiTools.scanning && a.aiTools.scanned })
	tt.Frame()
	mustClick(t, tt, m.AiACPInstall())
	waitFor(t, tt, "npm missing", func() bool {
		return !a.aiTools.installing["opencode"] && a.aiTools.installErr["opencode"] != nil
	})
	tt.Frame()
	if !tt.HasText(m.AiToolsNeedNpm()) {
		t.Fatalf("npm message not shown: %q", tt.Texts())
	}
}

// TestAIToolsReachedFromAISettings: the AI settings page's Manage button
// opens the AI tools page.
func TestAIToolsReachedFromAISettings(t *testing.T) {
	fakeACPScan(t)
	a, tt := newTestApp(t)
	m := locales.In("en")
	a.openSettings(prefAI)
	tt.Frame()
	mustClick(t, tt, m.AiToolsOpen())
	tt.Frame()
	if a.prefNow() != prefAITools {
		t.Fatalf("page %q, want %q", a.prefNow(), prefAITools)
	}
}

// TestAIToolsConfigShortcut: an installed tool that can switch models has a
// shortcut to the model switching page on its row; tools that cannot switch
// models do not.
func TestAIToolsConfigShortcut(t *testing.T) {
	fakeACPScan(t, aiToolsList()...)
	// Which tools the model switching page shows depends on the computer's
	// configuration files; pin them so the test does not depend on the
	// machine it runs on.
	fakeToolConfigured(t, settings.AIToolClaude, settings.AIToolCodex, settings.AIToolOpenCode, settings.AIToolGemini)
	a, tt := newTestApp(t)
	tt.SetSize(1200, 1800)
	m := locales.In("en")
	a.openSettings(prefAITools)
	tt.Frame()
	waitFor(t, tt, "tools listed", func() bool { return !a.aiTools.scanning && a.aiTools.scanned })
	tt.Frame()
	for _, name := range []string{"Claude Code", "Codex", "OpenCode", "Gemini CLI"} {
		if !tt.HasText(m.AiSwitchConfigure(name)) {
			t.Fatalf("no shortcut for %s; texts %q", name, tt.Texts())
		}
	}
	if tt.HasText(m.AiSwitchConfigure("Grok")) {
		t.Fatal("shortcut shown for a tool without model switching")
	}
	mustClick(t, tt, m.AiSwitchConfigure("OpenCode"))
	tt.Frame()
	if a.prefNow() != prefAISwitch {
		t.Fatalf("page %q, want %q", a.prefNow(), prefAISwitch)
	}
	waitFor(t, tt, "installed tools detected", func() bool {
		return a.aiSwitch != nil && a.aiSwitch.scanned && !a.aiSwitch.scanning
	})
	tt.Frame()
	if !tt.HasText(m.AiSwitchConfigFile(aiswitch.Path(settings.AIToolOpenCode))) {
		t.Fatalf("OpenCode block missing; texts %q", tt.Texts())
	}
}
