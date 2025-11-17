package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"rss-md/internal/api"
	"rss-md/internal/config"
	"rss-md/internal/markdown"
	"rss-md/internal/rss"
	"rss-md/internal/scheduler"
	"rss-md/internal/storage"
)

//go:embed web/*
var webFiles embed.FS

func main() {
	// 加载配置
	cfg, err := config.LoadConfig("config.yaml")
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	// 初始化组件
	rssParser := rss.NewParser()
	markdownConv := markdown.NewConverter()
	storageMgr, err := storage.NewManager(cfg.Storage.BaseDir)
	if err != nil {
		log.Fatalf("初始化存储管理器失败: %v", err)
	}

	// 创建 API 处理器
	apiHandler := api.NewHandler(cfg, rssParser, markdownConv, storageMgr)

	// 创建 HTTP 服务器
	mux := http.NewServeMux()

	// API 路由
	mux.Handle("/api/", apiHandler)

	// 前端静态文件
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			r.URL.Path = "/index.html"
		}
		data, err := webFiles.ReadFile("web" + r.URL.Path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", getContentType(r.URL.Path))
		w.Write(data)
	})

	// 创建定时任务调度器
	var sched *scheduler.Scheduler
	if cfg.Scheduler.Enabled {
		syncFunc := func(ctx context.Context, incremental bool) error {
			apiHandler.SyncFeeds(ctx, incremental)
			return nil
		}
		sched, err = scheduler.NewScheduler(cfg.Scheduler.Cron, syncFunc)
		if err != nil {
			log.Printf("创建定时任务失败: %v", err)
		} else {
			sched.Start()
			log.Printf("定时任务已启动，cron: %s", cfg.Scheduler.Cron)
		}
	}

	// 启动 HTTP 服务器
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	server := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	go func() {
		log.Printf("RSS 转 Markdown 服务启动在 http://%s", addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("服务器启动失败: %v", err)
		}
	}()

	// 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("正在关闭服务...")

	// 停止定时任务
	if sched != nil {
		sched.Stop()
	}

	// 关闭 HTTP 服务器
	ctx := context.Background()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("服务器关闭失败: %v", err)
	}

	log.Println("服务已关闭")
}

// getContentType 根据文件扩展名返回 Content-Type
func getContentType(path string) string {
	switch {
	case path[len(path)-5:] == ".html":
		return "text/html; charset=utf-8"
	case path[len(path)-4:] == ".css":
		return "text/css; charset=utf-8"
	case path[len(path)-3:] == ".js":
		return "application/javascript; charset=utf-8"
	default:
		return "text/plain; charset=utf-8"
	}
}

