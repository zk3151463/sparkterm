package session

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// fakeWindows is a Windows of the files given, with its usual variables.
func fakeWindows(files []string, gitRoots, distros []string, env map[string]string) winProbe {
	vars := map[string]string{"SystemRoot": `C:\Windows`, "ProgramFiles": `C:\Program Files`, "LOCALAPPDATA": `C:\Users\u\AppData\Local`, "ComSpec": `C:\Windows\System32\cmd.exe`}
	for k, v := range env {
		vars[k] = v
	}
	has := func(path string) bool {
		return slices.ContainsFunc(files, func(f string) bool { return strings.EqualFold(f, path) })
	}
	return winProbe{
		getenv: func(k string) string { return vars[k] },
		exists: has,
		lookPath: func(file string) (string, error) {
			for _, dir := range strings.Split(vars["PATH"], ";") {
				if dir != "" && has(dir+`\`+file) {
					return dir + `\` + file, nil
				}
			}
			return "", errors.New("not found")
		},
		gitRoots: gitRoots,
		distros:  distros,
	}
}

func shellIDs(shells []Shell) []string {
	var ids []string
	for _, sh := range shells {
		ids = append(ids, sh.ID)
	}
	return ids
}

// TestWindowsShells: the installed shells are found in order, PowerShell 7
// first; Git Bash is Git's bin\bash.exe, from the registry or git.exe on
// the PATH, and each WSL distribution but Docker Desktop's is one shell.
func TestWindowsShells(t *testing.T) {
	files := []string{
		`C:\Program Files\PowerShell\7\pwsh.exe`,
		`C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`,
		`C:\Windows\System32\cmd.exe`,
		`C:\Windows\System32\wsl.exe`,
		`D:\Git\bin\bash.exe`,
	}
	got := windowsShells(fakeWindows(files, []string{`D:\Git`}, []string{"Ubuntu-24.04", "docker-desktop", "Debian"}, map[string]string{"WSLENV": "USERPROFILE/p"}))
	if want := []string{"pwsh", "powershell", "cmd", "gitbash", "wsl:Ubuntu-24.04", "wsl:Debian"}; !slices.Equal(shellIDs(got), want) {
		t.Fatalf("shells %q, want %q", shellIDs(got), want)
	}
	if got[0].Path != files[0] || got[0].Name != "PowerShell" {
		t.Fatalf("PowerShell 7 is %+v", got[0])
	}
	bash := got[3]
	if bash.Path != `D:\Git\bin\bash.exe` || !slices.Equal(bash.Args, []string{"--login", "-i"}) || !slices.Contains(bash.Env, "CHERE_INVOKING=1") {
		t.Fatalf("Git Bash is %+v", bash)
	}
	wsl := got[4]
	if wsl.Name != "WSL · Ubuntu-24.04" || wsl.Path != `C:\Windows\System32\wsl.exe` || !slices.Equal(wsl.Args, []string{"-d", "Ubuntu-24.04", "--cd", "~"}) {
		t.Fatalf("WSL is %+v", wsl)
	}
	if !slices.Equal(wsl.Env, []string{"WSLENV=USERPROFILE/p:COLORTERM:TERM_PROGRAM"}) {
		t.Fatalf("WSL env %q", wsl.Env)
	}

	// Git found from git.exe on the PATH, PowerShell 7 from the PATH too.
	files = []string{`E:\tools\pwsh\pwsh.exe`, `E:\Git\cmd\git.exe`, `E:\Git\bin\bash.exe`, `C:\Windows\System32\cmd.exe`}
	got = windowsShells(fakeWindows(files, nil, nil, map[string]string{"PATH": `E:\tools\pwsh;E:\Git\cmd`}))
	if want := []string{"pwsh", "cmd", "gitbash"}; !slices.Equal(shellIDs(got), want) {
		t.Fatalf("shells %q, want %q", shellIDs(got), want)
	}
	if got[0].Path != `E:\tools\pwsh\pwsh.exe` || got[2].Path != `E:\Git\bin\bash.exe` {
		t.Fatalf("found %q and %q", got[0].Path, got[2].Path)
	}

	// Nothing installed is still the command interpreter; WSL without a
	// distribution is no shell.
	got = windowsShells(fakeWindows([]string{`C:\Windows\System32\wsl.exe`}, nil, nil, map[string]string{"ComSpec": ""}))
	if len(got) != 1 || got[0].ID != "cmd" || got[0].Path != "cmd.exe" {
		t.Fatalf("bare Windows has %+v", got)
	}
}

// TestGitRoot: Git's folder is found from git.exe in cmd, bin or
// mingw64\bin, and not from elsewhere.
func TestGitRoot(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Program Files\Git\cmd\git.exe`:         `C:\Program Files\Git`,
		`C:\Program Files\Git\bin\git.exe`:         `C:\Program Files\Git`,
		`C:\Program Files\Git\mingw64\bin\git.exe`: `C:\Program Files\Git`,
		`C:\scoop\shims\git.exe`:                   "",
	} {
		if got := gitRoot(in); got != want {
			t.Errorf("gitRoot(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestArgsAt: WSL's --cd takes the folder asked for, and other shells keep
// their arguments.
func TestArgsAt(t *testing.T) {
	wsl := Shell{ID: "wsl:Ubuntu", Args: []string{"-d", "Ubuntu", "--cd", "~"}}
	if got, want := argsAt(wsl, `C:\work`), []string{"-d", "Ubuntu", "--cd", `C:\work`}; !slices.Equal(got, want) {
		t.Errorf("WSL args = %q, want %q", got, want)
	}
	if got, want := argsAt(wsl, ""), wsl.Args; !slices.Equal(got, want) {
		t.Errorf("empty dir args = %q, want %q", got, want)
	}
	bash := Shell{ID: "gitbash", Args: []string{"--login", "-i"}}
	if got := argsAt(bash, `C:\work`); !slices.Equal(got, bash.Args) {
		t.Errorf("Git Bash args = %q, want %q", got, bash.Args)
	}
}

// fakeUnix is a Unix of the files given, with /etc/shells and $SHELL set.
func fakeUnix(goos string, files []string, etcShells, shell string) unixProbe {
	exists := func(path string) bool { return slices.Contains(files, path) }
	return unixProbe{
		goos: goos,
		getenv: func(k string) string {
			if k == "SHELL" {
				return shell
			}
			return ""
		},
		exists:   exists,
		readFile: func(string) ([]byte, error) { return []byte(etcShells), nil },
	}
}

// TestUnixShells: the login shell comes first, then /etc/shells in its
// order, then the shells the file leaves out; nothing repeats.
func TestUnixShells(t *testing.T) {
	etc := "/bin/bash\n# a comment\n/opt/homebrew/bin/fish\n/usr/bin/zsh\n"
	files := []string{"/usr/bin/zsh", "/usr/bin/fish", "/opt/homebrew/bin/nu", "/bin/bash"}
	got := unixShells(fakeUnix("darwin", files, etc, "/usr/bin/zsh"))
	if want := []string{"/usr/bin/zsh", "/bin/bash", "/opt/homebrew/bin/nu", "/usr/bin/fish"}; !slices.Equal(shellIDs(got), want) {
		t.Fatalf("shells %q, want %q", shellIDs(got), want)
	}
	if got[0].Name != "Zsh" || got[1].Name != "Bash" || got[2].Name != "Nushell" || got[3].Name != "Fish" {
		t.Fatalf("names %q", []string{got[0].Name, got[1].Name, got[2].Name, got[3].Name})
	}
	// Login shells run as one; dash and csh take no -l.
	if !slices.Equal(got[0].Args, []string{"-l"}) || !slices.Equal(got[2].Args, []string{"-l"}) {
		t.Fatalf("login args %v and %v", got[0].Args, got[2].Args)
	}
	got = unixShells(fakeUnix("linux", files, etc, ""))
	if want := []string{"/bin/sh", "/bin/bash", "/usr/bin/zsh", "/usr/bin/fish"}; !slices.Equal(shellIDs(got), want) {
		t.Fatalf("linux shells %q, want %q", shellIDs(got), want)
	}

	// A relative or missing $SHELL falls back, on macOS to zsh; the
	// fallback comes first and the shells that exist are still found.
	got = unixShells(fakeUnix("darwin", []string{"/bin/bash"}, "", "zsh"))
	if len(got) != 2 || got[0].Path != "/bin/zsh" || got[1].Path != "/bin/bash" {
		t.Fatalf("macOS fallback is %+v", got)
	}
	got = unixShells(fakeUnix("linux", []string{"/bin/bash"}, "", ""))
	if len(got) != 2 || got[0].Path != "/bin/sh" || got[1].Path != "/bin/bash" {
		t.Fatalf("Linux fallback is %+v", got)
	}

	// A missing /etc/shells and nothing installed still leaves the
	// fallback shell, so that a local terminal always has one to run.
	got = unixShells(unixProbe{goos: "linux", getenv: func(string) string { return "" },
		exists: func(string) bool { return false }, readFile: func(string) ([]byte, error) { return nil, errors.New("no file") }})
	if len(got) != 1 || got[0].Path != "/bin/sh" {
		t.Fatalf("nothing installed is %+v", got)
	}
	// On macOS the fallback is zsh.
	got = unixShells(unixProbe{goos: "darwin", getenv: func(string) string { return "" },
		exists: func(string) bool { return false }, readFile: func(string) ([]byte, error) { return nil, errors.New("no file") }})
	if len(got) != 1 || got[0].Path != "/bin/zsh" {
		t.Fatalf("bare macOS is %+v", got)
	}
}

// TestArgsFor: only the shells with a login flag take -l.
func TestArgsFor(t *testing.T) {
	for path, want := range map[string][]string{
		"/bin/bash":  {"-l"},
		"/bin/zsh":   {"-l"},
		"/bin/fish":  {"-l"},
		"/bin/nu":    {"-l"},
		"/bin/sh":    nil,
		"/bin/dash":  nil,
		"/bin/tcsh":  nil,
		"/bin/mksh":  {"-l"},
		"/bin/xyzsh": nil,
	} {
		if got := argsFor(path); !slices.Equal(got, want) {
			t.Errorf("argsFor(%q) = %q, want %q", path, got, want)
		}
	}
}
