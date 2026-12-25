package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/zk3151463/sparkterm/internal/ai/agent"
	"github.com/zk3151463/sparkterm/internal/ai/llm"
	"github.com/zk3151463/sparkterm/internal/keychain"
	"github.com/zk3151463/sparkterm/internal/settings"
	"github.com/zk3151463/sparkterm/locales"
)

// sseChatServer answers Chat Completions with content and a usage chunk.
func sseChatServer(t *testing.T, content string, in, out int) (*httptest.Server, *atomic.Int32, *atomic.Value) {
	t.Helper()
	var calls atomic.Int32
	var model atomic.Value
	text, _ := json.Marshal(content)
	body := fmt.Sprintf("data: {\"choices\":[{\"delta\":{\"content\":%s},\"finish_reason\":\"stop\"}]}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":%d,\"completion_tokens\":%d}}\n\ndata: [DONE]\n\n", text, in, out)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, _ := io.ReadAll(r.Body)
		var req struct {
			Model string `json:"model"`
		}
		_ = json.Unmarshal(raw, &req)
		model.Store(req.Model)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, body)
	}))
	return srv, &calls, &model
}

// TestAIFailoverRoutesToFallbackProvider: a provider that fails before any
// reply goes to its configured fallback with that provider's own model,
// the pane notes who answered, and the fallback's tokens are logged.
func TestAIFailoverRoutesToFallbackProvider(t *testing.T) {
	var primaryCalls atomic.Int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryCalls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, `{"error":{"message":"overloaded"}}`)
	}))
	defer primary.Close()
	backup, backupCalls, backupModel := sseChatServer(t, "from backup", 10, 4)
	defer backup.Close()

	a, tt := newTestApp(t)
	h := savedHost(t, a, "failover", "127.0.0.1")
	consentHost(t, a, h.ID)
	s := a.Settings()
	s.AIProviders = []settings.AIProvider{
		{ID: "p1", Name: "Primary", BaseURL: primary.URL, Model: "model-a", Fallbacks: []string{"p2"}},
		{ID: "p2", Name: "Backup", BaseURL: backup.URL, Model: "model-b"},
	}
	s.AIDefaultProvider = "p1"
	for _, id := range []string{"p1", "p2"} {
		if err := a.kc.Set(keychain.AIKey(id), []byte("test-key-not-real")); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	id, err := a.OpenAI(h.ID, openAt{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	a.SendAI(id, "hello")
	waitFor(t, tt, "fallback answer", func() bool { return !a.conns[id].ai.running && paneHas(a, id, "from backup") })
	if primaryCalls.Load() != 1 || backupCalls.Load() != 1 {
		t.Fatalf("primary=%d backup=%d", primaryCalls.Load(), backupCalls.Load())
	}
	if m, _ := backupModel.Load().(string); m != "model-b" {
		t.Fatalf("fallback saw model %q", m)
	}
	if got := a.todayTokens(); got != 14 {
		t.Fatalf("logged tokens %d", got)
	}
	parts := a.todayUsageParts()
	if len(parts) != 1 || parts[0].Provider != "Backup" || parts[0].Tokens != 14 {
		t.Fatalf("usage by provider %+v", parts)
	}
	if sum := a.aiUsageSummary(locales.In(i18n.Locale())); !strings.Contains(sum, "Backup") {
		t.Fatalf("usage summary %q", sum)
	}
	found := false
	for _, it := range a.conns[id].ai.items {
		if it.kind == "sys" && strings.Contains(it.text, "Primary") && strings.Contains(it.text, "Backup") {
			found = true
		}
	}
	if !found {
		t.Fatalf("timeline missing the failover note: %#v", a.conns[id].ai.items)
	}
}

// TestAIDailyBudgetWarnsThenBlocks: usage is logged per day, warns at 80%
// of the budget, notes the limit, and stops new turns once it is reached.
func TestAIDailyBudgetWarnsThenBlocks(t *testing.T) {
	srv, calls, _ := sseChatServer(t, "done", 85, 0)
	defer srv.Close()
	a, tt := newTestApp(t)
	h := savedHost(t, a, "budget", "127.0.0.1")
	consentHost(t, a, h.ID)
	s := a.Settings()
	s.AIProviders = []settings.AIProvider{{ID: "p", Name: "Provider", BaseURL: srv.URL, Model: "m"}}
	s.AIDefaultProvider = "p"
	s.AIDailyTokenBudget = 100
	if err := a.kc.Set(keychain.AIKey("p"), []byte("test-key-not-real")); err != nil {
		t.Fatal(err)
	}
	if err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	id, err := a.OpenAI(h.ID, openAt{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := a.conns[id]
	done := func(n int) {
		waitFor(t, tt, "turn done", func() bool { return !c.ai.running && calls.Load() == int32(n) })
		tt.Frame()
	}
	a.SendAI(id, "one")
	done(1)
	if a.todayTokens() != 85 {
		t.Fatalf("tokens after first turn %d", a.todayTokens())
	}
	if !paneHas(a, id, "80%") {
		t.Fatalf("missing the warning note: %#v", c.ai.items)
	}
	a.SendAI(id, "two")
	done(2)
	if a.todayTokens() != 170 {
		t.Fatalf("tokens after second turn %d", a.todayTokens())
	}
	if !paneHas(a, id, "170/100") {
		t.Fatalf("missing the limit note: %#v", c.ai.items)
	}
	a.SendAI(id, "three")
	tt.Frame()
	if calls.Load() != 2 {
		t.Fatalf("turn ran over budget: %d calls", calls.Load())
	}
	last := c.ai.items[len(c.ai.items)-1]
	if last.kind != "err" || last.text != "budget" {
		t.Fatalf("blocked turn said %q (%s)", last.text, last.kind)
	}
}

// TestAIBudgetStopsMidTurn: once today's budget is used up, further model
// calls of a turn that is already running stop too.
func TestAIBudgetStopsMidTurn(t *testing.T) {
	srv, calls, _ := sseChatServer(t, "late answer", 60, 0)
	defer srv.Close()
	a, tt := newTestApp(t)
	h := savedHost(t, a, "budget-mid", "127.0.0.1")
	consentHost(t, a, h.ID)
	s := a.Settings()
	s.AIProviders = []settings.AIProvider{{ID: "p", Name: "Provider", BaseURL: srv.URL, Model: "m"}}
	s.AIDefaultProvider = "p"
	s.AIDailyTokenBudget = 100
	if err := a.kc.Set(keychain.AIKey("p"), []byte("test-key-not-real")); err != nil {
		t.Fatal(err)
	}
	if err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	id, err := a.OpenAI(h.ID, openAt{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	c := a.conns[id]
	box := &modelBox{}
	if err := a.configureModelBox(c, box); err != nil {
		t.Fatal(err)
	}
	// The budget runs out while the turn is between model calls.
	a.noteAIUsage(id, "p", 100, llm.Request{}, llm.Message{Usage: llm.Usage{InputTokens: 100, Reported: true}})
	_, err = box.Stream(context.Background(), llm.Request{Messages: []llm.Message{{Role: "user", Content: "next"}}}, nil)
	if !errors.Is(err, errAIBudget) {
		t.Fatalf("mid-turn call error %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("provider called %d times over budget", calls.Load())
	}
	tt.Frame()
	if !paneHas(a, id, "100/100") {
		t.Fatalf("missing the limit note: %#v", c.ai.items)
	}
}

// TestAISendAllAsksEveryAssistant: one question goes to every idle AI pane
// of the active tab at once; a pane holding another draft is left alone.
func TestAISendAllAsksEveryAssistant(t *testing.T) {
	a, tt := newTestApp(t)
	h := savedHost(t, a, "fanout", "127.0.0.1")
	consentHost(t, a, h.ID)
	a.newModel = func(*conn) agent.Streamer {
		return &replyModel{replies: []llm.Message{{Role: "assistant", Content: "parallel answer"}}}
	}
	id1, err := a.OpenAI(h.ID, openAt{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// A tab holds one assistant, so the second is in a tab of its own.
	id2, err := a.OpenAI(h.ID, openAt{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if id1 == id2 || !a.canFanoutAI() || len(a.aiFanoutPanes()) != 2 {
		t.Fatalf("panes %d %d fanout %v (%d)", id1, id2, a.canFanoutAI(), len(a.aiFanoutPanes()))
	}
	a.conns[id1].ai.input = "compare this"
	a.SendAIAll(id1)
	waitFor(t, tt, "both answered", func() bool {
		return paneHas(a, id1, "parallel answer") && paneHas(a, id2, "parallel answer") &&
			paneHas(a, id1, "compare this") && paneHas(a, id2, "compare this")
	})

	// Another pane with its own draft keeps it and receives nothing.
	a.conns[id2].ai.input = "my own draft"
	before := len(a.conns[id2].ai.items)
	a.conns[id1].ai.input = "second question"
	a.SendAIAll(id1)
	tt.Frame()
	if len(a.conns[id2].ai.items) != before || a.conns[id2].ai.input != "my own draft" {
		t.Fatal("pane with a draft was overwritten")
	}
	if a.conns[id1].ai.running || a.conns[id1].ai.input != "second question" {
		t.Fatal("question was sent with no other pane able to take it")
	}
	last := a.conns[id1].ai.items[len(a.conns[id1].ai.items)-1]
	if last.kind != "sys" || !strings.Contains(last.text, "No other idle assistant") {
		t.Fatalf("skipped fan-out said %q (%s)", last.text, last.kind)
	}
}

// TestAISendAllCarriesAttachments: the question's files travel with it to
// every pane, so each assistant sees the same question.
func TestAISendAllCarriesAttachments(t *testing.T) {
	a, tt := newTestApp(t)
	h := savedHost(t, a, "fanout-files", "127.0.0.1")
	consentHost(t, a, h.ID)
	a.newModel = func(*conn) agent.Streamer {
		return &replyModel{replies: []llm.Message{{Role: "assistant", Content: "seen"}}}
	}
	id1, err := a.OpenAI(h.ID, openAt{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	id2, err := a.OpenAI(h.ID, openAt{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.conns[id1].ai.attach = []*aiAttach{{name: "notes.txt", data: []byte("hello file")}}
	a.SendAIAll(id1)
	waitFor(t, tt, "both answered", func() bool {
		return paneHas(a, id1, "seen") && paneHas(a, id2, "seen")
	})
	for _, id := range []int{id1, id2} {
		found := false
		for _, it := range a.conns[id].ai.items {
			if it.kind == "user" && len(it.files) == 1 && it.files[0].name == "notes.txt" && string(it.files[0].data) == "hello file" {
				found = true
			}
		}
		if !found {
			t.Fatalf("pane %d did not get the attachment: %#v", id, a.conns[id].ai.items)
		}
	}
}
