package cli

import (
	"context"
	"log/slog"
	"strings"

	"interview-agent/common"
	"interview-agent/internal/graph"
	"interview-agent/internal/loader"
)

func isQuit(s string) bool {
	return strings.EqualFold(s, "quit") || strings.EqualFold(s, "exit")
}

// readDocument 支持第一行直接给出文件路径、岗位链接或正文。
func (t *Terminal) readDocument(ctx context.Context, label string, allowURL bool) (string, error) {
	options := "文件路径"
	if allowURL {
		options += "、招聘页面 URL"
	}
	t.out.Info("\n请提供" + label + "，可输入" + options + "，或直接粘贴文本（单独一行 END 结束）。\n请输入: ")
	if !t.in.Scan() {
		return "", t.in.Err()
	}
	first := strings.TrimSpace(t.in.Text())
	switch {
	case first == "END":
		return "", nil
	case allowURL && common.IsURL(first):
		return t.fetchJD(ctx, first)
	case common.IsFilePath(first):
		return loader.LoadFile(first)
	default:
		return t.readLines([]string{first})
	}
}

func (t *Terminal) fetchJD(ctx context.Context, url string) (string, error) {
	slog.InfoContext(ctx, "正在抓取招聘页面", "component", "cli")
	return loader.ExtractJDFromURL(ctx, url, t.deps.ChatModel)
}

func (t *Terminal) readLines(lines []string) (string, error) {
	for t.in.Scan() {
		line := t.in.Text()
		if strings.TrimSpace(line) == "END" {
			break
		}
		lines = append(lines, line)
	}
	if err := t.in.Err(); err != nil {
		return "", err
	}
	return strings.Join(lines, "\n"), nil
}

func (t *Terminal) readAnswer() (string, error) {
	t.out.Info("你的回答（输入 END 结束本题，输入 quit 终止面试）：\n")
	if !t.in.Scan() {
		if err := t.in.Err(); err != nil {
			return "", err
		}
		return "", graph.ErrUserQuit
	}
	first := t.in.Text()
	trimmed := strings.TrimSpace(first)
	if isQuit(trimmed) {
		return "", graph.ErrUserQuit
	}
	if trimmed == "END" {
		return "", nil
	}
	return t.readLines([]string{first})
}
