//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

// maxConsoleLineBytes caps console input line length to prevent unbounded memory growth.
const maxConsoleLineBytes = 64 * 1024

// startConsole 从 in 读取服务器控制台命令，把输出写到 out。
// 读取在独立 goroutine 中进行；stdin 关闭（EOF）时自然退出，不阻止服务器
// 继续运行。stop 只在用户输入 stop/end 时调用。
func startConsole(in io.Reader, out io.Writer, execute func(string) (string, bool), stop func()) {
	if in == nil || execute == nil {
		return
	}
	go func() {
		scanner := bufio.NewScanner(in)
		// 控制台命令通常很短；放宽到 64 KiB，避免异常输入无限占用内存。
		scanner.Buffer(make([]byte, 0, 1024), maxConsoleLineBytes)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			output, quit := execute(line)
			if out != nil && output != "" {
				fmt.Fprintln(out, output)
			}
			if quit {
				if stop != nil {
					stop()
				}
				return
			}
		}
		if err := scanner.Err(); err != nil {
			slog.Warn("console input stopped", "error", err)
		}
	}()
}
