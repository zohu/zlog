package zlog

import (
	"fmt"
	"strconv"
)

type XLogger struct {
	*Logger
}

func NewXLogger(options *Options) *XLogger {
	return &XLogger{NewZLogger(options)}
}

func (x *XLogger) Debug(args ...any) {
	x.Logger.Debug(x.arrStr(args))
}
func (x *XLogger) Info(args ...any) {
	x.Logger.Info(x.arrStr(args))
}
func (x *XLogger) Warn(args ...any) {
	x.Logger.Warn(x.arrStr(args))
}
func (x *XLogger) Error(args ...any) {
	x.Logger.Error(x.arrStr(args))
}
func (x *XLogger) arrStr(args []any) string {
	if len(args) == 0 {
		return ""
	}
	buf := NewBuff()
	defer buf.Free()

	for i, v := range args {
		x.appendAny(buf, v)
		if i < len(args)-1 {
			buf.WriteByte(' ')
		}
	}
	return buf.String()
}
func (x *XLogger) appendAny(buf *Buffer, v any) {
	switch val := v.(type) {
	case string:
		buf.WriteString(val)
	case int:
		buf.WriteString(strconv.Itoa(val))
	case int64:
		buf.WriteString(strconv.FormatInt(val, 10))
	case uint64:
		buf.WriteString(strconv.FormatUint(val, 10))
	case float64:
		buf.WriteString(strconv.FormatFloat(val, 'g', -1, 64))
	case bool:
		buf.WriteString(strconv.FormatBool(val))
	case []byte:
		buf.Write(val)
	default:
		buf.WriteString(fmt.Sprint(val))
	}
}
