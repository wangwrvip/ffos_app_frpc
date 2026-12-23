package main

import (
	"bytes"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// LogWriter 以追加方式写入实例日志，超过 maxBytes 时裁剪旧内容，保留后半段。
type LogWriter struct {
	mu       sync.Mutex // 保护 file 与裁剪操作
	path     string     // 日志文件路径
	file     *os.File   // 当前打开的文件（追加写）
	maxBytes int64      // 上限（默认 2 MiB）
}

// NewLogWriter 打开或创建日志文件；目录权限 0700，文件权限 0600。
func NewLogWriter(path string, maxBytes int64) (*LogWriter, error) {
	if maxBytes <= 0 {
		maxBytes = 2 * 1024 * 1024
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, NewAppError(CodeInternalError, "创建日志目录失败: %v", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, NewAppError(CodeInternalError, "打开日志文件失败: %v", err)
	}
	_ = os.Chmod(path, 0o600)
	return &LogWriter{path: path, file: f, maxBytes: maxBytes}, nil
}

// Write 追加日志并在超过上限时裁剪；返回写入字节数。
func (w *LogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return 0, errors.New("log writer closed")
	}
	n, err := w.file.Write(p)
	if err != nil {
		return n, err
	}
	if info, statErr := w.file.Stat(); statErr == nil && info.Size() > w.maxBytes {
		if trimErr := w.trimLocked(); trimErr != nil {
			// 日志裁剪失败不应向 os/exec 的管道复制协程返回错误导致子进程输出阻塞；
			// 记录错误并尽量恢复追加句柄，保持日志链路可用。
			log.Printf("log writer trim failed (%s): %v", w.path, trimErr)
			if w.file == nil {
				if f, openErr := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); openErr == nil {
					w.file = f
				}
			}
		}
	}
	return n, nil
}

// trimLocked 保留日志后半段（约 maxBytes/2），去掉开头残缺行后原子替换文件。
func (w *LogWriter) trimLocked() error {
	if err := w.file.Close(); err != nil {
		return err
	}
	w.file = nil
	reopen := func() {
		if f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
			w.file = f
		}
	}
	data, err := os.ReadFile(w.path)
	if err != nil {
		reopen()
		return err
	}
	keep := w.maxBytes / 2
	if int64(len(data)) > keep {
		data = data[int64(len(data))-keep:]
		if idx := bytes.IndexByte(data, '\n'); idx >= 0 && idx+1 < len(data) {
			data = data[idx+1:]
		}
	}
	tmp := w.path + ".trim"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		reopen()
		return err
	}
	if err := os.Rename(tmp, w.path); err != nil {
		_ = os.Remove(tmp)
		reopen()
		return err
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	w.file = f
	return nil
}

// TailLines 返回当前日志最后 n 行。
func (w *LogWriter) TailLines(n int) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return TailLines(w.path, n)
}

// Clear 清空日志文件。
func (w *LogWriter) Clear() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return errors.New("log writer closed")
	}
	return w.file.Truncate(0)
}

// Close 关闭日志文件。
func (w *LogWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

// TailLines 从文件尾部读取最后 n 行；文件不存在或为空返回空串。
func TailLines(path string, n int) (string, error) {
	if n <= 0 {
		return "", nil
	}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", NewAppError(CodeInternalError, "读取日志失败: %v", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", NewAppError(CodeInternalError, "读取日志失败: %v", err)
	}
	size := info.Size()
	if size == 0 {
		return "", nil
	}
	const chunkSize = 32 * 1024
	var chunks [][]byte
	newlines := 0
	pos := size
	for pos > 0 && newlines <= n {
		step := int64(chunkSize)
		if pos < step {
			step = pos
		}
		pos -= step
		buf := make([]byte, step)
		if _, err := f.ReadAt(buf, pos); err != nil && !errors.Is(err, io.EOF) {
			return "", NewAppError(CodeInternalError, "读取日志失败: %v", err)
		}
		chunks = append([][]byte{buf}, chunks...)
		newlines += bytes.Count(buf, []byte{'\n'})
	}
	data := bytes.Join(chunks, nil)
	if pos > 0 {
		if idx := bytes.IndexByte(data, '\n'); idx >= 0 {
			data = data[idx+1:]
		}
	}
	text := strings.TrimSuffix(string(data), "\n")
	if text == "" {
		return "", nil
	}
	lines := strings.Split(text, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n") + "\n", nil
}
