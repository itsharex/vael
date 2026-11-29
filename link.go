package main

import (
	"net/url"
	"path"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Links: a reference to the lines that are selected, as a browser's link
// to a place in the repository, as See's Link does.

// linkRemote reads a URL for the project's remote: "git@github.com:user/
// repo.git" and the https, ssh and git forms all become an https address
// without the .git suffix.
func linkRemote(remote string) (base, host string, ok bool) {
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return "", "", false
	}
	var raw string
	switch {
	case strings.Contains(remote, "://"):
		parsed, err := url.Parse(remote)
		if err != nil || parsed.Host == "" {
			return "", "", false
		}
		host = parsed.Hostname()
		raw = parsed.Hostname() + "/" + strings.TrimPrefix(parsed.Path, "/")
	case strings.Contains(remote, ":") && !strings.HasPrefix(remote, "/"):
		// The scp form: git@github.com:user/repo.git.
		at := strings.LastIndex(remote, "@")
		colon := strings.Index(remote, ":")
		if at < 0 || colon < at {
			return "", "", false
		}
		host = remote[at+1 : colon]
		raw = host + "/" + remote[colon+1:]
	default:
		return "", "", false
	}
	raw = strings.TrimSuffix(raw, "/")
	raw = strings.TrimSuffix(raw, ".git")
	if host == "" {
		return "", "", false
	}
	return "https://" + raw, strings.ToLower(host), true
}

// linkPath escapes each part of a path, keeping the slashes that separate
// them.
func linkPath(rel string) string {
	parts := strings.Split(strings.TrimPrefix(rel, "/"), "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return path.Join(parts...)
}

// lineLink is the address of a file's lines at a branch: GitHub's and
// GitLab's shapes differ, and the rest of the hosts get GitHub's.
func lineLink(remote, branch, rel string, first, last int) (string, bool) {
	base, host, ok := linkRemote(remote)
	if !ok {
		return "", false
	}
	if branch == "" {
		branch = "HEAD"
	}
	file := linkPath(branch) + "/" + linkPath(rel)
	switch host {
	case "gitlab.com":
		file = "/-/blob/" + file
	case "bitbucket.org":
		file = "/src/" + file
	case "codeberg.org", "gitea.com":
		file = "/src/branch/" + file
	default:
		file = "/blob/" + file
	}
	link := base + file
	if first <= 0 {
		return link, true
	}
	if host == "bitbucket.org" {
		link += "#lines-" + itoa(first)
		if last > first {
			link += ":" + itoa(last)
		}
		return link, true
	}
	link += "#L" + itoa(first)
	if last > first {
		link += "-L" + itoa(last)
	}
	return link, true
}

// lineRange is the lines of the tab's selection, 1-based, or the line of
// the caret when nothing is selected. A selection that ends at the start of
// a line does not include that line.
func lineRange(tab *fileTab) (first, last int) {
	if tab == nil || tab.state == nil {
		return 0, 0
	}
	selection := tab.state.Selection()
	first = tab.state.Buffer.Pos(selection.Start()).Line + 1
	last = tab.state.Buffer.Pos(selection.End()).Line + 1
	if last > first && tab.state.Buffer.Pos(selection.End()).Col == 0 {
		last--
	}
	return first, last
}

// copyLink copies a link to the selected lines in the project's repository,
// asking the core for the remote so that it is the one of the machine the
// project is on.
func (a *app) copyLink() {
	a.copyLinkTab(a.active())
}

// copyLinkTab copies a link to the selected lines of one tab.
func (a *app) copyLinkTab(tab *fileTab) {
	if tab == nil || tab.diff != nil || tab.commitDiff != nil || tab.state == nil {
		a.message, a.messageKind = "请先打开一个文件。", "info"
		return
	}
	root := a.root
	if a.repo != nil {
		root = a.repo.Root
	}
	rel, err := a.gitRel(root, tab.path)
	if err != nil {
		a.message, a.messageKind = "这个文件不在项目里。", "info"
		return
	}
	rel = strings.TrimPrefix(filepathSlash(rel), "./")
	branch := "HEAD"
	if a.repo != nil && a.repo.Branch != "" {
		branch = a.repo.Branch
	}
	first, last := lineRange(tab)
	generation := a.generation
	backend, ctx := a.backend, a.projectCtx
	go func() {
		remote, _ := backend.Git(ctx, root, "remote", "get-url", "origin")
		a.update(func() {
			if generation != a.generation {
				return
			}
			if link, ok := lineLink(remote, branch, rel, first, last); ok {
				mygo.Clipboard.WriteText(link)
				a.message, a.messageKind = "已复制链接。", "success"
				return
			}
			mygo.Clipboard.WriteText(rel + ":" + itoa(first))
			a.message, a.messageKind = "没有找到 Git 远程（origin），已复制文件引用。", "info"
		})
	}()
}

// filepathSlash turns a path of the local system into one of a URL.
func filepathSlash(name string) string {
	return strings.ReplaceAll(name, "\\", "/")
}

// linkMenu adds the link commands to a tab's or an editor's context menu.
func linkMenu(m *ui.Menu, a *app, tab *fileTab) {
	if m.Item("复制链接").Chosen() {
		a.copyLinkTab(tab)
	}
}
