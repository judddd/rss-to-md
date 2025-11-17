package scheduler

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
)

// SyncFunc 同步函数类型
type SyncFunc func(ctx context.Context, incremental bool) error

// Scheduler 定时任务调度器
type Scheduler struct {
	cron      *cron.Cron
	syncFunc  SyncFunc
	isRunning bool
	mu        sync.RWMutex
	lastRun   time.Time
	nextRun   time.Time
}

// NewScheduler 创建新的调度器
func NewScheduler(cronExpr string, syncFunc SyncFunc) (*Scheduler, error) {
	// 使用秒级精度（支持 6 字段 cron 表达式）
	c := cron.New(cron.WithSeconds())

	s := &Scheduler{
		cron:     c,
		syncFunc: syncFunc,
	}

	// 添加定时任务
	_, err := c.AddFunc(cronExpr, func() {
		ctx := context.Background()
		log.Printf("定时任务触发: 开始增量同步")
		if err := syncFunc(ctx, true); err != nil {
			log.Printf("定时任务执行失败: %v", err)
		} else {
			s.mu.Lock()
			s.lastRun = time.Now()
			s.mu.Unlock()
			log.Printf("定时任务执行成功")
		}
	})

	if err != nil {
		return nil, fmt.Errorf("添加定时任务失败: %w", err)
	}

	return s, nil
}

// Start 启动调度器
func (s *Scheduler) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.isRunning {
		return
	}

	s.cron.Start()
	s.isRunning = true
	log.Printf("定时任务调度器已启动")
}

// Stop 停止调度器
func (s *Scheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.isRunning {
		return
	}

	ctx := s.cron.Stop()
	<-ctx.Done()
	s.isRunning = false
	log.Printf("定时任务调度器已停止")
}

// IsRunning 检查是否正在运行
func (s *Scheduler) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.isRunning
}

// GetLastRun 获取上次运行时间
func (s *Scheduler) GetLastRun() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastRun
}

// GetNextRun 获取下次运行时间
func (s *Scheduler) GetNextRun() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.nextRun
}

// SetLastRun 设置上次运行时间
func (s *Scheduler) SetLastRun(t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastRun = t
}

