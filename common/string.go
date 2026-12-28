package common

import "strings"

// TopicKey 忽略大小写和空白来匹配知识点，展示和持久化仍保留原名。
func TopicKey(topic string) string {
	return strings.ToLower(strings.Join(strings.Fields(topic), ""))
}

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
