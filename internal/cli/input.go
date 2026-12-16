package cli

import (
	"context"
	"fmt"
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
	fmt.Fprintf(t.out, "\n请提供%s，可输入文件路径", label)
	if allowURL {
		fmt.Fprint(t.out, "、招聘页面 URL")
	}
	fmt.Fprint(t.out, "，或直接粘贴文本（单独一行 END 结束）。\n请输入: ")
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
	fmt.Fprintf(t.out, "正在抓取: %s\n", url)
	jd, err := loader.ExtractJDFromURL(ctx, url, t.deps.ChatModel)
	if err != nil {
		return "", fmt.Errorf("URL 抓取失败，请改用文件或手动输入: %w", err)
	}
	return jd, nil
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
	fmt.Fprintln(t.out, "你的回答（输入 END 结束本题，输入 quit 终止面试）：")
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
