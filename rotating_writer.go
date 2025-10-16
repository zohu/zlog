package zlog

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/lestrrat-go/strftime"
)

// TimeRotatingWriter 按时间轮转的日志写入器
type TimeRotatingWriter struct {
	mu          sync.RWMutex
	file        *os.File
	formatter   *strftime.Strftime
	maxAge      time.Duration  // 保留日志时长，0 表示不清理
	linkName    string         // 软链接路径（可选）
	location    *time.Location // 时区
	withConsole bool           // 是否同时输出到控制台，默认否

	currentTime time.Time
}

// NewTimeRotatingWriter 创建轮转写入器
func NewTimeRotatingWriter(dir string, opts ...Option) (*TimeRotatingWriter, error) {
	formatter, err := strftime.New(path.Join(dir, "%Y-%m-%d.log"))
	if err != nil {
		return nil, err
	}

	w := &TimeRotatingWriter{
		formatter: formatter,
		location:  time.Local,
		maxAge:    time.Hour * 24 * 30, // 默认30 天
		linkName:  path.Join(dir, "latest.log"),
	}

	for _, opt := range opts {
		opt(w)
	}

	// 立即创建第一个日志文件
	if err = w.rotate(); err != nil {
		return nil, err
	}

	// 启动后台轮转检查（每分钟检查一次是否需要轮转）
	go w.startTicker()

	return w, nil
}

// Option 配置函数
type Option func(*TimeRotatingWriter)

func WithMaxAge(d time.Duration) Option {
	return func(w *TimeRotatingWriter) {
		w.maxAge = d
	}
}

func WithLinkName(name string) Option {
	return func(w *TimeRotatingWriter) {
		w.linkName = name
	}
}

func WithLocation(loc *time.Location) Option {
	return func(w *TimeRotatingWriter) {
		if loc != nil {
			w.location = loc
		}
	}
}
func WithConsole(b bool) Option {
	return func(w *TimeRotatingWriter) {
		w.withConsole = b
	}
}

// rotate 生成新文件（基于当前时间）
func (w *TimeRotatingWriter) rotate() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	now := time.Now().In(w.location)
	filename := w.formatter.FormatString(now)

	// 如果还在同一天（或同一周期），无需轮转
	if w.file != nil && !w.shouldRotate(now) {
		return nil
	}

	// 关闭旧文件
	if w.file != nil {
		w.file.Close()
	}

	// 创建目录
	dir := filepath.Dir(filename)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}

	// 创建新文件
	file, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("open file: %w", err)
	}

	w.file = file
	w.currentTime = now

	// 更新软链接
	if w.linkName != "" {
		_ = os.Remove(w.linkName)
		_ = os.Symlink(filename, w.linkName)
	}

	// 清理旧日志（异步）
	if w.maxAge > 0 {
		go w.cleanupOldLogs(now)
	}

	return nil
}

// shouldRotate 判断是否需要轮转（这里简化为：是否进入新“天”）
// 更通用做法是解析 pattern，但为简单起见，我们假设 pattern 含 %Y%m%d
func (w *TimeRotatingWriter) shouldRotate(now time.Time) bool {
	// 粗略判断：是否同一天
	y1, m1, d1 := w.currentTime.Date()
	y2, m2, d2 := now.Date()
	return y1 != y2 || m1 != m2 || d1 != d2
}

// Write 实现 io.Writer
func (w *TimeRotatingWriter) Write(p []byte) (n int, err error) {
	w.mu.RLock()
	defer w.mu.RUnlock()

	if w.file == nil {
		return 0, io.ErrClosedPipe
	}

	if w.withConsole {
		_, _ = os.Stdout.Write(p)
	}

	return w.file.Write(p)
}

// Close 实现 io.Closer
func (w *TimeRotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file != nil {
		err := w.file.Close()
		w.file = nil
		return err
	}
	return nil
}

// startTicker 每分钟检查是否需要轮转（避免长时间无日志写入导致不轮转）
func (w *TimeRotatingWriter) startTicker() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for {
		<-ticker.C
		_ = w.rotate() // rotate 内部会判断是否真的需要轮转
	}
}

// cleanupOldLogs 删除过期日志（基于文件名匹配）
func (w *TimeRotatingWriter) cleanupOldLogs(now time.Time) {
	dir := filepath.Dir(w.formatter.FormatString(now))
	base := filepath.Base(w.formatter.FormatString(time.Date(2006, 1, 2, 15, 4, 5, 0, time.UTC)))
	// 将 strftime 格式转为 glob 模式，例如 app-%Y-%m-%d.log → app-*.log
	globPattern := strings.ReplaceAll(base, "%Y", "*")
	globPattern = strings.ReplaceAll(globPattern, "%m", "*")
	globPattern = strings.ReplaceAll(globPattern, "%d", "*")
	globPattern = strings.ReplaceAll(globPattern, "%H", "*")
	globPattern = strings.ReplaceAll(globPattern, "%M", "*")
	globPattern = strings.ReplaceAll(globPattern, "%S", "*")
	globPattern = filepath.Join(dir, globPattern)

	files, err := filepath.Glob(globPattern)
	if err != nil {
		return
	}

	cutoff := now.Add(-w.maxAge)
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil {
			if fi.ModTime().Before(cutoff) {
				_ = os.Remove(f)
			}
		}
	}
}
