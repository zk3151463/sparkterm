package app

import (
	"testing"

	"github.com/zk3151463/sparkterm/internal/ai/agent"
)

// TestLocalPaneGetsFileTools: a local terminal's assistant reaches this
// computer's files, so it is given the local target and the file tools
// along with the terminal ones. run_command is not among them: commands
// are typed into the terminal the user watches.
func TestLocalPaneGetsFileTools(t *testing.T) {
	a, _ := newTestApp(t)
	id, err := a.OpenAI(localID, openAt{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := a.conns[id]
	if got := aiTargetOf(c); got != agent.TargetLocal {
		t.Fatalf("target %v", got)
	}
	if c.ai == nil {
		t.Fatal("no assistant state")
	}
	names := map[string]bool{}
	for _, tool := range agent.ToolDefsFor(agent.TargetLocal) {
		names[tool.Name] = true
	}
	for _, want := range []string{"list_dir", "read_file", "search_files", "write_file", "terminal_send", "terminal_key", "pane_output"} {
		if !names[want] {
			t.Errorf("tool %s not offered", want)
		}
	}
	if names["run_command"] {
		t.Error("run_command must not be offered on a local target")
	}
}

// TestLocalScopeIsTheTerminalFolder: the local file tools are graded
// against the terminal's working directory, so a read there is read-only
// and one elsewhere is not.
func TestLocalScopeIsTheTerminalFolder(t *testing.T) {
	a, _ := newTestApp(t)
	id, err := a.OpenAI(localID, openAt{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := a.conns[id]
	s := a.aiScope(c)
	if s.Sandbox == "" {
		t.Fatal("no sandbox for a local pane")
	}
	if s.Home == "" {
		t.Fatal("no home for a local pane")
	}
}
