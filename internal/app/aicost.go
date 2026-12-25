package app

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/zk3151463/sparkterm/internal/ai/agent"
	"github.com/zk3151463/sparkterm/internal/ai/llm"
	"github.com/zk3151463/sparkterm/internal/settings"
	"github.com/zk3151463/sparkterm/locales"
)

// Cost governance and BYOK routing.
//
// Every built-in assistant completion reports its tokens (or is estimated
// from the text when the endpoint reports none) into a small per-day log
// in the data folder. The daily token budget in Settings warns at 80% and
// stops new turns once it is used up. A provider may name fallback
// providers: when its request fails before any reply arrives, the same
// request goes to the next provider with that provider's own model and
// key, and the pane notes who answered.

// aiUsageDay is one day's token use of the built-in assistants.
type aiUsageDay struct {
	Input     int            `json:"input"`
	Output    int            `json:"output"`
	Requests  int            `json:"requests"`
	Providers map[string]int `json:"providers,omitempty"`
}

func (d *aiUsageDay) total() int { return d.Input + d.Output }

// aiUsageFile is the usage log: days by YYYY-MM-DD, and the last day a
// threshold notice was shown for the current budget.
type aiUsageFile struct {
	Days   map[string]*aiUsageDay `json:"days,omitempty"`
	Warned string                 `json:"warnedDay,omitempty"`
	Full   string                 `json:"fullDay,omitempty"`
}

const aiUsageKeepDays = 120

// usageDay is the log's day key for t.
func usageDay(t time.Time) string { return t.Format("2006-01-02") }

// usagePath is the usage log in the data folder, "" when there is none.
func (a *App) usagePath() string {
	if a.p.DataDir == "" {
		return ""
	}
	return filepath.Join(a.p.DataDir, "aiusage.json")
}

// loadUsageLocked reads the log once. aiUsageMu must be held.
func (a *App) loadUsageLocked() *aiUsageFile {
	if a.aiUsageLog != nil {
		return a.aiUsageLog
	}
	u := &aiUsageFile{Days: map[string]*aiUsageDay{}}
	if path := a.usagePath(); path != "" {
		if b, err := os.ReadFile(path); err == nil {
			var parsed aiUsageFile
			if json.Unmarshal(b, &parsed) == nil {
				if parsed.Days != nil {
					u = &parsed
				}
			}
		}
	}
	a.aiUsageLog = u
	return u
}

// saveUsageLocked writes the log, best effort: a usage log that cannot be
// saved never fails a turn. aiUsageMu must be held.
func (a *App) saveUsageLocked() {
	path := a.usagePath()
	if path == "" {
		return
	}
	b, err := json.MarshalIndent(a.aiUsageLog, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, append(b, '\n'), 0o600)
}

// pruneUsageLocked drops the oldest days beyond aiUsageKeepDays.
func pruneUsageLocked(u *aiUsageFile) {
	if len(u.Days) <= aiUsageKeepDays {
		return
	}
	days := make([]string, 0, len(u.Days))
	for d := range u.Days {
		days = append(days, d)
	}
	sort.Strings(days)
	for _, d := range days[:len(days)-aiUsageKeepDays] {
		delete(u.Days, d)
	}
}

// todayTokens is the tokens the built-in assistants used today.
func (a *App) todayTokens() int {
	a.aiUsageMu.Lock()
	defer a.aiUsageMu.Unlock()
	u := a.loadUsageLocked()
	if d := u.Days[usageDay(time.Now())]; d != nil {
		return d.total()
	}
	return 0
}

// aiUsagePart is one provider's tokens today.
type aiUsagePart struct {
	Provider string
	Tokens   int
}

// todayUsageParts lists the providers that used tokens today, most first.
// It runs on the UI thread, since it reads provider labels.
func (a *App) todayUsageParts() []aiUsagePart {
	a.aiUsageMu.Lock()
	var parts []aiUsagePart
	if d := a.loadUsageLocked().Days[usageDay(time.Now())]; d != nil {
		for id, n := range d.Providers {
			parts = append(parts, aiUsagePart{Provider: id, Tokens: n})
		}
	}
	a.aiUsageMu.Unlock()
	for i := range parts {
		if p := a.providerByID(parts[i].Provider); p != nil {
			parts[i].Provider = providerName(*p)
		}
	}
	sort.Slice(parts, func(i, j int) bool {
		if parts[i].Tokens != parts[j].Tokens {
			return parts[i].Tokens > parts[j].Tokens
		}
		return parts[i].Provider < parts[j].Provider
	})
	return parts
}

// aiUsageSummary is the budget row's subtitle: today's tokens and, when
// reported, which providers spent them.
func (a *App) aiUsageSummary(m locales.Messages) string {
	out := m.AiUsageToday(strconv.Itoa(a.todayTokens()))
	const maxParts = 4
	var shown []string
	for i, p := range a.todayUsageParts() {
		if i == maxParts {
			break
		}
		shown = append(shown, m.AiUsageProvider(p.Provider, strconv.Itoa(p.Tokens)))
	}
	if len(shown) > 0 {
		out += " · " + strings.Join(shown, " · ")
	}
	return out
}

// estimateTokens is a rough count for endpoints that report no usage: a
// few characters per token, counting CJK text at about one per character.
func estimateTokens(s string) int {
	if s == "" {
		return 0
	}
	n, cjk := 0, 0
	for _, r := range s {
		n++
		if r >= 0x2e80 {
			cjk++
		}
	}
	return cjk + (n-cjk+3)/4
}

// estimateUsage approximates a completion's tokens from its request and
// reply when the provider reported none.
func estimateUsage(req llm.Request, msg llm.Message) llm.Usage {
	in, out := 0, 0
	for _, m := range req.Messages {
		in += estimateTokens(m.Content) + 4
		for _, tc := range m.ToolCalls {
			in += estimateTokens(tc.Name) + estimateTokens(tc.Arguments)
		}
	}
	for _, t := range req.Tools {
		in += estimateTokens(t.Name) + estimateTokens(t.Description) + estimateTokens(string(t.Parameters))/2
	}
	out += estimateTokens(msg.Content)
	for _, tc := range msg.ToolCalls {
		out += estimateTokens(tc.Name) + estimateTokens(tc.Arguments)
	}
	return llm.Usage{InputTokens: in, OutputTokens: out, Reported: false}
}

// noteAIUsage records one completion and shows a notice when the daily
// budget's warning or limit is crossed. budget is the setting as the turn
// started, 0 for no limit. It runs on the turn's goroutine.
func (a *App) noteAIUsage(cid int, providerID string, budget int, req llm.Request, msg llm.Message) {
	if a == nil {
		return
	}
	u := msg.Usage
	if !u.Reported {
		u = estimateUsage(req, msg)
	}
	if u.Total() <= 0 {
		return
	}
	now := time.Now()
	day := usageDay(now)
	a.aiUsageMu.Lock()
	uf := a.loadUsageLocked()
	d := uf.Days[day]
	if d == nil {
		d = &aiUsageDay{}
		uf.Days[day] = d
	}
	prev := d.total()
	d.Input += u.InputTokens
	d.Output += u.OutputTokens
	d.Requests++
	if d.Providers == nil {
		d.Providers = map[string]int{}
	}
	if providerID != "" {
		d.Providers[providerID] += u.Total()
	}
	used := d.total()
	var warn, full bool
	if budget > 0 {
		mark := budget * settings.AIBudgetWarnPercent / 100
		if prev < mark && used >= mark && uf.Warned != day {
			uf.Warned, warn = day, true
		}
		if prev < budget && used >= budget && uf.Full != day {
			uf.Full, full = day, true
		}
	}
	pruneUsageLocked(uf)
	a.saveUsageLocked()
	a.aiUsageMu.Unlock()
	if !warn && !full {
		return
	}
	a.post(func() {
		c := a.conns[cid]
		if c == nil || c.ai == nil {
			return
		}
		m := locales.In(i18n.Locale())
		text := m.AiBudgetWarn(strconv.Itoa(used), strconv.Itoa(budget))
		if full {
			text = m.AiBudgetReached(strconv.Itoa(used), strconv.Itoa(budget))
		}
		c.ai.items = append(c.ai.items, aiItem{kind: "sys", text: text})
	})
}

// aiBudgetExceeded reports whether today's token budget is used up. It
// runs on the UI thread.
func (a *App) aiBudgetExceeded() bool {
	b := a.settings.AIDailyTokenBudget
	return b > 0 && a.todayTokens() >= b
}

// aiRoute is one fallback provider of a pane's chain: its own client and
// its own default model, since the pane's model may not exist there.
type aiRoute struct {
	provider string
	name     string
	s        agent.Streamer
	model    string
	effort   string
}

// aiFallbackRoutes builds the chain after p: each configured fallback
// provider that still exists, can chat and has a key. It runs on the UI
// thread.
func (a *App) aiFallbackRoutes(c *conn, p *settings.AIProvider) []aiRoute {
	if p == nil || len(p.Fallbacks) == 0 {
		return nil
	}
	var out []aiRoute
	for _, id := range p.Fallbacks {
		if id == "" || id == p.ID {
			continue
		}
		fb := a.providerByID(id)
		if fb == nil || !fb.CanChat() || fb.BaseURL == "" || fb.Model == "" {
			continue
		}
		cl, err := a.providerClient(fb)
		if err != nil {
			continue
		}
		out = append(out, aiRoute{provider: fb.ID, name: providerName(*fb), s: cl, model: fb.Model, effort: paneEffort(c, fb)})
	}
	return out
}

// configureModelBox points the pane's client at the pane's provider and
// its fallbacks. It runs on the UI thread.
func (a *App) configureModelBox(c *conn, box *modelBox) error {
	cl, err := a.aiClient(c)
	if err != nil {
		box.clear()
		return err
	}
	p := a.paneProvider(c)
	provider, name := "", ""
	if p != nil {
		provider, name = p.ID, providerName(*p)
	}
	box.setChain(a, c.id, provider, name, cl, paneModel(c, p), paneEffort(c, p), a.aiFallbackRoutes(c, p), a.settings.AIDailyTokenBudget)
	return nil
}

// noteAIFailover tells the pane that another provider answered.
func (a *App) noteAIFailover(cid int, from, to string) {
	if a == nil || to == "" {
		return
	}
	a.post(func() {
		c := a.conns[cid]
		if c == nil || c.ai == nil {
			return
		}
		m := locales.In(i18n.Locale())
		c.ai.items = append(c.ai.items, aiItem{kind: "sys", text: m.AiFailover(from, to)})
	})
}

// aiRetryable reports whether err is a failure another provider may not
// have: a network error, a timeout, a rate limit or a server error.
func aiRetryable(err error) bool {
	if err == nil || errors.Is(err, errAIKey) || errors.Is(err, errAIProvider) || errors.Is(err, errAIBudget) {
		return false
	}
	var api *llm.APIError
	if errors.As(err, &api) {
		switch api.Status {
		case 408, 409, 425, 429:
			return true
		}
		return api.Status >= 500
	}
	if errors.Is(err, llm.ErrProtocol) || errors.Is(err, llm.ErrIncompleteResponse) || errors.Is(err, llm.ErrTooBig) {
		return false
	}
	var ne net.Error
	return errors.As(err, &ne) || errors.Is(err, context.DeadlineExceeded)
}
