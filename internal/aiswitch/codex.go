package aiswitch

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/zk3151463/sparkterm/internal/settings"
)

func (e Env) applyCodex(p settings.ToolProfile, key string) (string, error) {
	dir := e.codexDir()
	configPath := filepath.Join(dir, "config.toml")
	authPath := filepath.Join(dir, "auth.json")
	existing, err := os.ReadFile(configPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	updated := editCodexTOML(string(existing), p)
	if err := writeFileAtomic(configPath, []byte(updated)); err != nil {
		return "", err
	}
	if err := writeJSON(authPath, map[string]any{"OPENAI_API_KEY": key}); err != nil {
		return "", err
	}
	return configPath, nil
}

// editCodexTOML sets the top-level model and model_provider and replaces the
// [model_providers.custom] table, keeping every other line of the file
// (MCP servers, plugins, projects and the user's other settings).
func editCodexTOML(text string, p settings.ToolProfile) string {
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\uFEFF"), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	firstHeader := len(lines)
	for i, line := range lines {
		if _, ok := tomlHeader(line); ok {
			firstHeader = i
			break
		}
	}
	top := lines[:firstHeader]
	rest := lines[firstHeader:]

	keptTop := make([]string, 0, len(top)+2)
	for _, line := range top {
		switch tomlTopKey(line) {
		case "model", "model_provider":
			continue
		}
		keptTop = append(keptTop, line)
	}
	for len(keptTop) > 0 && strings.TrimSpace(keptTop[len(keptTop)-1]) == "" {
		keptTop = keptTop[:len(keptTop)-1]
	}
	keptTop = append(keptTop, `model_provider = "custom"`, "model = "+tomlQuote(p.Model))

	wire := "responses"
	if p.WireAPI == "chat" {
		wire = "chat"
	}
	name := p.Name
	if name == "" {
		name = hostName(p.BaseURL)
	}
	if name == "" {
		name = "custom"
	}
	block := []string{
		"[model_providers.custom]",
		"name = " + tomlQuote(name),
		"base_url = " + tomlQuote(p.BaseURL),
		"wire_api = " + tomlQuote(wire),
		"requires_openai_auth = true",
	}

	var secs []section
	for _, line := range rest {
		if name, ok := tomlHeader(line); ok {
			secs = append(secs, section{name: name, lines: []string{line}})
			continue
		}
		if len(secs) > 0 {
			secs[len(secs)-1].lines = append(secs[len(secs)-1].lines, line)
		}
	}

	var parts []string
	if topText := strings.TrimRight(strings.Join(keptTop, "\n"), "\n"); topText != "" {
		parts = append(parts, topText)
	}
	inserted := false
	for _, sec := range secs {
		if sec.name == "model_providers.custom" {
			if !inserted {
				parts = append(parts, strings.Join(block, "\n"))
				inserted = true
			}
			continue
		}
		if strings.HasPrefix(sec.name, "model_providers.custom.") {
			continue
		}
		if body := strings.TrimRight(strings.Join(sec.lines, "\n"), "\n"); strings.TrimSpace(body) != "" {
			parts = append(parts, body)
		}
	}
	if !inserted {
		parts = append(parts, strings.Join(block, "\n"))
	}
	return strings.Join(parts, "\n\n") + "\n"
}

type section struct {
	name  string
	lines []string
}

// tomlHeader reads a table header line: the table name without quotes or
// spaces, and whether the line is one.
func tomlHeader(line string) (string, bool) {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "[") {
		return "", false
	}
	var name string
	if strings.HasPrefix(t, "[[") {
		i := strings.Index(t, "]]")
		if i < 0 {
			return "", false
		}
		name = t[2:i]
	} else {
		i := strings.Index(t, "]")
		if i < 0 {
			return "", false
		}
		name = t[1:i]
	}
	name = strings.NewReplacer(`"`, "", `'`, "", " ", "", "\t", "").Replace(name)
	return name, true
}

// tomlTopKey is the key of a top-level "key = value" line, or "" for
// anything else.
func tomlTopKey(line string) string {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "#") {
		return ""
	}
	k, _, ok := strings.Cut(t, "=")
	if !ok {
		return ""
	}
	return strings.TrimSpace(k)
}

func tomlQuote(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSpace(b.String())
}

func parseTOMLValue(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if raw[0] == '"' {
		if i := closingQuote(raw); i > 0 {
			if s, err := strconv.Unquote(raw[:i+1]); err == nil {
				return s
			}
		}
	}
	if raw[0] == '\'' {
		if i := strings.Index(raw[1:], "'"); i >= 0 {
			return raw[1 : 1+i]
		}
	}
	if i := strings.Index(raw, " #"); i >= 0 {
		raw = raw[:i]
	}
	return strings.TrimSpace(raw)
}

// closingQuote finds the closing quote of a TOML basic string, skipping
// escaped quotes.
func closingQuote(s string) int {
	esc := false
	for i := 1; i < len(s); i++ {
		switch {
		case esc:
			esc = false
		case s[i] == '\\':
			esc = true
		case s[i] == '"':
			return i
		}
	}
	return -1
}

func (e Env) importCodex() (settings.ToolProfile, string, bool, error) {
	dir := e.codexDir()
	configPath := filepath.Join(dir, "config.toml")
	b, err := os.ReadFile(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return settings.ToolProfile{}, "", false, nil
	}
	if err != nil {
		return settings.ToolProfile{}, "", false, err
	}
	text := strings.ReplaceAll(strings.TrimPrefix(string(b), "\uFEFF"), "\r\n", "\n")
	top := map[string]string{}
	var secs []section
	for _, line := range strings.Split(text, "\n") {
		if name, ok := tomlHeader(line); ok {
			secs = append(secs, section{name: name, lines: []string{line}})
			continue
		}
		if len(secs) > 0 {
			secs[len(secs)-1].lines = append(secs[len(secs)-1].lines, line)
			continue
		}
		if k := tomlTopKey(line); k != "" {
			_, v, _ := strings.Cut(line, "=")
			top[k] = parseTOMLValue(v)
		}
	}
	provider := strings.TrimSpace(top["model_provider"])
	if provider == "" {
		provider = "custom"
	}
	model := strings.TrimSpace(top["model"])
	var prov map[string]string
	for _, sec := range secs {
		if sec.name != "model_providers."+provider {
			continue
		}
		prov = map[string]string{}
		for _, line := range sec.lines[1:] {
			if k := tomlTopKey(line); k != "" {
				_, v, _ := strings.Cut(line, "=")
				prov[k] = parseTOMLValue(v)
			}
		}
		break
	}
	base := strings.TrimSpace(prov["base_url"])
	if base == "" || model == "" {
		return settings.ToolProfile{}, "", false, nil
	}
	key := ""
	if auth, err := readJSONObject(filepath.Join(dir, "auth.json")); err == nil {
		key = strings.TrimSpace(str(auth["OPENAI_API_KEY"]))
	}
	if key == "" {
		key = strings.TrimSpace(prov["experimental_bearer_token"])
	}
	name := strings.TrimSpace(prov["name"])
	if name == "" || name == provider {
		if h := hostName(base); h != "" {
			name = h
		} else {
			name = "Codex"
		}
	}
	wire := ""
	if prov["wire_api"] == "chat" {
		wire = "chat"
	}
	p := settings.ToolProfile{Tool: settings.AIToolCodex, Name: name, BaseURL: base, Model: model, WireAPI: wire}
	return p, key, true, nil
}
