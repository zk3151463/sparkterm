package app

import (
	"github.com/zk3151463/sparkterm/internal/icons"
	"github.com/zk3151463/sparkterm/internal/layout"
	"github.com/zk3151463/sparkterm/locales"
)

// This file keeps the local build's creation actions. The left sidebar is
// gone: these entries are used by the "+" after the tabs and by the
// command palette, while the title bar offers direct shell and AI buttons.

// localEntries are the entries of the local build's "+": a shell for
// every installed shell, the saved profiles, and the AI assistant.
func (a *App) localEntries(m locales.Messages) []menuEntry {
	out := []menuEntry{a.localEntry(m)}
	out = append(out, menuEntry{Icon: icons.LocalShell, Label: m.NewLocalTerminal(), Do: func() { a.openProfileForm(nil, "") }})
	for _, sh := range a.shells {
		if sh.ID == a.shell(localID).ID {
			continue
		}
		id := sh.ID
		out = append(out, menuEntry{Icon: icons.LocalShell, Label: m.LocalTerminalWith(sh.Name), Do: func() { a.openLocal(m, id, false) }})
	}
	out = append(out, a.profileEntries()...)
	return append(out, menuEntry{Icon: icons.Robot, Label: m.OpenAI(), Do: a.openLocalAI})
}

// profileEntries are the saved profiles as menu entries; none when the user
// has saved none.
func (a *App) profileEntries() []menuEntry {
	out := make([]menuEntry, 0, len(a.settings.Profiles))
	for _, p := range a.settings.Profiles {
		id := p.ID
		out = append(out, menuEntry{Icon: icons.Folder, Label: profileLabel(p), Do: func() {
			if _, err := a.OpenProfile(id); err != nil {
				a.toastError(locales.In("en").ErrGeneric(err.Error()))
			}
		}})
	}
	return out
}

// openLocalAI opens a terminal on this computer and an assistant beside
// it, so the assistant can type commands into that terminal.
func (a *App) openLocalAI() {
	// Reuse the terminal already in focus when there is one, so the
	// assistant types into the shell the user is looking at.
	if c := a.focused(); c == nil || c.kind != layout.Terminal || !isLocal(c.host.ID) {
		if _, err := a.OpenLocalTerminal(); err != nil {
			return
		}
	}
	a.OpenAIBeside()
}
