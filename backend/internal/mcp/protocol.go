// Package mcp 实现 Fizzra 的纯 Go stdio MCP 服务端
//
// 面向 Claude Code、Codex、Cursor、GoLand AI 等外部编码代理，提供确定性扫描、
// 结构化问题查询、源码上下文打包、定向复扫裁判与门禁差距查询能力，
// 零第三方依赖且绝不修改目标项目源码
package mcp

import "encoding/json"

// JSON-RPC 2.0 协议版本与标准错误码
const (
	JSONRPCVersion = "2.0"

	ErrCodeParse          = -32700
	ErrCodeInvalidRequest = -32600
	ErrCodeMethodNotFound = -32601
	ErrCodeInvalidParams  = -32602
	ErrCodeInternal       = -32603
)

// supportedProtocolVersions 列出服务端兼容的 MCP 协议版本，最新的排在前面
var supportedProtocolVersions = []string{
	"2025-06-18",
	"2025-03-26",
	"2024-11-05",
}

// Request 表示一条入站 JSON-RPC 2.0 请求或通知
// ID 为空表示通知，按规范不得回发响应
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// isNotification 报告请求是否缺少 id 字段
func (r Request) isNotification() bool {
	return len(r.ID) == 0 || string(r.ID) == "null"
}

// Response 表示一条出站 JSON-RPC 2.0 响应
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// RPCError 表示 JSON-RPC 协议层错误
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// InitializeParams 客户端握手入参
type InitializeParams struct {
	ProtocolVersion string `json:"protocolVersion"`
}

// InitializeResult 服务端握手响应
type InitializeResult struct {
	ProtocolVersion string             `json:"protocolVersion"`
	Capabilities    ServerCapabilities `json:"capabilities"`
	ServerInfo      ServerInfo         `json:"serverInfo"`
	Instructions    string             `json:"instructions,omitempty"`
}

// ServerCapabilities 声明服务端提供的 MCP 能力集合
type ServerCapabilities struct {
	Tools   *ToolsCapability   `json:"tools,omitempty"`
	Prompts *PromptsCapability `json:"prompts,omitempty"`
}

// ToolsCapability 工具能力声明
type ToolsCapability struct {
	ListChanged bool `json:"listChanged,omitempty"`
}

// PromptsCapability 提示词能力声明
type PromptsCapability struct {
	ListChanged bool `json:"listChanged,omitempty"`
}

// ServerInfo 服务端名称与版本
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ToolAnnotations 向客户端声明工具的只读与幂等属性
type ToolAnnotations struct {
	ReadOnlyHint    bool `json:"readOnlyHint,omitempty"`
	DestructiveHint bool `json:"destructiveHint,omitempty"`
	IdempotentHint  bool `json:"idempotentHint,omitempty"`
	OpenWorldHint   bool `json:"openWorldHint,omitempty"`
}

// ToolDef 描述一个可供代理调用的 MCP 工具
type ToolDef struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	InputSchema map[string]any   `json:"inputSchema"`
	Annotations *ToolAnnotations `json:"annotations,omitempty"`
}

// ListToolsResult tools/list 返回载荷
type ListToolsResult struct {
	Tools []ToolDef `json:"tools"`
}

// CallToolParams tools/call 入参
type CallToolParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

// TextContent MCP 文本内容块
type TextContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// CallToolResult tools/call 返回载荷
type CallToolResult struct {
	Content []TextContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

// PromptArgument 描述 MCP Prompt 接受的参数
type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

// PromptDef 描述一条内置工作流提示词
type PromptDef struct {
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	Arguments   []PromptArgument `json:"arguments,omitempty"`
}

// ListPromptsResult prompts/list 返回载荷
type ListPromptsResult struct {
	Prompts []PromptDef `json:"prompts"`
}

// GetPromptParams prompts/get 入参
type GetPromptParams struct {
	Name      string            `json:"name"`
	Arguments map[string]string `json:"arguments,omitempty"`
}

// PromptMessage 组成提示词模板的单条消息
type PromptMessage struct {
	Role    string      `json:"role"`
	Content TextContent `json:"content"`
}

// GetPromptResult prompts/get 返回载荷
type GetPromptResult struct {
	Description string          `json:"description,omitempty"`
	Messages    []PromptMessage `json:"messages"`
}
