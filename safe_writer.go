package zlog

import (
	"bufio"
	"io"
	"os"
	"runtime"
	"strings"
)

/**
 * safe writer for log
 */

const maxTokenLength = bufio.MaxScanTokenSize / 2

func SafeWriter(w ...io.Writer) *io.PipeWriter {
	if len(w) == 0 {
		w = []io.Writer{os.Stdout}
	}
	reader, writer := io.Pipe()
	go scan(reader, w[0])
	runtime.SetFinalizer(writer, writerFinalizer)
	return writer
}

func scanLinesOrGiveLong(data []byte, atEOF bool) (advance int, token []byte, err error) {
	advance, token, err = bufio.ScanLines(data, atEOF)
	if advance > 0 || err != nil {
		return
	}
	if len(data) > 0 {
		if atEOF {
			return len(data), data, nil
		}
		if len(data) >= maxTokenLength {
			return maxTokenLength, data[:maxTokenLength], nil
		}
		return 0, nil, nil
	}
	return 0, nil, nil
}

func writerFinalizer(w *io.PipeWriter) {
	_ = w.Close()
}

func scan(r *io.PipeReader, w io.Writer) {
	scanner := bufio.NewScanner(r)
	scanner.Split(scanLinesOrGiveLong)
	for scanner.Scan() {
		text := scanner.Text()
		if strings.TrimSpace(text) != "" {
			_, _ = w.Write([]byte(text + "\n"))
		}
	}
	_ = r.Close()
}
