// Package aiswitch writes the provider and model configuration of external
// AI coding tools (Claude Code, Codex, OpenCode and Gemini CLI) so the
// user can switch between saved configurations in one click, as CC-Switch
// does. It writes each tool's own configuration file, so the choice also
// applies in other terminals.
package aiswitch

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode"

	"github.com/zk3151463/sparkterm/internal/settings"
)

// Tool is one external AI tool whose provider and model can be switched.
type Tool struct {
	ID   string
	Name string
}

var tools = []Tool{
	{settings.AIToolClaude, "Claude Code"},
	{settings.AIToolCodex, "Codex"},
	{settings.AIToolOpenCode, "OpenCode"},
	{settings.AIToolGemini, "Gemini CLI"},
}

// Tools lists the supported tools in display order.
func Tools() []Tool { return append([]Tool(nil), tools...) }

// Additive reports whether a tool keeps several providers in its own
// configuration at once, as CC-Switch's AppSpec::additive does. OpenCode is
// additive: its provider map holds many providers and one is the default.
// Claude Code, Codex and Gemini CLI keep a single configuration in effect and
// switch by replacing it, so adding a configuration means switching to it.
func Additive(tool string) bool { return tool == settings.AIToolOpenCode }

// Env is where a tool's configuration lives: the user's home directory and
// the environment overrides that move it. SystemEnv reads this computer's.
type Env struct {
	Home   string
	Getenv func(string) string
}

// SystemEnv is this computer's environment.
func SystemEnv() Env {
	home, _ := os.UserHomeDir()
	return Env{Home: home, Getenv: os.Getenv}
}

func (e Env) getenv(name string) string {
	if e.Getenv == nil {
		return ""
	}
	return strings.TrimSpace(e.Getenv(name))
}

// Configured reports whether tool has a configuration file on this
// computer, following CC-Switch's rule: a tool is available when its own
// configuration file exists, whether or not its CLI is on PATH. Environment
// overrides (CLAUDE_CONFIG_DIR, CODEX_HOME, XDG_CONFIG_HOME, OPENCODE_CONFIG)
// move the file exactly as they do for Path.
func (e Env) Configured(tool string) bool {
	exists := func(path string) bool {
		if path == "" {
			return false
		}
		st, err := os.Stat(path)
		return err == nil && !st.IsDir()
	}
	switch tool {
	case settings.AIToolClaude:
		if exists(filepath.Join(e.claudeDir(), "settings.json")) {
			return true
		}
		// CC-Switch also accepts the legacy claude.json naming.
		return exists(filepath.Join(e.claudeDir(), "claude.json"))
	case settings.AIToolCodex:
		return exists(filepath.Join(e.codexDir(), "config.toml"))
	case settings.AIToolOpenCode:
		if p := e.getenv("OPENCODE_CONFIG"); p != "" {
			return exists(p)
		}
		dir := e.opencodeDir()
		return exists(filepath.Join(dir, "opencode.jsonc")) || exists(filepath.Join(dir, "opencode.json"))
	case settings.AIToolGemini:
		return exists(filepath.Join(e.geminiDir(), ".env"))
	}
	return false
}

// Configured reports whether tool has a configuration file on this computer.
func Configured(tool string) bool { return SystemEnv().Configured(tool) }

// Path is the configuration file a switch writes for tool.
func (e Env) Path(tool string) string {
	switch tool {
	case settings.AIToolClaude:
		return filepath.Join(e.claudeDir(), "settings.json")
	case settings.AIToolCodex:
		return filepath.Join(e.codexDir(), "config.toml")
	case settings.AIToolOpenCode:
		return e.opencodePath()
	case settings.AIToolGemini:
		return filepath.Join(e.geminiDir(), ".env")
	}
	return ""
}

// Path is the configuration file a switch writes for tool on this computer.
func Path(tool string) string { return SystemEnv().Path(tool) }

// Apply writes p and its API key to the tool's configuration files on this
// computer and returns the main file written.
func Apply(p settings.ToolProfile, key string) (string, error) {
	return SystemEnv().Apply(p, key)
}

// Import reads the current configuration of tool on this computer.
func Import(tool string) (settings.ToolProfile, string, bool, error) {
	return SystemEnv().Import(tool)
}

// Apply writes p and its API key to the tool's configuration files and
// returns the main file written.
func (e Env) Apply(p settings.ToolProfile, key string) (string, error) {
	if !settings.ValidAITool(p.Tool) {
		return "", fmt.Errorf("aiswitch: unknown tool %q", p.Tool)
	}
	if strings.TrimSpace(p.BaseURL) == "" {
		return "", errors.New("aiswitch: base URL is empty")
	}
	if strings.TrimSpace(p.Model) == "" {
		return "", errors.New("aiswitch: model is empty")
	}
	switch p.Tool {
	case settings.AIToolClaude:
		return e.applyClaude(p, key)
	case settings.AIToolCodex:
		return e.applyCodex(p, key)
	case settings.AIToolOpenCode:
		return e.applyOpenCode(p, key)
	case settings.AIToolGemini:
		return e.applyGemini(p, key)
	}
	return "", fmt.Errorf("aiswitch: unknown tool %q", p.Tool)
}

// AddProvider writes p into an additive tool's config as one of several
// providers, leaving the current default untouched. It is the "add to
// config" action for tools whose Additive reports true.
func AddProvider(p settings.ToolProfile, key string) (string, error) {
	return SystemEnv().AddProvider(p, key)
}

// RemoveProvider removes one provider from an additive tool's config,
// leaving the other providers in place. configID is the provider key in the
// tool's configuration (OpenCode's provider entry ID).
func RemoveProvider(tool, configID string) (string, error) {
	return SystemEnv().RemoveProvider(tool, configID)
}

// SetDefault makes p the default provider/model of an additive tool without
// disturbing the other providers.
func SetDefault(p settings.ToolProfile) (string, error) {
	return SystemEnv().SetDefault(p)
}

func (e Env) AddProvider(p settings.ToolProfile, key string) (string, error) {
	if !settings.ValidAITool(p.Tool) {
		return "", fmt.Errorf("aiswitch: unknown tool %q", p.Tool)
	}
	if !Additive(p.Tool) {
		return "", fmt.Errorf("aiswitch: %q is not additive", p.Tool)
	}
	if strings.TrimSpace(p.BaseURL) == "" {
		return "", errors.New("aiswitch: base URL is empty")
	}
	switch p.Tool {
	case settings.AIToolOpenCode:
		return e.addOpenCodeProvider(p, key)
	}
	return "", fmt.Errorf("aiswitch: unsupported additive tool %q", p.Tool)
}

func (e Env) RemoveProvider(tool, configID string) (string, error) {
	if !settings.ValidAITool(tool) {
		return "", fmt.Errorf("aiswitch: unknown tool %q", tool)
	}
	if !Additive(tool) {
		return "", fmt.Errorf("aiswitch: %q is not additive", tool)
	}
	switch tool {
	case settings.AIToolOpenCode:
		return e.removeOpenCodeProvider(configID)
	}
	return "", fmt.Errorf("aiswitch: unsupported additive tool %q", tool)
}

func (e Env) SetDefault(p settings.ToolProfile) (string, error) {
	if !settings.ValidAITool(p.Tool) {
		return "", fmt.Errorf("aiswitch: unknown tool %q", p.Tool)
	}
	if !Additive(p.Tool) {
		return "", fmt.Errorf("aiswitch: %q is not additive", p.Tool)
	}
	switch p.Tool {
	case settings.AIToolOpenCode:
		return e.setOpenCodeDefault(p)
	}
	return "", fmt.Errorf("aiswitch: unsupported additive tool %q", p.Tool)
}

// Model is a model the tool's configuration knows: ID is what is written
// to the config, Name is the human-readable label when the config has one,
// and Role is the slot it belongs to (Claude's Sonnet, Codex's Default...).
type Model struct {
	ID   string
	Name string
	Role string
}

// ModelGroup is one named slot for a model in a tool's configuration.
// Claude has one per role (Sonnet, Opus, ...), Codex has a default and a
// subagent, OpenCode has its model dictionary, Gemini has a single model.
// Keeping them separate is how CC-Switch shows each platform's models.
type ModelGroup struct {
	Label string // role/slot name, "" for a plain list
	Model        // the model in this slot, ID empty when unset
}

// ClaudeModelRoles are the model slots Claude Code reads, in display order.
var ClaudeModelRoles = []struct{ Label, IDKey, NameKey string }{
	{"Sonnet", "ANTHROPIC_DEFAULT_SONNET_MODEL", "ANTHROPIC_DEFAULT_SONNET_MODEL_NAME"},
	{"Opus", "ANTHROPIC_DEFAULT_OPUS_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL_NAME"},
	{"Fable", "ANTHROPIC_DEFAULT_FABLE_MODEL", "ANTHROPIC_DEFAULT_FABLE_MODEL_NAME"},
	{"Haiku", "ANTHROPIC_DEFAULT_HAIKU_MODEL", "ANTHROPIC_DEFAULT_HAIKU_MODEL_NAME"},
	{"Subagent", "CLAUDE_CODE_SUBAGENT_MODEL", ""},
}

// ModelGroups reads the model slots of tool, separated the way CC-Switch
// shows them: Claude by role, Codex by default/subagent, OpenCode by its
// model dictionary, Gemini as one model.
func (e Env) ModelGroups(tool string) []ModelGroup {
	var out []ModelGroup
	switch tool {
	case settings.AIToolClaude:
		doc, err := readJSONObject(filepath.Join(e.claudeDir(), "settings.json"))
		if err != nil {
			return nil
		}
		env := mapOf(doc["env"])
		for _, role := range ClaudeModelRoles {
			id := str(env[role.IDKey])
			if id == "" {
				continue
			}
			name := ""
			if role.NameKey != "" {
				name = str(env[role.NameKey])
			}
			out = append(out, ModelGroup{Label: role.Label, Model: Model{ID: id, Name: name}})
		}
	case settings.AIToolCodex:
		b, err := os.ReadFile(filepath.Join(e.codexDir(), "config.toml"))
		if err != nil {
			return nil
		}
		text := strings.ReplaceAll(strings.TrimPrefix(string(b), "\uFEFF"), "\r\n", "\n")
		top := map[string]string{}
		section := ""
		for _, line := range strings.Split(text, "\n") {
			if h, ok := tomlHeader(line); ok {
				section = h
				continue
			}
			k := tomlTopKey(line)
			if k == "" {
				continue
			}
			_, v, _ := strings.Cut(line, "=")
			val := parseTOMLValue(v)
			if section == "" {
				top[k] = val
			} else if section == "agents" && k == "default_subagent_model" {
				top["__subagent"] = val
			}
		}
		if id := strings.TrimSpace(top["model"]); id != "" {
			out = append(out, ModelGroup{Label: "Default", Model: Model{ID: id}})
		}
		if id := strings.TrimSpace(top["__subagent"]); id != "" {
			out = append(out, ModelGroup{Label: "Subagent", Model: Model{ID: id}})
		}
	case settings.AIToolOpenCode:
		b, err := os.ReadFile(e.opencodePath())
		if err != nil {
			return nil
		}
		doc, err := parseJSONC(b)
		if err != nil {
			return nil
		}
		providers := mapOf(doc["provider"])
		ids := make([]string, 0, len(providers))
		for id := range providers {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			models := mapOf(mapOf(providers[id])["models"])
			names := make([]string, 0, len(models))
			for name := range models {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				out = append(out, ModelGroup{Label: id, Model: Model{ID: name, Name: str(mapOf(models[name])["name"])}})
			}
		}
	case settings.AIToolGemini:
		b, err := os.ReadFile(filepath.Join(e.geminiDir(), ".env"))
		if err != nil {
			return nil
		}
		if id := parseEnvFile(string(b))["GEMINI_MODEL"]; id != "" {
			out = append(out, ModelGroup{Model: Model{ID: id}})
		}
	}
	return out
}

// ModelGroups reads the tool's model slots on this computer.
func ModelGroups(tool string) []ModelGroup { return SystemEnv().ModelGroups(tool) }

// ModelList reads the complete set of models the tool's configuration
// names, following CC-Switch's sources:
//   - Claude: ANTHROPIC_MODEL and the DEFAULT_* / SMALL_FAST variables,
//     preferring their *_MODEL_NAME display names and SUBAGENT_MODEL.
//   - Codex: the top-level model and every entry in the model catalog that
//     model_catalog_json points at (slug + display_name).
//   - OpenCode: the top-level model and each provider's models keys.
//   - Gemini: GEMINI_MODEL.
func (e Env) ModelList(tool string) []Model {
	var out []Model
	seen := map[string]int{}
	add := func(id, name string) {
		id, name = strings.TrimSpace(id), strings.TrimSpace(name)
		if id == "" {
			return
		}
		if i, ok := seen[id]; ok {
			if out[i].Name == "" && name != "" {
				out[i].Name = name
			}
			return
		}
		seen[id] = len(out)
		out = append(out, Model{ID: id, Name: name})
	}
	switch tool {
	case settings.AIToolClaude:
		doc, err := readJSONObject(filepath.Join(e.claudeDir(), "settings.json"))
		if err != nil {
			return nil
		}
		env := mapOf(doc["env"])
		define := func(idKey, nameKey string) {
			id := str(env[idKey])
			name := str(env[nameKey])
			if name == "" {
				name = str(env[idKey+"_NAME"])
			}
			add(id, name)
		}
		define("ANTHROPIC_MODEL", "ANTHROPIC_MODEL_NAME")
		for _, k := range claudeModels {
			define(k, k+"_NAME")
		}
		add(str(env["CLAUDE_CODE_SUBAGENT_MODEL"]), "")
		// Fable is a separate model variable CC-Switch also keeps.
		define("ANTHROPIC_DEFAULT_FABLE_MODEL", "ANTHROPIC_DEFAULT_FABLE_MODEL_NAME")
	case settings.AIToolCodex:
		b, err := os.ReadFile(filepath.Join(e.codexDir(), "config.toml"))
		if err != nil {
			return nil
		}
		text := strings.ReplaceAll(strings.TrimPrefix(string(b), "\uFEFF"), "\r\n", "\n")
		top := map[string]string{}
		for _, line := range strings.Split(text, "\n") {
			if _, ok := tomlHeader(line); ok {
				break
			}
			if k := tomlTopKey(line); k != "" {
				_, v, _ := strings.Cut(line, "=")
				top[k] = parseTOMLValue(v)
			}
		}
		add(top["model"], "")
		// The model catalog is a JSON file named by model_catalog_json in
		// config.toml, next to the config, with models[].slug/display_name.
		if rel := strings.TrimSpace(top["model_catalog_json"]); rel != "" {
			if !filepath.IsAbs(rel) {
				rel = filepath.Join(e.codexDir(), rel)
			}
			if cat, err := os.ReadFile(rel); err == nil {
				var doc map[string]any
				if json.Unmarshal(cat, &doc) == nil {
					for _, v := range listOf(doc["models"]) {
						m := mapOf(v)
						add(str(m["slug"]), firstString(m, "display_name", "displayName"))
					}
				}
			}
		}
	case settings.AIToolOpenCode:
		b, err := os.ReadFile(e.opencodePath())
		if err != nil {
			return nil
		}
		doc, err := parseJSONC(b)
		if err != nil {
			return nil
		}
		if _, model, ok := strings.Cut(strings.TrimSpace(str(doc["model"])), "/"); ok {
			add(model, "")
		}
		providers := mapOf(doc["provider"])
		ids := make([]string, 0, len(providers))
		for id := range providers {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			models := mapOf(mapOf(providers[id])["models"])
			names := make([]string, 0, len(models))
			for name := range models {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				add(name, str(mapOf(models[name])["name"]))
			}
		}
	case settings.AIToolGemini:
		b, err := os.ReadFile(filepath.Join(e.geminiDir(), ".env"))
		if err != nil {
			return nil
		}
		add(parseEnvFile(string(b))["GEMINI_MODEL"], "")
	}
	return out
}

// Models reads the model IDs the tool's configuration names, in the order
// they appear.
func (e Env) Models(tool string) []string {
	list := e.ModelList(tool)
	if len(list) == 0 {
		return nil
	}
	out := make([]string, len(list))
	for i, m := range list {
		out[i] = m.ID
	}
	return out
}

// Models reads the model IDs the tool's configuration names on this
// computer.
func Models(tool string) []string { return SystemEnv().Models(tool) }

// ModelList reads the tool's complete model list on this computer.
func ModelList(tool string) []Model { return SystemEnv().ModelList(tool) }

// Import reads the current configuration of tool: the profile it describes,
// its API key when one is in the file, and whether there was anything to
// import.
func (e Env) Import(tool string) (settings.ToolProfile, string, bool, error) {
	switch tool {
	case settings.AIToolClaude:
		return e.importClaude()
	case settings.AIToolCodex:
		return e.importCodex()
	case settings.AIToolOpenCode:
		return e.importOpenCode()
	case settings.AIToolGemini:
		return e.importGemini()
	}
	return settings.ToolProfile{}, "", false, fmt.Errorf("aiswitch: unknown tool %q", tool)
}

func (e Env) claudeDir() string {
	if d := e.getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}
	return filepath.Join(e.Home, ".claude")
}

func (e Env) codexDir() string {
	if d := e.getenv("CODEX_HOME"); d != "" {
		return d
	}
	return filepath.Join(e.Home, ".codex")
}

func (e Env) opencodeDir() string {
	if d := e.getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "opencode")
	}
	return filepath.Join(e.Home, ".config", "opencode")
}

func (e Env) opencodePath() string {
	if p := e.getenv("OPENCODE_CONFIG"); p != "" {
		return p
	}
	dir := e.opencodeDir()
	for _, name := range []string{"opencode.jsonc", "opencode.json"} {
		path := filepath.Join(dir, name)
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			return path
		}
	}
	return filepath.Join(dir, "opencode.json")
}

func (e Env) geminiDir() string {
	return filepath.Join(e.Home, ".gemini")
}

// EntryID is the OpenCode provider ID for a profile: a slug of its name,
// or fallback when the name has no Latin letters or digits.
func EntryID(name, fallback string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_':
			b.WriteRune(r)
			dash = false
		case r == '-' || unicode.IsSpace(r) || r == '/' || r == '\\' || r == ':' || r == '@':
			if b.Len() > 0 && !dash {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	s := strings.Trim(b.String(), "-._")
	if s == "" {
		return fallback
	}
	return s
}

func hostName(raw string) string {
	if u, err := url.Parse(strings.TrimSpace(raw)); err == nil && u.Host != "" {
		return u.Host
	}
	return ""
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// listOf returns v as a slice when it is one.
func listOf(v any) []any {
	list, _ := v.([]any)
	return list
}

// firstString returns the first non-empty string-valued key in v.
func firstString(v map[string]any, keys ...string) string {
	for _, k := range keys {
		if s := str(v[k]); s != "" {
			return s
		}
	}
	return ""
}

func mapOf(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func cloneMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// readJSONObject reads a JSON object file, returning an empty object when
// it does not exist yet.
func readJSONObject(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(b)) == 0 {
		return map[string]any{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if doc == nil {
		doc = map[string]any{}
	}
	return doc, nil
}

func writeJSON(path string, doc any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return err
	}
	return writeFileAtomic(path, buf.Bytes())
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if runtime.GOOS != "windows" {
		_ = tmp.Chmod(0o600)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
