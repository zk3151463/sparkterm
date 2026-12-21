package session

import (
	"path"
	"strings"
)

// unixShells enumerates a Unix machine's shells: the login shell first,
// then the entries of /etc/shells that exist, then well-known shells the
// file often leaves out (Homebrew's fish and nushell among them). The
// probe stands in for the filesystem and the environment, so tests run
// on any platform. Paths are POSIX: the path package, not filepath,
// which on Windows would read them as its own.
type unixProbe struct {
	// goos is "darwin" where /opt/homebrew is looked into first.
	goos string
	// getenv reads an environment variable, "SHELL" above all.
	getenv func(string) string
	// exists reports a file (not a folder) is there.
	exists func(string) bool
	// readFile reads /etc/shells.
	readFile func(string) ([]byte, error)
}

// unixShellDirs are the folders shells are looked for in, in the order
// they are tried.
func unixShellDirs(goos string) []string {
	dirs := []string{"/usr/local/bin", "/usr/bin", "/bin"}
	if goos == "darwin" {
		dirs = append([]string{"/opt/homebrew/bin"}, dirs...)
	}
	return dirs
}

// unixShellNames are the shell programs looked for in each folder that
// /etc/shells does not name itself.
var unixShellNames = []string{"fish", "nu", "dash", "tcsh", "csh", "ksh", "bash", "zsh"}

// argsFor is how a shell is asked to run as a login shell. Only the
// shells that take the flag get it: dash and csh do not have one, and
// the old code used to hand -l to whatever $SHELL was.
func argsFor(sh string) []string {
	switch strings.ToLower(path.Base(sh)) {
	case "bash", "zsh", "fish", "nu", "ksh", "ksh93", "mksh":
		return []string{"-l"}
	}
	return nil
}

// shellName is how the shell at sh is shown.
func shellName(sh string) string {
	switch base := strings.ToLower(path.Base(sh)); base {
	case "fish":
		return "Fish"
	case "nu":
		return "Nushell"
	case "zsh":
		return "Zsh"
	case "bash":
		return "Bash"
	default:
		return path.Base(sh)
	}
}

// unixShells are the shells of a Unix machine, the login shell first;
// there is always one, even when nothing exists (the fallback path is
// kept without being checked, as the old behaviour did).
func unixShells(p unixProbe) []Shell {
	var out []Shell
	seen := map[string]bool{}
	add := func(sh string, unchecked bool) {
		if !path.IsAbs(sh) || seen[sh] {
			return
		}
		if !unchecked && !p.exists(sh) {
			return
		}
		seen[sh] = true
		out = append(out, Shell{ID: sh, Name: shellName(sh), Path: sh, Args: argsFor(sh)})
	}
	// The user's login shell first, else the usual default, which needs
	// not exist for the fallback to keep working.
	sh := p.getenv("SHELL")
	if !path.IsAbs(sh) {
		sh = "/bin/sh"
		if p.goos == "darwin" {
			sh = "/bin/zsh"
		}
		add(sh, true)
	} else {
		add(sh, false)
	}
	// /etc/shells, in the order it lists them.
	if b, err := p.readFile("/etc/shells"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				add(line, false)
			}
		}
	}
	// The shells /etc/shells often leaves out, Homebrew's among them.
	for _, dir := range unixShellDirs(p.goos) {
		for _, name := range unixShellNames {
			add(path.Join(dir, name), false)
		}
	}
	return out
}
