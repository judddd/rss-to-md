package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sync"
	"time"

	"rss-md/internal/config"
	"rss-md/internal/markdown"
	"rss-md/internal/rss"
	"rss-md/internal/storage"
)

// SyncStatus 同步状态
type SyncStatus struct {
	IsRunning   bool      `json:"is_running"`
	LastSync    time.Time `json:"last_sync"`
	CurrentFeed string    `json:"current_feed"`
	TotalFeeds  int       `json:"total_feeds"`
	Processed   int       `json:"processed"`
	Success     int       `json:"success"`
	Failed      int       `json:"failed"`
	Error       string    `json:"error,omitempty"`
}

// FeedInfo RSS 源信息
type FeedInfo struct {
	Name        string    `json:"name"`
	URL         string    `json:"url"`
	FileCount   int       `json:"file_count"`
	LastUpdated time.Time `json:"last_updated"`
	Files       []storage.FileInfo `json:"files,omitempty"`
}

// Handler API 处理器
type Handler struct {
	config      *config.Config
	rssParser   *rss.Parser
	markdownConv *markdown.Converter
	storageMgr  *storage.Manager
	syncStatus  *SyncStatus
	statusMu    sync.RWMutex
}

// NewHandler 创建新的 API 处理器
func NewHandler(cfg *config.Config, parser *rss.Parser, conv *markdown.Converter, mgr *storage.Manager) *Handler {
	return &Handler{
		config:      cfg,
		rssParser:   parser,
		markdownConv: conv,
		storageMgr:  mgr,
		syncStatus: &SyncStatus{
			IsRunning: false,
		},
	}
}

// ServeHTTP 实现 http.Handler 接口
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// 设置 CORS 头
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	path := r.URL.Path

	switch {
	case path == "/api/status":
		h.handleStatus(w, r)
	case path == "/api/feeds":
		h.handleFeeds(w, r)
	case path == "/api/sync/all":
		h.handleSyncAll(w, r)
	case path == "/api/sync/incremental":
		h.handleSyncIncremental(w, r)
	default:
		// 匹配 /api/feeds/{feedName} 路径
		prefix := "/api/feeds/"
		if len(path) > len(prefix) && path[:len(prefix)] == prefix {
			feedName := path[len(prefix):]
			// URL 解码 feedName（处理特殊字符）
			decodedName, err := url.QueryUnescape(feedName)
			if err == nil {
				feedName = decodedName
			}
			if r.URL.Query().Get("files") == "true" {
				h.handleFeedFiles(w, r, feedName)
			} else {
				h.handleFeedInfo(w, r, feedName)
			}
		} else {
			http.NotFound(w, r)
		}
	}
}

// handleStatus 处理状态查询
func (h *Handler) handleStatus(w http.ResponseWriter, r *http.Request) {
	h.statusMu.RLock()
	status := *h.syncStatus
	h.statusMu.RUnlock()

	h.writeJSON(w, status)
}

// handleFeeds 处理 RSS 源列表
func (h *Handler) handleFeeds(w http.ResponseWriter, r *http.Request) {
	feeds := make([]FeedInfo, 0, len(h.config.Feeds))

	for _, feedCfg := range h.config.Feeds {
		fileCount, _ := h.storageMgr.GetFileCount(feedCfg.Name)
		feeds = append(feeds, FeedInfo{
			Name:      feedCfg.Name,
			URL:       feedCfg.URL,
			FileCount: fileCount,
		})
	}

	h.writeJSON(w, feeds)
}

// handleFeedFiles 处理 RSS 源文件列表
func (h *Handler) handleFeedFiles(w http.ResponseWriter, r *http.Request, feedName string) {
	files, err := h.storageMgr.ListFiles(feedName)
	if err != nil {
		http.Error(w, fmt.Sprintf("获取文件列表失败: %v", err), http.StatusInternalServerError)
		return
	}

	h.writeJSON(w, files)
}

// handleFeedInfo 处理 RSS 源信息
func (h *Handler) handleFeedInfo(w http.ResponseWriter, r *http.Request, feedName string) {
	var feedCfg *config.FeedConfig
	for i := range h.config.Feeds {
		if h.config.Feeds[i].Name == feedName {
			feedCfg = &h.config.Feeds[i]
			break
		}
	}

	if feedCfg == nil {
		http.NotFound(w, r)
		return
	}

	fileCount, _ := h.storageMgr.GetFileCount(feedName)
	files, _ := h.storageMgr.ListFiles(feedName)

	feedInfo := FeedInfo{
		Name:      feedCfg.Name,
		URL:       feedCfg.URL,
		FileCount: fileCount,
		Files:     files,
	}

	h.writeJSON(w, feedInfo)
}

// handleSyncAll 处理全量同步
func (h *Handler) handleSyncAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	go h.syncFeeds(context.Background(), false)
	h.writeJSON(w, map[string]string{"message": "全量同步已启动"})
}

// handleSyncIncremental 处理增量同步
func (h *Handler) handleSyncIncremental(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	go h.syncFeeds(context.Background(), true)
	h.writeJSON(w, map[string]string{"message": "增量同步已启动"})
}

// SyncFeeds 同步 RSS 源（公开方法，供外部调用）
func (h *Handler) SyncFeeds(ctx context.Context, incremental bool) {
	h.syncFeeds(ctx, incremental)
}

// syncFeeds 同步 RSS 源
func (h *Handler) syncFeeds(ctx context.Context, incremental bool) {
	h.statusMu.Lock()
	if h.syncStatus.IsRunning {
		h.statusMu.Unlock()
		log.Println("同步任务已在运行中")
		return
	}
	h.syncStatus.IsRunning = true
	h.syncStatus.TotalFeeds = len(h.config.Feeds)
	h.syncStatus.Processed = 0
	h.syncStatus.Success = 0
	h.syncStatus.Failed = 0
	h.syncStatus.Error = ""
	h.statusMu.Unlock()

	defer func() {
		h.statusMu.Lock()
		h.syncStatus.IsRunning = false
		h.syncStatus.LastSync = time.Now()
		h.statusMu.Unlock()
	}()

	for i, feedCfg := range h.config.Feeds {
		h.statusMu.Lock()
		h.syncStatus.CurrentFeed = feedCfg.Name
		h.syncStatus.Processed = i + 1
		h.statusMu.Unlock()

		log.Printf("开始同步 RSS 源: %s (%s)", feedCfg.Name, feedCfg.URL)

		feed, err := h.rssParser.ParseURL(feedCfg.URL)
		if err != nil {
			log.Printf("解析 RSS 源失败 %s: %v", feedCfg.Name, err)
			h.statusMu.Lock()
			h.syncStatus.Failed++
			h.statusMu.Unlock()
			continue
		}

		savedCount := 0
		skippedCount := 0
		for _, item := range feed.Items {
			markdown := h.markdownConv.ConvertItem(item)
			filePath, isNew, err := h.storageMgr.SaveItem(feedCfg.Name, item, markdown)
			if err != nil {
				log.Printf("保存文件失败 %s: %v", feedCfg.Name, err)
				continue
			}
			
			if isNew {
				savedCount++
				log.Printf("已保存新文件: %s", filePath)
			} else {
				skippedCount++
				if !incremental {
					// 全量同步时也记录跳过的文件
					log.Printf("文件已存在，跳过: %s", filePath)
				}
			}
		}
		
		if skippedCount > 0 {
			log.Printf("RSS 源 %s 同步完成，新增 %d 个文件，跳过 %d 个已存在文件", feedCfg.Name, savedCount, skippedCount)
		} else {
			log.Printf("RSS 源 %s 同步完成，保存了 %d 个文件", feedCfg.Name, savedCount)
		}
		h.statusMu.Lock()
		h.syncStatus.Success++
		h.statusMu.Unlock()
	}

	log.Printf("所有 RSS 源同步完成")
}

// writeJSON 写入 JSON 响应
func (h *Handler) writeJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		http.Error(w, fmt.Sprintf("编码 JSON 失败: %v", err), http.StatusInternalServerError)
	}
}

