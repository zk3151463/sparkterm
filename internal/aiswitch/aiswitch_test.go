package aiswitch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/zk3151463/sparkterm/internal/settings"
)

func testEnv(home string, vars map[string]string) Env {
	return Env{Home: home, Getenv: func(k string) string { return vars[k] }}
}

func readJSONFile(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return doc
}

func TestClaudeApplyAndImport(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, nil)
	dir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := `{
  "env": {
    "ANTHROPIC_AUTH_TOKEN": "old-token",
    "ANTHROPIC_BASE_URL": "http://127.0.0.1:15721",
    "ANTHROPIC_DEFAULT_SONNET_MODEL": "old-sonnet",
    "ANTHROPIC_DEFAULT_FABLE_MODEL": "old-fable",
    "ANTHROPIC_DEFAULT_SONNET_MODEL_NAME": "old-name",
    "CLAUDE_CODE_SUBAGENT_MODEL": "old-sub",
    "KEEP_ME": "yes"
  },
  "language": "chinese",
  "worktree": {"baseRef": "head"}
}`
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	p := settings.ToolProfile{Tool: settings.AIToolClaude, Name: "Relay", BaseURL: "https://relay.example", Model: "claude-sonnet-4-5", AuthField: "ANTHROPIC_API_KEY"}
	gotPath, err := e.Apply(p, "sk-new")
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != path {
		t.Fatalf("path = %q, want %q", gotPath, path)
	}
	doc := readJSONFile(t, path)
	if doc["language"] != "chinese" {
		t.Fatalf("unrelated settings lost: %v", doc)
	}
	if wt, _ := doc["worktree"].(map[string]any); wt["baseRef"] != "head" {
		t.Fatalf("worktree lost: %v", doc["worktree"])
	}
	env, _ := doc["env"].(map[string]any)
	if env["KEEP_ME"] != "yes" {
		t.Fatalf("unrelated env lost: %v", env)
	}
	if _, ok := env["ANTHROPIC_AUTH_TOKEN"]; ok {
		t.Fatalf("stale token kept: %v", env)
	}
	want := map[string]string{
		"ANTHROPIC_API_KEY":                   "sk-new",
		"ANTHROPIC_BASE_URL":                  "https://relay.example",
		"ANTHROPIC_MODEL":                     "claude-sonnet-4-5",
		"ANTHROPIC_DEFAULT_SONNET_MODEL":      "claude-sonnet-4-5",
		"ANTHROPIC_DEFAULT_OPUS_MODEL":        "claude-sonnet-4-5",
		"ANTHROPIC_DEFAULT_HAIKU_MODEL":       "claude-sonnet-4-5",
		"ANTHROPIC_SMALL_FAST_MODEL":          "claude-sonnet-4-5",
		"ANTHROPIC_DEFAULT_FABLE_MODEL":       "claude-sonnet-4-5",
		"ANTHROPIC_DEFAULT_SONNET_MODEL_NAME": "old-name",
		"CLAUDE_CODE_SUBAGENT_MODEL":          "claude-sonnet-4-5",
	}
	for k, v := range want {
		if env[k] != v {
			t.Errorf("env[%s] = %v, want %s", k, env[k], v)
		}
	}

	imp, key, ok, err := e.Import(settings.AIToolClaude)
	if err != nil || !ok {
		t.Fatalf("import: ok=%v err=%v", ok, err)
	}
	if key != "sk-new" || imp.BaseURL != p.BaseURL || imp.Model != p.Model || imp.AuthField != "ANTHROPIC_API_KEY" || imp.Name != "relay.example" {
		t.Fatalf("imported %+v key %q", imp, key)
	}
}

func TestClaudeCreatesConfigAndUsesOverrideDir(t *testing.T) {
	home := t.TempDir()
	custom := filepath.Join(home, "claude-cfg")
	e := testEnv(home, map[string]string{"CLAUDE_CONFIG_DIR": custom})
	p := settings.ToolProfile{Tool: settings.AIToolClaude, Name: "Official", BaseURL: "https://api.anthropic.com", Model: "claude-opus-4-6"}
	if _, err := e.Apply(p, "sk-ant"); err != nil {
		t.Fatal(err)
	}
	env, _ := readJSONFile(t, filepath.Join(custom, "settings.json"))["env"].(map[string]any)
	if env["ANTHROPIC_AUTH_TOKEN"] != "sk-ant" || env["ANTHROPIC_BASE_URL"] != p.BaseURL || env["ANTHROPIC_MODEL"] != p.Model {
		t.Fatalf("env = %v", env)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "settings.json")); !os.IsNotExist(err) {
		t.Fatal("wrote to the default directory despite CLAUDE_CONFIG_DIR")
	}
}

func TestCodexApplyPreservesFileAndImports(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, nil)
	dir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := `notify = ["notify.exe", "turn-ended"]
model_provider = "old"
model = "old-model"
model_reasoning_effort = "high"
web_search = "disabled"

[desktop]
followUpQueueMode = "steer"

[model_providers.custom]
name = "old-name"
base_url = "http://127.0.0.1:15721/v1"
wire_api = "responses"
experimental_bearer_token = "stale-token"
requires_openai_auth = false

[model_providers.other]
name = "other"
base_url = "https://other.example/v1"

[mcp_servers.GVA_MCP]
url = "http://127.0.0.1:8889/mcp"

[projects.'d:\www\demo']
trust_level = "trusted"
`
	configPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(configPath, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	p := settings.ToolProfile{Tool: settings.AIToolCodex, Name: "My Relay", BaseURL: "https://relay.example/v1", Model: "gpt-5.6", WireAPI: "chat"}
	path, err := e.Apply(p, "sk-codex")
	if err != nil {
		t.Fatal(err)
	}
	if path != configPath {
		t.Fatalf("path = %q", path)
	}
	b, _ := os.ReadFile(configPath)
	text := string(b)
	for _, want := range []string{
		`notify = ["notify.exe", "turn-ended"]`,
		`model_provider = "custom"`,
		`model = "gpt-5.6"`,
		`model_reasoning_effort = "high"`,
		`web_search = "disabled"`,
		"[desktop]",
		"[model_providers.custom]",
		`name = "My Relay"`,
		`base_url = "https://relay.example/v1"`,
		`wire_api = "chat"`,
		`requires_openai_auth = true`,
		"[model_providers.other]",
		`base_url = "https://other.example/v1"`,
		"[mcp_servers.GVA_MCP]",
		`url = "http://127.0.0.1:8889/mcp"`,
		`[projects.'d:\www\demo']`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("config.toml missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "stale-token") || strings.Contains(text, "old-model") {
		t.Errorf("stale config kept:\n%s", text)
	}
	if n := strings.Count(text, `model_provider = "custom"`); n != 1 {
		t.Errorf("model_provider appears %d times:\n%s", n, text)
	}
	auth := readJSONFile(t, filepath.Join(dir, "auth.json"))
	if auth["OPENAI_API_KEY"] != "sk-codex" {
		t.Fatalf("auth = %v", auth)
	}

	imp, key, ok, err := e.Import(settings.AIToolCodex)
	if err != nil || !ok {
		t.Fatalf("import: ok=%v err=%v", ok, err)
	}
	if key != "sk-codex" || imp.BaseURL != p.BaseURL || imp.Model != p.Model || imp.Name != "My Relay" || imp.WireAPI != "chat" {
		t.Fatalf("imported %+v key %q", imp, key)
	}
}

func TestCodexImportsBearerTokenAndCreatesConfig(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, nil)
	dir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := `model_provider = "custom"
model = "agnes-2.5-flash"

[model_providers.custom]
name = "custom"
base_url = "http://127.0.0.1:15721/v1"
wire_api = "responses"
experimental_bearer_token = "bearer-key"
requires_openai_auth = false
`
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	imp, key, ok, err := e.Import(settings.AIToolCodex)
	if err != nil || !ok || key != "bearer-key" || imp.BaseURL != "http://127.0.0.1:15721/v1" || imp.Model != "agnes-2.5-flash" || imp.Name != "127.0.0.1:15721" {
		t.Fatalf("import: %+v key=%q ok=%v err=%v", imp, key, ok, err)
	}

	// No config yet: Apply creates both files with a minimal config.
	fresh := testEnv(t.TempDir(), nil)
	if _, err := fresh.Apply(settings.ToolProfile{Tool: settings.AIToolCodex, Name: "Fresh", BaseURL: "https://api.openai.com/v1", Model: "gpt-5.6"}, "k"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(fresh.Home, ".codex", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`model_provider = "custom"`, `model = "gpt-5.6"`, `[model_providers.custom]`, `wire_api = "responses"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("fresh config missing %q:\n%s", want, b)
		}
	}
}

func TestOpenCodeApplyPreservesOtherConfig(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, nil)
	dir := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := `{
  // keep this comment working
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "GVA_MCP": {"type": "remote", "url": "http://127.0.0.1:8889/mcp",},
  },
  "provider": {
    "apihubagnes": {
      "npm": "@ai-sdk/openai-compatible",
      "name": "Agnes Hub",
      "options": {"baseURL": "https://apihub.agnes-ai.com/v1", "apiKey": "old-key", "setCacheKey": true,},
      "models": {
        "agnes-3.0-flash": {"name": "Agnes 3.0 Flash"},
      },
    },
  },
  "model": "apihubagnes/agnes-3.0-flash",
}`
	path := filepath.Join(dir, "opencode.jsonc")
	if err := os.WriteFile(path, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	// Updating the existing entry keeps its other models and options.
	p := settings.ToolProfile{Tool: settings.AIToolOpenCode, Name: "Agnes Hub", BaseURL: "https://new.example/v1", Model: "agnes-3.0-pro", Entry: "apihubagnes"}
	if got, err := e.Apply(p, "new-key"); err != nil || got != path {
		t.Fatalf("apply: path=%q err=%v", got, err)
	}
	doc := readJSONFile(t, path)
	if doc["model"] != "apihubagnes/agnes-3.0-pro" {
		t.Fatalf("model = %v", doc["model"])
	}
	if mcp, _ := doc["mcp"].(map[string]any); mcp["GVA_MCP"] == nil {
		t.Fatalf("mcp lost: %v", doc["mcp"])
	}
	entry := doc["provider"].(map[string]any)["apihubagnes"].(map[string]any)
	opts := entry["options"].(map[string]any)
	if opts["baseURL"] != "https://new.example/v1" || opts["apiKey"] != "new-key" || opts["setCacheKey"] != true {
		t.Fatalf("options = %v", opts)
	}
	models := entry["models"].(map[string]any)
	if _, ok := models["agnes-3.0-flash"]; !ok {
		t.Fatalf("existing model lost: %v", models)
	}
	if m, ok := models["agnes-3.0-pro"].(map[string]any); !ok || m["name"] != "agnes-3.0-pro" {
		t.Fatalf("new model = %v", models)
	}

	// A new profile gets its own entry.
	p2 := settings.ToolProfile{Tool: settings.AIToolOpenCode, Name: "Local Qwen", BaseURL: "http://127.0.0.1:8089/v1", Model: "qwen4:35b", NPM: "@ai-sdk/openai"}
	if _, err := e.Apply(p2, "local"); err != nil {
		t.Fatal(err)
	}
	doc = readJSONFile(t, path)
	if doc["model"] != "local-qwen/qwen4:35b" {
		t.Fatalf("model = %v", doc["model"])
	}
	entry = doc["provider"].(map[string]any)["local-qwen"].(map[string]any)
	if entry["npm"] != "@ai-sdk/openai" || entry["name"] != "Local Qwen" {
		t.Fatalf("entry = %v", entry)
	}

	// Import reads the active entry and its key.
	imp, key, ok, err := e.Import(settings.AIToolOpenCode)
	if err != nil || !ok {
		t.Fatalf("import: ok=%v err=%v", ok, err)
	}
	if key != "local" || imp.Entry != "local-qwen" || imp.BaseURL != p2.BaseURL || imp.Model != p2.Model || imp.NPM != "@ai-sdk/openai" || imp.Name != "Local Qwen" {
		t.Fatalf("imported %+v key %q", imp, key)
	}
}

func TestOpenCodeEnvPlaceholderAndFallbackEntry(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, map[string]string{"MY_KEY": "from-env"})
	dir := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `{"provider":{"p":{"options":{"baseURL":"https://x.example/v1","apiKey":"{env:MY_KEY}"}}},"model":"p/m1"}`
	if err := os.WriteFile(filepath.Join(dir, "opencode.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	imp, key, ok, err := e.Import(settings.AIToolOpenCode)
	if err != nil || !ok || key != "from-env" || imp.Model != "m1" || imp.Name != "p" {
		t.Fatalf("import: %+v key=%q ok=%v err=%v", imp, key, ok, err)
	}
	if got := EntryID("中文名称", "tp123"); got != "tp123" {
		t.Fatalf("EntryID fallback = %q", got)
	}
	if got := EntryID("My Relay / v2", "tp123"); got != "my-relay-v2" {
		t.Fatalf("EntryID slug = %q", got)
	}
	// No config yet: Apply creates opencode.json.
	fresh := testEnv(t.TempDir(), nil)
	path, err := fresh.Apply(settings.ToolProfile{Tool: settings.AIToolOpenCode, Name: "Fresh", BaseURL: "https://api.example/v1", Model: "m"}, "k")
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(fresh.Home, ".config", "opencode", "opencode.json") {
		t.Fatalf("path = %q", path)
	}
	doc := readJSONFile(t, path)
	if doc["model"] != "fresh/m" {
		t.Fatalf("doc = %v", doc)
	}
}

func TestGeminiApplyAndImport(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, nil)
	dir := filepath.Join(home, ".gemini")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(envPath, []byte("# comment\nexport GEMINI_API_KEY=old\nGEMINI_MODEL=old-model\nOTHER=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	settingsPath := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(settingsPath, []byte(`{"theme":"dark","security":{"auth":{"selectedType":"oauth-personal"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	p := settings.ToolProfile{Tool: settings.AIToolGemini, Name: "Gemini Relay", BaseURL: "https://gemini.example", Model: "gemini-3.8-flash"}
	got, err := e.Apply(p, "gem-key")
	if err != nil || got != envPath {
		t.Fatalf("apply: path=%q err=%v", got, err)
	}
	b, _ := os.ReadFile(envPath)
	text := string(b)
	for _, want := range []string{"# comment\n", "GEMINI_API_KEY=gem-key\n", "GOOGLE_GEMINI_BASE_URL=https://gemini.example\n", "GEMINI_MODEL=gemini-3.8-flash\n", "OTHER=1\n"} {
		if !strings.Contains(text, want) {
			t.Errorf(".env missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "old-model") || strings.Contains(text, "export GEMINI_API_KEY") {
		t.Errorf("stale .env kept:\n%s", text)
	}
	doc := readJSONFile(t, settingsPath)
	if doc["theme"] != "dark" {
		t.Fatalf("unrelated settings lost: %v", doc)
	}
	auth := doc["security"].(map[string]any)["auth"].(map[string]any)
	if auth["selectedType"] != "gemini-api-key" {
		t.Fatalf("auth = %v", auth)
	}
	imp, key, ok, err := e.Import(settings.AIToolGemini)
	if err != nil || !ok || key != "gem-key" || imp.BaseURL != p.BaseURL || imp.Model != p.Model || imp.Name != "gemini.example" {
		t.Fatalf("import: %+v key=%q ok=%v err=%v", imp, key, ok, err)
	}
}

func TestModelsReadsConfiguredModels(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, nil)
	write := func(rel, text string) {
		t.Helper()
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(".claude", "settings.json"),
		`{"env":{"ANTHROPIC_MODEL":"claude-a","ANTHROPIC_DEFAULT_SONNET_MODEL":"claude-b","ANTHROPIC_SMALL_FAST_MODEL":"claude-a"}}`)
	write(filepath.Join(".codex", "config.toml"),
		"model_provider = \"custom\"\nmodel = \"gpt-codex\"\n\n[model_providers.custom]\nname = \"x\"\nmodel = \"not-top\"\n")
	write(filepath.Join(".config", "opencode", "opencode.jsonc"), `{
  // comment
  "model": "p1/m-current",
  "provider": {
    "p1": {"models": {"m-b": {"name": "B"}, "m-current": {"name": "C"}}},
    "p2": {"models": {"m-a": {"name": "A"}}}
  }
}`)
	write(filepath.Join(".gemini", ".env"), "GEMINI_API_KEY=k\nGEMINI_MODEL=gemini-x\n")

	for _, tc := range []struct {
		tool string
		want []string
	}{
		{settings.AIToolClaude, []string{"claude-a", "claude-b"}},
		{settings.AIToolCodex, []string{"gpt-codex"}},
		{settings.AIToolOpenCode, []string{"m-current", "m-b", "m-a"}},
		{settings.AIToolGemini, []string{"gemini-x"}},
		{"unknown", nil},
	} {
		if got := e.Models(tc.tool); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: models %q, want %q", tc.tool, got, tc.want)
		}
	}
	// No configuration files yet: no models.
	if got := testEnv(t.TempDir(), nil).Models(settings.AIToolClaude); len(got) != 0 {
		t.Fatalf("models without a file: %q", got)
	}
}

func TestPresets(t *testing.T) {
	for _, tool := range []string{settings.AIToolClaude, settings.AIToolCodex, settings.AIToolOpenCode, settings.AIToolGemini} {
		list := Presets(tool)
		if len(list) == 0 {
			t.Fatalf("no presets for %s", tool)
		}
		seen := map[string]bool{}
		for _, pr := range list {
			if pr.Name == "" || pr.Website == "" || pr.KeyURL == "" {
				t.Errorf("%s: incomplete preset %+v", tool, pr)
			}
			p := pr.Profile
			if p.Tool != tool || p.ID == "" || p.Name != pr.Name || p.BaseURL == "" || p.Model == "" {
				t.Errorf("%s: incomplete profile %+v", tool, p)
			}
			if seen[p.ID] {
				t.Errorf("%s: duplicate preset ID %q", tool, p.ID)
			}
			seen[p.ID] = true
			if _, err := settings.CheckBaseURL(p.BaseURL); err != nil {
				t.Errorf("%s: bad preset URL %q: %v", tool, p.BaseURL, err)
			}
		}
	}
	if len(Presets("unknown")) != 0 {
		t.Fatal("presets for an unknown tool")
	}
}

// TestConfiguredFollowsConfigFiles: a tool is available when its own
// configuration file exists, not when its CLI is found. This is the rule
// CC-Switch uses and is why Codex/OpenCode show up even without a launcher
// on PATH. Environment overrides move the file as they do for Path.
func TestConfiguredFollowsConfigFiles(t *testing.T) {
	home := t.TempDir()
	vars := map[string]string{}
	e := testEnv(home, vars)

	write := func(rel string) {
		t.Helper()
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Nothing configured yet.
	for _, tool := range []string{settings.AIToolClaude, settings.AIToolCodex, settings.AIToolOpenCode, settings.AIToolGemini} {
		if e.Configured(tool) {
			t.Errorf("%s configured without a file", tool)
		}
	}

	write(filepath.Join(".claude", "settings.json"))
	if !e.Configured(settings.AIToolClaude) {
		t.Error("Claude settings.json not detected")
	}
	write(filepath.Join(".codex", "config.toml"))
	if !e.Configured(settings.AIToolCodex) {
		t.Error("Codex config.toml not detected")
	}
	write(filepath.Join(".config", "opencode", "opencode.jsonc"))
	if !e.Configured(settings.AIToolOpenCode) {
		t.Error("OpenCode opencode.jsonc not detected")
	}
	write(filepath.Join(".gemini", ".env"))
	if !e.Configured(settings.AIToolGemini) {
		t.Error("Gemini .env not detected")
	}

	// Legacy Claude name and OpenCode's plain json are accepted too.
	home2 := t.TempDir()
	e2 := testEnv(home2, nil)
	if e2.Configured(settings.AIToolClaude) || e2.Configured(settings.AIToolOpenCode) {
		t.Fatal("a tool is configured in an empty home")
	}
	os.MkdirAll(filepath.Join(home2, ".claude"), 0o755)
	os.WriteFile(filepath.Join(home2, ".claude", "claude.json"), []byte("{}"), 0o644)
	if !e2.Configured(settings.AIToolClaude) {
		t.Error("legacy claude.json not detected")
	}
	os.MkdirAll(filepath.Join(home2, ".config", "opencode"), 0o755)
	os.WriteFile(filepath.Join(home2, ".config", "opencode", "opencode.json"), []byte("{}"), 0o644)
	if !e2.Configured(settings.AIToolOpenCode) {
		t.Error("opencode.json not detected")
	}

	// Directory overrides move the file.
	home3 := t.TempDir()
	custom := filepath.Join(home3, "custom-codex")
	os.MkdirAll(custom, 0o755)
	os.WriteFile(filepath.Join(custom, "config.toml"), []byte(""), 0o644)
	vars3 := map[string]string{"CODEX_HOME": custom}
	e3 := testEnv(home3, vars3)
	if !e3.Configured(settings.AIToolCodex) {
		t.Error("CODEX_HOME override not detected")
	}

	// OPENCODE_CONFIG points at a file outside the default directory.
	home4 := t.TempDir()
	customCfg := filepath.Join(home4, "my-opencode.json")
	os.WriteFile(customCfg, []byte("{}"), 0o644)
	e4 := testEnv(home4, map[string]string{"OPENCODE_CONFIG": customCfg})
	if !e4.Configured(settings.AIToolOpenCode) {
		t.Error("OPENCODE_CONFIG override not detected")
	}
}

// TestModelListReadsAllSources: CC-Switch shows every model a tool's
// configuration knows, with the human-readable name when present. Codex's
// model_catalog_json and Claude's *_MODEL_NAME keys are the sources that
// were missing before.
func TestModelListReadsAllSources(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, nil)
	write := func(rel, text string) {
		t.Helper()
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(".claude", "settings.json"), `{"env":{
		"ANTHROPIC_MODEL":"claude-sonnet-5",
		"ANTHROPIC_MODEL_NAME":"Sonnet Five",
		"ANTHROPIC_DEFAULT_OPUS_MODEL":"claude-opus-5",
		"ANTHROPIC_DEFAULT_OPUS_MODEL_NAME":"Opus Five",
		"CLAUDE_CODE_SUBAGENT_MODEL":"sub-model"
	}}`)
	write(filepath.Join(".codex", "config.toml"), "model = \"agnes-2.5-flash\"\nmodel_catalog_json = \"catalog.json\"\n")
	write(filepath.Join(".codex", "catalog.json"), `{"models":[
		{"slug":"agnes-2.5-flash","display_name":"Agnes 2.5"},
		{"slug":"agnes-3.0-flash","displayName":"Agnes 3.0"}
	]}`)

	claude := e.ModelList(settings.AIToolClaude)
	byID := map[string]Model{}
	for _, m := range claude {
		byID[m.ID] = m
	}
	if byID["claude-sonnet-5"].Name != "Sonnet Five" {
		t.Errorf("Claude display name: %+v", byID["claude-sonnet-5"])
	}
	if byID["claude-opus-5"].Name != "Opus Five" {
		t.Errorf("Claude opus display name: %+v", byID["claude-opus-5"])
	}
	if _, ok := byID["sub-model"]; !ok {
		t.Errorf("Claude subagent model missing: %+v", claude)
	}

	codex := e.ModelList(settings.AIToolCodex)
	if len(codex) != 2 {
		t.Fatalf("Codex models %+v, want 2", codex)
	}
	if codex[0].ID != "agnes-2.5-flash" || codex[0].Name != "Agnes 2.5" {
		t.Errorf("Codex first model %+v", codex[0])
	}
	if codex[1].ID != "agnes-3.0-flash" || codex[1].Name != "Agnes 3.0" {
		t.Errorf("Codex catalog model %+v", codex[1])
	}
}

// TestModelGroupsSeparatesByPlatform: each platform's models are grouped by
// their own slots, the way CC-Switch shows them.
func TestModelGroupsSeparatesByPlatform(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, nil)
	write := func(rel, text string) {
		t.Helper()
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(".claude", "settings.json"), `{"env":{
		"ANTHROPIC_DEFAULT_SONNET_MODEL":"claude-sonnet-5","ANTHROPIC_DEFAULT_SONNET_MODEL_NAME":"Sonnet Five",
		"ANTHROPIC_DEFAULT_OPUS_MODEL":"claude-opus-5","ANTHROPIC_DEFAULT_FABLE_MODEL":"claude-fable-5",
		"ANTHROPIC_DEFAULT_HAIKU_MODEL":"claude-haiku-5-5","CLAUDE_CODE_SUBAGENT_MODEL":"sub"
	}}`)
	write(filepath.Join(".codex", "config.toml"), "model = \"gpt-5\"\n[agents]\ndefault_subagent_model = \"sub-model\"\n")
	write(filepath.Join(".config", "opencode", "opencode.json"), `{"model":"p1/a","provider":{
		"p1":{"models":{"a":{"name":"Model A"},"b":{}}},
		"p2":{"models":{"c":{}}}
	}}`)
	write(filepath.Join(".gemini", ".env"), "GEMINI_MODEL=gemini-x\n")

	claude := e.ModelGroups(settings.AIToolClaude)
	if len(claude) != 5 {
		t.Fatalf("Claude groups %+v, want 5", claude)
	}
	if claude[0].Label != "Sonnet" || claude[0].ID != "claude-sonnet-5" || claude[0].Name != "Sonnet Five" {
		t.Errorf("Claude Sonnet %+v", claude[0])
	}
	if claude[4].Label != "Subagent" || claude[4].ID != "sub" {
		t.Errorf("Claude Subagent %+v", claude[4])
	}

	codex := e.ModelGroups(settings.AIToolCodex)
	if len(codex) != 2 || codex[0].Label != "Default" || codex[0].ID != "gpt-5" ||
		codex[1].Label != "Subagent" || codex[1].ID != "sub-model" {
		t.Errorf("Codex groups %+v", codex)
	}

	opencode := e.ModelGroups(settings.AIToolOpenCode)
	if len(opencode) != 3 {
		t.Fatalf("OpenCode groups %+v, want 3", opencode)
	}
	if opencode[0].Label != "p1" || opencode[0].ID != "a" || opencode[0].Name != "Model A" {
		t.Errorf("OpenCode first %+v", opencode[0])
	}

	gemini := e.ModelGroups(settings.AIToolGemini)
	if len(gemini) != 1 || gemini[0].ID != "gemini-x" {
		t.Errorf("Gemini groups %+v", gemini)
	}
}

// TestPlatformsSeparatesProviders: a tool's configuration can contain
// several suppliers. Each one is returned as its own platform with only its
// own models, so the UI can render one card per platform like CC-Switch.
func TestPlatformsSeparatesProviders(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, map[string]string{"OPENAI_API_KEY": "sk-env"})
	write := func(rel, text string) {
		t.Helper()
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(".config", "opencode", "opencode.json"), `{"model":"deepseek/deepseek-chat","provider":{
		"deepseek":{"name":"DeepSeek","npm":"@ai-sdk/openai-compatible","options":{"baseURL":"https://api.deepseek.com/v1","apiKey":"sk-deepseek"},"models":{"deepseek-chat":{"name":"DeepSeek Chat"},"deepseek-reasoner":{}}},
		"kimi":{"name":"Kimi For Coding","options":{"baseURL":"https://api.kimi.com/coding/v1","apiKey":"{env:OPENAI_API_KEY}"},"models":{"kimi-for-coding":{}}}
	}}`)
	opencode := e.Platforms(settings.AIToolOpenCode)
	if len(opencode) != 2 {
		t.Fatalf("OpenCode platforms %+v, want 2", opencode)
	}
	if opencode[0].ConfigID != "deepseek" || opencode[0].Name != "DeepSeek" || !opencode[0].Current {
		t.Errorf("DeepSeek platform %+v", opencode[0])
	}
	if opencode[0].Secret != "sk-deepseek" || len(opencode[0].Models) != 2 {
		t.Errorf("DeepSeek secret/models %+v", opencode[0])
	}
	if opencode[1].ConfigID != "kimi" || opencode[1].Current || opencode[1].Secret != "sk-env" {
		t.Errorf("Kimi platform %+v", opencode[1])
	}
	if len(opencode[1].Models) != 1 || opencode[1].Models[0].ID != "kimi-for-coding" {
		t.Errorf("Kimi models %+v", opencode[1].Models)
	}

	write(filepath.Join(".codex", "config.toml"), `model_provider = "kimi"
model = "kimi-for-coding"
[model_providers.kimi]
name = "Kimi For Coding"
base_url = "https://api.kimi.com/coding/v1"
wire_api = "responses"
[model_providers.deepseek]
name = "DeepSeek"
base_url = "https://api.deepseek.com/v1"
wire_api = "chat"
`)
	write(filepath.Join(".codex", "auth.json"), `{"OPENAI_API_KEY":"sk-codex"}`)
	codex := e.Platforms(settings.AIToolCodex)
	if len(codex) != 2 {
		t.Fatalf("Codex platforms %+v, want 2", codex)
	}
	if codex[0].ConfigID != "deepseek" || codex[0].Current || codex[0].WireAPI != "chat" {
		t.Errorf("Codex DeepSeek %+v", codex[0])
	}
	if codex[1].ConfigID != "kimi" || !codex[1].Current || codex[1].Secret != "sk-codex" {
		t.Errorf("Codex Kimi %+v", codex[1])
	}
	if len(codex[1].Models) != 1 || codex[1].Models[0].ID != "kimi-for-coding" || codex[1].Models[0].Role != "Default" {
		t.Errorf("Codex Kimi models %+v", codex[1].Models)
	}
}

// TestAdditiveCapability: only OpenCode keeps several providers in one
// config; Claude Code, Codex and Gemini CLI are switch tools. This mirrors
// CC-Switch's AppSpec::additive flag and decides which card actions apply.
func TestAdditiveCapability(t *testing.T) {
	for _, tc := range []struct {
		tool string
		want bool
	}{
		{settings.AIToolOpenCode, true},
		{settings.AIToolClaude, false},
		{settings.AIToolCodex, false},
		{settings.AIToolGemini, false},
	} {
		if got := Additive(tc.tool); got != tc.want {
			t.Errorf("Additive(%s) = %v, want %v", tc.tool, got, tc.want)
		}
	}
	for _, fn := range []func() (string, error){
		func() (string, error) { return AddProvider(settings.ToolProfile{Tool: settings.AIToolClaude}, "k") },
		func() (string, error) { return RemoveProvider(settings.AIToolClaude, "x") },
		func() (string, error) { return SetDefault(settings.ToolProfile{Tool: settings.AIToolGemini}) },
	} {
		if _, err := fn(); err == nil {
			t.Error("additive operation on a switch tool must fail")
		}
	}
}

// TestAdditiveOpenCodeAddRemoveDefault: adding a provider keeps the current
// default and the other providers, removing one leaves the rest, and setting
// a default only moves the top-level model pointer.
func TestAdditiveOpenCodeAddRemoveDefault(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, nil)
	dir := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "opencode.jsonc")
	initial := `{
  "provider": {
    "first": {"npm": "@ai-sdk/openai-compatible", "name": "First", "options": {"baseURL": "https://first.example/v1", "apiKey": "k1"}, "models": {"m1": {"name": "M1"}}},
  },
  "model": "first/m1",
}`
	if err := os.WriteFile(path, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	second := settings.ToolProfile{Tool: settings.AIToolOpenCode, Name: "Second", BaseURL: "https://second.example/v1", Model: "m2", Entry: "second"}
	if _, err := e.AddProvider(second, "k2"); err != nil {
		t.Fatal(err)
	}
	doc := readJSONFile(t, path)
	if doc["model"] != "first/m1" {
		t.Fatalf("add must not change default, got %v", doc["model"])
	}
	providers := doc["provider"].(map[string]any)
	if len(providers) != 2 || providers["first"] == nil || providers["second"] == nil {
		t.Fatalf("providers after add %v", providers)
	}

	// Setting the default points at the second provider without removing the first.
	if _, err := e.SetDefault(second); err != nil {
		t.Fatal(err)
	}
	doc = readJSONFile(t, path)
	if doc["model"] != "second/m2" {
		t.Fatalf("default = %v", doc["model"])
	}
	if len(doc["provider"].(map[string]any)) != 2 {
		t.Fatalf("set default removed a provider: %v", doc["provider"])
	}

	// Removing the default clears the pointer, other providers stay.
	if _, err := e.RemoveProvider(settings.AIToolOpenCode, "second"); err != nil {
		t.Fatal(err)
	}
	doc = readJSONFile(t, path)
	if _, ok := doc["model"]; ok {
		t.Fatalf("default not cleared after removing it: %v", doc["model"])
	}
	providers = doc["provider"].(map[string]any)
	if len(providers) != 1 || providers["first"] == nil {
		t.Fatalf("providers after remove %v", providers)
	}

	// Reading the config shows the single remaining provider as the platform.
	platforms := e.Platforms(settings.AIToolOpenCode)
	if len(platforms) != 1 || platforms[0].ConfigID != "first" {
		t.Fatalf("platforms %+v", platforms)
	}
}
