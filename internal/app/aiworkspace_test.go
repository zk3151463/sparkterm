package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zk3151463/sparkterm/internal/assets"
)

func TestGitBranch(t *testing.T) {
	dir := t.TempDir()
	if got := gitBranch(dir); got != "" {
		t.Fatalf("no .git: got %q", got)
	}
	git := filepath.Join(dir, ".git")
	if err := os.Mkdir(git, 0o755); err != nil {
		t.Fatal(err)
	}
	head := filepath.Join(git, "HEAD")
	if err := os.WriteFile(head, []byte("ref: refs/heads/feature/workspace\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := gitBranch(dir); got != "feature/workspace" {
		t.Fatalf("branch = %q", got)
	}
	if err := os.WriteFile(head, []byte("0123456789abcdef0123456789abcdef01234567\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := gitBranch(dir); got != "0123456" {
		t.Fatalf("detached = %q", got)
	}
	// A linked worktree points at a git directory elsewhere.
	other := filepath.Join(filepath.Dir(dir), "elsewhere")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(head, []byte("gitdir: "+filepath.ToSlash(other)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "HEAD"), []byte("ref: refs/heads/worktree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := gitBranch(dir); got != "worktree" {
		t.Fatalf("worktree = %q", got)
	}
}

func TestTopEntries(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"src", "docs", ".env", "README.md"} {
		p := filepath.Join(dir, name)
		if name == "src" || name == "docs" {
			if err := os.Mkdir(p, 0o755); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := strings.Join(topEntries(dir), ",")
	if got != "README.md,docs/,src/" {
		t.Fatalf("entries = %q", got)
	}
	if got := topEntries(filepath.Join(dir, "missing")); got != nil {
		t.Fatalf("missing dir = %v", got)
	}
}

func TestRecentCommands(t *testing.T) {
	term := strings.Join([]string{
		"\x1b[32muser@pc\x1b[0m:~$ git status",
		"On branch main",
		"\x1b[32muser@pc\x1b[0m:~$ go test ./internal/app",
		"ok  github.com/zk3151463/sparkterm/internal/app",
		"PS C:\\work> dir",
		"Directory: C:\\work",
	}, "\r\n")
	got := strings.Join(recentCommands(term), "|")
	want := "git status|go test ./internal/app|dir"
	if got != want {
		t.Fatalf("commands = %q, want %q", got, want)
	}
	// Output that happens to contain ">" is not a PowerShell prompt.
	if got := recentCommands("echo hello > file.txt"); len(got) != 0 {
		t.Fatalf("false prompt = %v", got)
	}
	// Only the last max commands are kept.
	var many strings.Builder
	for i := 0; i < workspaceMaxCommands+5; i++ {
		many.WriteString("\n$ cmd" + string(rune('a'+i)))
	}
	cmds := recentCommands(many.String())
	if len(cmds) != workspaceMaxCommands || cmds[0] != "cmdf" || cmds[len(cmds)-1] != "cmdq" {
		t.Fatalf("window = %v", cmds)
	}
}

func TestWorkspaceContext(t *testing.T) {
	if got := workspaceContext("", "$ ls"); got != "" {
		t.Fatalf("empty dir = %q", got)
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := workspaceContext(dir, "user@pc:~$ go test ./...\nok\n")
	for _, want := range []string{"Working directory: " + dir, "Git branch: main", "Top-level entries", "go.mod", "go test ./..."} {
		if !strings.Contains(ctx, want) {
			t.Errorf("context missing %q: %s", want, ctx)
		}
	}
	if strings.Contains(ctx, "ok\n") || strings.Contains(ctx, "Instr") {
		t.Errorf("context has output or instructions: %s", ctx)
	}
	if got := clipName(strings.Repeat("x", 100), 10); got != "xxxxxxxxxx…" {
		t.Fatalf("clip = %q", got)
	}
}

func TestAIWorkspaceOnlyLocal(t *testing.T) {
	a, _ := newTestApp(t)
	local := &conn{host: assets.Host{ID: localID}}
	remote := &conn{host: assets.Host{ID: "remote-1"}}
	if got := a.aiWorkspace(local); got == "" {
		t.Fatal("local pane should get workspace context")
	}
	if got := a.aiWorkspace(remote); got != "" {
		t.Fatalf("remote pane got workspace context: %q", got)
	}
	off := false
	a.settings.AIWorkspaceContext = &off
	if got := a.aiWorkspace(local); got != "" {
		t.Fatalf("disabled context still sent: %q", got)
	}
	a.settings.AIWorkspaceContext = nil
}
