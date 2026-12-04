//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strings"
)

// splitCommandTokens 按 Brigadier 的基础字符串语义切分命令：
//   - 空白分隔参数；
//   - 单/双引号包住含空格的整段参数，引号不进入结果；
//   - 反斜杠转义下一个字符（引号内同样生效）；
//   - 空引号 "" 产生一个空参数。
//
// 不解析 JSON/NBT 括号；这些由具体命令继续解析。
func splitCommandTokens(line string) ([]string, error) {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "/")
	var (
		tokens  []string
		current strings.Builder
		quote   byte
		started bool
	)
	flush := func() {
		if started {
			tokens = append(tokens, current.String())
			current.Reset()
			started = false
		}
	}
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if quote != 0 {
			switch ch {
			case '\\':
				if i+1 >= len(line) {
					return nil, fmt.Errorf("命令末尾有未完成的转义")
				}
				i++
				current.WriteByte(line[i])
				started = true
			case quote:
				quote = 0
				started = true
			default:
				current.WriteByte(ch)
				started = true
			}
			continue
		}
		switch ch {
		case ' ', '\t', '\r', '\n':
			flush()
		case '\'', '"':
			quote = ch
			started = true
		case '\\':
			if i+1 >= len(line) {
				return nil, fmt.Errorf("命令末尾有未完成的转义")
			}
			i++
			current.WriteByte(line[i])
			started = true
		default:
			current.WriteByte(ch)
			started = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("命令引号未闭合")
	}
	flush()
	return tokens, nil
}
