//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strings"
)

// commandTokenSpan 是一个命令参数及其在原始行（去掉首尾空白与开头的 /）
// 中的字节区间。end 是开区间，指向 token 后的空白或行尾。
type commandTokenSpan struct {
	text  string
	start int
	end   int
}

// splitCommandTokens 按 Brigadier 的基础字符串语义切分命令：
//   - 空白分隔参数；
//   - 单/双引号包住含空格的整段参数，引号不进入结果；
//   - 反斜杠转义下一个字符（引号内同样生效）；
//   - 空引号 "" 产生一个空参数。
//
// 不解析 JSON/NBT 括号；这些由具体命令继续解析。
func splitCommandTokens(line string) ([]string, error) {
	spans, err := splitCommandTokensWithOffsets(line)
	if err != nil {
		return nil, err
	}
	tokens := make([]string, len(spans))
	for i, span := range spans {
		tokens[i] = span.text
	}
	return tokens, nil
}

const (
	maxCommandLineLen = 32768
	maxCommandTokens  = 512
)

// splitCommandTokensWithOffsets 与 splitCommandTokens 相同，但保留每个 token
// 在原始行中的区间，供 /execute run 保留 tellraw JSON 的原始引号。
func splitCommandTokensWithOffsets(line string) ([]commandTokenSpan, error) {
	if len(line) > maxCommandLineLen {
		return nil, fmt.Errorf("命令过长（最大 %d 字节）", maxCommandLineLen)
	}
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "/")
	var (
		tokens     []commandTokenSpan
		current    strings.Builder
		quote      byte
		started    bool
		tokenStart int
	)
	startToken := func(i int) {
		if !started {
			tokenStart = i
			started = true
		}
	}
	flush := func(end int) error {
		if started {
			if len(tokens) >= maxCommandTokens {
				return fmt.Errorf("命令参数过多（最大 %d）", maxCommandTokens)
			}
			tokens = append(tokens, commandTokenSpan{text: current.String(), start: tokenStart, end: end})
			current.Reset()
			started = false
		}
		return nil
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
			if err := flush(i); err != nil {
				return nil, err
			}
		case '\'', '"':
			startToken(i)
			quote = ch
		case '\\':
			if i+1 >= len(line) {
				return nil, fmt.Errorf("命令末尾有未完成的转义")
			}
			startToken(i)
			i++
			current.WriteByte(line[i])
		default:
			startToken(i)
			current.WriteByte(ch)
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("命令引号未闭合")
	}
	if err := flush(len(line)); err != nil {
		return nil, err
	}
	return tokens, nil
}
