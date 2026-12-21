package app

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Workspace context is what the built-in assistant knows about the
// directory the linked local terminal sits in. It is sent as untrusted
// data next to the terminal output: names on the computer can contain
// text that looks like an instruction, so the model must treat all of it
// as data. Nothing here is sent for a remote host.

const (
	workspaceMaxEntries  = 30
	workspaceMaxCommands = 12
	workspaceMaxName     = 80
	workspaceMaxChars    = 4000
)

var (
	ansiEscape = regexp.MustCompile(`\x1b(?:\[[0-9;?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))`)
	// A shell prompt ends in one of these marks, followed by the command
	// the user or the assistant typed. ">" alone is handled for PowerShell.
	promptMark = regexp.MustCompile(`(?:^|[\s:\[(@~])(?:\$|#|%|❯|λ|➜) (.{1,300})$`)
	psPrompt   = regexp.MustCompile(`^PS .{0,96}> (.{1,300})$`)
)

// workspaceContext builds the extra context for dir from the terminal's
// visible text. Both arguments may be empty; the result then is empty.
func workspaceContext(dir, term string) string {
	if dir == "" {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Working directory: %s\n", clipName(dir, 2*workspaceMaxName))
	if branch := gitBranch(dir); branch != "" {
		fmt.Fprintf(&b, "Git branch: %s\n", clipName(branch, workspaceMaxName))
	}
	if entries := topEntries(dir); len(entries) > 0 {
		fmt.Fprintf(&b, "Top-level entries (%d): %s\n", len(entries), strings.Join(entries, ", "))
	}
	if cmds := recentCommands(term); len(cmds) > 0 {
		b.WriteString("Recent command lines seen in the terminal:\n")
		for _, cmd := range cmds {
			fmt.Fprintf(&b, "  %s\n", cmd)
		}
	}
	s := b.String()
	if len(s) > workspaceMaxChars {
		s = s[:workspaceMaxChars]
	}
	return strings.TrimRight(s, "\n")
}

// gitBranch reads the checked-out branch without starting git. A linked
// worktree's .git is a file pointing at its git directory, followed at
// most three times so a malformed pointer cannot loop.
func gitBranch(dir string) string {
	headFile := filepath.Join(dir, ".git", "HEAD")
	for depth := 0; depth < 4; depth++ {
		b, err := os.ReadFile(headFile)
		if err != nil {
			return ""
		}
		head := strings.TrimSpace(string(b))
		if p, ok := strings.CutPrefix(head, "gitdir: "); ok {
			p = strings.TrimSpace(p)
			if !filepath.IsAbs(p) {
				p = filepath.Join(filepath.Dir(headFile), p)
			}
			// A linked worktree keeps its HEAD in the git directory
			// itself, not under another .git.
			headFile = filepath.Join(filepath.Clean(p), "HEAD")
			continue
		}
		if b, ok := strings.CutPrefix(head, "ref: refs/heads/"); ok {
			return clipName(strings.TrimSpace(b), workspaceMaxName)
		}
		// A detached HEAD names a commit; the short hash is enough.
		if len(head) >= 7 && !strings.ContainsAny(head, " \t\r\n") {
			return head[:7]
		}
		return ""
	}
	return ""
}

// topEntries lists the names beside the terminal, directories with a
// trailing slash. Hidden entries stay out: they are usually tooling and
// can carry secrets in their names.
func topEntries(dir string) []string {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]string, 0, workspaceMaxEntries)
	for _, de := range des {
		name := de.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if de.IsDir() {
			name += "/"
		}
		out = append(out, clipName(name, workspaceMaxName))
		if len(out) == workspaceMaxEntries {
			break
		}
	}
	return out
}

// recentCommands picks the command lines out of the terminal text, most
// recent first in the sense that only the last max are kept in order.
// Anything that cannot be told apart from output is left out.
func recentCommands(term string) []string {
	if term == "" {
		return nil
	}
	lines := strings.Split(ansiEscape.ReplaceAllString(term, ""), "\n")
	out := make([]string, 0, workspaceMaxCommands)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		cmd := ""
		if m := psPrompt.FindStringSubmatch(line); m != nil {
			cmd = m[1]
		} else {
			ms := promptMark.FindAllStringSubmatch(line, -1)
			if len(ms) > 0 {
				cmd = ms[len(ms)-1][1]
			}
		}
		cmd = strings.TrimSpace(cmd)
		if cmd == "" || strings.HasPrefix(cmd, "#") || len(cmd) > 300 {
			continue
		}
		// An ANSI escape can still be inside a prompt's command.
		cmd = strings.TrimSpace(ansiEscape.ReplaceAllString(cmd, ""))
		if cmd == "" {
			continue
		}
		if n := len(out); n == workspaceMaxCommands {
			copy(out, out[1:])
			out[n-1] = cmd
			continue
		}
		out = append(out, cmd)
	}
	return out
}

func clipName(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

// aiWorkspace is the workspace context of c's linked local terminal.
// Remote hosts get none: their paths and commands are not this computer's.
func (a *App) aiWorkspace(c *conn) string {
	if c == nil || !isLocal(c.host.ID) || !a.settings.WorkspaceContext() {
		return ""
	}
	dir := a.localCwd(c)
	if dir == "" {
		return ""
	}
	return workspaceContext(dir, a.aiTerminal(c))
}
