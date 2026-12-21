package aiswitch

import (
	"path/filepath"
	"strings"

	"github.com/zk3151463/sparkterm/internal/settings"
)

// claudeModels are the model variables Claude Code reads besides
// ANTHROPIC_MODEL. A switch points all of them at the chosen model so
// subagents and background tasks use the same provider and model.
var claudeModels = []string{
	"ANTHROPIC_DEFAULT_SONNET_MODEL",
	"ANTHROPIC_DEFAULT_OPUS_MODEL",
	"ANTHROPIC_DEFAULT_HAIKU_MODEL",
	"ANTHROPIC_SMALL_FAST_MODEL",
}

func (e Env) applyClaude(p settings.ToolProfile, key string) (string, error) {
	path := filepath.Join(e.claudeDir(), "settings.json")
	doc, err := readJSONObject(path)
	if err != nil {
		return "", err
	}
	env := mapOf(doc["env"])
	if env == nil {
		env = map[string]any{}
	} else {
		env = cloneMap(env)
	}
	field := p.AuthField
	other := "ANTHROPIC_AUTH_TOKEN"
	if field == "ANTHROPIC_API_KEY" {
		other = "ANTHROPIC_AUTH_TOKEN"
	} else {
		field = "ANTHROPIC_AUTH_TOKEN"
		other = "ANTHROPIC_API_KEY"
	}
	delete(env, other)
	env[field] = key
	env["ANTHROPIC_BASE_URL"] = p.BaseURL
	env["ANTHROPIC_MODEL"] = p.Model
	for _, name := range claudeModels {
		env[name] = p.Model
	}
	// Point any other model variables the file already has (such as
	// ANTHROPIC_DEFAULT_FABLE_MODEL or CLAUDE_CODE_SUBAGENT_MODEL) at the
	// chosen model too, leaving display names alone.
	for name := range env {
		if name == "ANTHROPIC_DEFAULT_HAIKU_MODEL_NAME" || name == "ANTHROPIC_DEFAULT_SONNET_MODEL_NAME" ||
			name == "ANTHROPIC_DEFAULT_OPUS_MODEL_NAME" || name == "ANTHROPIC_DEFAULT_FABLE_MODEL_NAME" {
			continue
		}
		if strings.HasPrefix(name, "ANTHROPIC_DEFAULT_") && strings.HasSuffix(name, "_MODEL") || name == "CLAUDE_CODE_SUBAGENT_MODEL" {
			env[name] = p.Model
		}
	}
	doc["env"] = env
	if err := writeJSON(path, doc); err != nil {
		return "", err
	}
	return path, nil
}

func (e Env) importClaude() (settings.ToolProfile, string, bool, error) {
	path := filepath.Join(e.claudeDir(), "settings.json")
	doc, err := readJSONObject(path)
	if err != nil {
		return settings.ToolProfile{}, "", false, err
	}
	env := mapOf(doc["env"])
	base := strings.TrimSpace(str(env["ANTHROPIC_BASE_URL"]))
	model := strings.TrimSpace(str(env["ANTHROPIC_MODEL"]))
	if model == "" {
		model = strings.TrimSpace(str(env["ANTHROPIC_DEFAULT_SONNET_MODEL"]))
	}
	if model == "" {
		model = strings.TrimSpace(str(env["ANTHROPIC_DEFAULT_OPUS_MODEL"]))
	}
	if base == "" || model == "" {
		return settings.ToolProfile{}, "", false, nil
	}
	key, authField := strings.TrimSpace(str(env["ANTHROPIC_AUTH_TOKEN"])), ""
	if key == "" {
		if k := strings.TrimSpace(str(env["ANTHROPIC_API_KEY"])); k != "" {
			key, authField = k, "ANTHROPIC_API_KEY"
		}
	}
	name := hostName(base)
	if name == "" {
		name = "Claude Code"
	}
	p := settings.ToolProfile{Tool: settings.AIToolClaude, Name: name, BaseURL: base, Model: model, AuthField: authField}
	return p, key, true, nil
}
