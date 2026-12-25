package llm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestStreamReportsUsage checks that each wire format keeps the token
// count the endpoint reports: Chat Completions sends it in a final chunk
// with no choices, Anthropic splits it over message_start and
// message_delta, and Responses sends it with the completed response.
func TestStreamReportsUsage(t *testing.T) {
	stream := func(body string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, body)
		}))
	}
	t.Run("chat", func(t *testing.T) {
		srv := stream(`data: {"choices":[{"delta":{"content":"hi"},"finish_reason":"stop"}]}

data: {"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":3,"total_tokens":15}}

data: [DONE]

`)
		defer srv.Close()
		c := &Client{BaseURL: srv.URL, APIKey: "test-key-not-real", Model: "m"}
		msg, err := c.Stream(context.Background(), Request{Messages: []Message{{Role: "user", Content: "hi"}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !msg.Usage.Reported || msg.Usage.InputTokens != 12 || msg.Usage.OutputTokens != 3 || msg.Usage.Total() != 15 {
			t.Fatalf("usage %+v", msg.Usage)
		}
	})
	t.Run("anthropic", func(t *testing.T) {
		srv := stream(`event: message_start
data: {"type":"message_start","message":{"role":"assistant","content":[],"usage":{"input_tokens":20,"output_tokens":1,"cache_creation_input_tokens":5,"cache_read_input_tokens":15}}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":7}}

event: message_stop
data: {"type":"message_stop"}

`)
		defer srv.Close()
		c := &Client{Format: FormatAnthropic, BaseURL: srv.URL, APIKey: "test-key-not-real", Model: "m"}
		msg, err := c.Stream(context.Background(), Request{Messages: []Message{{Role: "user", Content: "hi"}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		// Prompt tokens include cache writes and reads, which Anthropic
		// reports beside input_tokens.
		if !msg.Usage.Reported || msg.Usage.InputTokens != 40 || msg.Usage.OutputTokens != 7 {
			t.Fatalf("usage %+v", msg.Usage)
		}
	})
	t.Run("responses", func(t *testing.T) {
		srv := stream(`data: {"type":"response.output_text.delta","delta":"hi"}

data: {"type":"response.completed","response":{"status":"completed","output":[],"usage":{"input_tokens":30,"output_tokens":4,"total_tokens":34}}}

`)
		defer srv.Close()
		c := &Client{Format: FormatResponses, BaseURL: srv.URL, APIKey: "test-key-not-real", Model: "m"}
		msg, err := c.Stream(context.Background(), Request{Messages: []Message{{Role: "user", Content: "hi"}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !msg.Usage.Reported || msg.Usage.InputTokens != 30 || msg.Usage.OutputTokens != 4 || msg.Usage.Total() != 34 {
			t.Fatalf("usage %+v", msg.Usage)
		}
	})
	t.Run("chat json", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, `{"choices":[{"message":{"content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":9,"completion_tokens":2}}`)
		}))
		defer srv.Close()
		c := &Client{BaseURL: srv.URL, APIKey: "test-key-not-real", Model: "m"}
		msg, err := c.Stream(context.Background(), Request{Messages: []Message{{Role: "user", Content: "hi"}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !msg.Usage.Reported || msg.Usage.InputTokens != 9 || msg.Usage.OutputTokens != 2 {
			t.Fatalf("usage %+v", msg.Usage)
		}
	})
	t.Run("chat asks for stream usage", func(t *testing.T) {
		var bodies []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			bodies = append(bodies, string(raw))
			if strings.Contains(string(raw), "stream_options") {
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"error":{"message":"Unrecognized request argument supplied: stream_options"}}`)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
		}))
		defer srv.Close()
		c := &Client{BaseURL: srv.URL, APIKey: "test-key-not-real", Model: "m"}
		msg, err := c.Stream(context.Background(), Request{Messages: []Message{{Role: "user", Content: "hi"}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if msg.Content != "hi" || len(bodies) != 2 || !strings.Contains(bodies[0], `"include_usage":true`) || strings.Contains(bodies[1], "stream_options") {
			t.Fatalf("content %q bodies %v", msg.Content, bodies)
		}
		if msg.Usage.Reported {
			t.Fatalf("usage %+v without a usage chunk", msg.Usage)
		}
	})
	t.Run("no usage", func(t *testing.T) {
		srv := stream(`data: {"choices":[{"delta":{"content":"hi"},"finish_reason":"stop"}]}

data: [DONE]

`)
		defer srv.Close()
		c := &Client{BaseURL: srv.URL, APIKey: "test-key-not-real", Model: "m"}
		msg, err := c.Stream(context.Background(), Request{Messages: []Message{{Role: "user", Content: "hi"}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if msg.Usage.Reported || msg.Usage.Total() != 0 {
			t.Fatalf("usage %+v", msg.Usage)
		}
	})
}
