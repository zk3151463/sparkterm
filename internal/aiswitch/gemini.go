package aiswitch

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/zk3151463/sparkterm/internal/settings"
)

func (e Env) applyGemini(p settings.ToolProfile, key string) (string, error) {
	dir := e.geminiDir()
	envPath := filepath.Join(dir, ".env")
	settingsPath := filepath.Join(dir, "settings.json")

	envText := ""
	if b, err := os.ReadFile(envPath); err == nil {
		envText = string(b)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	updated := editEnvFile(envText, []envEntry{
		{"GEMINI_API_KEY", key},
		{"GOOGLE_GEMINI_BASE_URL", p.BaseURL},
		{"GEMINI_MODEL", p.Model},
	})
	if err := writeFileAtomic(envPath, []byte(updated)); err != nil {
		return "", err
	}

	doc, err := readJSONObject(settingsPath)
	if err != nil {
		return "", err
	}
	security := mapOf(doc["security"])
	if security == nil {
		security = map[string]any{}
	} else {
		security = cloneMap(security)
	}
	auth := mapOf(security["auth"])
	if auth == nil {
		auth = map[string]any{}
	} else {
		auth = cloneMap(auth)
	}
	auth["selectedType"] = "gemini-api-key"
	security["auth"] = auth
	doc["security"] = security
	if err := writeJSON(settingsPath, doc); err != nil {
		return "", err
	}
	return envPath, nil
}

func (e Env) importGemini() (settings.ToolProfile, string, bool, error) {
	path := filepath.Join(e.geminiDir(), ".env")
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings.ToolProfile{}, "", false, nil
	}
	if err != nil {
		return settings.ToolProfile{}, "", false, err
	}
	env := parseEnvFile(string(b))
	base := strings.TrimSpace(env["GOOGLE_GEMINI_BASE_URL"])
	model := strings.TrimSpace(env["GEMINI_MODEL"])
	if base == "" || model == "" {
		return settings.ToolProfile{}, "", false, nil
	}
	key := strings.TrimSpace(env["GEMINI_API_KEY"])
	name := hostName(base)
	if name == "" {
		name = "Gemini CLI"
	}
	p := settings.ToolProfile{Tool: settings.AIToolGemini, Name: name, BaseURL: base, Model: model}
	return p, key, true, nil
}

type envEntry struct{ key, value string }

// editEnvFile replaces the lines of the given keys and appends the ones
// the file lacks, keeping every other line and comment as it was.
func editEnvFile(text string, entries []envEntry) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	seen := map[string]bool{}
	for i, line := range lines {
		if k := envKey(line); k != "" {
			for _, en := range entries {
				if k == en.key {
					lines[i] = en.key + "=" + en.value
					seen[en.key] = true
				}
			}
		}
	}
	for _, en := range entries {
		if !seen[en.key] {
			lines = append(lines, en.key+"="+en.value)
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func envKey(line string) string {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "#") {
		return ""
	}
	t = strings.TrimPrefix(t, "export ")
	k, _, ok := strings.Cut(t, "=")
	if !ok {
		return ""
	}
	return strings.TrimSpace(k)
}

func parseEnvFile(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		k := envKey(line)
		if k == "" {
			continue
		}
		t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
		_, v, _ := strings.Cut(t, "=")
		v = strings.TrimSpace(v)
		if i := strings.Index(v, " #"); i >= 0 && !strings.HasPrefix(v, `"`) && !strings.HasPrefix(v, "'") {
			v = strings.TrimSpace(v[:i])
		}
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		out[k] = v
	}
	return out
}
