package fizzratest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rolingg/fizzra/backend/internal/ai"
)

func TestMCPHandshakeAndEndToEndTools(t *testing.T) {
	h := newHarness(t)

	dir := writeFixture(t, map[string]string{
		"go.mod":  "module mcpdemo\n\ngo 1.24\n",
		"main.go": "package mcpdemo\n\nfunc Run() { panic(\"boom\") }\n",
	})

	var reqBuf bytes.Buffer
	writeRPC := func(id int, method string, params any) {
		msg := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
		if params != nil {
			msg["params"] = params
		}
		b, _ := json.Marshal(msg)
		reqBuf.Write(b)
		reqBuf.WriteByte('\n')
	}

	writeRPC(1, "initialize", map[string]any{"protocolVersion": "2024-11-05"})
	writeRPC(2, "tools/list", nil)
	writeRPC(3, "prompts/list", nil)
	writeRPC(4, "tools/call", map[string]any{
		"name":      "fizzra_scan",
		"arguments": map[string]any{"path": dir, "analyzers": []string{"custom"}},
	})
	writeRPC(5, "tools/call", map[string]any{
		"name":      "fizzra_list_issues",
		"arguments": map[string]any{"project": dir},
	})
	writeRPC(6, "tools/call", map[string]any{
		"name":      "fizzra_gate_status",
		"arguments": map[string]any{"project": dir},
	})

	var outBuf bytes.Buffer
	if err := h.MCP.ServeStdio(t.Context(), &reqBuf, &outBuf); err != nil {
		t.Fatalf("mcp serve: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(outBuf.String()), "\n")
	if len(lines) != 6 {
		t.Fatalf("expected 6 JSON-RPC responses, got %d:\n%s", len(lines), outBuf.String())
	}
	for i, line := range lines {
		var resp map[string]any
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			t.Fatalf("invalid json response #%d: %v", i+1, err)
		}
		if resp["error"] != nil {
			t.Fatalf("unexpected RPC error on #%d: %v", i+1, resp["error"])
		}
	}
	if !strings.Contains(lines[1], "fizzra_verify") || !strings.Contains(lines[2], "fizzra_fix_workflow") {
		t.Fatalf("missing expected MCP tool or prompt in listing")
	}
}

func TestAIGuardOfflineRedactionAndSSE(t *testing.T) {
	// 分级离线守卫，拦截公网地址并放行 localhost
	if err := ai.CheckOffline("https://api.openai.com/v1", true); err == nil {
		t.Fatalf("expected offline mode to block public endpoint")
	}
	if err := ai.CheckOffline("http://127.0.0.1:11434/v1", true); err != nil {
		t.Fatalf("expected offline mode to allow localhost, got %v", err)
	}

	// 2. 密钥脱敏
	redacted := ai.RedactSecrets("token=ghp_abcdefghijklmnopqrstuvwxyz1234567890")
	if strings.Contains(redacted, "ghp_") {
		t.Fatalf("secret not redacted: %s", redacted)
	}

	// 3. OpenAI 兼容 SSE 流式解析
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, line := range []string{
			`data: {"choices":[{"delta":{"content":"hello "}}]}`,
			"",
			`data: {"choices":[{"delta":{"content":"fizzra"}}]}`,
			"",
			`data: [DONE]`,
		} {
			if _, err := fmt.Fprintln(w, line); err != nil {
				t.Errorf("write SSE response: %v", err)
				return
			}
		}
	}))
	defer srv.Close()

	var chunks strings.Builder
	resp, err := ai.ChatStream(t.Context(), ai.Provider{
		Protocol: ai.ProtocolOpenAI,
		BaseURL:  srv.URL,
		Model:    "mock-model",
	}, true, ai.ChatRequest{
		Messages: []ai.ChatMessage{{Role: "user", Content: "ping"}},
	}, func(delta string) error {
		chunks.WriteString(delta)
		return nil
	})
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if resp.Content != "hello fizzra" || chunks.String() != "hello fizzra" {
		t.Fatalf("unexpected stream content: resp=%q chunks=%q", resp.Content, chunks.String())
	}
}
