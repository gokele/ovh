package logger

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/ovh-buy/server/internal/storage"
	"github.com/ovh-buy/server/internal/types"
)

const (
	maxLogs       = 1000
	flushInterval = time.Minute
)

// Logger 内存累积 + 批量刷盘 + 控制台输出
type Logger struct {
	flushMu        sync.Mutex
	mu             sync.Mutex
	entries        []types.LogEntry
	dirty          bool
	lastErrorFlush time.Time
	logsFile       string
	stdlog         *slog.Logger
}

// New 创建 logger
func New(logsFile string, console *slog.Logger) *Logger {
	if console == nil {
		console = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}
	l := &Logger{
		entries:  make([]types.LogEntry, 0, maxLogs),
		logsFile: logsFile,
		stdlog:   console,
	}
	l.Load()
	return l
}

// Load 启动时读取已有日志（最多保留 maxLogs 条）
func (l *Logger) Load() {
	l.mu.Lock()
	defer l.mu.Unlock()

	var existing []types.LogEntry
	if err := storage.ReadJSON(l.logsFile, &existing); err != nil {
		l.stdlog.Warn("read logs file", "err", err)
		return
	}
	if len(existing) > maxLogs {
		existing = existing[len(existing)-maxLogs:]
	}
	l.entries = existing
}

// Add 添加一条日志
func (l *Logger) Add(level, message, source string) {
	severity := slog.LevelInfo
	switch level {
	case "ERROR":
		severity = slog.LevelError
	case "WARNING", "WARN":
		severity = slog.LevelWarn
	case "DEBUG":
		severity = slog.LevelDebug
	}
	ctx := context.Background()
	if !l.stdlog.Enabled(ctx, severity) {
		return
	}
	if source == "" {
		source = "system"
	}
	now := time.Now()
	entry := types.LogEntry{
		ID:        uuid.NewString(),
		Timestamp: now.Format(time.RFC3339Nano),
		Level:     level,
		Message:   message,
		Source:    source,
	}

	l.mu.Lock()
	l.entries = append(l.entries, entry)
	if len(l.entries) > maxLogs {
		l.entries = l.entries[len(l.entries)-maxLogs:]
	}
	l.dirty = true
	// 首次错误立即保存。持续故障时合并后续错误，避免每次轮询都重写整份文件。
	shouldWrite := severity == slog.LevelError && now.Sub(l.lastErrorFlush) >= flushInterval
	if shouldWrite {
		l.lastErrorFlush = now
	}
	l.mu.Unlock()

	l.stdlog.Log(ctx, severity, "["+source+"] "+message)
	if shouldWrite {
		l.Flush()
	}
}

// Info/Warn/Error/Debug 便捷方法
func (l *Logger) Info(msg, source string)  { l.Add("INFO", msg, source) }
func (l *Logger) Warn(msg, source string)  { l.Add("WARNING", msg, source) }
func (l *Logger) Error(msg, source string) { l.Add("ERROR", msg, source) }
func (l *Logger) Debug(msg, source string) { l.Add("DEBUG", msg, source) }

// FlushPeriodically 合并高频轮询日志。进程退出或自更新前由调用方同步 Flush。
func (l *Logger) FlushPeriodically(ctx context.Context) {
	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.Flush()
		}
	}
}

// Flush 只保存有变化的快照，写入期间产生的新日志留给下一次。
func (l *Logger) Flush() error {
	l.flushMu.Lock()
	defer l.flushMu.Unlock()
	l.mu.Lock()
	if !l.dirty {
		l.mu.Unlock()
		return nil
	}
	snapshot := make([]types.LogEntry, len(l.entries))
	copy(snapshot, l.entries)
	l.dirty = false
	l.mu.Unlock()
	if err := storage.WriteJSON(l.logsFile, snapshot); err != nil {
		l.stdlog.Error("write logs file", "err", err)
		l.mu.Lock()
		l.dirty = true
		l.mu.Unlock()
		return err
	}
	return nil
}

// Snapshot 取当前内存中的日志副本
func (l *Logger) Snapshot() []types.LogEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	cp := make([]types.LogEntry, len(l.entries))
	copy(cp, l.entries)
	return cp
}

// Clear 清空所有日志（含文件）
func (l *Logger) Clear() error {
	l.flushMu.Lock()
	defer l.flushMu.Unlock()
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := storage.WriteJSON(l.logsFile, []types.LogEntry{}); err != nil {
		return err
	}
	l.entries = l.entries[:0]
	l.dirty = false
	l.lastErrorFlush = time.Time{}
	return nil
}

// MarshalEntries 调试用：序列化全部条目
func (l *Logger) MarshalEntries() string {
	b, _ := json.MarshalIndent(l.Snapshot(), "", "  ")
	return string(b)
}
