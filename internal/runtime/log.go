package runtime

import (
	"bytes"
	"io"
	"strings"
	"sync"
)

// redactedLog buffers complete lines so a secret split across child writes is
// still removed. Oversized lines are dropped rather than buffered indefinitely.
type redactedLog struct {
	mu       sync.Mutex
	dst      io.Writer
	secrets  []string
	line     []byte
	dropping bool
}

func (w *redactedLog) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		part := p
		if i >= 0 {
			part = p[:i]
		}
		if !w.dropping {
			if len(w.line)+len(part) > 65536 {
				w.line = nil
				w.dropping = true
			} else {
				w.line = append(w.line, part...)
			}
		}
		if i < 0 {
			break
		}
		if w.dropping {
			_, _ = io.WriteString(w.dst, "[oversized runtime log line omitted]\n")
		} else {
			s := string(w.line)
			for _, secret := range w.secrets {
				if secret != "" {
					s = strings.ReplaceAll(s, secret, "[redacted]")
				}
			}
			_, _ = io.WriteString(w.dst, s+"\n")
		}
		w.line = nil
		w.dropping = false
		p = p[i+1:]
	}
	return n, nil
}
