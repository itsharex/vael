// Package mcpserver exposes a small read-only MCP surface for external coding
// agents. It deliberately uses the same workspace primitives as Vael Core.
package mcpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"vael/internal/core"
	"vael/internal/workspace"
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type response struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id,omitempty"`
	Result  any    `json:"result,omitempty"`
	Error   any    `json:"error,omitempty"`
}

type toolCall struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

// Serve reads MCP JSON-RPC messages from r and writes responses to w.
func Serve(r io.Reader, w io.Writer, root string) error {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return err
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("MCP 项目路径不是目录")
	}
	reader := bufio.NewReader(r)
	encoder := json.NewEncoder(w)
	for {
		line, err := reader.ReadBytes('\n')
		if len(strings.TrimSpace(string(line))) > 0 {
			var req request
			if decodeErr := json.Unmarshal(line, &req); decodeErr != nil {
				if encodeErr := encoder.Encode(response{JSONRPC: "2.0", Error: map[string]any{"code": -32700, "message": decodeErr.Error()}}); encodeErr != nil {
					return encodeErr
				}
			} else if req.ID != nil {
				result, callErr := handle(context.Background(), absolute, req)
				resp := response{JSONRPC: "2.0", ID: req.ID}
				if callErr != nil {
					resp.Error = map[string]any{"code": -32603, "message": callErr.Error()}
				} else {
					resp.Result = result
				}
				if encodeErr := encoder.Encode(resp); encodeErr != nil {
					return encodeErr
				}
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

func handle(ctx context.Context, root string, req request) (any, error) {
	switch req.Method {
	case "initialize":
		return map[string]any{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "vael", "version": core.Version},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": toolDefinitions()}, nil
	case "tools/call":
		var call toolCall
		if err := json.Unmarshal(req.Params, &call); err != nil {
			return nil, err
		}
		value, err := callTool(ctx, root, call)
		if err != nil {
			return map[string]any{"content": []any{map[string]any{"type": "text", "text": err.Error()}}, "isError": true}, nil
		}
		data, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return nil, err
		}
		return map[string]any{"content": []any{map[string]any{"type": "text", "text": string(data)}}}, nil
	default:
		return nil, fmt.Errorf("不支持的 MCP 方法：%s", req.Method)
	}
}

func toolDefinitions() []map[string]any {
	return []map[string]any{
		{"name": "read_file", "description": "读取项目内的 UTF-8 文本文件（只读）", "inputSchema": objectSchema(map[string]any{"path": map[string]any{"type": "string"}}, []string{"path"})},
		{"name": "search_text", "description": "在项目文件中搜索文本或正则表达式（只读）", "inputSchema": objectSchema(map[string]any{"query": map[string]any{"type": "string"}, "regex": map[string]any{"type": "boolean"}, "matchCase": map[string]any{"type": "boolean"}}, []string{"query"})},
		{"name": "git_status", "description": "读取当前 Git 分支和工作区状态（只读）", "inputSchema": objectSchema(map[string]any{}, nil)},
		{"name": "search_symbol", "description": "搜索项目中的函数、类型和类声明（只读）", "inputSchema": objectSchema(map[string]any{"query": map[string]any{"type": "string"}}, []string{"query"})},
		{"name": "git_diff", "description": "查看项目中的 Git 差异（只读）", "inputSchema": objectSchema(map[string]any{"path": map[string]any{"type": "string"}, "staged": map[string]any{"type": "boolean"}}, nil)},
	}
}

func objectSchema(properties map[string]any, required []string) map[string]any {
	return map[string]any{"type": "object", "properties": properties, "required": required}
}

func callTool(ctx context.Context, root string, call toolCall) (any, error) {
	switch call.Name {
	case "read_file":
		path, err := localPath(root, stringArg(call.Arguments, "path"))
		if err != nil {
			return nil, err
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return nil, err
		}
		relative, err := filepath.Rel(root, resolved)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("文件必须位于项目目录内")
		}
		return workspace.Read(path)
	case "search_text":
		index, err := workspace.Index(ctx, root)
		if err != nil {
			return nil, err
		}
		results, err := workspace.SearchOptionsFor(ctx, root, index.Files, stringArg(call.Arguments, "query"), workspace.SearchOptions{
			Regex: boolArg(call.Arguments, "regex"), MatchCase: boolArg(call.Arguments, "matchCase"),
		})
		return results, err
	case "git_status":
		return workspace.StatusContext(ctx, root)
	case "search_symbol":
		index, err := workspace.Index(ctx, root)
		if err != nil {
			return nil, err
		}
		symbols, err := workspace.ProjectSymbols(ctx, root, index.Files, 4000)
		if err != nil {
			return nil, err
		}
		return workspace.MatchSymbols(symbols, stringArg(call.Arguments, "query"), 100), nil
	case "git_diff":
		args := []string{"diff"}
		if boolArg(call.Arguments, "staged") {
			args = []string{"diff", "--cached"}
		}
		if relative := stringArg(call.Arguments, "path"); relative != "" {
			if _, err := localPath(root, relative); err != nil {
				return nil, err
			}
			args = append(args, "--", filepath.ToSlash(relative))
		}
		return workspace.GitContext(ctx, root, args...)
	default:
		return nil, fmt.Errorf("未知工具：%s", call.Name)
	}
}

func localPath(root, relative string) (string, error) {
	if strings.TrimSpace(relative) == "" || !filepath.IsLocal(relative) {
		return "", fmt.Errorf("路径必须是项目内的相对路径")
	}
	return filepath.Join(root, relative), nil
}

func stringArg(args map[string]any, key string) string {
	value, _ := args[key].(string)
	return value
}

func boolArg(args map[string]any, key string) bool {
	value, _ := args[key].(bool)
	return value
}
