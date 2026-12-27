package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"

	"github.com/rolingg/fizzra/backend/internal/config"
	"github.com/rolingg/fizzra/backend/internal/engine"
	"github.com/rolingg/fizzra/backend/internal/service"
	"github.com/rolingg/fizzra/backend/internal/store"
)

// Server 持有 MCP 服务端运行所需的后端依赖
// 所有工具复用与 CLI 和 Web 一致的引擎、评分和存储实现，确保口径严格统一
type Server struct {
	Svc     *service.Service
	Data    store.Data
	Engine  *engine.Engine
	Cfg     *config.Config
	Log     *slog.Logger
	Version string

	writeMu sync.Mutex
}

// ServerOptions 聚合 MCP 服务端运行所需的后端依赖
type ServerOptions struct {
	Svc     *service.Service
	Data    store.Data
	Engine  *engine.Engine
	Cfg     *config.Config
	Log     *slog.Logger
	Version string
}

// NewServer 构造 MCP 服务端实例
func NewServer(opts ServerOptions) *Server {
	log := opts.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	version := opts.Version
	if version == "" {
		version = service.Version
	}
	return &Server{
		Svc:     opts.Svc,
		Data:    opts.Data,
		Engine:  opts.Engine,
		Cfg:     opts.Cfg,
		Log:     log,
		Version: version,
	}
}

// ServeStdio 从 in 逐行读取 JSON-RPC 2.0 消息并将响应写入 out
//
// 使用 bufio.Reader 而非 bufio.Scanner，避免消息超过 64KB 时因行缓冲上限中断。
// 所有运行日志均写向 stderr，不向 out 输出任何非协议内容
func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	reader := bufio.NewReader(in)
	for {
		if err := ctx.Err(); err != nil {
			return nil
		}

		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			trimmed := bytes.TrimSpace(line)
			if len(trimmed) > 0 {
				if resp := s.HandleMessage(ctx, trimmed); resp != nil {
					if writeErr := s.writeResponse(out, resp); writeErr != nil {
						return fmt.Errorf("write mcp response: %w", writeErr)
					}
				}
			}
		}

		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("read mcp stdin: %w", err)
		}
	}
}

// writeResponse 以单行 JSON 写入响应流，符合 MCP stdio 传输规范
func (s *Server) writeResponse(out io.Writer, resp *Response) error {
	payload, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	payload = append(payload, '\n')

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err = out.Write(payload)
	return err
}

// HandleMessage 解析并分发单条 JSON-RPC 消息，通知消息返回 nil
func (s *Server) HandleMessage(ctx context.Context, raw []byte) *Response {
	var req Request
	if err := json.Unmarshal(raw, &req); err != nil {
		return errorResponse(json.RawMessage("null"), ErrCodeParse, "invalid JSON: "+err.Error())
	}
	if req.JSONRPC != JSONRPCVersion || strings.TrimSpace(req.Method) == "" {
		if req.isNotification() {
			return nil
		}
		return errorResponse(req.ID, ErrCodeInvalidRequest, "invalid JSON-RPC 2.0 request")
	}

	// 通知消息（无 id）按规范不返回响应
	if req.isNotification() {
		s.Log.Debug("mcp notification received", "method", req.Method)
		return nil
	}

	switch req.Method {
	case "initialize":
		return s.handleInitialize(req)
	case "ping":
		return okResponse(req.ID, map[string]any{})
	case "tools/list":
		return okResponse(req.ID, ListToolsResult{Tools: toolDefinitions()})
	case "tools/call":
		return s.handleCallTool(ctx, req)
	case "prompts/list":
		return okResponse(req.ID, ListPromptsResult{Prompts: promptDefinitions()})
	case "prompts/get":
		return s.handleGetPrompt(req)
	default:
		return errorResponse(req.ID, ErrCodeMethodNotFound, fmt.Sprintf("method %q not supported", req.Method))
	}
}

func (s *Server) handleInitialize(req Request) *Response {
	var params InitializeParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			s.Log.Debug("ignore malformed initialize params", "err", err)
		}
	}

	negotiated := supportedProtocolVersions[0]
	if params.ProtocolVersion != "" && slices.Contains(supportedProtocolVersions, params.ProtocolVersion) {
		negotiated = params.ProtocolVersion
	}

	return okResponse(req.ID, InitializeResult{
		ProtocolVersion: negotiated,
		Capabilities: ServerCapabilities{
			Tools:   &ToolsCapability{},
			Prompts: &PromptsCapability{},
		},
		ServerInfo: ServerInfo{
			Name:    "fizzra",
			Version: s.Version,
		},
		Instructions: "Fizzra is a deterministic multi-language code quality verifier. Use fizzra_scan and fizzra_list_issues to inspect real findings, fizzra_get_issue for source context, and always call fizzra_verify after editing code to confirm fixes.",
	})
}

func (s *Server) handleCallTool(ctx context.Context, req Request) *Response {
	var params CallToolParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, ErrCodeInvalidParams, "invalid tools/call params: "+err.Error())
	}
	if strings.TrimSpace(params.Name) == "" {
		return errorResponse(req.ID, ErrCodeInvalidParams, "tool name is required")
	}

	s.Log.Info("mcp tool call", "tool", params.Name)

	var (
		result any
		err    error
	)
	switch params.Name {
	case "fizzra_scan":
		result, err = s.toolScan(ctx, params.Arguments)
	case "fizzra_list_issues":
		result, err = s.toolListIssues(ctx, params.Arguments)
	case "fizzra_get_issue":
		result, err = s.toolGetIssue(ctx, params.Arguments)
	case "fizzra_verify":
		result, err = s.toolVerify(ctx, params.Arguments)
	case "fizzra_gate_status":
		result, err = s.toolGateStatus(ctx, params.Arguments)
	default:
		return errorResponse(req.ID, ErrCodeInvalidParams, fmt.Sprintf("unknown tool %q", params.Name))
	}

	if err != nil {
		return okResponse(req.ID, CallToolResult{
			Content: []TextContent{{Type: "text", Text: err.Error()}},
			IsError: true,
		})
	}

	encoded, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return errorResponse(req.ID, ErrCodeInternal, "marshal tool result: "+err.Error())
	}
	return okResponse(req.ID, CallToolResult{
		Content: []TextContent{{Type: "text", Text: string(encoded)}},
	})
}

func (s *Server) handleGetPrompt(req Request) *Response {
	var params GetPromptParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, ErrCodeInvalidParams, "invalid prompts/get params: "+err.Error())
	}
	res, err := getPrompt(params.Name, params.Arguments)
	if err != nil {
		return errorResponse(req.ID, ErrCodeInvalidParams, err.Error())
	}
	return okResponse(req.ID, res)
}

func okResponse(id json.RawMessage, result any) *Response {
	return &Response{
		JSONRPC: JSONRPCVersion,
		ID:      id,
		Result:  result,
	}
}

func errorResponse(id json.RawMessage, code int, msg string) *Response {
	return &Response{
		JSONRPC: JSONRPCVersion,
		ID:      id,
		Error:   &RPCError{Code: code, Message: msg},
	}
}
