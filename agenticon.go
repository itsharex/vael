package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"vael/internal/workspace"
)

const agentImagePrefix = "vael-image:"

func (a *app) agentImagePath(key string) string {
	if a.agentsPath == "" || !strings.HasPrefix(key, agentImagePrefix) {
		return ""
	}
	name := filepath.Base(strings.TrimPrefix(key, agentImagePrefix))
	return filepath.Join(filepath.Dir(a.agentsPath), "agent-images", name)
}

func (a *app) agentImage(entry workspace.Agent) ui.ImageSource {
	if !strings.HasPrefix(entry.Icon, agentImagePrefix) {
		return nil
	}
	if img, ok := a.agentImages[entry.Icon]; ok {
		return img
	}
	data, err := os.ReadFile(a.agentImagePath(entry.Icon))
	if err != nil {
		return nil
	}
	src, err := ui.DecodeImage(data)
	if err != nil {
		return nil
	}
	a.agentImages[entry.Icon] = src
	return src
}

func (a *app) drawAgentIcon(c *ui.Context, entry workspace.Agent, size float32, color ui.Color) {
	if img := a.agentImage(entry); img != nil {
		ui.Image(c, img).Size(size, size).Fit(ui.Cover).Radius(3)
		return
	}
	if svg := a.agentSVG(entry); svg != nil {
		ui.Icon(c, svg).Size(size, size).TextColor(color)
	}
}

func (a *app) activeAgent() *workspace.Agent {
	if tab := a.chatActive(); tab != nil && tab.agent != "" {
		if agent := a.agentByName(tab.agent); agent != nil {
			return agent
		}
	}
	return a.agents.Chosen(a.agentChosen)
}

func (a *app) chooseAgentImage(name string) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择 Agent 图片", Directory: false})
		a.update(func() {
			if err != nil {
				a.report(err)
				return
			}
			if len(paths) == 0 {
				return
			}
			if a.agentsPath == "" {
				a.message = "Agent 配置尚未就绪，暂时无法保存图片。"
				return
			}
			src := paths[0]
			switch strings.ToLower(filepath.Ext(src)) {
			case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
			default:
				a.message = "请选择 PNG、JPG、GIF、WebP 或 BMP 图片。"
				return
			}
			data, readErr := os.ReadFile(src)
			if readErr != nil {
				a.report(readErr)
				return
			}
			if _, decodeErr := ui.DecodeImage(data); decodeErr != nil {
				a.message = "无法读取这张图片。"
				return
			}
			sum := sha256.Sum256(data)
			ext := strings.ToLower(filepath.Ext(src))
			if ext == ".jpeg" {
				ext = ".jpg"
			}
			filename := hex.EncodeToString(sum[:8]) + ext
			dir := filepath.Join(filepath.Dir(a.agentsPath), "agent-images")
			if err := os.MkdirAll(dir, 0755); err != nil {
				a.report(err)
				return
			}
			if err := os.WriteFile(filepath.Join(dir, filename), data, 0644); err != nil {
				a.report(err)
				return
			}
			icon := agentImagePrefix + filename
			if name == "" {
				a.agentAddIcon = icon
				return
			}
			agent := a.agentByName(name)
			if agent == nil {
				return
			}
			agent.Icon = icon
			delete(a.agentImages, icon)
			a.saveAgents()
		})
	}()
}

// The icons the ACP registry gives an agent are SVG files: they are
// fetched once, cached beside the agents, and shown wherever the agent
// is named—its conversation and the settings.

// agentSVG is an agent's icon, or nil before it has been fetched. The
// fetch happens in the background, and the next frame draws it.
func (a *app) agentSVG(entry workspace.Agent) *ui.SVG {
	if entry.Icon == "" {
		return nil
	}
	key := entry.Icon
	if svg, ok := a.agentIcons[key]; ok {
		return svg
	}
	if strings.HasPrefix(key, agentIdenticonPrefix) {
		svg, err := ui.ParseSVG([]byte(agentIdenticonSVG(strings.TrimPrefix(key, agentIdenticonPrefix))))
		if err != nil {
			return nil
		}
		a.agentIcons[key] = svg
		return svg
	}
	path := a.agentIconPath(key)
	if path != "" {
		if data, err := os.ReadFile(path); err == nil {
			if svg, err := ui.ParseSVG(data); err == nil {
				a.agentIcons[key] = svg
				return svg
			}
		}
	}
	if a.agentIconBusy[key] {
		return nil
	}
	a.agentIconBusy[key] = true
	go a.fetchAgentIcon(key, entry.Icon)
	return nil
}

// currentAgentSVG is the icon of the agent the panel uses.
func (a *app) currentAgentSVG() *ui.SVG {
	chosen := a.agents.Chosen(a.agentChosen)
	if chosen == nil {
		return nil
	}
	return a.agentSVG(*chosen)
}

// agentLogo is the icon of the current agent, or the built-in mark while
// its registry icon is missing or still being fetched.
func (a *app) agentLogo() *ui.SVG {
	if svg := a.currentAgentSVG(); svg != nil {
		return svg
	}
	return agentIcon
}

// agentTabLogo is the icon of the agent that owns a conversation tab.
func (a *app) agentTabLogo(tab *chatTab) *ui.SVG {
	if tab != nil && tab.agent != "" {
		if agent := a.agents.Chosen(tab.agent); agent != nil {
			if svg := a.agentSVG(*agent); svg != nil {
				return svg
			}
		}
	} else if svg := a.currentAgentSVG(); svg != nil {
		return svg
	}
	return agentIcon
}

// agentIconPath is where an icon is kept, by the hash of its address.
func (a *app) agentIconPath(key string) string {
	if a.agentsPath == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(filepath.Dir(a.agentsPath), "agent-icons", hex.EncodeToString(sum[:])[:16]+".svg")
}

// fetchAgentIcon downloads an icon of the registry and caches it.
func (a *app) fetchAgentIcon(key, icon string) {
	url := icon
	if !strings.Contains(url, "://") {
		url = "https://" + url
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err == nil {
		req.Header.Set("User-Agent", "Vael")
	}
	var data []byte
	if err == nil {
		var resp *http.Response
		resp, err = (&http.Client{}).Do(req)
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				data, err = io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			} else {
				err = &os.PathError{Op: "下载图标", Path: url, Err: os.ErrInvalid}
			}
		}
	}
	if err == nil && !strings.Contains(string(data), "<svg") {
		err = &os.PathError{Op: "不是 SVG", Path: url, Err: os.ErrInvalid}
	}
	if err == nil {
		if path := a.agentIconPath(key); path != "" {
			if dir := filepath.Dir(path); dir != "" {
				_ = os.MkdirAll(dir, 0o755)
			}
			_ = os.WriteFile(path, data, 0o644)
		}
	}
	a.update(func() {
		delete(a.agentIconBusy, key)
		if err != nil {
			return
		}
		if svg, parseErr := ui.ParseSVG(data); parseErr == nil {
			a.agentIcons[key] = svg
		}
	})
}
