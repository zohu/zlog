package zlog

import (
	"context"
	"encoding"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"unicode"
)

const (
	ANSIReset  = "\033[0m"
	ANSIDebug  = "\033[90m"
	ANSIInfo   = "\033[32m"
	ANSIWarn   = "\033[33m"
	ANSIError  = "\033[31m"
	ANSITime   = "\033[37m"
	ANSISource = "\033[34;4m"
)
const (
	StackDefaultSkip = 5
)

type TextHandler struct {
	groupPrefix string
	groups      []string

	attrsPrefix  string
	attrsReplace func(groups []string, attr slog.Attr) slog.Attr

	level      slog.Leveler
	uncolor    Color
	stack      Stack
	stackSkip  int
	timeFormat string

	r         io.Writer
	isConsole bool
	sync.Mutex
}

func NewTextHandler(opts *Options) slog.Handler {
	opts = firstTruth(opts, &Options{})
	opts.Validate()

	handler := &TextHandler{
		level:        opts.Level,
		timeFormat:   opts.TimeFormat,
		stack:        opts.Stack,
		stackSkip:    opts.StackSkip,
		attrsReplace: opts.AttrReplace,
		uncolor:      opts.Color,
		r:            opts.Writer,
		isConsole:    IsConsole(opts.Writer),
	}
	if opts.Color == ColorAuto {
		if handler.isConsole {
			handler.uncolor = ColorAlways
		} else {
			handler.uncolor = ColorNever
		}
	}
	return handler
}

func (h *TextHandler) Handle(_ context.Context, r slog.Record) error {
	buf := NewBuff()
	defer buf.Free()

	// time
	if !r.Time.IsZero() {
		h.colorStart(buf, ANSITime)
		val := r.Time.Round(0) // strip monotonic to match Attr behavior
		if h.attrsReplace == nil {
			buf.WriteString(r.Time.Format(h.timeFormat))
			_ = buf.WriteByte(' ')
		} else if a := h.attrsReplace(nil /* groups */, slog.Time(slog.TimeKey, val)); a.Key != "" {
			if a.Value.Kind() == slog.KindTime {
				buf.WriteString(a.Value.Time().Format(h.timeFormat))
			} else {
				h.appendValue(buf, a.Value, false)
			}
			_ = buf.WriteByte(' ')
		}
		h.colorEnd(buf)
	}

	// level
	h.colorLevel(buf, r.Level)
	if h.attrsReplace == nil {
		h.appendLevel(buf, r.Level)
		_ = buf.WriteByte(' ')
	} else if a := h.attrsReplace(nil /* groups */, slog.Any(slog.LevelKey, r.Level)); a.Key != "" {
		h.appendValue(buf, a.Value, false)
		_ = buf.WriteByte(' ')
	}
	h.colorEnd(buf)

	// source
	if h.stack == StackOn {
		pcs := make([]uintptr, 16)
		n := runtime.Callers(StackDefaultSkip+h.stackSkip, pcs)
		fs := runtime.CallersFrames(pcs[:n])
		f, _ := fs.Next()
		if f.File != "" {
			src := &slog.Source{
				Function: f.Function,
				File:     f.File,
				Line:     f.Line,
			}
			h.colorStart(buf, ANSISource)
			if h.attrsReplace == nil {
				h.appendSource(buf, src)
			} else if a := h.attrsReplace(nil /* groups */, slog.Any(slog.SourceKey, src)); a.Key != "" {
				h.appendValue(buf, a.Value, false)
			}
			h.colorEnd(buf)
			_ = buf.WriteByte(' ')
		}
	}

	// message
	h.colorLevel(buf, r.Level)
	if h.attrsReplace == nil {
		_, _ = buf.WriteString(r.Message)
	} else if a := h.attrsReplace(nil /* groups */, slog.String(slog.MessageKey, r.Message)); a.Key != "" {
		h.appendValue(buf, a.Value, false)
	}
	h.colorEnd(buf)
	_ = buf.WriteByte(' ')

	// handler attributes
	if len(h.attrsPrefix) > 0 {
		_, _ = buf.WriteString(h.attrsPrefix)
	}

	// attributes
	r.Attrs(func(attr slog.Attr) bool {
		h.appendAttr(buf, attr, h.groupPrefix, h.groups)
		return true
	})

	if buf.Len() == 0 {
		return nil
	}

	// replace last space with newline
	buf.Truncate(buf.Len() - 1)
	buf.WriteByte('\n')

	h.Lock()
	defer h.Unlock()

	_, err := h.r.Write(buf.Bytes())
	return err
}
func (h *TextHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= h.level.Level()
}
func (h *TextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	h2 := h.clone()

	buf := NewBuff()
	defer buf.Free()

	// write attributes to buffer
	for _, attr := range attrs {
		h.appendAttr(buf, attr, h.groupPrefix, h.groups)
	}
	h2.attrsPrefix = h.attrsPrefix + buf.String()
	return h2
}
func (h *TextHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	h2 := h.clone()
	h2.groupPrefix += name + "."
	h2.groups = append(h2.groups, name)
	return h2
}
func (h *TextHandler) appendLevelDelta(buf *Buffer, delta slog.Level) {
	if delta == 0 {
		return
	} else if delta > 0 {
		_ = buf.WriteByte('+')
	}
	buf.WriteString(strconv.Itoa(int(delta)))
}
func (h *TextHandler) appendKey(buf *Buffer, key, groups string) {
	h.appendString(buf, groups+key, true)
	_ = buf.WriteByte('=')
}
func (h *TextHandler) appendLevel(buf *Buffer, level slog.Level) {
	switch {
	case level < slog.LevelInfo:
		_, _ = buf.WriteString("DBG")
		h.appendLevelDelta(buf, level-slog.LevelDebug)
	case level < slog.LevelWarn:
		_, _ = buf.WriteString("INF")
		h.appendLevelDelta(buf, level-slog.LevelInfo)
	case level < slog.LevelError:
		_, _ = buf.WriteString("WRN")
		h.appendLevelDelta(buf, level-slog.LevelWarn)
	default:
		_, _ = buf.WriteString("ERR")
		h.appendLevelDelta(buf, level-slog.LevelError)
	}
}
func (h *TextHandler) appendValue(buf *Buffer, v slog.Value, quote bool) {
	switch v.Kind() {
	case slog.KindString:
		h.appendString(buf, v.String(), quote)
	case slog.KindInt64:
		buf.WriteString(strconv.FormatInt(v.Int64(), 10))
	case slog.KindUint64:
		buf.WriteString(strconv.FormatUint(v.Uint64(), 10))
	case slog.KindFloat64:
		buf.WriteString(strconv.FormatFloat(v.Float64(), 'g', -1, 64))
	case slog.KindBool:
		buf.WriteString(strconv.FormatBool(v.Bool()))
	case slog.KindDuration:
		h.appendString(buf, v.Duration().String(), quote)
	case slog.KindTime:
		h.appendString(buf, v.Time().String(), quote)
	case slog.KindAny:
		switch cv := v.Any().(type) {
		case slog.Level:
			h.appendLevel(buf, cv)
		case encoding.TextMarshaler:
			data, err := cv.MarshalText()
			if err != nil {
				break
			}
			h.appendString(buf, string(data), quote)
		case *slog.Source:
			h.appendSource(buf, cv)
		default:
			h.appendString(buf, fmt.Sprintf("%+v", v.Any()), quote)
		}
	default:
	}
}
func (h *TextHandler) appendAttr(buf *Buffer, attr slog.Attr, groupsPrefix string, groups []string) {
	attr.Value = attr.Value.Resolve()
	if rep := h.attrsReplace; rep != nil && attr.Value.Kind() != slog.KindGroup {
		attr = rep(groups, attr)
		attr.Value = attr.Value.Resolve()
	}

	if attr.Equal(slog.Attr{}) {
		return
	}

	if attr.Value.Kind() == slog.KindGroup {
		if attr.Key != "" {
			groupsPrefix += attr.Key + "."
			groups = append(groups, attr.Key)
		}
		for _, groupAttr := range attr.Value.Group() {
			h.appendAttr(buf, groupAttr, groupsPrefix, groups)
		}
		return
	}

	h.appendKey(buf, attr.Key, groupsPrefix)
	h.appendValue(buf, attr.Value, true)
	_ = buf.WriteByte(' ')
}

func (h *TextHandler) colorStart(buf *Buffer, ansi string) {
	if h.uncolor == ColorNever {
		return
	}
	_, _ = buf.WriteString(ansi)
}
func (h *TextHandler) colorLevel(buf *Buffer, level slog.Level) {
	if h.uncolor == ColorNever {
		return
	}
	switch level {
	case slog.LevelDebug:
		_, _ = buf.WriteString(ANSIDebug)
	case slog.LevelInfo:
		_, _ = buf.WriteString(ANSIInfo)
	case slog.LevelWarn:
		_, _ = buf.WriteString(ANSIWarn)
	case slog.LevelError:
		_, _ = buf.WriteString(ANSIError)
	default:
		_, _ = buf.WriteString(ANSIDebug)
	}
}
func (h *TextHandler) colorEnd(buf *Buffer) {
	if h.uncolor == ColorNever {
		return
	}
	_, _ = buf.WriteString(ANSIReset)
}

func (h *TextHandler) appendSource(buf *Buffer, src *slog.Source) {
	dir, file := filepath.Split(src.File)
	_, _ = buf.WriteString(filepath.Join(filepath.Base(dir), file))
	_ = buf.WriteByte(':')
	_, _ = buf.WriteString(strconv.Itoa(src.Line))
}
func (h *TextHandler) appendString(buf *Buffer, s string, quote bool) {
	if quote && h.needsQuote(s) {
		buf.WriteByte('"')
		buf.WriteString(s)
		buf.WriteByte('"')
	} else {
		_, _ = buf.WriteString(s)
	}
}
func (h *TextHandler) needsQuote(s string) bool {
	if len(s) == 0 {
		return true
	}
	for _, r := range s {
		if unicode.IsSpace(r) || r == '"' || r == '=' || !unicode.IsPrint(r) {
			return true
		}
	}
	return false
}
func (h *TextHandler) clone() *TextHandler {
	return &TextHandler{
		groupPrefix:  h.groupPrefix,
		groups:       h.groups,
		attrsPrefix:  h.attrsPrefix,
		attrsReplace: h.attrsReplace,
		uncolor:      h.uncolor,
		stack:        h.stack,
		stackSkip:    h.stackSkip,
		level:        h.level,
		timeFormat:   h.timeFormat,

		r: h.r,
	}
}
