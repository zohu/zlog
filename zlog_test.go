package zlog

import (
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
