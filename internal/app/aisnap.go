package app

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/zk3151463/sparkterm/internal/snapshots"
	"github.com/zk3151463/sparkterm/locales"
)

// A local assistant turn that changes files leaves a snapshot of the
// originals, so "Roll back AI changes" in the assistant pane puts the
// files back as they were. Snapshots live in the data folder beside the
// settings; a turn that changed nothing leaves none.

// snapshotStore is the store in the data folder, made on first use.
func (a *App) snapshotStore() *snapshots.Store {
	if a.p.DataDir == "" {
		return nil
	}
	a.snapMu.Lock()
	defer a.snapMu.Unlock()
	if a.snapStore == nil {
		a.snapStore = snapshots.New(filepath.Join(a.p.DataDir, "snapshots"))
	}
	return a.snapStore
}

// beginAISnapshot starts the snapshot of the turn about to run, on the UI
// thread. Only a local assistant's file tools are captured; a remote or
// terminal turn changes no local file here.
func (a *App) beginAISnapshot(c *conn) {
	if c == nil || c.ai == nil {
		return
	}
	if _, ok := c.ai.tools.(*localTools); !ok {
		return
	}
	st := a.snapshotStore()
	if st == nil {
		return
	}
	b, err := st.Begin(c.ai.task, a.localCwd(c))
	if err != nil {
		return
	}
	a.snapMu.Lock()
	if a.snapBuilds == nil {
		a.snapBuilds = map[int]*snapshots.Builder{}
	}
	if old := a.snapBuilds[c.id]; old != nil {
		old.Discard()
	}
	a.snapBuilds[c.id] = b
	a.snapMu.Unlock()
}

// captureAISnapshot records path as it is before the turn changes it. It
// runs on the turn's goroutine; a turn with no snapshot does nothing.
func (a *App) captureAISnapshot(id int, path string) {
	a.snapMu.Lock()
	b := a.snapBuilds[id]
	a.snapMu.Unlock()
	if b == nil {
		return
	}
	_ = b.Capture(path)
}

// commitAISnapshot writes the turn's snapshot when it captured at least
// one file. It runs on the turn's goroutine, before onAIDone.
func (a *App) commitAISnapshot(id int) {
	a.snapMu.Lock()
	b := a.snapBuilds[id]
	delete(a.snapBuilds, id)
	a.snapMu.Unlock()
	if b == nil {
		return
	}
	snap, err := b.Commit()
	if err != nil || snap == nil {
		return
	}
	a.post(func() { a.setPaneSnapshot(id, snap.ID) })
}

// sameRoot reports whether two directories name the same place.
func sameRoot(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// setPaneSnapshot records the newest snapshot of a pane and the cached
// "can roll back" answer the header reads. An empty id forgets it.
func (a *App) setPaneSnapshot(id int, snapID string) {
	a.snapMu.Lock()
	defer a.snapMu.Unlock()
	if a.snapLast == nil {
		a.snapLast = map[int]string{}
	}
	if a.snapAvail == nil {
		a.snapAvail = map[int]bool{}
	}
	if a.snapChecked == nil {
		a.snapChecked = map[int]bool{}
	}
	if snapID == "" {
		delete(a.snapLast, id)
	} else {
		a.snapLast[id] = snapID
	}
	a.snapAvail[id], a.snapChecked[id] = snapID != "", true
}

// paneSnapshot is the snapshot panes c rolls back to: its own newest one,
// else the newest one of a turn in the pane's working directory that no
// other pane claims (after a restart, when the pane's own last snapshot is
// no longer known). It runs on the UI thread, since it reads the linked
// terminal's directory.
func (a *App) paneSnapshot(c *conn) *snapshots.Snapshot {
	st := a.snapshotStore()
	if st == nil || c == nil {
		return nil
	}
	a.snapMu.Lock()
	last := a.snapLast[c.id]
	a.snapMu.Unlock()
	list, err := st.List()
	if err != nil || len(list) == 0 {
		return nil
	}
	if last != "" {
		for i := range list {
			if list[i].ID == last {
				return &list[i]
			}
		}
		// Pruned or removed elsewhere: forget it and match by directory.
		a.snapMu.Lock()
		if a.snapLast[c.id] == last {
			delete(a.snapLast, c.id)
		}
		a.snapMu.Unlock()
	}
	root := a.localCwd(c)
	if root == "" {
		return nil
	}
	claimed := map[string]bool{}
	a.snapMu.Lock()
	for pid, sid := range a.snapLast {
		if pid != c.id && sid != "" {
			claimed[sid] = true
		}
	}
	a.snapMu.Unlock()
	for i := range list {
		if claimed[list[i].ID] {
			continue
		}
		if sameRoot(list[i].Root, root) {
			return &list[i]
		}
	}
	return nil
}

// canRollbackAI reports whether pane id has a snapshot to roll back to.
// The answer is cached per pane: the UI asks on every frame.
func (a *App) canRollbackAI(id int) bool {
	a.snapMu.Lock()
	if a.snapChecked[id] {
		v := a.snapAvail[id]
		a.snapMu.Unlock()
		return v
	}
	a.snapMu.Unlock()
	avail := a.paneSnapshot(a.conns[id]) != nil
	a.snapMu.Lock()
	if a.snapAvail == nil {
		a.snapAvail = map[int]bool{}
	}
	if a.snapChecked == nil {
		a.snapChecked = map[int]bool{}
	}
	a.snapAvail[id], a.snapChecked[id] = avail, true
	a.snapMu.Unlock()
	return avail
}

// RollbackLastAI puts the files of pane id's newest snapshot back as they
// were: a file the turn changed gets its original content, a file it
// created is removed. The result shows in the pane's timeline.
func (a *App) RollbackLastAI(id int) {
	c := a.conns[id]
	if c == nil || c.ai == nil || c.ai.running {
		return
	}
	m := locales.In(i18n.Locale())
	st := a.snapshotStore()
	snap := a.paneSnapshot(c)
	if st == nil || snap == nil {
		a.setPaneSnapshot(id, "")
		c.ai.items = append(c.ai.items, aiItem{kind: "sys", text: m.AiRollbackNone()})
		return
	}
	res, err := st.Restore(snap.ID)
	if err != nil {
		c.ai.items = append(c.ai.items, aiItem{kind: "err", text: m.AiRollbackFailed()})
		return
	}
	// The snapshot has been applied: the next rollback steps back one turn.
	_ = st.Remove(snap.ID)
	a.snapMu.Lock()
	if a.snapLast[id] == snap.ID {
		delete(a.snapLast, id)
	}
	a.snapMu.Unlock()
	next := ""
	if s := a.paneSnapshot(c); s != nil {
		next = s.ID
	}
	a.setPaneSnapshot(id, next)
	c.ai.items = append(c.ai.items, aiItem{kind: "sys", text: m.AiRollbackDone(res.Restored, res.Removed)})
	if !c.ai.running && a.unlocked() {
		_ = a.saveChat(c)
	}
}
