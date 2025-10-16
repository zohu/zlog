package zlog

import (
	"io"
	"log/slog"
	"os"
	"reflect"
	"time"

	"golang.org/x/term"
)

type Color int

const (
	ColorAuto Color = iota
	ColorAlways
	ColorNever
)

type Stack int

const (
	StackAuto Stack = iota
	StackOn
	StackOff
)

type Options struct {
	Level       slog.Leveler
	Color       Color
	TimeFormat  string
	AttrReplace func(groups []string, attr slog.Attr) slog.Attr
	Stack       Stack
	StackSkip   int
	Writer      io.Writer
}

func (o *Options) Validate() {
	if o.Level == nil {
		o.Level = slog.LevelInfo
	}
	if o.Writer == nil {
		o.Writer = os.Stdout
	}
	o.Color = firstTruth(o.Color, ColorAuto)
	o.Stack = firstTruth(o.Stack, StackOn)
	o.TimeFormat = firstTruth(o.TimeFormat, time.DateTime)
	if o.AttrReplace == nil {
		o.AttrReplace = func(groups []string, attr slog.Attr) slog.Attr {
			return attr
		}
	}
}
func firstTruth[T any](args ...T) T {
	for _, item := range args {
		if !reflect.ValueOf(item).IsZero() {
			return item
		}
	}
	return args[0]
}
func IsConsole(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(file.Fd()))
}
