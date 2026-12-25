package app

import (
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/zk3151463/sparkterm/internal/layout"
	"github.com/zk3151463/sparkterm/internal/settings"
	"github.com/zk3151463/sparkterm/locales"
)

// Multi-agent parallel orchestration: one question goes to every idle AI
// assistant pane at once, each with its own agent, provider and model, so
// their answers can be compared pane by pane.

// aiPanesOf are the AI panes of tabs, in layout order.
func (a *App) aiPanesOf(tabs []*layout.Tab) []*conn {
	var out []*conn
	for _, t := range tabs {
		for _, p := range t.Panes() {
			if c := a.conns[p.Item.ID]; c != nil && c.kind == layout.AI && c.ai != nil {
				out = append(out, c)
			}
		}
	}
	return out
}

// aiFanoutPanes are the AI panes a fan-out question goes to: every open
// assistant pane, since a tab holds one assistant at most.
func (a *App) aiFanoutPanes() []*conn {
	return a.aiPanesOf(a.allTabs())
}

// canFanoutAI reports whether there is another assistant to ask: the
// pane's header shows the fan-out button only then.
func (a *App) canFanoutAI() bool { return len(a.aiFanoutPanes()) > 1 }

// canAskAll reports whether pane c holds a question to send to the other
// assistants: text or an attachment.
func canAskAll(c *conn) bool {
	return c != nil && c.ai != nil && (strings.TrimSpace(c.ai.input) != "" || len(c.ai.attach) > 0)
}

// SendAIAll sends pane id's draft question to every other idle assistant
// pane and to pane id itself, so several agents answer the same question
// at once. A busy pane, a pane holding a different draft, an assistant
// whose host has not confirmed the first-use notice yet, or an external
// agent on a host without SSH is left alone; nothing is sent when no other
// pane can take it, and the pane says so. Attachments go with the question.
func (a *App) SendAIAll(id int) {
	c := a.conns[id]
	if c == nil || c.ai == nil || c.ai.running || c.ai.steer != nil {
		return
	}
	text := strings.TrimSpace(c.ai.input)
	if text == "" && len(c.ai.attach) == 0 {
		return
	}
	if !a.consented(c.host.ID) {
		// The host's first question asks once; confirming sends to all.
		a.consent = &consentAsk{host: c.host.ID, conn: id, text: text, open: true, all: true}
		return
	}
	files := cloneAIAttach(c.ai.attach)
	others := 0
	for _, t := range a.aiFanoutPanes() {
		if t.id == id || t.ai.running || t.ai.steer != nil {
			continue
		}
		if !a.consented(t.host.ID) {
			// Another host's first question would replace this consent sheet.
			continue
		}
		if settings.IsACP(t.ai.agent) && !hasSSH(t.host) {
			continue
		}
		if draft := strings.TrimSpace(t.ai.input); draft != "" && draft != text {
			continue
		}
		t.ai.input = text
		if len(t.ai.attach) == 0 {
			t.ai.attach = cloneAIAttach(files)
		}
		a.SendAI(t.id, text)
		others++
	}
	if others == 0 {
		c.ai.items = append(c.ai.items, aiItem{kind: "sys", text: locales.In(i18n.Locale()).AiAskAllNone()})
		return
	}
	a.SendAI(id, text)
}
