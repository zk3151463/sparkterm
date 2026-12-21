package aiswitch

import "github.com/zk3151463/sparkterm/internal/settings"

// Preset is a provider offered out of the box, with the links a user needs
// to sign up and get a key. Saving one creates a normal ToolProfile with the
// settings its tool expects.
type Preset struct {
	Name    string
	Website string
	KeyURL  string
	Profile settings.ToolProfile
}

// Presets lists the recommended providers for tool, in display order. The
// IDs are stable so a provider keeps its key when its details are saved
// again.
func Presets(tool string) []Preset {
	switch tool {
	case settings.AIToolClaude:
		return []Preset{
			{
				Name: "Claude Official", Website: "https://www.anthropic.com/claude-code",
				KeyURL: "https://console.anthropic.com/settings/keys",
				Profile: settings.ToolProfile{ID: "preset-claude-official", Tool: tool, Name: "Claude Official",
					BaseURL: "https://api.anthropic.com", Model: "claude-sonnet-4-5", AuthField: "ANTHROPIC_API_KEY"},
			},
			{
				Name: "Kimi For Coding", Website: "https://www.kimi.com/code/",
				KeyURL: "https://platform.moonshot.cn/console/api-keys",
				Profile: settings.ToolProfile{ID: "preset-claude-kimi", Tool: tool, Name: "Kimi For Coding",
					BaseURL: "https://api.kimi.com/coding/", Model: "kimi-for-coding", AuthField: "ANTHROPIC_AUTH_TOKEN"},
			},
			{
				Name: "DeepSeek", Website: "https://platform.deepseek.com",
				KeyURL: "https://platform.deepseek.com/api_keys",
				Profile: settings.ToolProfile{ID: "preset-claude-deepseek", Tool: tool, Name: "DeepSeek",
					BaseURL: "https://api.deepseek.com/anthropic", Model: "deepseek-flash", AuthField: "ANTHROPIC_AUTH_TOKEN"},
			},
			{
				Name: "OpenRouter", Website: "https://openrouter.ai", KeyURL: "https://openrouter.ai/keys",
				Profile: settings.ToolProfile{ID: "preset-claude-openrouter", Tool: tool, Name: "OpenRouter",
					BaseURL: "https://openrouter.ai/api", Model: "anthropic/claude-sonnet-5.5", AuthField: "ANTHROPIC_AUTH_TOKEN"},
			},
		}
	case settings.AIToolCodex:
		return []Preset{
			{
				Name: "Kimi For Coding", Website: "https://www.kimi.com/code/",
				KeyURL: "https://www.kimi.com/code/",
				Profile: settings.ToolProfile{ID: "preset-codex-kimi", Tool: tool, Name: "Kimi For Coding",
					BaseURL: "https://api.kimi.com/coding/v1", Model: "kimi-for-coding", WireAPI: "responses"},
			},
			{
				Name: "DeepSeek", Website: "https://platform.deepseek.com",
				KeyURL: "https://platform.deepseek.com/api_keys",
				Profile: settings.ToolProfile{ID: "preset-codex-deepseek", Tool: tool, Name: "DeepSeek",
					BaseURL: "https://api.deepseek.com", Model: "deepseek-flash", WireAPI: "responses"},
			},
			{
				Name: "OpenRouter", Website: "https://openrouter.ai", KeyURL: "https://openrouter.ai/keys",
				Profile: settings.ToolProfile{ID: "preset-codex-openrouter", Tool: tool, Name: "OpenRouter",
					BaseURL: "https://openrouter.ai/api/v1", Model: "openai/gpt-5.4", WireAPI: "responses"},
			},
		}
	case settings.AIToolOpenCode:
		return []Preset{
			{
				Name: "Kimi For Coding", Website: "https://www.kimi.com/code/",
				KeyURL: "https://platform.kimi.com/console/api-keys",
				Profile: settings.ToolProfile{ID: "preset-opencode-kimi", Tool: tool, Name: "Kimi For Coding",
					BaseURL: "https://api.kimi.com/coding/v1", Model: "kimi-for-coding", NPM: "@ai-sdk/anthropic", Entry: "kimi"},
			},
			{
				Name: "DeepSeek", Website: "https://platform.deepseek.com",
				KeyURL: "https://platform.deepseek.com/api_keys",
				Profile: settings.ToolProfile{ID: "preset-opencode-deepseek", Tool: tool, Name: "DeepSeek",
					BaseURL: "https://api.deepseek.com/v1", Model: "deepseek-flash", NPM: "@ai-sdk/openai-compatible", Entry: "deepseek"},
			},
			{
				Name: "OpenRouter", Website: "https://openrouter.ai", KeyURL: "https://openrouter.ai/keys",
				Profile: settings.ToolProfile{ID: "preset-opencode-openrouter", Tool: tool, Name: "OpenRouter",
					BaseURL: "https://openrouter.ai/api/v1", Model: "anthropic/claude-sonnet-5.5", NPM: "@ai-sdk/anthropic", Entry: "openrouter"},
			},
		}
	case settings.AIToolGemini:
		return []Preset{
			{
				Name: "Google Official", Website: "https://ai.google.dev/", KeyURL: "https://aistudio.google.com/apikey",
				Profile: settings.ToolProfile{ID: "preset-gemini-official", Tool: tool, Name: "Google Official",
					BaseURL: "https://generativelanguage.googleapis.com", Model: "gemini-2.5-pro"},
			},
			{
				Name: "OpenRouter", Website: "https://openrouter.ai", KeyURL: "https://openrouter.ai/keys",
				Profile: settings.ToolProfile{ID: "preset-gemini-openrouter", Tool: tool, Name: "OpenRouter",
					BaseURL: "https://openrouter.ai/api", Model: "gemini-3.8-flash"},
			},
		}
	}
	return nil
}
