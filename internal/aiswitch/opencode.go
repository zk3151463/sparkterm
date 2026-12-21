package aiswitch

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/zk3151463/sparkterm/internal/settings"
)

const defaultOpenCodeNPM = "@ai-sdk/openai-compatible"

// readOpenCodeDoc reads the config as an object, tolerating a missing file.
func (e Env) readOpenCodeDoc(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	doc, err := parseJSONC(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return doc, nil
}

// writeOpenCodeEntry writes p into the config's provider map, preserving
// every other provider and the entry's other models and options. It returns
// the provider key it wrote. It does not touch the top-level model, so an
// additive tool can hold many providers while only one is the default.
func writeOpenCodeEntry(doc map[string]any, p settings.ToolProfile, key string) string {
	providers := mapOf(doc["provider"])
	if providers == nil {
		providers = map[string]any{}
	} else {
		providers = cloneMap(providers)
	}
	entryKey := p.Entry
	if entryKey == "" {
		entryKey = EntryID(p.Name, p.ID)
	}
	entry := mapOf(providers[entryKey])
	if entry == nil {
		entry = map[string]any{}
	} else {
		entry = cloneMap(entry)
	}
	npm := strings.TrimSpace(p.NPM)
	if npm == "" {
		if s := strings.TrimSpace(str(entry["npm"])); s != "" {
			npm = s
		} else {
			npm = defaultOpenCodeNPM
		}
	}
	entry["npm"] = npm
	name := p.Name
	if name == "" {
		name = p.Model
	}
	entry["name"] = name
	opts := mapOf(entry["options"])
	if opts == nil {
		opts = map[string]any{}
	} else {
		opts = cloneMap(opts)
	}
	opts["baseURL"] = p.BaseURL
	opts["apiKey"] = key
	entry["options"] = opts
	models := mapOf(entry["models"])
	if models == nil {
		models = map[string]any{}
	} else {
		models = cloneMap(models)
	}
	if cur, ok := models[p.Model].(map[string]any); ok {
		model := cloneMap(cur)
		if strings.TrimSpace(str(model["name"])) == "" {
			model["name"] = p.Model
		}
		models[p.Model] = model
	} else if _, ok := models[p.Model]; !ok {
		models[p.Model] = map[string]any{"name": p.Model}
	}
	entry["models"] = models
	providers[entryKey] = entry
	doc["provider"] = providers
	return entryKey
}

func (e Env) applyOpenCode(p settings.ToolProfile, key string) (string, error) {
	path := e.opencodePath()
	doc, err := e.readOpenCodeDoc(path)
	if err != nil {
		return "", err
	}
	entryKey := writeOpenCodeEntry(doc, p, key)
	doc["model"] = entryKey + "/" + p.Model
	if err := writeJSON(path, doc); err != nil {
		return "", err
	}
	return path, nil
}

// addOpenCodeProvider writes p into the provider map without changing the
// current default. This is the additive "add to config" action: the other
// providers stay and keep working. The first provider becomes the default.
func (e Env) addOpenCodeProvider(p settings.ToolProfile, key string) (string, error) {
	path := e.opencodePath()
	doc, err := e.readOpenCodeDoc(path)
	if err != nil {
		return "", err
	}
	entryKey := writeOpenCodeEntry(doc, p, key)
	if strings.TrimSpace(str(doc["model"])) == "" {
		doc["model"] = entryKey + "/" + p.Model
	}
	if err := writeJSON(path, doc); err != nil {
		return "", err
	}
	return path, nil
}

// setOpenCodeDefault points the top-level model at p's provider and model.
func (e Env) setOpenCodeDefault(p settings.ToolProfile) (string, error) {
	path := e.opencodePath()
	doc, err := e.readOpenCodeDoc(path)
	if err != nil {
		return "", err
	}
	entryKey := p.Entry
	if entryKey == "" {
		entryKey = EntryID(p.Name, p.ID)
	}
	doc["model"] = entryKey + "/" + p.Model
	if err := writeJSON(path, doc); err != nil {
		return "", err
	}
	return path, nil
}

// removeOpenCodeProvider deletes one provider entry, leaving the others in
// place. If the removed provider was the default, the top-level model is
// cleared so the tool falls back to its own default.
func (e Env) removeOpenCodeProvider(id string) (string, error) {
	path := e.opencodePath()
	doc, err := e.readOpenCodeDoc(path)
	if err != nil {
		return "", err
	}
	providers := mapOf(doc["provider"])
	if providers != nil {
		providers = cloneMap(providers)
		delete(providers, id)
		doc["provider"] = providers
	}
	ref := strings.TrimSpace(str(doc["model"]))
	if ref == id || strings.HasPrefix(ref, id+"/") {
		delete(doc, "model")
	}
	if err := writeJSON(path, doc); err != nil {
		return "", err
	}
	return path, nil
}

func (e Env) importOpenCode() (settings.ToolProfile, string, bool, error) {
	path := e.opencodePath()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings.ToolProfile{}, "", false, nil
	}
	if err != nil {
		return settings.ToolProfile{}, "", false, err
	}
	doc, err := parseJSONC(b)
	if err != nil {
		return settings.ToolProfile{}, "", false, fmt.Errorf("%s: %w", path, err)
	}
	ref := strings.TrimSpace(str(doc["model"]))
	entryKey, model, ok := strings.Cut(ref, "/")
	if !ok || entryKey == "" || model == "" {
		return settings.ToolProfile{}, "", false, nil
	}
	entry := mapOf(mapOf(doc["provider"])[entryKey])
	if entry == nil {
		return settings.ToolProfile{}, "", false, nil
	}
	opts := mapOf(entry["options"])
	base := strings.TrimSpace(str(opts["baseURL"]))
	if base == "" {
		return settings.ToolProfile{}, "", false, nil
	}
	key := strings.TrimSpace(str(opts["apiKey"]))
	if strings.HasPrefix(key, "{env:") && strings.HasSuffix(key, "}") {
		key = e.getenv(strings.TrimSpace(key[5 : len(key)-1]))
	}
	name := strings.TrimSpace(str(entry["name"]))
	if name == "" {
		name = entryKey
	}
	p := settings.ToolProfile{
		Tool: settings.AIToolOpenCode, Name: name, BaseURL: base, Model: model,
		NPM: strings.TrimSpace(str(entry["npm"])), Entry: entryKey,
	}
	return p, key, true, nil
}

// parseJSONC reads a JSON object that may contain // and /* */ comments
// and trailing commas, as OpenCode's opencode.jsonc allows.
func parseJSONC(src []byte) (map[string]any, error) {
	src = bytes.TrimPrefix(src, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(src)) == 0 {
		return map[string]any{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(stripJSONC(src)))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if doc == nil {
		doc = map[string]any{}
	}
	return doc, nil
}

// stripJSONC removes comments and trailing commas outside strings.
func stripJSONC(src []byte) []byte {
	var out []byte
	inStr, esc := false, false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inStr {
			out = append(out, c)
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			out = append(out, c)
			continue
		}
		if c == '/' && i+1 < len(src) {
			switch src[i+1] {
			case '/':
				for i < len(src) && src[i] != '\n' {
					i++
				}
				if i < len(src) {
					out = append(out, '\n')
				}
				continue
			case '*':
				i += 2
				for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
					if src[i] == '\n' {
						out = append(out, '\n')
					}
					i++
				}
				i++
				continue
			}
		}
		out = append(out, c)
	}
	var res []byte
	inStr, esc = false, false
	for i := 0; i < len(out); i++ {
		c := out[i]
		if inStr {
			res = append(res, c)
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			res = append(res, c)
			continue
		}
		if c == ',' {
			j := i + 1
			for j < len(out) && (out[j] == ' ' || out[j] == '\t' || out[j] == '\n' || out[j] == '\r') {
				j++
			}
			if j < len(out) && (out[j] == '}' || out[j] == ']') {
				continue
			}
		}
		res = append(res, c)
	}
	return res
}
