// SparkTerm is a native local terminal with an AI assistant: tabs and
// split panes of shells drawn by its own VT engine.
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/zk3151463/sparkterm/internal/app"
	"github.com/zk3151463/sparkterm/internal/awake"
	"github.com/zk3151463/sparkterm/internal/gtkfix"
	"github.com/zk3151463/sparkterm/internal/keychain"
	"github.com/zk3151463/sparkterm/internal/launch"
	"github.com/zk3151463/sparkterm/internal/macfix"
	"github.com/zk3151463/sparkterm/internal/netwatch"
	"github.com/zk3151463/sparkterm/internal/portable"
	"github.com/zk3151463/sparkterm/internal/settings"
	"github.com/zk3151463/sparkterm/internal/theme"
	"github.com/zk3151463/sparkterm/internal/updater"
)

func themeSource(m theme.Mode) mygo.ThemeSource {
	switch m {
	case theme.Light:
		return mygo.ThemeLight
	case theme.Dark:
		return mygo.ThemeDark
	}
	return mygo.ThemeSystem
}

// appIdentifier is the stable credential service and canonical data scope.
// Development and bare `go run` builds use the same identifier so they open
// the packaged app's data with the same master key instead of presenting an
// unlock error.
const appIdentifier = "com.manke.sparkterm"

// legacyScopes are the older AAD scopes written when the scope followed the
// build's display name (installed app, mygo dev, go run).
var legacyScopes = []string{"SparkTerm", "SparkTerm Dev", "sparkterm"}

// platform is the app's hooks into MyGo.
func platform() app.Platform {
	return app.Platform{
		Post:           postUI,
		ResolveStorage: storagePaths,
		Version:        mygo.App.Version(),
		Storage:        storage,
		CacheDir:       cacheDir,
		Secrets:        keychain.System{Primary: appIdentifier, Services: []string{appIdentifier + ".dev"}},
		// MyGo's native updater plugin (mygo.Use in main) checks the
		// releases of the repository in mygo.json (updates.github) and
		// verifies their signatures with updates.publicKey.
		Updates:   updater.MygoBackend{},
		SetTheme:  func(m theme.Mode) { mygo.Theme.SetSource(themeSource(m)) },
		SetLocale: mygo.App.SetLocale,
		OpenPath:  mygo.Shell.OpenPath,
		CopySecret: func(text string) error {
			return mygo.Clipboard.Write(transfer.TextData(text), mygo.ClipboardOptions{Concealed: true})
		},
		PickFile: func(title string) (string, error) {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: title, ShowHiddenFiles: true})
			if err != nil || len(paths) == 0 {
				return "", err
			}
			return paths[0], nil
		},
		PickFiles: func(title string) ([]string, error) {
			return mygo.Dialog.Open(mygo.OpenDialogOptions{Title: title, Multiple: true, ShowHiddenFiles: true})
		},
		SaveFile: func(title, path string) (string, error) {
			return mygo.Dialog.Save(mygo.SaveDialogOptions{Title: title, DefaultPath: path, CreateDirectories: true})
		},
		PickFolder: func(title, start string) (string, error) {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: title, DefaultPath: start, Directory: true, CreateDirectories: true, ShowHiddenFiles: true})
			if err != nil || len(paths) == 0 {
				return "", err
			}
			return paths[0], nil
		},
		OpenWith:     openWith,
		OpenWindow:   openWindow,
		WatchNetwork: netwatch.Watch,
		Awake:        awake.System(),
		// SSH, RDP and SFTP are available, and a fresh install starts with
		// no pane open: the user chooses what to open.
		LocalOnly:               false,
		OpenLocalOnStartDefault: false,
	}
}

// storage is where the data of this copy may move, nil where it cannot;
// cacheDir is where a portable copy copies the files it opens in other
// apps. setupStorage sets them before the app runs.
var (
	storage  *app.Storage
	cacheDir string
)

// setupStorage keeps the data of a portable copy beside its executable,
// in place of the user's application data, after making the move the
// last launch asked for (portable.Apply).
func setupStorage() {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" || os.Getenv("SPARKTERM_DATA_DIR") != "" {
		return
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	config, cerr := os.UserConfigDir()
	if err != nil || cerr != nil {
		return
	}
	dir, appData := filepath.Dir(exe), filepath.Join(config, mygo.App.Name())
	// The copy that asked quits as this one starts: wait for its lock.
	moveErr := portable.Apply(dir, appData, 15*time.Second)
	if moveErr != nil {
		log.Printf("sparkterm: data move failed: %v", moveErr)
	}
	here := portable.Active(runtime.GOOS, dir)
	if here {
		d := portable.Path(dir)
		mygo.App.SetPath(mygo.PathUserData, d)
		mygo.App.SetPath(mygo.PathCache, filepath.Join(d, "cache"))
		mygo.App.SetPath(mygo.PathLogs, filepath.Join(d, "logs"))
		cacheDir = filepath.Join(d, "cache", "open")
	}
	if !portable.Supported(runtime.GOOS, dir) {
		return
	}
	storage = &app.Storage{Portable: here, PortableDir: portable.Path(dir), AppDataDir: appData, MoveErr: moveErr,
		Move: func() error {
			if err := portable.Request(dir, !here); err != nil {
				return err
			}
			relaunch()
			return nil
		}}
}

func relaunch() { mygo.App.Relaunch(launch.RelaunchFlag) }

// updateChoices reads the update settings the app saved: the interval
// between automatic checks and whether automatic checks are on. The
// updater plugin takes them once, when it is used at launch; the app
// applies later changes with SetAutomaticChecks and on the next start for
// the interval. A missing or unreadable settings file keeps the defaults.
func updateChoices() (time.Duration, bool) {
	def := settings.Default()
	dir, err := storagePaths()
	if err != nil || dir.DataDir == "" {
		return time.Duration(def.UpdateIntervalHours) * time.Hour, def.CheckUpdates
	}
	s, err := settings.Load(filepath.Join(dir.DataDir, "settings.json"))
	if err != nil {
		return time.Duration(def.UpdateIntervalHours) * time.Hour, def.CheckUpdates
	}
	return time.Duration(s.UpdateIntervalHours) * time.Hour, s.CheckUpdates
}

func storagePaths() (app.StoragePaths, error) {
	canonical, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return app.StoragePaths{}, err
	}
	dir := os.Getenv("SPARKTERM_DATA_DIR")
	if dir == "" {
		dir = canonical
	}
	return app.StoragePaths{DataDir: dir, LockPath: filepath.Join(canonical, "secrets.lock"), Scope: appIdentifier, FallbackScopes: legacyScopes}, nil
}

// windowVibrancy is the material behind the window: the sidebar material
// on macOS only (on Windows a material window loses its menu bar, and
// Linux has none).
func windowVibrancy() mygo.Vibrancy {
	if runtime.GOOS == "darwin" {
		return mygo.VibrancySidebar
	}
	return mygo.VibrancyNone
}

// ownWindowButtons says the app draws the window's buttons in its title
// bar: on Linux and Windows. macOS keeps its traffic lights.
func ownWindowButtons() bool { return runtime.GOOS != "darwin" }

// appMenu is MyGo's default menu bar (macOS) with Close Window on ⇧⌘W:
// ⌘W closes the focused pane, as in Terminal, and the menu would take it
// before the window does. The View menu leaves out the page's items
// (reload and zoom): a window of native UI has no page, so they do
// nothing, yet the menu would take ⌘R (reconnect) and ⌘=, ⌘- and ⌘0 (the
// app's zoom) before the window does.
func appMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Role: mygo.RoleFileMenu, Submenu: []*mygo.MenuItem{{Role: mygo.RoleClose, Accelerator: "CmdOrCtrl+Shift+W"}}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu, Submenu: []*mygo.MenuItem{{Role: mygo.RoleToggleDevTools}, mygo.Separator(), {Role: mygo.RoleToggleFullScreen}}},
		{Role: mygo.RoleWindowMenu},
	})
}

// allowMultipleInstances keeps production builds single-instance: a second
// launch hands its command line to the running copy. Development builds may
// run side by side, so two copies can be tested against one credential store.
func allowMultipleInstances() bool { return mygo.IsDev() }

func main() {
	if !allowMultipleInstances() && !mygo.App.RequestSingleInstanceLock() {
		return
	}
	wd, _ := os.Getwd()
	launchDir := launch.Dir(os.Args[1:], wd)
	// MyGo's updater relaunches with the current arguments by default.
	// The command line belongs to this launch and has now been consumed.
	os.Args = os.Args[:1]
	setupStorage()
	// The updater's interval is read once, at launch: a change in the
	// settings applies on the next start.
	updateInterval, updateAuto := updateChoices()
	mygo.Use(updater.Plugin(updateInterval, updateAuto))
	if runtime.GOOS == "darwin" {
		mygo.App.SetMenu(appMenu())
	}
	var a *app.App
	var d *desktop
	// MyGo delivers both open callbacks on the main thread. Hold only
	// the directories that arrive before there is an App to receive them.
	var earlyLaunchDirs []string
	openLaunchDir := func(dir string) {
		if a == nil {
			if dir != "" {
				earlyLaunchDirs = append(earlyLaunchDirs, dir)
			}
			return
		}
		a.SetLaunchDir(dir)
		if d != nil {
			d.show()
		}
	}
	mygo.App.WhenReady(func() {
		// Linux: size the window buttons' bar to its buttons, and keep text
		// in its color with cairo before 1.17.8 (see gtkfix).
		gtkfix.Apply()
		gtkfix.TextColor()
		// Startup failures are presented with safe, localized diagnostics in the UI.
		p := platform()
		p.SetTrayIcon = func(style string) error { return d.setTrayIcon(style) }
		p.SetRememberLayout = changeRememberLayout
		p.Notify = showNotification
		p.Relaunch = relaunch
		p.MainWindowBackground = func() bool {
			return d != nil && (!mygo.App.IsActive() || !d.window.IsFocused() || !d.window.IsVisible() || d.window.IsMinimized())
		}
		p.ActivateMainWindow = func() {
			d.show()
			d.window.Focus()
		}
		p.MainWindowPosition = func() (x, y int) {
			mygo.RunOnMain(func() { x, y = d.window.Position() })
			return x, y
		}
		a, _ = app.New(p)
		a.SetLaunchDir(launchDir)
		for _, dir := range earlyLaunchDirs {
			a.SetLaunchDir(dir)
		}
		earlyLaunchDirs = nil
		installWindowStates(a)
		mygo.App.OnQuit(a.Close)
		prepareWindowState("main")
		opts := mygo.WindowOptions{
			Title:           "SparkTerm",
			Width:           1200,
			Height:          760,
			MinWidth:        820,
			MinHeight:       520,
			StateKey:        "main",
			BackgroundColor: "light-dark(#EDEDF0,#28282A)",
			// Native UI only: no web view anywhere in SparkTerm.
			Content: ui.View(a.View),
		}
		applyWorkspaceChrome(&opts, windowFrameless())
		w := mygo.NewWindow(opts)
		rememberWindow(w, "main")
		// macOS: right clicks over the title bar reach the tabs (see macfix),
		// once the window has made MyGo's view class.
		macfix.TitleBarClicks()
		d = newDesktop(a, w)
		a.Start()
		mygo.App.OnDidResignActive(a.NotifyPendingApprovals)
		w.OnBlur(a.NotifyPendingApprovals)
		w.OnHide(a.NotifyPendingApprovals)
		w.OnMinimize(func() {
			a.SetMinimized(true)
			a.NotifyPendingApprovals()
		})
		w.OnRestore(func() { a.SetMinimized(false) })
		if ownWindowButtons() {
			// Off the frame that clicked them: closing the window there
			// would take it down under the view.
			a.SetWindow(app.WindowControls{
				Minimize:   func() { go w.Minimize() },
				Maximize:   func() { go w.Maximize() },
				Unmaximize: func() { go w.Unmaximize() },
				Close:      func() { go w.Close() },
			})
			a.SetMaximized(w.IsMaximized())
			w.OnMaximize(func() { a.SetMaximized(true) })
			w.OnUnmaximize(func() { a.SetMaximized(false) })
		}
	})
	mygo.App.OnOpenFile(openLaunchDir)
	mygo.App.OnSecondInstance(func(args []string, wd string) {
		openLaunchDir(launch.Dir(args, wd))
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func showNotification(ctx context.Context, note app.Notification) (func(), error) {
	n := mygo.NewNotification(mygo.NotificationOptions{ID: note.ID, Title: note.Title, Body: note.Body})
	if note.OnClick != nil {
		n.OnClick(note.OnClick)
	}
	if err := n.ShowContext(ctx); err != nil {
		// Remove the request from the native authorization queue, too.
		if ctx.Err() != nil {
			n.Close()
		}
		if errors.Is(err, mygo.ErrNotificationsDenied) {
			return nil, app.ErrNotificationsDenied
		}
		return nil, err
	}
	return n.Close, nil
}
