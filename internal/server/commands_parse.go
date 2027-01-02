//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/hex"
	"fmt"
	"strings"
)

func r1910IsASCIISpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\v' || b == '\f' || b == '\r'
}

// r1910TrimSpace trims ASCII whitespace without allocating, falling back to
// strings.TrimSpace only when a non-ASCII leading/trailing byte is encountered.
func r1910TrimSpace(s string) string {
	start := 0
	end := len(s)
	for start < end {
		c := s[start]
		if c >= 0x80 {
			return strings.TrimSpace(s)
		}
		if !r1910IsASCIISpace(c) {
			break
		}
		start++
	}
	for end > start {
		c := s[end-1]
		if c >= 0x80 {
			return strings.TrimSpace(s[start:])
		}
		if !r1910IsASCIISpace(c) {
			break
		}
		end--
	}
	return s[start:end]
}

// r1910TrimSuffixSlash trims a single trailing '/' without calling into strings.
func r1910TrimSuffixSlash(s string) string {
	if len(s) > 0 && s[len(s)-1] == '/' {
		return s[:len(s)-1]
	}
	return s
}

// r1910Fields splits s on ASCII whitespace into dst[:0] without allocating on
// pure-ASCII inputs; falls back to strings.Fields if any non-ASCII byte appears.
func r1910Fields(s string, dst []string) []string {
	out := dst[:0]
	n := len(s)
	i := 0
	for i < n {
		c := s[i]
		if c >= 0x80 {
			return append(dst[:0], strings.Fields(s)...)
		}
		if r1910IsASCIISpace(c) {
			i++
			continue
		}
		start := i
		i++
		for i < n {
			cj := s[i]
			if cj >= 0x80 {
				return append(dst[:0], strings.Fields(s)...)
			}
			if r1910IsASCIISpace(cj) {
				break
			}
			i++
		}
		out = append(out, s[start:i])
	}
	return out
}

// r1910EqualFoldASCII reports whether s equals all-lowercase ASCII literal lower
// case-insensitively on ASCII bytes without allocating.
func r1910EqualFoldASCII(s, lower string) bool {
	if len(s) != len(lower) {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lower[i] {
			return false
		}
	}
	return true
}

// r1910LowerASCII lowercases ASCII bytes in s, returning s unmodified (zero-alloc)
// when no uppercase ASCII byte is present.
func r1910LowerASCII(s string) string {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			b := make([]byte, len(s))
			copy(b, s[:i])
			b[i] = c + ('a' - 'A')
			for j := i + 1; j < len(s); j++ {
				cj := s[j]
				if cj >= 'A' && cj <= 'Z' {
					cj += 'a' - 'A'
				}
				b[j] = cj
			}
			return string(b)
		}
	}
	return s
}

// r1910AppendUUIDHex appends the 32-char lowercase undashed hex representation of uuid to b.
func r1910AppendUUIDHex(b []byte, uuid [16]byte) []byte {
	var hexBuf [32]byte
	hex.Encode(hexBuf[:], uuid[:])
	return append(b, hexBuf[:]...)
}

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
	if len(spans) == 0 {
		return []string{}, nil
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
	line = r1910TrimSpace(line)
	if len(line) > 0 && line[0] == '/' {
		line = line[1:]
	}
	if len(line) == 0 {
		return nil, nil
	}
	var (
		tokens     []commandTokenSpan
		current    strings.Builder
		useBuilder bool
		quote      byte
		started    bool
		tokenStart int
	)
	flush := func(end int) error {
		if started {
			if len(tokens) >= maxCommandTokens {
				return fmt.Errorf("命令参数过多（最大 %d）", maxCommandTokens)
			}
			var text string
			if useBuilder {
				text = current.String()
				current.Reset()
				useBuilder = false
			} else {
				text = line[tokenStart:end]
			}
			tokens = append(tokens, commandTokenSpan{text: text, start: tokenStart, end: end})
			started = false
		}
		return nil
	}
	switchToBuilder := func(upTo int) {
		if !useBuilder {
			if started && upTo > tokenStart {
				current.WriteString(line[tokenStart:upTo])
			}
			useBuilder = true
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
			if err := flush(i); err != nil {
				return nil, err
			}
		case '\'', '"':
			if !started {
				tokenStart = i
				started = true
			}
			switchToBuilder(i)
			quote = ch
		case '\\':
			if i+1 >= len(line) {
				return nil, fmt.Errorf("命令末尾有未完成的转义")
			}
			if !started {
				tokenStart = i
				started = true
			}
			switchToBuilder(i)
			i++
			current.WriteByte(line[i])
		default:
			if !started {
				tokenStart = i
				started = true
			}
			if useBuilder {
				current.WriteByte(ch)
			}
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
