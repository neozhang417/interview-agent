package common

// ExtractJSON 从可能包含 markdown 代码块的文本中提取 JSON
func ExtractJSON(text string) string {
	start := -1
	for i := 0; i < len(text); i++ {
		if text[i] == '{' || text[i] == '[' {
			start = i
			break
		}
	}
	if start == -1 {
		return text
	}

	// 找到匹配的结束字符
	endChar := byte('}')
	if text[start] == '[' {
		endChar = ']'
	}

	end := -1
	for i := len(text) - 1; i >= start; i-- {
		if text[i] == endChar {
			end = i + 1
			break
		}
	}
	if end == -1 {
		return text
	}

	return text[start:end]
}
