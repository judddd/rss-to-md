package rss

import (
	"fmt"
	"time"

	"github.com/mmcdole/gofeed"
)

// FeedItem 表示一个 RSS 条目
type FeedItem struct {
	Title       string
	Link        string
	Description string
	Content     string
	Author      string
	PublishedAt time.Time
	UpdatedAt   time.Time
	GUID        string
}

// Feed 表示一个 RSS 源
type Feed struct {
	Title       string
	Description string
	Link        string
	Items       []FeedItem
	LastUpdated time.Time
}

// Parser RSS 解析器
type Parser struct {
	fp *gofeed.Parser
}

// NewParser 创建新的 RSS 解析器
func NewParser() *Parser {
	return &Parser{
		fp: gofeed.NewParser(),
	}
}

// ParseURL 从 URL 解析 RSS 源
func (p *Parser) ParseURL(url string) (*Feed, error) {
	feed, err := p.fp.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("解析 RSS 源失败: %w", err)
	}

	return p.convertFeed(feed), nil
}

// convertFeed 将 gofeed.Feed 转换为内部 Feed 结构
func (p *Parser) convertFeed(feed *gofeed.Feed) *Feed {
	result := &Feed{
		Title:       feed.Title,
		Description: feed.Description,
		Link:        feed.Link,
		Items:       make([]FeedItem, 0, len(feed.Items)),
	}

	if feed.UpdatedParsed != nil {
		result.LastUpdated = *feed.UpdatedParsed
	} else if feed.PublishedParsed != nil {
		result.LastUpdated = *feed.PublishedParsed
	}

	for _, item := range feed.Items {
		feedItem := FeedItem{
			Title:       item.Title,
			Link:        item.Link,
			Description: item.Description,
			Content:     item.Content,
			GUID:        item.GUID,
		}

		if item.Author != nil {
			feedItem.Author = item.Author.Name
		}

		if item.PublishedParsed != nil {
			feedItem.PublishedAt = *item.PublishedParsed
		}

		if item.UpdatedParsed != nil {
			feedItem.UpdatedAt = *item.UpdatedParsed
		} else if item.PublishedParsed != nil {
			feedItem.UpdatedAt = *item.PublishedParsed
		}

		// 如果没有内容，使用描述
		if feedItem.Content == "" {
			feedItem.Content = feedItem.Description
		}

		result.Items = append(result.Items, feedItem)
	}

	return result
}

