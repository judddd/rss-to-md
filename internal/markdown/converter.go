package markdown

import (
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"

	md "github.com/JohannesKaufmann/html-to-markdown"
	"rss-md/internal/rss"
)

// Converter Markdown 转换器
type Converter struct {
}

// NewConverter 创建新的 Markdown 转换器
func NewConverter() *Converter {
	return &Converter{}
}

// ConvertItem 将 RSS 条目转换为 Markdown 格式
func (c *Converter) ConvertItem(item rss.FeedItem) string {
	var builder strings.Builder

	// Front Matter (YAML)
	builder.WriteString("---\n")
	builder.WriteString(fmt.Sprintf("title: %s\n", c.escapeYAML(item.Title)))
	builder.WriteString(fmt.Sprintf("link: %s\n", item.Link))
	if item.Author != "" {
		builder.WriteString(fmt.Sprintf("author: %s\n", c.escapeYAML(item.Author)))
	}
	builder.WriteString(fmt.Sprintf("published: %s\n", item.PublishedAt.Format(time.RFC3339)))
	if !item.UpdatedAt.IsZero() && item.UpdatedAt != item.PublishedAt {
		builder.WriteString(fmt.Sprintf("updated: %s\n", item.UpdatedAt.Format(time.RFC3339)))
	}
	if item.GUID != "" {
		builder.WriteString(fmt.Sprintf("guid: %s\n", item.GUID))
	}
	builder.WriteString("---\n\n")

	// 标题
	builder.WriteString(fmt.Sprintf("# %s\n\n", item.Title))

	// 元信息
	builder.WriteString(fmt.Sprintf("**链接**: [%s](%s)\n\n", item.Link, item.Link))
	if item.Author != "" {
		builder.WriteString(fmt.Sprintf("**作者**: %s\n\n", item.Author))
	}
	builder.WriteString(fmt.Sprintf("**发布时间**: %s\n\n", item.PublishedAt.Format("2006-01-02 15:04:05")))

	// 内容
	content := c.htmlToMarkdown(item.Content)
	if content == "" {
		content = c.htmlToMarkdown(item.Description)
	}
	if content != "" {
		builder.WriteString("---\n\n")
		builder.WriteString(content)
		builder.WriteString("\n")
	}

	return builder.String()
}

// GenerateFileName 生成文件名
func (c *Converter) GenerateFileName(item rss.FeedItem) string {
	// 使用时间戳和标题生成文件名
	timestamp := item.PublishedAt.Format("20060102_150405")
	title := c.sanitizeFileName(item.Title)
	
	// 限制文件名长度
	if len(title) > 50 {
		title = title[:50]
	}
	
	return fmt.Sprintf("%s_%s.md", timestamp, title)
}

// sanitizeFileName 清理文件名，移除非法字符
func (c *Converter) sanitizeFileName(name string) string {
	// 移除或替换非法字符
	reg := regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
	name = reg.ReplaceAllString(name, "_")
	
	// 移除多余空格和下划线
	reg = regexp.MustCompile(`[\s_]+`)
	name = reg.ReplaceAllString(name, "_")
	
	// 移除首尾下划线
	name = strings.Trim(name, "_")
	
	if name == "" {
		name = "untitled"
	}
	
	return name
}

// escapeYAML 转义 YAML 字符串
func (c *Converter) escapeYAML(s string) string {
	if strings.Contains(s, ":") || strings.Contains(s, "\n") || strings.Contains(s, `"`) {
		return fmt.Sprintf(`"%s"`, strings.ReplaceAll(s, `"`, `\"`))
	}
	return s
}

// htmlToMarkdown 将 HTML 转换为 Markdown
func (c *Converter) htmlToMarkdown(htmlContent string) string {
	if htmlContent == "" {
		return ""
	}

	// 先预处理 HTML，确保代码块格式正确
	htmlContent = c.preprocessHTML(htmlContent)

	// 使用 html-to-markdown 库进行转换
	converter := md.NewConverter("", true, nil)

	markdown, err := converter.ConvertString(htmlContent)
	if err != nil {
		// 如果转换失败，使用备用方案
		return c.fallbackHTMLToMarkdown(htmlContent)
	}

	// 后处理：清理多余空行，确保代码块格式正确
	markdown = c.postprocessMarkdown(markdown)

	return strings.TrimSpace(markdown)
}

// preprocessHTML 预处理 HTML，修复常见问题
func (c *Converter) preprocessHTML(htmlContent string) string {
	// 先保护代码块中的内容，避免被后续处理影响
	codeBlocks := make([]string, 0)
	codeBlockPlaceholder := "___CODE_BLOCK_PLACEHOLDER_%d___"
	
	// 提取并保护所有代码块（包括 <pre><code> 和单独的 <pre>）
	// 使用非贪婪匹配，但需要处理嵌套的标签
	preCodeReg := regexp.MustCompile(`<pre[^>]*>([\s\S]*?)</pre>`)
	htmlContent = preCodeReg.ReplaceAllStringFunc(htmlContent, func(match string) string {
		// 提取 <pre> 标签内的所有内容
		contentReg := regexp.MustCompile(`<pre[^>]*>([\s\S]*?)</pre>`)
		matches := contentReg.FindStringSubmatch(match)
		if len(matches) > 1 {
			content := matches[1]
			
			// 如果内容包含 <code>，提取 code 内的内容
			codeReg := regexp.MustCompile(`<code[^>]*>([\s\S]*?)</code>`)
			if codeMatches := codeReg.FindStringSubmatch(content); len(codeMatches) > 1 {
				content = codeMatches[1]
			}
			
			// 使用 html.UnescapeString 完整解码所有 HTML 实体
			content = html.UnescapeString(content)
			
			// 额外处理一些可能遗漏的实体
			content = strings.ReplaceAll(content, "&nbsp;", " ")
			content = strings.ReplaceAll(content, "&#160;", " ")
			
			// 保存代码块内容
			placeholder := fmt.Sprintf(codeBlockPlaceholder, len(codeBlocks))
			codeBlocks = append(codeBlocks, content)
			return fmt.Sprintf("<pre><code>%s</code></pre>", placeholder)
		}
		return match
	})

	// 确保段落之间有正确的分隔
	htmlContent = strings.ReplaceAll(htmlContent, "</p><p>", "</p>\n<p>")
	htmlContent = strings.ReplaceAll(htmlContent, "</p>", "</p>\n")
	htmlContent = strings.ReplaceAll(htmlContent, "<p>", "\n<p>")
	
	// 处理没有段落标签的文本块（在标签之间）
	// 在 </h2>、</h3> 等标题后添加段落标签
	htmlContent = regexp.MustCompile(`(</h[1-6]>)\s*([A-Z])`).ReplaceAllString(htmlContent, "$1\n<p>$2")
	
	// 恢复代码块内容（在最后恢复，避免被其他处理影响）
	for i, code := range codeBlocks {
		placeholder := fmt.Sprintf(codeBlockPlaceholder, i)
		htmlContent = strings.ReplaceAll(htmlContent, placeholder, html.EscapeString(code))
	}

	return htmlContent
}

// postprocessMarkdown 后处理 Markdown，修复格式问题
func (c *Converter) postprocessMarkdown(markdown string) string {
	// 修复代码块格式（确保代码块前后有空行）
	markdown = regexp.MustCompile(`([^\n])\n` + "```" + `([^\n])`).ReplaceAllString(markdown, "$1\n\n```$2")
	markdown = regexp.MustCompile("```([^\n])\n([^\n])").ReplaceAllString(markdown, "```$1\n\n$2")

	// 修复段落分隔：在数字编号的步骤之间添加空行
	// 匹配类似 "16. Text" 这样的模式
	markdown = regexp.MustCompile(`(\d+\.\s+[^\n]+)\n(\d+\.\s+[^\n]+)`).ReplaceAllString(markdown, "$1\n\n$2")
	
	// 修复段落分隔：在大写字母开头的句子之间添加空行（如果它们在同一行）
	// 但避免在代码块、列表项内部添加
	lines := strings.Split(markdown, "\n")
	var result []string
	inCodeBlock := false
	
	for i, line := range lines {
		// 检查是否在代码块中
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inCodeBlock = !inCodeBlock
		}
		
		result = append(result, line)
		
		// 如果不在代码块中，且当前行以大写字母开头，下一行也以大写字母开头
		// 且当前行不以列表标记开头，则添加空行
		if !inCodeBlock && i < len(lines)-1 {
			currentTrimmed := strings.TrimSpace(line)
			nextTrimmed := strings.TrimSpace(lines[i+1])
			
			// 检查是否是段落分隔点
			if currentTrimmed != "" && nextTrimmed != "" &&
				!strings.HasPrefix(currentTrimmed, "-") &&
				!strings.HasPrefix(currentTrimmed, "*") &&
				!strings.HasPrefix(currentTrimmed, "```") &&
				!strings.HasPrefix(nextTrimmed, "-") &&
				!strings.HasPrefix(nextTrimmed, "*") &&
				!strings.HasPrefix(nextTrimmed, "```") &&
				!strings.HasPrefix(nextTrimmed, "#") {
				
				// 如果下一行以大写字母开头，可能是新段落
				if len(nextTrimmed) > 0 {
					firstChar := nextTrimmed[0]
					if firstChar >= 'A' && firstChar <= 'Z' {
						// 检查是否是编号列表
						if !regexp.MustCompile(`^\d+\.`).MatchString(nextTrimmed) {
							result = append(result, "")
						}
					}
				}
			}
		}
	}
	
	markdown = strings.Join(result, "\n")

	// 清理多余的空行（超过 2 个连续换行）
	markdown = regexp.MustCompile(`\n{3,}`).ReplaceAllString(markdown, "\n\n")

	return markdown
}

// fallbackHTMLToMarkdown 备用方案：简单的 HTML 转 Markdown
func (c *Converter) fallbackHTMLToMarkdown(htmlContent string) string {
	// 这是一个简化的备用实现
	// 实际使用中，html-to-markdown 库应该能处理大部分情况
	content := htmlContent
	
	// 处理代码块
	codeBlockReg := regexp.MustCompile(`<pre[^>]*><code[^>]*>([\s\S]*?)</code></pre>`)
	content = codeBlockReg.ReplaceAllStringFunc(content, func(match string) string {
		codeReg := regexp.MustCompile(`<pre[^>]*><code[^>]*>([\s\S]*?)</code></pre>`)
		matches := codeReg.FindStringSubmatch(match)
		if len(matches) > 1 {
			return fmt.Sprintf("```\n%s\n```", strings.TrimSpace(matches[1]))
		}
		return match
	})
	
	// 处理行内代码
	inlineCodeReg := regexp.MustCompile(`<code[^>]*>([^<]+)</code>`)
	content = inlineCodeReg.ReplaceAllString(content, "`$1`")
	
	// 处理标题
	content = strings.ReplaceAll(content, "<h1>", "# ")
	content = strings.ReplaceAll(content, "</h1>", "\n\n")
	content = strings.ReplaceAll(content, "<h2>", "## ")
	content = strings.ReplaceAll(content, "</h2>", "\n\n")
	content = strings.ReplaceAll(content, "<h3>", "### ")
	content = strings.ReplaceAll(content, "</h3>", "\n\n")
	
	// 处理段落
	content = strings.ReplaceAll(content, "<p>", "")
	content = strings.ReplaceAll(content, "</p>", "\n\n")
	
	// 处理列表
	content = strings.ReplaceAll(content, "<ul>", "")
	content = strings.ReplaceAll(content, "</ul>", "\n")
	content = strings.ReplaceAll(content, "<ol>", "")
	content = strings.ReplaceAll(content, "</ol>", "\n")
	content = strings.ReplaceAll(content, "<li>", "- ")
	content = strings.ReplaceAll(content, "</li>", "\n")
	
	// 处理链接
	linkReg := regexp.MustCompile(`<a[^>]+href=["']([^"']+)["'][^>]*>([^<]+)</a>`)
	content = linkReg.ReplaceAllString(content, "[$2]($1)")
	
	// 处理图片
	imgReg := regexp.MustCompile(`<img[^>]+(?:alt=["']([^"']*)["'])?[^>]*src=["']([^"']+)["'][^>]*>`)
	content = imgReg.ReplaceAllString(content, "![$1]($2)")
	
	// 处理粗体和斜体
	content = strings.ReplaceAll(content, "<strong>", "**")
	content = strings.ReplaceAll(content, "</strong>", "**")
	content = strings.ReplaceAll(content, "<b>", "**")
	content = strings.ReplaceAll(content, "</b>", "**")
	content = strings.ReplaceAll(content, "<em>", "*")
	content = strings.ReplaceAll(content, "</em>", "*")
	content = strings.ReplaceAll(content, "<i>", "*")
	content = strings.ReplaceAll(content, "</i>", "*")
	
	// 移除剩余的 HTML 标签
	htmlTagReg := regexp.MustCompile(`<[^>]+>`)
	content = htmlTagReg.ReplaceAllString(content, "")
	
	// 清理多余的空行
	content = regexp.MustCompile(`\n{3,}`).ReplaceAllString(content, "\n\n")
	
	return strings.TrimSpace(content)
}

