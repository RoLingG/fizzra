package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

const (
	ProtocolOpenAI    = "openai"
	ProtocolAnthropic = "anthropic"

	defaultTimeoutSec   = 120
	maxTimeoutSec       = 600
	maxErrorBodyBytes   = 4096
	anthropicAPIVersion = "2023-06-01"
)

// Provider 描述一套用户自填的模型接入配置
type Provider struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Protocol   string `json:"protocol"`
	BaseURL    string `json:"baseUrl"`
	APIKey     string `json:"apiKey"`
	Model      string `json:"model"`
	TimeoutSec int    `json:"timeoutSec"`
	IsDefault  bool   `json:"isDefault"`
}

// ChatMessage 表示对话请求中的单条消息
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatRequest 表示一次只读对话请求
type ChatRequest struct {
	Messages    []ChatMessage
	MaxTokens   int
	Temperature float64
}

// ChatResponse 表示完成后的汇总响应与 Token 用量
type ChatResponse struct {
	Content          string
	PromptTokens     int
	CompletionTokens int
}

// NormalizeProtocol 归一化协议标识，默认 OpenAI 兼容
func NormalizeProtocol(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", ProtocolOpenAI, "openai-compatible", "openai_compatible":
		return ProtocolOpenAI, nil
	case ProtocolAnthropic, "claude":
		return ProtocolAnthropic, nil
	default:
		return "", fmt.Errorf("unsupported protocol %q (valid: openai, anthropic)", raw)
	}
}

// ChatStream 向模型发起流式请求，每收到增量片段即回调 onDelta
func ChatStream(
	ctx context.Context,
	p Provider,
	offline bool,
	req ChatRequest,
	onDelta func(delta string) error,
) (*ChatResponse, error) {
	if err := CheckOffline(p.BaseURL, offline); err != nil {
		return nil, err
	}
	proto, err := NormalizeProtocol(p.Protocol)
	if err != nil {
		return nil, err
	}
	apiKey, err := ResolveAPIKey(p.APIKey)
	if err != nil {
		return nil, err
	}

	timeout := providerTimeout(p.TimeoutSec)
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	client := &http.Client{}
	switch proto {
	case ProtocolAnthropic:
		return streamAnthropic(reqCtx, client, p, apiKey, req, onDelta)
	default:
		return streamOpenAI(reqCtx, client, p, apiKey, req, onDelta)
	}
}

// TestConnection 用极简 1 轮对话探测模型配置是否连通可用
func TestConnection(ctx context.Context, p Provider, offline bool) error {
	probeTimeout := min(providerTimeout(p.TimeoutSec), 30*time.Second)
	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	resp, err := ChatStream(probeCtx, p, offline, ChatRequest{
		Messages: []ChatMessage{
			{Role: "user", Content: "Reply with OK."},
		},
		MaxTokens:   16,
		Temperature: 0,
	}, nil)
	if err != nil {
		return err
	}
	if strings.TrimSpace(resp.Content) == "" {
		return errors.New("model returned empty response")
	}
	return nil
}

// ListModels 通过用户填写的 BaseURL、APIKey 与协议拉取可用模型列表
func ListModels(ctx context.Context, p Provider, offline bool) ([]string, error) {
	if err := CheckOffline(p.BaseURL, offline); err != nil {
		return nil, err
	}
	proto, err := NormalizeProtocol(p.Protocol)
	if err != nil {
		return nil, err
	}
	apiKey, err := ResolveAPIKey(p.APIKey)
	if err != nil {
		return nil, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, min(providerTimeout(p.TimeoutSec), 20*time.Second))
	defer cancel()

	endpoint := openAIModelsEndpoint(p.BaseURL)
	if proto == ProtocolAnthropic {
		endpoint = anthropicModelsEndpoint(p.BaseURL)
	}

	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build models request: %w", err)
	}
	httpReq.Header.Set("Accept", "application/json")
	if proto == ProtocolAnthropic {
		httpReq.Header.Set("anthropic-version", anthropicAPIVersion)
		if apiKey != "" {
			httpReq.Header.Set("x-api-key", apiKey)
		}
	} else if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := (&http.Client{}).Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request models endpoint: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		return nil, readHTTPError(resp)
	}
	return parseModelListJSON(resp.Body)
}

func openAIModelsEndpoint(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	trimmed = strings.TrimSuffix(trimmed, "/chat/completions")
	if strings.HasSuffix(trimmed, "/models") {
		return trimmed
	}
	return trimmed + "/models"
}

func anthropicModelsEndpoint(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	trimmed = strings.TrimSuffix(trimmed, "/messages")
	if strings.HasSuffix(trimmed, "/models") {
		return trimmed
	}
	if strings.HasSuffix(trimmed, "/v1") {
		return trimmed + "/models"
	}
	return trimmed + "/v1/models"
}

func parseModelListJSON(r io.Reader) ([]string, error) {
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			Name string `json:"name"`
			ID   string `json:"id"`
		} `json:"models"`
	}
	if err := json.NewDecoder(r).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode models list: %w", err)
	}

	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, item := range parsed.Data {
		add(item.ID)
	}
	for _, item := range parsed.Models {
		if item.ID != "" {
			add(item.ID)
		} else {
			add(item.Name)
		}
	}
	slices.Sort(out)
	return out, nil
}

func providerTimeout(sec int) time.Duration {
	if sec <= 0 {
		return defaultTimeoutSec * time.Second
	}
	if sec > maxTimeoutSec {
		return maxTimeoutSec * time.Second
	}
	return time.Duration(sec) * time.Second
}

// ---------------------------------------------------------------------------
// OpenAI 兼容协议（OpenAI / DeepSeek / 通义 / OpenRouter / Ollama / LM Studio）
// ---------------------------------------------------------------------------

func openAIEndpoint(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if strings.HasSuffix(trimmed, "/chat/completions") {
		return trimmed
	}
	return trimmed + "/chat/completions"
}

func streamOpenAI(
	ctx context.Context,
	client *http.Client,
	p Provider,
	apiKey string,
	req ChatRequest,
	onDelta func(string) error,
) (*ChatResponse, error) {
	payload := map[string]any{
		"model":    p.Model,
		"messages": req.Messages,
		"stream":   true,
	}
	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}
	if req.Temperature >= 0 {
		payload["temperature"] = req.Temperature
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, openAIEndpoint(p.BaseURL), bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream, application/json")
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request AI endpoint: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		return nil, readHTTPError(resp)
	}

	// 部分兼容中转在流式开关下仍可能直接返回 JSON，按 Content-Type 平滑兜底
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "application/json") {
		return parseOpenAIJSON(resp.Body, onDelta)
	}
	return parseOpenAISSE(resp.Body, onDelta)
}

func parseOpenAIJSON(r io.Reader, onDelta func(string) error) (*ChatResponse, error) {
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(r).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode AI response: %w", err)
	}
	var content string
	if len(parsed.Choices) > 0 {
		content = parsed.Choices[0].Message.Content
	}
	if content != "" && onDelta != nil {
		if err := onDelta(content); err != nil {
			return nil, err
		}
	}
	return &ChatResponse{
		Content:          content,
		PromptTokens:     parsed.Usage.PromptTokens,
		CompletionTokens: parsed.Usage.CompletionTokens,
	}, nil
}

func parseOpenAISSE(r io.Reader, onDelta func(string) error) (*ChatResponse, error) {
	var (
		out   strings.Builder
		usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		}
	)

	err := readSSEDataLines(r, func(data string) error {
		if data == "[DONE]" {
			return io.EOF
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if jsonErr := json.Unmarshal([]byte(data), &chunk); jsonErr != nil {
			return nil
		}
		if chunk.Usage != nil {
			usage.PromptTokens = chunk.Usage.PromptTokens
			usage.CompletionTokens = chunk.Usage.CompletionTokens
		}
		if len(chunk.Choices) > 0 && chunk.Choices[0].Delta.Content != "" {
			delta := chunk.Choices[0].Delta.Content
			out.WriteString(delta)
			if onDelta != nil {
				return onDelta(delta)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &ChatResponse{
		Content:          out.String(),
		PromptTokens:     usage.PromptTokens,
		CompletionTokens: usage.CompletionTokens,
	}, nil
}

// ---------------------------------------------------------------------------
// Anthropic 原生协议
// ---------------------------------------------------------------------------

func anthropicEndpoint(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if strings.HasSuffix(trimmed, "/messages") {
		return trimmed
	}
	if strings.HasSuffix(trimmed, "/v1") {
		return trimmed + "/messages"
	}
	return trimmed + "/v1/messages"
}

func streamAnthropic(
	ctx context.Context,
	client *http.Client,
	p Provider,
	apiKey string,
	req ChatRequest,
	onDelta func(string) error,
) (*ChatResponse, error) {
	var (
		systemParts []string
		messages    []ChatMessage
	)
	for _, m := range req.Messages {
		if m.Role == "system" {
			systemParts = append(systemParts, m.Content)
			continue
		}
		messages = append(messages, m)
	}

	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 2048
	}
	payload := map[string]any{
		"model":      p.Model,
		"max_tokens": maxTokens,
		"messages":   messages,
		"stream":     true,
	}
	if len(systemParts) > 0 {
		payload["system"] = strings.Join(systemParts, "\n\n")
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, anthropicEndpoint(p.BaseURL), bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("build anthropic request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("anthropic-version", anthropicAPIVersion)
	if apiKey != "" {
		httpReq.Header.Set("x-api-key", apiKey)
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request anthropic endpoint: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		return nil, readHTTPError(resp)
	}
	return parseAnthropicSSE(resp.Body, onDelta)
}

func parseAnthropicSSE(r io.Reader, onDelta func(string) error) (*ChatResponse, error) {
	var (
		out              strings.Builder
		promptTokens     int
		completionTokens int
	)

	err := readSSEDataLines(r, func(data string) error {
		var ev struct {
			Type    string `json:"type"`
			Message *struct {
				Usage struct {
					InputTokens int `json:"input_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Delta *struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"delta"`
			Usage *struct {
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
		}
		if jsonErr := json.Unmarshal([]byte(data), &ev); jsonErr != nil {
			return nil
		}
		switch ev.Type {
		case "message_start":
			if ev.Message != nil {
				promptTokens = ev.Message.Usage.InputTokens
			}
		case "content_block_delta":
			if ev.Delta != nil && ev.Delta.Text != "" {
				out.WriteString(ev.Delta.Text)
				if onDelta != nil {
					return onDelta(ev.Delta.Text)
				}
			}
		case "message_delta":
			if ev.Usage != nil {
				completionTokens = ev.Usage.OutputTokens
			}
		case "message_stop":
			return io.EOF
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &ChatResponse{
		Content:          out.String(),
		PromptTokens:     promptTokens,
		CompletionTokens: completionTokens,
	}, nil
}

// readSSEDataLines 使用 bufio.Reader 按行提取 SSE data: 载荷，不受 Scanner 64KB 缓冲限制
func readSSEDataLines(r io.Reader, handle func(data string) error) error {
	reader := bufio.NewReader(r)
	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "data:") {
				data := strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
				if data != "" {
					if handleErr := handle(data); handleErr != nil {
						if errors.Is(handleErr, io.EOF) {
							return nil
						}
						return handleErr
					}
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("read AI stream: %w", err)
		}
	}
}

func readHTTPError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
	msg := strings.TrimSpace(string(body))
	if msg == "" {
		msg = resp.Status
	}
	return fmt.Errorf("AI endpoint returned HTTP %d: %s", resp.StatusCode, msg)
}
