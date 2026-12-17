package loader

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nguyenthenguyen/docx"
)

// loadDOCX 解析 DOCX 文件，提取纯文本
func loadDOCX(path string) (string, error) {
	r, err := docx.ReadDocxFile(path)
	if err != nil {
		return "", err
	}
	defer r.Close()

	doc := r.Editable()
	content := doc.GetContent()

	// docx 库返回的内容可能含 XML 标签残留，做基本清理
	content = strings.TrimSpace(content)
	if content == "" {
		return "", errors.New(fmt.Sprintf("loader: DOCX 内容为空: %s", path))
	}

	return content, nil
}
