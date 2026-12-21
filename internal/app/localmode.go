package app

import (
	"github.com/zk3151463/sparkterm/locales"
)

// This file holds the small filters that turn the full application into a
// local terminal with AI. No remote code is removed: the interface simply
// never offers a host, a transfer or a network setting in this mode.

// localPaletteHidden are the commands that only make sense on a server.
// Opening a files pane is not one of them: on this computer it browses the
// local files beside the terminal.
var localPaletteHidden = map[string]bool{
	actQuickConnect: true,
	actReconnect:    true,
	actSendBreak:    true,
}

// actionHidden reports whether an action with a shortcut must not run or be
// offered in this build: the local terminal has no server to act on.
func (a *App) actionHidden(id string) bool {
	return a.localOnly && localPaletteHidden[id]
}

// localPrefHidden are the settings pages that need a server.
var localPrefHidden = map[prefPage]bool{
	prefFiles:       true,
	prefCredentials: true,
	prefProxies:     true,
	prefKnownHosts:  true,
	prefMigration:   true,
	prefBackup:      true,
}

// prefAllowed reports whether page p belongs in this build's settings.
func (a *App) prefAllowed(p prefPage) bool {
	return !a.localOnly || !localPrefHidden[p]
}

// visiblePrefGroups is prefGroups without the pages that need a server.
func (a *App) visiblePrefGroups(m locales.Messages) []prefGroup {
	all := prefGroups(m)
	if !a.localOnly {
		return all
	}
	out := make([]prefGroup, 0, len(all))
	for _, g := range all {
		items := make([]prefItem, 0, len(g.items))
		for _, it := range g.items {
			if a.prefAllowed(it.page) {
				items = append(items, it)
			}
		}
		if len(items) > 0 {
			g.items = items
			out = append(out, g)
		}
	}
	return out
}

// prefMatches is settingsMatches without the pages that need a server.
func (a *App) prefMatches(m locales.Messages, q string) []settingHits {
	hits := a.settingsMatches(m, q)
	if !a.localOnly {
		return hits
	}
	out := make([]settingHits, 0, len(hits))
	for _, h := range hits {
		if a.prefAllowed(h.item.page) {
			out = append(out, h)
		}
	}
	return out
}
