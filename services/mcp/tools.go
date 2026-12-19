package mcp

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"gorm.io/gorm"
)

const toolPageSize = 50

var (
	toolNamePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)+$`)
	errArgument     = errors.New("invalid arguments")
	errDenied       = errors.New("permission denied")
	errConflict     = errors.New("conflicting state")
	cursorKey       = []byte(rand.Text())
)

type requirement struct {
	module string
	access string
}

type tool struct {
	tool         *sdk.Tool
	scope        requirement
	alternatives []requirement
	required     []requirement
	run          sdk.ToolHandler
}

type noArguments struct{}

type pageInput struct {
	Page     int `json:"page,omitempty" jsonschema:"Page number, beginning at 1"`
	PageSize int `json:"pageSize,omitempty" jsonschema:"Items per page, from 1 to 100, default 50"`
}

func (p *pageInput) normalize() error {
	if p.Page < 0 || p.Page > 1_000_000 || p.PageSize < 0 || p.PageSize > 100 {
		return errArgument
	}
	if p.Page == 0 {
		p.Page = 1
	}
	if p.PageSize == 0 {
		p.PageSize = 50
	}
	return nil
}

type pageResult[T any] struct {
	Items    []T   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
}

// memoryPage slices a validated page from a complete, ordered list.
func memoryPage[T any](input pageInput, items []T) pageResult[T] {
	start := min((input.Page-1)*input.PageSize, len(items))
	end := min(start+input.PageSize, len(items))
	if items == nil {
		items = []T{}
	}
	return pageResult[T]{Items: items[start:end], Total: int64(len(items)), Page: input.Page, PageSize: input.PageSize}
}

func addRead[In, Out any](s *Server, name, description, module string, handler func(context.Context, requestState, In) (Out, error)) {
	addTool(s, name, description, requirement{module, "read"}, toolEffects{idempotent: true}, handler)
}

func addSensitiveRead[In, Out any](s *Server, name, description, module string, handler func(context.Context, requestState, In) (Out, error)) {
	addRead(s, name, description, module, handler)
	entry := s.tools[name]
	entry.required = []requirement{{"sensitive_export", "read"}}
	s.tools[name] = entry
	s.modules["sensitive_export"] = false
}

type toolEffects struct {
	destructive bool
	idempotent  bool
	openWorld   bool
}

func addTool[In, Out any](s *Server, name, description string, scope requirement, effects toolEffects, handler func(context.Context, requestState, In) (Out, error)) {
	_, duplicate := s.tools[name]
	if duplicate || !toolNamePattern.MatchString(name) || description == "" || handler == nil ||
		scope.module == "" || (scope.access != "read" && scope.access != "write") {
		panic("invalid MCP tool declaration: " + name)
	}
	input, err := jsonschema.For[In](nil)
	if err != nil || input.Type != "object" {
		panic("invalid MCP input schema: " + name)
	}
	output, err := jsonschema.For[Out](nil)
	if err != nil || output.Type != "object" {
		panic("invalid MCP output schema: " + name)
	}
	validator, err := input.Resolve(nil)
	if err != nil {
		panic("invalid MCP tool schema: " + name)
	}
	readOnly := scope.access == "read"
	s.tools[name] = tool{
		tool: &sdk.Tool{Name: name, Description: description, InputSchema: input, OutputSchema: output,
			Annotations: &sdk.ToolAnnotations{ReadOnlyHint: readOnly, DestructiveHint: &effects.destructive, IdempotentHint: effects.idempotent, OpenWorldHint: &effects.openWorld}},
		scope: scope,
		run: func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			arguments := req.Params.Arguments
			if len(arguments) == 0 {
				arguments = json.RawMessage(`{}`)
			}
			var raw any
			var in In
			if json.Unmarshal(arguments, &raw) != nil || validator.Validate(raw) != nil || json.Unmarshal(arguments, &in) != nil {
				return failed("INVALID_ARGUMENT", "Check the tool's input schema."), nil
			}
			state, _ := ctx.Value(requestStateKey{}).(requestState)
			// Old protocol versions may detach SDK contexts from the HTTP connection.
			callCtx, cancel := context.WithCancel(ctx)
			defer cancel()
			stop := context.AfterFunc(state.ctx, cancel)
			defer stop()
			if err := state.ctx.Err(); err != nil {
				return failed("CANCELLED", "The request was cancelled."), nil
			}
			out, err := handler(callCtx, state, in)
			switch {
			case errors.Is(err, errArgument):
				return failed("INVALID_ARGUMENT", "Check the tool arguments."), nil
			case errors.Is(err, errDenied):
				return failed("PERMISSION_DENIED", "This credential cannot perform the operation."), nil
			case errors.Is(err, errConflict):
				return failed("CONFLICT", "The operation conflicts with the current state."), nil
			case errors.Is(err, gorm.ErrRecordNotFound):
				return failed("NOT_FOUND", "The requested resource was not found."), nil
			case errors.Is(err, context.Canceled):
				return failed("CANCELLED", "The request was cancelled."), nil
			case err != nil:
				return failed("INTERNAL_ERROR", "The operation failed."), nil
			}
			encoded, err := json.Marshal(out)
			if err != nil {
				return failed("INTERNAL_ERROR", "The result could not be encoded."), nil
			}
			if len(encoded) > messageLimit {
				return failed("RESULT_TOO_LARGE", "Use filters or a smaller page size."), nil
			}
			return &sdk.CallToolResult{
				StructuredContent: json.RawMessage(encoded),
				Content:           []sdk.Content{&sdk.TextContent{Text: string(encoded)}},
			}, nil
		},
	}
	s.names = append(s.names, name)
	s.modules[scope.module] = s.modules[scope.module] || !readOnly
}

type failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func failed(code, message string) *sdk.CallToolResult {
	return &sdk.CallToolResult{IsError: true, StructuredContent: failure{code, message},
		Content: []sdk.Content{&sdk.TextContent{Text: code + ": " + message}}}
}

func (t tool) allowed(permissions Permissions) bool {
	for _, scope := range t.required {
		if !permissions.allows(scope.module, scope.access) {
			return false
		}
	}
	if permissions.allows(t.scope.module, t.scope.access) {
		return true
	}
	for _, scope := range t.alternatives {
		if permissions.allows(scope.module, scope.access) {
			return true
		}
	}
	return false
}

func (s *Server) authorizeTools(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
		state, ok := ctx.Value(requestStateKey{}).(requestState)
		if !ok {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "MCP authentication missing"}
		}
		switch req := req.(type) {
		case *sdk.ListToolsRequest:
			return s.listTools(state.identity, req)
		case *sdk.CallToolRequest:
			if req.Params == nil {
				return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "Missing tool parameters"}
			}
			start := time.Now()
			t, ok := s.tools[req.Params.Name]
			if !ok {
				audit(state, "unknown", "NOT_FOUND", "", start)
				return failed("NOT_FOUND", "Unknown tool."), nil
			}
			if !t.allowed(state.permissions) {
				audit(state, t.tool.Name, "PERMISSION_DENIED", "", start)
				return failed("PERMISSION_DENIED", "This credential cannot perform the operation."), nil
			}
			if !s.calls.allow(state.id, state.toolBudget) {
				audit(state, t.tool.Name, "RATE_LIMITED", "", start)
				return failed("RATE_LIMITED", "Too many tool calls. Wait a moment and retry."), nil
			}
			if t.scope.access == "write" {
				if !s.beginWrite(state.id) {
					audit(state, t.tool.Name, "RATE_LIMITED", "", start)
					return failed("RATE_LIMITED", "Wait for the current write to finish."), nil
				}
				defer s.endWrite(state.id)
			}
			result, err := next(ctx, method, req)
			code, taskID := "OK", ""
			if err != nil {
				code = "INTERNAL_ERROR"
			} else if call, ok := result.(*sdk.CallToolResult); ok {
				switch payload := call.StructuredContent.(type) {
				case failure:
					code = payload.Code
				case json.RawMessage:
					var task taskIDResult
					if json.Unmarshal(payload, &task) == nil {
						taskID = task.TaskID
					}
				}
			}
			audit(state, t.tool.Name, code, taskID, start)
			return result, err
		default:
			return next(ctx, method, req)
		}
	}
}

func (s *Server) listTools(actor identity, req *sdk.ListToolsRequest) (*sdk.ListToolsResult, error) {
	tools := make([]*sdk.Tool, 0, len(s.names))
	for _, name := range s.names {
		entry := s.tools[name]
		if entry.allowed(actor.permissions) {
			tools = append(tools, entry.tool)
		}
	}
	start := 0
	if req.Params != nil && req.Params.Cursor != "" {
		rawOffset, _, _ := strings.Cut(req.Params.Cursor, ".")
		offset, err := strconv.Atoi(rawOffset)
		if err != nil || offset < toolPageSize || offset >= len(tools) || !hmac.Equal([]byte(req.Params.Cursor), []byte(pageCursor(actor, offset))) {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "Invalid tool cursor"}
		}
		start = offset
	}
	end := min(start+toolPageSize, len(tools))
	result := &sdk.ListToolsResult{Tools: tools[start:end]}
	if end < len(tools) {
		result.NextCursor = pageCursor(actor, end)
	}
	return result, nil
}

func pageCursor(actor identity, offset int) string {
	position := strconv.Itoa(offset)
	mac := hmac.New(sha256.New, cursorKey)
	permissions, _ := json.Marshal(actor.permissions)
	mac.Write([]byte(position + ":" + actor.id + ":"))
	mac.Write(permissions)
	return position + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
