package zlog

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
)

func TestLogger(t *testing.T) {
	Debug("hello world", "name", "zhang")
	Info("hello world", "name", "zhang")
	Warn("hello world", "name", "zhang")
	Error("hello world", "name", "zhang")

	log1 := NewZLogger(&Options{
		Level:      slog.LevelDebug,
		Color:      ColorAlways,
		TimeFormat: time.RFC3339,
	})

	log1.Debugf("hello world name=%s", "zhang")
	log1.Infof("hello world name=%s", "zhang")
	log1.Warnf("hello world name=%s", "zhang")
	log1.Errorf("hello world name=%s", "zhang")

	log2 := NewZLogger(&Options{
		Level:      slog.LevelDebug,
		Color:      ColorAlways,
		TimeFormat: time.RFC3339,
		Stack:      StackOff,
		Writer:     SafeWriter(),
	})
	log2.Info("hello world1")
	log2.Info("hello world2")
	log2.Info("hello world3")
	time.Sleep(time.Second)

	// 写入日志文件
	writer, err := NewTimeRotatingWriter("log", WithConsole(true))
	if err != nil {
		t.Fatal(err)
		return
	}
	log3 := NewZLogger(&Options{
		Writer: writer,
	})
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)
	defer cancel()
	for {
		select {
		case <-ticker.C:
			log3.Info("hello world")
		case <-ctx.Done():
			return
		}
	}
}

func BenchmarkParallelZlog(b *testing.B) {
	b.ReportAllocs()
	log2 := NewZLogger(&Options{
		Writer: io.Discard,
	})
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			log2.Debug("hello world", "name", "zhang")
		}
	})
}
