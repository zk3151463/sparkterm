package aiswitch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zk3151463/sparkterm/internal/settings"
)

// Platform is one supplier/provider found in an external AI tool's own
// configuration. CC-Switch renders each of these as its own card: OpenCode
// keeps a map of providers, Codex keeps model_providers tables, while Claude
// Code and Gemini have a single endpoint. A saved configuration is attached
// to a platform by the UI, but the platform itself is always read from the
// tool's configuration so the list shows what is really configured.
type Platform struct {
	// ConfigID is the provider key in the tool's configuration ("deepseek"
	// in OpenCode's provider map, or "custom" in Codex's TOML table).
	ConfigID string
	// ID is the saved configuration's ID, empty when this platform has not
	// been saved in the app yet.
	ID string
	// Tool is the external tool this platform belongs to.
	Tool string
	// Name and BaseURL are shown on the card and written back on a switch.
	Name    string
	BaseURL string
	// Secret is the key currently in the tool's configuration. It is kept
	// in memory only; saved keys live in the encrypted store.
	Secret string
	// Models are this platform's own models. Role is the slot in the
	// tool's configuration, such as Claude's Sonnet or Codex's Default.
	Models []Model
	// AuthField, WireAPI, NPM and Entry are the tool-specific settings a
	// saved configuration needs when it is applied again.
	AuthField string
	WireAPI   string
	NPM       string
	Entry     string
	// Current reports whether the tool's top-level selection points here.
	Current bool
	// Live reports whether this came from the tool's configuration file.
	Live bool
}

// Profile turns a platform into the configuration written by Apply. The
// first model is the tool's current selection for this platform.
func (p Platform) Profile() settings.ToolProfile {
	model := ""
	if len(p.Models) > 0 {
		model = p.Models[0].ID
	}
	return settings.ToolProfile{
		ID: p.ID, Tool: p.Tool, Name: p.Name, BaseURL: p.BaseURL, Model: model,
		AuthField: p.AuthField, WireAPI: p.WireAPI, NPM: p.NPM, Entry: p.Entry,
	}
}

// Platforms returns the supplier/provider cards configured for tool on this
// computer. It deliberately returns every provider in a tool's config, not
// just the one currently selected: that is how CC-Switch shows platforms.
func Platforms(tool string) []Platform { return SystemEnv().Platforms(tool) }

// Platforms returns the supplier/provider cards configured for tool.
func (e Env) Platforms(tool string) []Platform {
	switch tool {
	case settings.AIToolClaude:
		return e.claudePlatforms()
	case settings.AIToolCodex:
		return e.codexPlatforms()
	case settings.AIToolOpenCode:
		return e.opencodePlatforms()
	case settings.AIToolGemini:
		return e.geminiPlatforms()
	}
	return nil
}

func addPlatformModel(models []Model, id, name, role string) []Model {
	id, name, role = strings.TrimSpace(id), strings.TrimSpace(name), strings.TrimSpace(role)
	if id == "" {
		return models
	}
	for i := range models {
		if models[i].ID == id {
			if models[i].Name == "" {
				models[i].Name = name
			}
			if models[i].Role == "" {
				models[i].Role = role
			}
			return models
		}
	}
	return append(models, Model{ID: id, Name: name, Role: role})
}

func (e Env) claudePlatforms() []Platform {
	doc, err := readJSONObject(filepath.Join(e.claudeDir(), "settings.json"))
	if err != nil {
		return nil
	}
	env := mapOf(doc["env"])
	base := strings.TrimSpace(str(env["ANTHROPIC_BASE_URL"]))
	if base == "" {
		return nil
	}
	name := hostName(base)
	if name == "" {
		name = "Claude Code"
	}
	key := strings.TrimSpace(str(env["ANTHROPIC_AUTH_TOKEN"]))
	authField := ""
	if key == "" {
		key = strings.TrimSpace(str(env["ANTHROPIC_API_KEY"]))
		authField = "ANTHROPIC_API_KEY"
	}
	var models []Model
	models = addPlatformModel(models, str(env["ANTHROPIC_MODEL"]), str(env["ANTHROPIC_MODEL_NAME"]), "Default")
	for _, role := range ClaudeModelRoles {
		nameKey := role.NameKey
		models = addPlatformModel(models, str(env[role.IDKey]), str(env[nameKey]), role.Label)
	}
	return []Platform{{
		ConfigID: "default", Tool: settings.AIToolClaude, Name: name, BaseURL: base,
		Secret: key, Models: models, AuthField: authField, Current: true, Live: true,
	}}
}

func (e Env) codexPlatforms() []Platform {
	b, err := os.ReadFile(filepath.Join(e.codexDir(), "config.toml"))
	if err != nil {
		return nil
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
	selected := strings.TrimSpace(top["model_provider"])
	if selected == "" {
		selected = "custom"
	}
	selectedModel := strings.TrimSpace(top["model"])
	var subagent string
	var catalog []Model
	for _, sec := range secs {
		switch sec.name {
		case "agents":
			for _, line := range sec.lines[1:] {
				if k := tomlTopKey(line); k == "default_subagent_model" {
					_, v, _ := strings.Cut(line, "=")
					subagent = parseTOMLValue(v)
				}
			}
		}
	}
	catalog = e.codexCatalogModels(top)

	secret := ""
	if auth, err := readJSONObject(filepath.Join(e.codexDir(), "auth.json")); err == nil {
		secret = strings.TrimSpace(str(auth["OPENAI_API_KEY"]))
	}

	var out []Platform
	seen := map[string]bool{}
	for _, sec := range secs {
		if !strings.HasPrefix(sec.name, "model_providers.") {
			continue
		}
		id := strings.TrimPrefix(sec.name, "model_providers.")
		if id == "" || seen[id] {
			continue
		}
		prov := map[string]string{}
		for _, line := range sec.lines[1:] {
			if k := tomlTopKey(line); k != "" {
				_, v, _ := strings.Cut(line, "=")
				prov[k] = parseTOMLValue(v)
			}
		}
		base := strings.TrimSpace(prov["base_url"])
		if base == "" {
			continue
		}
		seen[id] = true
		name := strings.TrimSpace(prov["name"])
		if name == "" || name == id {
			name = hostName(base)
		}
		if name == "" {
			name = id
		}
		current := id == selected
		var models []Model
		if current {
			models = addPlatformModel(models, selectedModel, "", "Default")
			models = addPlatformModel(models, subagent, "", "Subagent")
			for _, m := range catalog {
				models = addPlatformModel(models, m.ID, m.Name, m.Role)
			}
		}
		key := ""
		if current {
			key = secret
		}
		if key == "" {
			key = strings.TrimSpace(prov["experimental_bearer_token"])
		}
		wire := ""
		if prov["wire_api"] == "chat" {
			wire = "chat"
		}
		out = append(out, Platform{
			ConfigID: id, Tool: settings.AIToolCodex, Name: name, BaseURL: base,
			Secret: key, Models: models, WireAPI: wire, Current: current, Live: true,
		})
	}
	// A selected provider without a base_url is the official OpenAI
	// endpoint; it is still a platform the user can see.
	if !seen[selected] && selectedModel != "" {
		name := selected
		if name == "custom" {
			name = "Codex"
		}
		var models []Model
		models = addPlatformModel(models, selectedModel, "", "Default")
		models = addPlatformModel(models, subagent, "", "Subagent")
		for _, m := range catalog {
			models = addPlatformModel(models, m.ID, m.Name, m.Role)
		}
		out = append(out, Platform{
			ConfigID: selected, Tool: settings.AIToolCodex, Name: name,
			Secret: secret, Models: models, Current: true, Live: true,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ConfigID < out[j].ConfigID })
	return out
}

func (e Env) codexCatalogModels(top map[string]string) []Model {
	rel := strings.TrimSpace(top["model_catalog_json"])
	if rel == "" {
		return nil
	}
	if !filepath.IsAbs(rel) {
		rel = filepath.Join(e.codexDir(), rel)
	}
	b, err := os.ReadFile(rel)
	if err != nil {
		return nil
	}
	var doc map[string]any
	if json.Unmarshal(b, &doc) != nil {
		return nil
	}
	var out []Model
	for _, v := range listOf(doc["models"]) {
		m := mapOf(v)
		out = addPlatformModel(out, str(m["slug"]), firstString(m, "display_name", "displayName"), "")
	}
	return out
}

func (e Env) opencodePlatforms() []Platform {
	b, err := os.ReadFile(e.opencodePath())
	if err != nil {
		return nil
	}
	doc, err := parseJSONC(b)
	if err != nil {
		return nil
	}
	currentID, currentModel, _ := strings.Cut(strings.TrimSpace(str(doc["model"])), "/")
	providers := mapOf(doc["provider"])
	ids := make([]string, 0, len(providers))
	for id := range providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []Platform
	for _, id := range ids {
		entry := mapOf(providers[id])
		opts := mapOf(entry["options"])
		base := strings.TrimSpace(str(opts["baseURL"]))
		var models []Model
		modelMap := mapOf(entry["models"])
		modelNames := make([]string, 0, len(modelMap))
		for name := range modelMap {
			modelNames = append(modelNames, name)
		}
		sort.Strings(modelNames)
		selected := id == currentID
		if selected && currentModel != "" {
			models = addPlatformModel(models, currentModel, str(mapOf(modelMap[currentModel])["name"]), "Default")
		}
		for _, name := range modelNames {
			if selected && name == currentModel {
				continue
			}
			models = addPlatformModel(models, name, str(mapOf(modelMap[name])["name"]), "")
		}
		if base == "" && len(models) == 0 {
			continue
		}
		name := strings.TrimSpace(str(entry["name"]))
		if name == "" {
			name = hostName(base)
		}
		if name == "" {
			name = id
		}
		key := resolveOpenCodeKey(e, str(opts["apiKey"]))
		out = append(out, Platform{
			ConfigID: id, Tool: settings.AIToolOpenCode, Name: name, BaseURL: base,
			Secret: key, Models: models, NPM: strings.TrimSpace(str(entry["npm"])),
			Entry: id, Current: id == currentID, Live: true,
		})
	}
	return out
}

func (e Env) geminiPlatforms() []Platform {
	b, err := os.ReadFile(filepath.Join(e.geminiDir(), ".env"))
	if err != nil {
		return nil
	}
	env := parseEnvFile(string(b))
	base := strings.TrimSpace(env["GOOGLE_GEMINI_BASE_URL"])
	model := strings.TrimSpace(env["GEMINI_MODEL"])
	if base == "" && model == "" {
		return nil
	}
	name := hostName(base)
	if name == "" {
		name = "Gemini CLI"
	}
	var models []Model
	models = addPlatformModel(models, model, "", "Default")
	return []Platform{{
		ConfigID: "default", Tool: settings.AIToolGemini, Name: name, BaseURL: base,
		Secret: strings.TrimSpace(env["GEMINI_API_KEY"]), Models: models,
		Current: true, Live: true,
	}}
}

func resolveOpenCodeKey(e Env, raw string) string {
	key := strings.TrimSpace(raw)
	if strings.HasPrefix(key, "{env:") && strings.HasSuffix(key, "}") {
		key = e.getenv(strings.TrimSpace(key[5 : len(key)-1]))
	}
	return strings.TrimSpace(key)
}
