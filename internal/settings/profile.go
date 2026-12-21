package settings

import (
	"errors"
	"strings"
)

// Profile is a saved workspace: a shell, the folder it starts in, and the
// command typed into it once it is up. Opening one opens that terminal.
type Profile struct {
	// ID names the profile across runs; the app gives a new one a random ID.
	ID string `json:"id"`
	// Name is how the profile is shown.
	Name string `json:"name"`
	// Group is the sidebar group (project) the local terminal belongs to;
	// "" is ungrouped.
	Group string `json:"group,omitempty"`
	// Shell is the ID of the shell (session.Shell); "" is the default one.
	Shell string `json:"shell,omitempty"`
	// Dir is the folder the shell starts in; "" is the user's home.
	Dir string `json:"dir,omitempty"`
	// Run is typed into the shell once it is ready; "" types nothing.
	Run string `json:"run,omitempty"`
	// Env are entries set over the app's environment for this shell only,
	// as "NAME=value".
	Env []string `json:"env,omitempty"`
}

// ErrProfileName is a profile without a name.
var ErrProfileName = errors.New("settings: a profile needs a name")

// maxProfileName and maxProfileRun bound what a profile may hold, so a
// pasted blob cannot become one.
const (
	maxProfileName = 80
	maxProfileRun   = 4096
	maxProfileEnv   = 64
)

// Normalize returns p with its name and fields trimmed, and what is wrong
// with it. A name is required; a run line may not hold a control character
// other than a tab, and an env entry must be NAME=value.
func (p Profile) Normalize() (Profile, error) {
	p.ID = strings.TrimSpace(p.ID)
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return p, ErrProfileName
	}
	if len([]rune(p.Name)) > maxProfileName {
		return p, errors.New("settings: the profile name is too long")
	}
	p.Shell = strings.TrimSpace(p.Shell)
	p.Group = cleanGroup(p.Group)
	p.Dir = strings.TrimSpace(p.Dir)
	p.Run = strings.TrimRight(p.Run, "\r\n")
	if len(p.Run) > maxProfileRun {
		return p, errors.New("settings: the profile command is too long")
	}
	for _, r := range p.Run {
		if r < 0x20 && r != '\t' {
			return p, errors.New("settings: the profile command holds a control character")
		}
	}
	if len(p.Env) > maxProfileEnv {
		return p, errors.New("settings: too many environment entries")
	}
	env := make([]string, 0, len(p.Env))
	for _, e := range p.Env {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		name, _, ok := strings.Cut(e, "=")
		if !ok || strings.TrimSpace(name) == "" {
			return p, errors.New("settings: an environment entry is not NAME=value")
		}
		env = append(env, e)
	}
	p.Env = env
	return p, nil
}

// cleanGroup trims a group path and the names in it, as assets.CleanGroup
// does for hosts.
func cleanGroup(g string) string {
	parts := strings.Split(strings.TrimSpace(g), "/")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
	}
	return strings.Join(parts, "/")
}

// ProfileByID returns the profile of id, and whether there is one.
func (s Settings) ProfileByID(id string) (Profile, bool) {
	for _, p := range s.Profiles {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}
