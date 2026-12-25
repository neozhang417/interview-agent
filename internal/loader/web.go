package loader

import (
	"context"
	"errors"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"interview-agent/internal/const"
	"interview-agent/internal/mcp"
)

// WebScraper 持有 MCP 网页抓取器的引用，供全局使用
var webScraper *mcp.WebScraper

// InitWebScraper 初始化 MCP 网页抓取器（程序启动时调用）
func InitWebScraper() error {
	ws, err := mcp.NewWebScraper()
	if err != nil {
		return err
	}
	webScraper = ws
	return nil
}

// CloseWebScraper 关闭 MCP 网页抓取器
func CloseWebScraper() {
	if webScraper != nil {
		webScraper.Close()
		webScraper = nil
	}
}

// FetchURL 通过 MCP Playwright 抓取网页内容（支持 JS 渲染的 SPA 页面）
func FetchURL(ctx context.Context, url string) (string, error) {
	if webScraper == nil {
		return "", errors.New("loader: MCP 网页抓取器未初始化，请先调用 InitWebScraper()")
	}

	return webScraper.ScrapeURL(ctx, url)
}

// ExtractJDFromURL 通过 MCP 抓取网页 + 用 LLM 提取 JD 正文
// 招聘页面通常夹杂导航和广告，用 LLM 从抓取内容中提取核心 JD
func ExtractJDFromURL(ctx context.Context, url string, chatModel model.BaseChatModel) (string, error) {
	rawText, err := FetchURL(ctx, url)
	if err != nil {
		return "", err
	}

	// 截断过长的网页内容（避免超出 token 限制）
	if len(rawText) > 10000 {
		rawText = rawText[:10000]
	}

	prompt := consts.ExtractJDPromptPrefix + rawText

	messages := []*schema.Message{
		schema.UserMessage(prompt),
	}

	resp, err := chatModel.Generate(ctx, messages)
	if err != nil {
		// LLM 提取失败，退化为返回原始文本
		return rawText, nil
	}

	// 检测 LLM 是否真的提取到了有效 JD（而非返回"无法提取"等错误描述）
	respLower := strings.ToLower(resp.Content)
	invalidMarkers := []string{"无法提取", "无法识别", "未包含", "不包含", "没有找到", "错误页", "err_"}
	for _, marker := range invalidMarkers {
		if strings.Contains(respLower, marker) {
			return "", errors.New("loader: 该链接未包含有效的职位描述，请直接粘贴 JD 文本或上传文件")
		}
	}

	return resp.Content, nil
}
