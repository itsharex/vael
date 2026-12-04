package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/textproto"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type httpFileRequest struct {
	method, url, body string
	headers           http.Header
}

var httpVariable = regexp.MustCompile(`\{\{([A-Za-z_][A-Za-z0-9_.-]*)\}\}`)

func isHTTPFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".http" || ext == ".rest"
}

// parseHTTPFileRequest reads the request block containing cursorLine and
// expands file variables declared as @name = value.
func parseHTTPFileRequest(text string, cursorLine int) (httpFileRequest, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	vars := map[string]string{}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "@") {
			continue
		}
		name, value, ok := strings.Cut(strings.TrimPrefix(trimmed, "@"), "=")
		if ok && strings.TrimSpace(name) != "" {
			vars[strings.TrimSpace(name)] = strings.TrimSpace(value)
		}
	}
	resolve := func(value string) string {
		return httpVariable.ReplaceAllStringFunc(value, func(match string) string {
			parts := httpVariable.FindStringSubmatch(match)
			if len(parts) == 2 {
				if value, ok := vars[parts[1]]; ok {
					return value
				}
			}
			return match
		})
	}

	start, end := 0, len(lines)
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "###") {
			if i < cursorLine {
				start = i + 1
			} else if i >= cursorLine {
				end = i
				break
			}
		}
	}
	block := lines[start:end]
	requestLine := -1
	for i, line := range block {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "@") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) >= 2 && isHTTPMethod(fields[0]) {
			requestLine = i
			break
		}
	}
	if requestLine < 0 {
		return httpFileRequest{}, fmt.Errorf("光标所在区块里没有 HTTP 请求")
	}
	fields := strings.Fields(strings.TrimSpace(block[requestLine]))
	req := httpFileRequest{method: strings.ToUpper(fields[0]), url: resolve(fields[1]), headers: make(http.Header)}
	if strings.Contains(req.url, "{{") {
		return httpFileRequest{}, fmt.Errorf("请求 URL 含有未定义的变量：%s", req.url)
	}
	separator := -1
	for i := requestLine + 1; i < len(block); i++ {
		if strings.TrimSpace(block[i]) == "" {
			separator = i
			break
		}
		line := strings.TrimSpace(block[i])
		if strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if ok {
			req.headers.Add(textproto.CanonicalMIMEHeaderKey(strings.TrimSpace(name)), resolve(strings.TrimSpace(value)))
		}
	}
	if separator >= 0 && separator+1 < len(block) {
		body := strings.Join(block[separator+1:], "\n")
		if strings.HasPrefix(strings.TrimSpace(body), "< ") {
			return httpFileRequest{}, fmt.Errorf("暂不支持从文件载入请求体")
		}
		req.body = resolve(strings.TrimSpace(body))
		if strings.Contains(req.body, "{{") {
			return httpFileRequest{}, fmt.Errorf("请求体含有未定义的变量")
		}
	}
	return req, nil
}

func isHTTPMethod(method string) bool {
	switch strings.ToUpper(method) {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
		http.MethodHead, http.MethodOptions, "TRACE", "CONNECT":
		return true
	default:
		return false
	}
}

func (a *app) runHTTPAtCursor() {
	tab := a.active()
	if tab == nil || tab.state == nil || !isHTTPFile(tab.path) {
		a.message, a.messageKind = "请先打开 .http 或 .rest 文件。", "info"
		return
	}
	pos := tab.state.CursorPos()
	req, err := parseHTTPFileRequest(tab.state.Buffer.String(), pos.Line)
	if err != nil {
		a.httpError = err.Error()
		a.httpStatus, a.httpResponse = "", ""
		a.showBottom, a.bottomTab = true, "http-client"
		return
	}
	a.sendHTTPRequest(req)
}

func (a *app) sendHTTPRequest(spec httpFileRequest) {
	ctx, cancel := context.WithTimeout(a.projectCtx, 45*time.Second)
	if a.httpCancel != nil {
		a.httpCancel()
	}
	a.httpCancel = cancel
	a.httpRequestID++
	id, generation := a.httpRequestID, a.generation
	a.httpLoading, a.httpError = true, ""
	a.httpStatus, a.httpResponse, a.httpRequestURL = "", "", spec.method+" "+spec.url
	a.httpDuration = 0
	a.showBottom, a.bottomTab = true, "http-client"
	go func() {
		started := time.Now()
		request, err := http.NewRequestWithContext(ctx, spec.method, spec.url, strings.NewReader(spec.body))
		if err == nil {
			request.Header = spec.headers.Clone()
		}
		var response *http.Response
		if err == nil {
			response, err = (&http.Client{}).Do(request)
		}
		status, output := "", ""
		if err == nil {
			status = response.Status
			var body []byte
			body, err = io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
			response.Body.Close()
			if len(body) > 1<<20 {
				body = body[:1<<20]
				output += "[响应正文超过 1 MiB，已截断]\n"
			}
			if err == nil {
				var pretty bytes.Buffer
				if json.Indent(&pretty, body, "", "  ") == nil && json.Valid(body) {
					body = pretty.Bytes()
				}
				output += "响应头:\n"
				for name, values := range response.Header {
					for _, value := range values {
						output += name + ": " + value + "\n"
					}
				}
				output += "\n" + string(body)
			}
		}
		duration := time.Since(started).Milliseconds()
		a.update(func() {
			if id != a.httpRequestID || generation != a.generation {
				return
			}
			a.httpLoading, a.httpCancel = false, nil
			a.httpDuration = duration
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				a.httpError = err.Error()
				return
			}
			a.httpStatus, a.httpResponse = status, output
		})
	}()
}

func (a *app) httpClientView(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().Height(32).Padding(0, 10).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "HTTP Client").FontSize(12).FontWeight(650).TextColor(p.text).Grow(1)
		if a.httpRequestURL != "" {
			ui.Text(c, a.httpRequestURL).FontSize(10.5).TextColor(p.muted).SingleLine().Ellipsis("…")
		}
		if a.httpLoading {
			ui.Text(c, "请求中…").FontSize(10.5).TextColor(p.muted)
			if iconButton(c, stopIcon, "取消请求", false, p) && a.httpCancel != nil {
				a.httpCancel()
				a.httpLoading, a.httpCancel = false, nil
			}
		}
		if a.httpStatus != "" {
			color := p.accent
			if strings.HasPrefix(a.httpStatus, "4") || strings.HasPrefix(a.httpStatus, "5") {
				color = p.warn
			}
			ui.Text(c, a.httpStatus+fmt.Sprintf(" · %d ms", a.httpDuration)).FontSize(10.5).TextColor(color)
		}
	})
	if a.httpError != "" {
		ui.Text(c, a.httpError).FontSize(11).TextColor(p.warn).Padding(10, 8)
		return
	}
	if a.httpResponse == "" {
		ui.Column(c).FillWidth().Padding(10, 8).Gap(4).Children(func() {
			ui.Text(c, "运行 .http 或 .rest 文件中的请求").FontSize(11.5).TextColor(p.text)
			ui.Text(c, "将光标放在请求区块中，从命令面板运行「HTTP：运行当前请求」。支持 ### 区块、请求头、正文和 @变量。").FontSize(10.5).TextColor(p.muted)
		})
		return
	}
	ui.Scroll(c).FillWidth().Grow(1).Children(func() {
		ui.Text(c, a.httpResponse).Font("monospace").FontSize(11).TextColor(p.text).Padding(8, 10).LineHeight(1.45)
	})
}
