// Package logx: log a archivo con rotación (5 archivos de 5 MB, como el del Mac). Es lo que se pide para
// diagnosticar en un PC ajeno: nunca incluye texto escrito ni el portapapeles.
package logx

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	maxSize  = 5 << 20
	maxFiles = 5
)

var (
	mu   sync.Mutex
	out  io.Writer = os.Stderr
	file *os.File
	path string
	size int64
	echo bool
)

// Init abre el log en dir/host.log. Con echo, además lo escribe en stderr (desarrollo).
func Init(dir string, alsoStderr bool) error {
	mu.Lock()
	defer mu.Unlock()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path = filepath.Join(dir, "host.log")
	echo = alsoStderr
	return openLocked()
}

// Path: dónde está el log ("" si no se inicializó).
func Path() string {
	mu.Lock()
	defer mu.Unlock()
	return path
}

func openLocked() error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	st, _ := f.Stat()
	file, out = f, f
	if st != nil {
		size = st.Size()
	}
	return nil
}

func rotateLocked() {
	file.Close()
	for i := maxFiles - 1; i >= 1; i-- {
		old := fmt.Sprintf("%s.%d", path, i)
		if i == 1 {
			_ = os.Rename(path, old)
		} else {
			_ = os.Rename(fmt.Sprintf("%s.%d", path, i-1), old)
		}
	}
	size = 0
	if err := openLocked(); err != nil {
		out = os.Stderr
	}
}

// Printf escribe una línea con hora.
func Printf(format string, args ...any) {
	line := time.Now().Format("2006-01-02 15:04:05.000 ") + fmt.Sprintf(format, args...) + "\n"
	mu.Lock()
	defer mu.Unlock()
	if file != nil && size+int64(len(line)) > maxSize {
		rotateLocked()
	}
	n, _ := io.WriteString(out, line)
	size += int64(n)
	if echo && out != os.Stderr {
		_, _ = io.WriteString(os.Stderr, line)
	}
}
