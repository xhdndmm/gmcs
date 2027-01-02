//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// Package logging 提供服务器日志的文件输出与大小轮转。
//
// 设计：
//   - RotatingWriter：按大小轮转的追加写入器（超过上限时把当前文件重命名为
//     <path>.1，覆盖旧备份）；并发安全，用于 slog 的文件输出。
//   - TeeHandler：把日志同时写到控制台与文件（文件写失败不影响控制台）。
//   - NewAuditLogger：审计日志（聊天/命令/玩家事件）写入 JSONL 文件；
//     路径为空时返回丢弃型 logger。
package logging

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// RotatingWriter 是按大小轮转的追加写入器。
type RotatingWriter struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	file     *os.File
	size     int64
	closed   bool
}

// DefaultMaxBytes 是默认的日志轮转大小（16 MiB）。
const DefaultMaxBytes int64 = 16 << 20

// NewRotatingWriter 打开（或创建）日志文件；maxBytes <= 0 时使用默认值。
func NewRotatingWriter(path string, maxBytes int64) (*RotatingWriter, error) {
	if path == "" || strings.ContainsRune(path, 0) || strings.HasSuffix(path, string(os.PathSeparator)) {
		return nil, fmt.Errorf("日志文件路径无效：%q", path)
	}
	clean := filepath.Clean(path)
	if clean == "." || clean == ".." {
		return nil, fmt.Errorf("日志文件路径无效：%q", path)
	}
	path = clean
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil && filepath.Dir(path) != "." {
		return nil, fmt.Errorf("创建日志目录：%w", err)
	}
	writer := &RotatingWriter{path: path, maxBytes: maxBytes}
	if err := writer.open(); err != nil {
		return nil, err
	}
	return writer, nil
}

// open 打开文件并记录当前大小。
func (w *RotatingWriter) open() error {
	file, err := openAppendNoFollow(w.path, 0o600)
	if err != nil {
		return fmt.Errorf("打开日志文件 %s：%w", w.path, err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return fmt.Errorf("读取日志文件状态 %s：%w", w.path, err)
	}
	if !info.Mode().IsRegular() {
		_ = file.Close()
		return fmt.Errorf("拒绝打开非普通日志文件 %s", w.path)
	}
	w.file = file
	w.size = info.Size()
	return nil
}

// Write 追加写入并在超过大小上限时轮转。
func (w *RotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return 0, os.ErrClosed
	}
	if w.size > 0 && (w.size >= w.maxBytes || int64(len(p)) > w.maxBytes-w.size) {
		if err := w.rotate(); err != nil {
			// 轮转失败时继续写入当前文件（日志不能拖垮服务器）；
			// rotate 失败后会尽力重新打开原文件，保证 w.file 仍然有效。
			_ = err
		}
	}
	if w.file == nil {
		// 极端情况下轮转与重新打开都失败：返回错误而不是 nil 指针解引用。
		return 0, os.ErrClosed
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

// rotate 把当前文件重命名为 .1（覆盖旧备份）并重新创建。
//
// 打开的文件无法在 Windows 上直接重命名，所以必须先关闭；关闭之后的任何
// 失败（删除备份/重命名/重新创建）都必须尽力重新打开原路径，否则之后所有
// 日志都会写向已关闭的句柄而永久丢失。
func (w *RotatingWriter) rotate() error {
	if w.file == nil {
		// 上一次轮转已经关闭了旧文件但没打开新文件（极端磁盘错误）：
		// 直接尝试重新打开，不重复重命名。
		return w.open()
	}
	if err := w.file.Close(); err != nil {
		return err
	}
	w.file = nil
	recoverFile := func(cause error) error {
		if reopenErr := w.open(); reopenErr != nil {
			return errors.Join(cause, reopenErr)
		}
		return cause
	}
	backup := w.path + ".1"
	if runtime.GOOS == "windows" {
		if err := os.Remove(backup); err != nil && !errors.Is(err, os.ErrNotExist) {
			return recoverFile(err)
		}
	}
	if err := os.Rename(w.path, backup); err != nil {
		return recoverFile(err)
	}
	if err := w.open(); err != nil {
		return err
	}
	return nil
}

// Close 关闭文件。
func (w *RotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	if w.file == nil {
		return nil
	}
	return w.file.Close()
}

// TeeHandler 把日志同时写到两个 slog.Handler。
type TeeHandler struct {
	console slog.Handler
	file    slog.Handler
}

// NewTeeHandler 返回同时写入 console 与 file 的处理器。
func NewTeeHandler(console, file slog.Handler) *TeeHandler {
	return &TeeHandler{console: console, file: file}
}

// Enabled 报告任一处理器是否启用该级别。
func (h *TeeHandler) Enabled(ctx context.Context, level slog.Level) bool {
	if h == nil {
		return false
	}
	return (h.console != nil && h.console.Enabled(ctx, level)) || (h.file != nil && h.file.Enabled(ctx, level))
}

// Handle 依次写入两个处理器；返回合并的错误。
func (h *TeeHandler) Handle(ctx context.Context, record slog.Record) error {
	if h == nil {
		return nil
	}
	consoleEnabled := h.console != nil && h.console.Enabled(ctx, record.Level)
	fileEnabled := h.file != nil && h.file.Enabled(ctx, record.Level)
	var err1, err2 error
	if consoleEnabled && fileEnabled {
		err1 = h.console.Handle(ctx, record.Clone())
		err2 = h.file.Handle(ctx, record)
	} else if consoleEnabled {
		err1 = h.console.Handle(ctx, record)
	} else if fileEnabled {
		err2 = h.file.Handle(ctx, record)
	} else {
		return nil
	}
	if err1 == nil {
		return err2
	}
	if err2 == nil {
		return err1
	}
	return errors.Join(err1, err2)
}

// WithAttrs 返回携带附加属性的 TeeHandler。
func (h *TeeHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if h == nil {
		return nil
	}
	var c, f slog.Handler
	if h.console != nil {
		c = h.console.WithAttrs(attrs)
	}
	if h.file != nil {
		f = h.file.WithAttrs(attrs)
	}
	return &TeeHandler{console: c, file: f}
}

// WithGroup 返回携带分组名的 TeeHandler。
func (h *TeeHandler) WithGroup(name string) slog.Handler {
	if h == nil {
		return nil
	}
	var c, f slog.Handler
	if h.console != nil {
		c = h.console.WithGroup(name)
	}
	if h.file != nil {
		f = h.file.WithGroup(name)
	}
	return &TeeHandler{console: c, file: f}
}

func r2003FirstBadLogByte(s string) int {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c == 0x7f {
			return i
		}
	}
	return -1
}

// sanitizeLogString strips ASCII control characters (0x00–0x1F, 0x7F) and ANSI CSI/OSC escape sequences
// to prevent CRLF log injection and terminal escape injection.
func sanitizeLogString(s string) string {
	firstBad := r2003FirstBadLogByte(s)
	if firstBad < 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	if firstBad > 0 {
		b.WriteString(s[:firstBad])
	}
	for i := firstBad; i < len(s); {
		c := s[i]
		if c == 0x1b {
			if i+1 < len(s) && s[i+1] == '[' {
				i += 2
				for i < len(s) && (s[i] < 0x40 || s[i] > 0x7e) {
					i++
				}
				if i < len(s) {
					i++
				}
				continue
			}
			if i+1 < len(s) && s[i+1] == ']' {
				i += 2
				for i < len(s) {
					if s[i] == 0x07 {
						i++
						break
					}
					if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
						i += 2
						break
					}
					i++
				}
				continue
			}
			i++
			continue
		}
		if c < 0x20 || c == 0x7f {
			if c == '\r' || c == '\n' || c == '\t' {
				b.WriteByte(' ')
			}
			i++
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func r2003AttrNeedsSanitize(a slog.Attr) bool {
	if r2003FirstBadLogByte(a.Key) >= 0 {
		return true
	}
	switch a.Value.Kind() {
	case slog.KindString:
		return r2003FirstBadLogByte(a.Value.String()) >= 0
	case slog.KindGroup:
		for _, sub := range a.Value.Group() {
			if r2003AttrNeedsSanitize(sub) {
				return true
			}
		}
	}
	return false
}

func sanitizeLogAttr(a slog.Attr) slog.Attr {
	if !r2003AttrNeedsSanitize(a) {
		return a
	}
	a.Key = sanitizeLogString(a.Key)
	switch a.Value.Kind() {
	case slog.KindString:
		a.Value = slog.StringValue(sanitizeLogString(a.Value.String()))
	case slog.KindGroup:
		attrs := a.Value.Group()
		cleaned := make([]slog.Attr, len(attrs))
		for i, sub := range attrs {
			cleaned[i] = sanitizeLogAttr(sub)
		}
		a.Value = slog.GroupValue(cleaned...)
	}
	return a
}

type sanitizingHandler struct {
	next slog.Handler
}

func (h sanitizingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next != nil && h.next.Enabled(ctx, level)
}

func (h sanitizingHandler) Handle(ctx context.Context, record slog.Record) error {
	if h.next == nil {
		return nil
	}
	dirty := r2003FirstBadLogByte(record.Message) >= 0
	if !dirty {
		record.Attrs(func(a slog.Attr) bool {
			if r2003AttrNeedsSanitize(a) {
				dirty = true
				return false
			}
			return true
		})
	}
	if !dirty {
		return h.next.Handle(ctx, record)
	}
	clean := slog.NewRecord(record.Time, record.Level, sanitizeLogString(record.Message), record.PC)
	record.Attrs(func(a slog.Attr) bool {
		clean.AddAttrs(sanitizeLogAttr(a))
		return true
	})
	return h.next.Handle(ctx, clean)
}

func (h sanitizingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if h.next == nil {
		return h
	}
	dirty := false
	for _, a := range attrs {
		if r2003AttrNeedsSanitize(a) {
			dirty = true
			break
		}
	}
	if !dirty {
		return sanitizingHandler{next: h.next.WithAttrs(attrs)}
	}
	cleaned := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		cleaned[i] = sanitizeLogAttr(a)
	}
	return sanitizingHandler{next: h.next.WithAttrs(cleaned)}
}

func (h sanitizingHandler) WithGroup(name string) slog.Handler {
	if h.next == nil {
		return h
	}
	return sanitizingHandler{next: h.next.WithGroup(sanitizeLogString(name))}
}

// Setup 按参数构建全局日志处理器：
//
//   - level：最低级别（如 "debug"、"info"、"warn"、"error"）；
//   - filePath 非空时，日志同时写入该文件（按 maxBytes 轮转）；
//   - 返回的 io.Closer 用于关闭文件（可安全多次调用）。
func Setup(level string, filePath string, maxBytes int64) (*slog.Logger, io.Closer, error) {
	var slogLevel slog.Level
	switch level {
	case "", "info":
		slogLevel = slog.LevelInfo
	case "debug":
		slogLevel = slog.LevelDebug
	case "warn":
		slogLevel = slog.LevelWarn
	case "error":
		slogLevel = slog.LevelError
	default:
		if err := slogLevel.UnmarshalText([]byte(level)); err != nil {
			return nil, nil, fmt.Errorf("未知日志级别 %q：%w", level, err)
		}
	}
	options := &slog.HandlerOptions{Level: slogLevel}
	console := sanitizingHandler{next: slog.NewTextHandler(os.Stderr, options)}
	if filePath == "" {
		return slog.New(console), io.NopCloser(nil), nil
	}
	writer, err := NewRotatingWriter(filePath, maxBytes)
	if err != nil {
		return nil, nil, err
	}
	file := sanitizingHandler{next: slog.NewTextHandler(writer, options)}
	return slog.New(NewTeeHandler(console, file)), writer, nil
}

// NewAuditLogger 打开审计日志（JSONL 格式，按大小轮转）。
// 路径为空时返回写入 io.Discard 的 logger。
func NewAuditLogger(filePath string, maxBytes int64) (*slog.Logger, io.Closer, error) {
	if filePath == "" {
		return slog.New(slog.NewJSONHandler(io.Discard, nil)), io.NopCloser(nil), nil
	}
	writer, err := NewRotatingWriter(filePath, maxBytes)
	if err != nil {
		return nil, nil, err
	}
	handler := sanitizingHandler{next: slog.NewJSONHandler(writer, &slog.HandlerOptions{Level: slog.LevelInfo})}
	return slog.New(handler), writer, nil
}
