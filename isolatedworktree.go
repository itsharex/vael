package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"vael/internal/core"
)

func createAgentWorktree(ctx context.Context, backend *core.Client, root, chatID string) (string, string, error) {
	if backend == nil || root == "" {
		return "", "", fmt.Errorf("项目连接尚未就绪")
	}
	if _, err := backend.Git(ctx, root, "rev-parse", "--show-toplevel"); err != nil {
		return "", "", fmt.Errorf("隔离 worktree 需要 Git 仓库：%w", err)
	}
	parent := filepath.Dir(root)
	base := filepath.Join(parent, ".vael-worktrees")
	if err := ensureWorktreeDirectory(ctx, backend, parent, filepath.Base(base)); err != nil {
		return "", "", err
	}
	hash := sha256.Sum256([]byte(filepath.Clean(root)))
	projectDir := filepath.Base(root) + "-" + fmt.Sprintf("%x", hash[:4])
	if err := ensureWorktreeDirectory(ctx, backend, base, projectDir); err != nil {
		return "", "", err
	}
	stamp := time.Now().UTC().Format("20060102-150405") + fmt.Sprintf("-%09d", time.Now().Nanosecond())
	id := strings.Trim(strings.ReplaceAll(chatID, " ", "-"), "-/")
	branch := "vael/" + id + "-" + stamp
	path := filepath.Join(base, projectDir, id+"-"+stamp)
	if _, err := backend.Git(ctx, root, "worktree", "add", "-b", branch, path, "HEAD"); err != nil {
		return "", "", fmt.Errorf("创建 Agent 隔离 worktree 失败：%w", err)
	}
	return path, branch, nil
}

func createNamedWorktree(ctx context.Context, backend *core.Client, root, branch string) (string, error) {
	branch = strings.TrimSpace(branch)
	if backend == nil || root == "" || branch == "" {
		return "", fmt.Errorf("请输入分支名称")
	}
	if _, err := backend.Git(ctx, root, "check-ref-format", "--branch", branch); err != nil {
		return "", fmt.Errorf("分支名称无效：%w", err)
	}
	parent := filepath.Dir(root)
	base := filepath.Join(parent, ".vael-worktrees")
	if err := ensureWorktreeDirectory(ctx, backend, parent, filepath.Base(base)); err != nil {
		return "", err
	}
	hash := sha256.Sum256([]byte(filepath.Clean(root)))
	projectDir := filepath.Base(root) + "-" + fmt.Sprintf("%x", hash[:4])
	if err := ensureWorktreeDirectory(ctx, backend, base, projectDir); err != nil {
		return "", err
	}
	slug := strings.Trim(strings.ReplaceAll(branch, "/", "-"), "-.")
	stamp := time.Now().UTC().Format("20060102-150405") + fmt.Sprintf("-%09d", time.Now().Nanosecond())
	path := filepath.Join(base, projectDir, slug+"-"+stamp)
	if _, err := backend.Git(ctx, root, "worktree", "add", "-b", branch, path, "HEAD"); err != nil {
		return "", fmt.Errorf("创建 Worktree 失败：%w", err)
	}
	return path, nil
}

func ensureWorktreeDirectory(ctx context.Context, backend *core.Client, parent, name string) error {
	path := filepath.Join(parent, name)
	if _, err := backend.Stat(ctx, path); err == nil {
		return nil
	}
	if err := backend.Create(ctx, parent, name, true); err != nil {
		if _, statErr := backend.Stat(ctx, path); statErr == nil {
			return nil
		}
		return err
	}
	return nil
}

func removeAgentWorktree(ctx context.Context, backend *core.Client, root, path string) error {
	if backend == nil || root == "" || path == "" {
		return fmt.Errorf("隔离 worktree 信息不完整")
	}
	worktreeBase := filepath.Clean(filepath.Join(filepath.Dir(root), ".vael-worktrees")) + string(filepath.Separator)
	cleanPath := filepath.Clean(path)
	if !filepath.IsAbs(path) || cleanPath == filepath.Clean(root) || !strings.HasPrefix(cleanPath+string(filepath.Separator), worktreeBase) {
		return fmt.Errorf("worktree 路径无效")
	}
	_, err := backend.Git(ctx, root, "worktree", "remove", path)
	return err
}
