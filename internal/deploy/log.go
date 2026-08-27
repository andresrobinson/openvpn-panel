package deploy

import "sync"

const logCap = 500

type LogBuffer struct {
	mu    sync.Mutex
	lines []string
}

func NewLogBuffer() *LogBuffer {
	return &LogBuffer{}
}

func (b *LogBuffer) Add(format string, args ...any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(args) > 0 {
		b.lines = append(b.lines, fmtSprintf(format, args...))
	} else {
		b.lines = append(b.lines, format)
	}
	if len(b.lines) > logCap {
		b.lines = b.lines[len(b.lines)-logCap:]
	}
}

func (b *LogBuffer) Lines(since int) ([]string, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	total := len(b.lines)
	if since >= total {
		return nil, total
	}
	if since < 0 {
		since = 0
	}
	out := make([]string, total-since)
	copy(out, b.lines[since:])
	return out, total
}

func fmtSprintf(format string, args ...any) string {
	if len(args) == 0 {
		return format
	}
	var b []byte
	ai := 0
	for i := 0; i < len(format); i++ {
		c := format[i]
		if c != '%' {
			b = append(b, c)
			continue
		}
		i++
		verb := format[i]
		switch verb {
		case 's':
			b = append(b, []byte(fmtV(args[ai]))...)
			ai++
		case 'd', 'v':
			b = append(b, []byte(fmtV(args[ai]))...)
			ai++
		case '%':
			b = append(b, '%')
		}
	}
	return string(b)
}

func fmtV(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case int:
		return itoa(t)
	case int64:
		return itoa64(t)
	case error:
		return t.Error()
	}
	return "?"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var d []byte
	for n > 0 {
		d = append(d, byte('0'+n%10))
		n /= 10
	}
	r := make([]byte, len(d))
	for i, c := range d {
		r[len(d)-1-i] = c
	}
	if neg {
		return "-" + string(r)
	}
	return string(r)
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var d []byte
	for n > 0 {
		d = append(d, byte('0'+n%10))
		n /= 10
	}
	r := make([]byte, len(d))
	for i, c := range d {
		r[len(d)-1-i] = c
	}
	if neg {
		return "-" + string(r)
	}
	return string(r)
}