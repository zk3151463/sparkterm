package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/zk3151463/sparkterm/internal/settings"
	"github.com/zk3151463/sparkterm/internal/theme"
)

func TestThemeSource(t *testing.T) {
	for m, want := range map[theme.Mode]mygo.ThemeSource{theme.Auto: mygo.ThemeSystem, theme.Light: mygo.ThemeLight, theme.Dark: mygo.ThemeDark} {
		if got := themeSource(m); got != want {
			t.Errorf("themeSource(%q) = %q, want %q", m, got, want)
		}
	}
}

func TestPlatformExposesRemoteFeaturesWithNoTerminalOnStart(t *testing.T) {
	p := platform()
	if p.LocalOnly {
		t.Fatal("SSH/RDP/SFTP are still hidden by LocalOnly")
	}
	if p.OpenLocalOnStartDefault {
		t.Fatal("a fresh install opens a terminal by default")
	}
	if p.Updates == nil {
		t.Fatal("the in-app updater is not connected")
	}
}

// TestUpdateChoices: the updater plugin reads the interval and automatic
// checks from the saved settings at launch; without a settings file the
// defaults apply.
func TestUpdateChoices(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SPARKTERM_DATA_DIR", dir)
	def := settings.Default()
	if iv, auto := updateChoices(); iv != time.Duration(def.UpdateIntervalHours)*time.Hour || auto != def.CheckUpdates {
		t.Fatalf("defaults: %v %v", iv, auto)
	}
	s := settings.Default()
	s.UpdateIntervalHours = 6
	s.CheckUpdates = false
	if err := settings.Save(filepath.Join(dir, "settings.json"), s); err != nil {
		t.Fatal(err)
	}
	if iv, auto := updateChoices(); iv != 6*time.Hour || auto {
		t.Fatalf("saved settings: %v %v", iv, auto)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if iv, auto := updateChoices(); iv != time.Duration(def.UpdateIntervalHours)*time.Hour || auto != def.CheckUpdates {
		t.Fatalf("unreadable settings: %v %v", iv, auto)
	}
}

// TestAppMenuLeavesAppShortcuts verifies that the macOS menu bar takes none
// of the window's shortcuts the menu would otherwise get first: ⌘W (close
// pane), ⌘R (reconnect) and ⌘=, ⌘- and ⌘0 (zoom). The menu bar is set on
// macOS only, and its roles expand to other platforms' items elsewhere.
func TestAppMenuLeavesAppShortcuts(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the app menu is set on macOS only")
	}
	taken := map[string]bool{"CmdOrCtrl+W": true, "CmdOrCtrl+R": true, "CmdOrCtrl+Plus": true, "CmdOrCtrl+=": true, "CmdOrCtrl+-": true, "CmdOrCtrl+0": true}
	var walk func([]*mygo.MenuItem)
	walk = func(items []*mygo.MenuItem) {
		for _, it := range items {
			if taken[it.Accelerator] {
				t.Errorf("menu item %q (role %q) takes %s", it.Label, it.Role, it.Accelerator)
			}
			walk(it.Submenu)
		}
	}
	walk(appMenu().Items())
}

// TestSingleInstanceOnlyInProduction: development builds may run two copies
// side by side; production builds (mygo build sets mygo.production=1, or
// MYGO_ENV=production) keep the single-instance lock.
func TestSingleInstanceOnlyInProduction(t *testing.T) {
	t.Setenv("MYGO_ENV", "")
	if got, want := allowMultipleInstances(), mygo.IsDev(); got != want {
		t.Fatalf("allowMultipleInstances() = %v, want %v", got, want)
	}
	t.Setenv("MYGO_ENV", "production")
	if allowMultipleInstances() {
		t.Fatal("production builds must keep the single-instance lock")
	}
}
