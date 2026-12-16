// Package loader 实现文档加载，支持 PDF / TXT / DOCX / Markdown 文件解析
package loader

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LoadFile 根据文件扩展名自动选择解析器，返回纯文本内容
func LoadFile(path string) (string, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return "", fmt.Errorf("loader: 文件不存在: %s", path)
	}

	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".txt", ".md", ".markdown":
		return loadText(path)
	case ".pdf":
		return loadPDF(path)
	case ".docx":
		return loadDOCX(path)
	case ".doc":
		return "", fmt.Errorf("loader: 不支持 .doc 格式（Word 97-2003），请转换为 .docx")
	default:
		// 尝试当纯文本读取
		return loadText(path)
	}
}

// ParseBase64File 解码 base64 文件并提取文本
func ParseBase64File(filename string, base64Data string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(base64Data)
	if err != nil {
		return "", fmt.Errorf("base64 解码失败: %w", err)
	}

	return ParseFileBytes(filename, data)
}

// ParseFileBytes 同名上传使用独立临时文件，保留解析器需要的扩展名。
func ParseFileBytes(filename string, data []byte) (string, error) {
	f, err := os.CreateTemp("", "ia-upload-*"+filepath.Ext(filename))
	if err != nil {
		return "", fmt.Errorf("创建临时文件失败: %w", err)
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("写入临时文件失败: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("关闭临时文件失败: %w", err)
	}
	return LoadFile(f.Name())
}

// loadText 读取纯文本文件
func loadText(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("loader: 读取文件失败: %w", err)
	}
	content := strings.TrimSpace(string(data))
	if content == "" {
		return "", fmt.Errorf("loader: 文件内容为空: %s", path)
	}
	return content, nil
}
