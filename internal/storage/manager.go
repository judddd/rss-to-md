package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"rss-md/internal/rss"
)

// FileInfo 文件信息
type FileInfo struct {
	Path      string    `json:"path"`
	Title     string    `json:"title"`
	Link      string    `json:"link"`
	Published time.Time `json:"published"`
	Size      int64     `json:"size"`
}

// Manager 存储管理器
type Manager struct {
	baseDir string
}

// NewManager 创建新的存储管理器
func NewManager(baseDir string) (*Manager, error) {
	if err := os.MkdirAll(baseDir, 0755); err != nil {
		return nil, fmt.Errorf("创建存储目录失败: %w", err)
	}

	return &Manager{
		baseDir: baseDir,
	}, nil
}

// SaveItem 保存 RSS 条目为 Markdown 文件
// 返回文件路径（相对于 baseDir）和是否为新文件
func (m *Manager) SaveItem(feedName string, item rss.FeedItem, content string) (string, bool, error) {
	// 生成文件路径：{base_dir}/{feed_name}/{year}/{month}/{filename}.md
	year := item.PublishedAt.Format("2006")
	month := item.PublishedAt.Format("01")

	feedDir := filepath.Join(m.baseDir, feedName, year, month)
	if err := os.MkdirAll(feedDir, 0755); err != nil {
		return "", false, fmt.Errorf("创建目录失败: %w", err)
	}

	// 生成文件名
	fileName := m.generateFileName(item)
	filePath := filepath.Join(feedDir, fileName)

	// 检查文件是否已存在（基于内容哈希）
	if m.fileExists(filePath, content) {
	// 返回相对路径（统一使用正斜杠）
	relPath, _ := filepath.Rel(m.baseDir, filePath)
	relPath = filepath.ToSlash(relPath)
	return relPath, false, nil // 文件已存在，跳过
	}

	// 写入文件
	if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
		return "", false, fmt.Errorf("写入文件失败: %w", err)
	}

	// 返回相对路径（统一使用正斜杠）
	relPath, _ := filepath.Rel(m.baseDir, filePath)
	relPath = filepath.ToSlash(relPath)
	return relPath, true, nil
}

// generateFileName 生成文件名
func (m *Manager) generateFileName(item rss.FeedItem) string {
	// 格式：title_yyyyymmdd.md
	dateStr := item.PublishedAt.Format("20060102")
	
	// 清理标题作为文件名的一部分
	title := m.sanitizeFileName(item.Title)
	
	// 限制标题长度，避免文件名过长
	if len(title) > 80 {
		title = title[:80]
	}
	
	return fmt.Sprintf("%s_%s.md", title, dateStr)
}

// sanitizeFileName 清理文件名
func (m *Manager) sanitizeFileName(name string) string {
	// 移除或替换非法字符
	invalidChars := []string{"<", ">", ":", "\"", "/", "\\", "|", "?", "*"}
	for _, char := range invalidChars {
		name = filepath.Clean(strings.ReplaceAll(name, char, "_"))
	}
	
	// 移除多余空格
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, " ", "_")
	
	if name == "" {
		name = "untitled"
	}
	
	return name
}

// fileExists 检查文件是否存在（基于内容）
func (m *Manager) fileExists(filePath string, content string) bool {
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return false
	}
	
	// 读取现有文件内容
	existingContent, err := os.ReadFile(filePath)
	if err != nil {
		return false
	}
	
	// 比较内容（简单比较，可以优化为哈希比较）
	return string(existingContent) == content
}

// ListFiles 列出指定 RSS 源的所有文件
func (m *Manager) ListFiles(feedName string) ([]FileInfo, error) {
	feedDir := filepath.Join(m.baseDir, feedName)
	if _, err := os.Stat(feedDir); os.IsNotExist(err) {
		return []FileInfo{}, nil
	}

	var files []FileInfo
	err := filepath.Walk(feedDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() && filepath.Ext(path) == ".md" {
			relPath, err := filepath.Rel(m.baseDir, path)
			if err != nil {
				relPath = path
			}
			// 统一使用正斜杠作为路径分隔符（跨平台兼容）
			relPath = filepath.ToSlash(relPath)
			files = append(files, FileInfo{
				Path: relPath,
				Size: info.Size(),
			})
		}

		return nil
	})

	return files, err
}

// GetFileCount 获取文件数量
func (m *Manager) GetFileCount(feedName string) (int, error) {
	files, err := m.ListFiles(feedName)
	return len(files), err
}

