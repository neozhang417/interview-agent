package common

import "strings"

// ContainsAny 检查文本是否包含关键词列表中的任意一个（大小写不敏感）
func ContainsAny(text string, keywords []string) bool {
	lower := strings.ToLower(text)
	for _, kw := range keywords {
		if strings.Contains(lower, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

// IsURL 判断输入是否是 URL
func IsURL(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// IsFilePath 判断输入是否是文件路径
func IsFilePath(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	// 以 / 、 ./ 、 ~/ 开头，或包含文件扩展名
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, "./") || strings.HasPrefix(s, "~/") {
		return true
	}
	ext := strings.ToLower(s)
	return strings.HasSuffix(ext, ".pdf") || strings.HasSuffix(ext, ".docx") ||
		strings.HasSuffix(ext, ".txt") || strings.HasSuffix(ext, ".md")
}
