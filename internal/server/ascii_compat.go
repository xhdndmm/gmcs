package server

import (
	"errors"
	"strings"

	"gmcs/internal/world"
)

func r2003IsASCIISpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\v' || c == '\f' || c == '\r'
}

func r2003TrimSpaceASCII(s string) string {
	start := 0
	for start < len(s) {
		c := s[start]
		if c >= 0x80 {
			return strings.TrimSpace(s)
		}
		if !r2003IsASCIISpace(c) {
			break
		}
		start++
	}
	end := len(s)
	for end > start {
		c := s[end-1]
		if c >= 0x80 {
			return strings.TrimSpace(s)
		}
		if !r2003IsASCIISpace(c) {
			break
		}
		end--
	}
	return s[start:end]
}

func r2003LowerASCII(s string) string {
	firstUpper := -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 {
			return strings.ToLower(s)
		}
		if c >= 'A' && c <= 'Z' && firstUpper < 0 {
			firstUpper = i
		}
	}
	if firstUpper < 0 {
		return s
	}
	buf := make([]byte, len(s))
	copy(buf, s[:firstUpper])
	for i := firstUpper; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		buf[i] = c
	}
	return string(buf)
}

func r2003LowerByte(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

func r2003ContainsFoldASCII(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	if len(sub) > len(s) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
		}
	}
	for i := 0; i < len(sub); i++ {
		if sub[i] >= 0x80 {
			return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
		}
	}
	c0 := r2003LowerByte(sub[0])
	limit := len(s) - len(sub)
	for i := 0; i <= limit; i++ {
		if r2003LowerByte(s[i]) != c0 {
			continue
		}
		match := true
		for j := 1; j < len(sub); j++ {
			if r2003LowerByte(s[i+j]) != r2003LowerByte(sub[j]) {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func r2003FieldsASCII(s string, dst []string) []string {
	dst = dst[:0]
	i := 0
	n := len(s)
	for i < n {
		for i < n {
			c := s[i]
			if c >= 0x80 {
				return append(dst[:0], strings.Fields(s)...)
			}
			if !r2003IsASCIISpace(c) {
				break
			}
			i++
		}
		if i >= n {
			break
		}
		start := i
		for i < n {
			c := s[i]
			if c >= 0x80 {
				return append(dst[:0], strings.Fields(s)...)
			}
			if r2003IsASCIISpace(c) {
				break
			}
			i++
		}
		dst = append(dst, s[start:i])
	}
	return dst
}

func r1101LowerASCII(s string) string     { return r2003LowerASCII(s) }
func r1101LowerTrimASCII(s string) string { return r2003LowerASCII(r2003TrimSpaceASCII(s)) }
func r1101TrimSpaceASCII(s string) string { return r2003TrimSpaceASCII(s) }
func r1101TrimQuotesASCII(s string) string {
	s = r2003TrimSpaceASCII(s)
	if len(s) >= 2 && ((s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '"' && s[len(s)-1] == '"')) {
		return s[1 : len(s)-1]
	}
	return s
}
func r1202TrimSpaceASCII(s string) string { return r2003TrimSpaceASCII(s) }

func r1101LowerTrimQuotesASCII(s string) string {
	return r2003LowerASCII(r1101TrimQuotesASCII(s))
}
func r1101ContainsFoldASCII(s, sub string) bool {
	return r2003ContainsFoldASCII(s, sub)
}
func r1202FieldsASCII(s string, dst []string) []string {
	return r2003FieldsASCII(s, dst)
}
func toLowerASCIIFast(s string) string { return r2003LowerASCII(s) }

var (
	errR1202EmptyCoord     = errors.New("空坐标")
	errR1202NonFiniteCoord = errors.New("坐标必须是有限数")
)

func r1202ToLowerASCII(s string) string { return r2003LowerASCII(s) }

func lowerASCII(s string) string { return r2003LowerASCII(s) }
func firstNonSpaceByte(b []byte) byte {
	for _, c := range b {
		switch c {
		case ' ', '\t', '\r', '\n':
			continue
		default:
			return c
		}
	}
	return 0
}

const r1308DegToRad = 0.017453292519943295

func lowerTrimASCII(s string) string { return r2003LowerASCII(r2003TrimSpaceASCII(s)) }

const (
	r1306SkipNone uint8 = iota
	r1306SkipOrigin
	r1306SkipMegaTrunkBase
)

func r1306GrowthBlocksReplaceable(w *world.World, x, y, z int, blocks []growthBlock, skipMode uint8) bool {
	table := leafStateFlagsTable()
	for _, block := range blocks {
		if skipMode == r1306SkipOrigin {
			if block.dx == 0 && block.dy == 0 && block.dz == 0 {
				continue
			}
		} else if skipMode == r1306SkipMegaTrunkBase {
			if block.dy == 0 && isMegaTrunkOffset(block.dx, block.dz) {
				continue
			}
		}
		by := y + block.dy
		if _, ok := world.SectionIndex(by); !ok {
			return false
		}
		state := w.BlockAtNoLoad(x+block.dx, by, z+block.dz)
		if state != world.AirBlock && r1306FlagsOf(table, state)&r1306LeafFlagIsTagLeaf == 0 {
			return false
		}
	}
	return true
}
