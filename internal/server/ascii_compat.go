package server

import (
	"errors"
	"strings"

	"gmcs/internal/world"
)

func r1101LowerASCII(s string) string     { return strings.ToLower(s) }
func r1101LowerTrimASCII(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
func r1101TrimSpaceASCII(s string) string { return strings.TrimSpace(s) }
func r1101TrimQuotesASCII(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '"' && s[len(s)-1] == '"')) {
		return s[1 : len(s)-1]
	}
	return s
}
func r1202TrimSpaceASCII(s string) string { return strings.TrimSpace(s) }

func r1101LowerTrimQuotesASCII(s string) string {
	return r1101LowerASCII(r1101TrimQuotesASCII(s))
}
func r1101ContainsFoldASCII(s, sub string) bool {
	return strings.Contains(r1101LowerASCII(s), r1101LowerASCII(sub))
}
func r1202FieldsASCII(s string, dst []string) []string {
	return append(dst[:0], strings.Fields(s)...)
}
func toLowerASCIIFast(s string) string { return strings.ToLower(s) }

var (
	errR1202EmptyCoord     = errors.New("空坐标")
	errR1202NonFiniteCoord = errors.New("坐标必须是有限数")
)

func r1202ToLowerASCII(s string) string { return strings.ToLower(s) }

func lowerASCII(s string) string { return strings.ToLower(s) }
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

func lowerTrimASCII(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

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
