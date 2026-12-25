package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zk3151463/sparkterm/internal/ai/agent"
	"github.com/zk3151463/sparkterm/internal/ai/llm"
	"github.com/zk3151463/sparkterm/internal/snapshots"
)

// TestLocalAIRollback: a local assistant turn that changes a file keeps
// the original as a snapshot, and RollbackLastAI puts the changed file
// back, removes a file the turn created, and consumes the snapshot.
func TestLocalAIRollback(t *testing.T) {
	a, tt := newTestApp(t)
	work := t.TempDir()
	changed := filepath.Join(work, "a.txt")
	created := filepath.Join(work, "b.txt")
	if err := os.WriteFile(changed, []byte("before\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	consentHost(t, a, localID)
	s := a.Settings()
	s.AIDefaultMode = "full"
	if err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	call := func(id, path, content string) llm.ToolCall {
		args, err := json.Marshal(map[string]string{"path": path, "content": content, "reason": "edit"})
		if err != nil {
			t.Fatal(err)
		}
		return llm.ToolCall{ID: id, Name: "write_file", Arguments: string(args)}
	}
	a.newModel = func(*conn) agent.Streamer {
		return &replyModel{replies: []llm.Message{{
			Role: "assistant",
			ToolCalls: []llm.ToolCall{
				call("c1", changed, "after\n"),
				call("c2", created, "new\n"),
			},
		}}}
	}
	id, err := a.OpenAI(localID, openAt{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	c := a.conns[id]
	a.SendAI(id, "edit the files")
	waitFor(t, tt, "turn done", func() bool { return !c.ai.running && paneHas(a, id, "done") })
	if got, err := os.ReadFile(changed); err != nil || string(got) != "after\n" {
		t.Fatalf("changed file %q, %v", got, err)
	}
	if _, err := os.Stat(created); err != nil {
		t.Fatalf("created file missing: %v", err)
	}
	waitFor(t, tt, "snapshot available", func() bool { return a.canRollbackAI(id) })

	a.RollbackLastAI(id)
	tt.Frame()
	if got, err := os.ReadFile(changed); err != nil || string(got) != "before\n" {
		t.Fatalf("rolled back file %q, %v", got, err)
	}
	if _, err := os.Stat(created); !os.IsNotExist(err) {
		t.Fatalf("created file still there: %v", err)
	}
	if a.canRollbackAI(id) {
		t.Fatal("rollback left a snapshot available")
	}
	found := false
	for _, it := range c.ai.items {
		if it.kind == "sys" && strings.Contains(it.text, "Restored 1 file") && strings.Contains(it.text, "removed 1 created file") {
			found = true
		}
	}
	if !found {
		t.Fatalf("timeline missing the rollback note: %#v", c.ai.items)
	}

	// A second rollback has nothing to put back.
	a.RollbackLastAI(id)
	tt.Frame()
	last := c.ai.items[len(c.ai.items)-1]
	if last.kind != "sys" || !strings.Contains(last.text, "No AI changes to roll back") {
		t.Fatalf("second rollback said %q", last.text)
	}
}

// TestAISnapshotRollbackIsPerPane: each assistant pane rolls back its own
// newest snapshot, never another pane's, and after a restart (when the
// pane's own last snapshot is forgotten) a snapshot of the same working
// directory can still be found.
func TestAISnapshotRollbackIsPerPane(t *testing.T) {
	a, tt := newTestApp(t)
	h := savedHost(t, a, "snap-panes", "127.0.0.1")
	consentHost(t, a, h.ID)
	id1, err := a.OpenAI(h.ID, openAt{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	id2, err := a.OpenAI(h.ID, openAt{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if id1 == id2 {
		t.Fatalf("both panes are %d", id1)
	}
	st := a.snapshotStore()
	if st == nil {
		t.Fatal("no snapshot store")
	}
	workA, workB := t.TempDir(), t.TempDir()
	fileA, fileB := filepath.Join(workA, "a.txt"), filepath.Join(workB, "b.txt")
	for path, before := range map[string]string{fileA: "before a\n", fileB: "before b\n"} {
		if err := os.WriteFile(path, []byte(before), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk := func(root, path string) *snapshots.Snapshot {
		b, err := st.Begin("turn", root)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Capture(path); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("after\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		s, err := b.Commit()
		if err != nil || s == nil {
			t.Fatalf("commit: %v %v", s, err)
		}
		return s
	}
	s1 := mk(workA, fileA)
	time.Sleep(2 * time.Millisecond)
	s2 := mk(workB, fileB)
	a.setPaneSnapshot(id1, s1.ID)
	a.setPaneSnapshot(id2, s2.ID)
	a.RollbackLastAI(id1)
	tt.Frame()
	if got, err := os.ReadFile(fileA); err != nil || string(got) != "before a\n" {
		t.Fatalf("pane 1 rolled back %q, %v", got, err)
	}
	if got, err := os.ReadFile(fileB); err != nil || string(got) != "after\n" {
		t.Fatalf("pane 2's file changed to %q, %v", got, err)
	}
	if !a.canRollbackAI(id2) {
		t.Fatal("pane 2 lost its own snapshot")
	}
	a.RollbackLastAI(id2)
	tt.Frame()
	if got, err := os.ReadFile(fileB); err != nil || string(got) != "before b\n" {
		t.Fatalf("pane 2 rolled back %q, %v", got, err)
	}

	// After a restart the pane's own snapshot is unknown: the newest one of
	// its working directory answers instead.
	home := a.localCwd(a.conns[id1])
	fileC := filepath.Join(workA, "c.txt")
	if err := os.WriteFile(fileC, []byte("before c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s3 := mk(home, fileC)
	a.setPaneSnapshot(id2, "")
	a.snapMu.Lock()
	a.snapLast = map[int]string{}
	a.snapChecked, a.snapAvail = map[int]bool{}, map[int]bool{}
	a.snapMu.Unlock()
	if !a.canRollbackAI(id1) {
		t.Fatal("snapshot of the same working directory was not found")
	}
	a.RollbackLastAI(id1)
	tt.Frame()
	if got, err := os.ReadFile(fileC); err != nil || string(got) != "before c\n" {
		t.Fatalf("root-matched rollback left %q, %v", got, err)
	}
	_ = s3
}
