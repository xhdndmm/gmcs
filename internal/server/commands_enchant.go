//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"
	"strings"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

func r2007IsASCIISpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

func r2007FieldsASCII(s string, dst []string) []string {
	out := dst[:0]
	i := 0
	for i < len(s) {
		for i < len(s) {
			c := s[i]
			if r2007IsASCIISpace(c) {
				i++
				continue
			}
			if c >= 0x80 {
				return append(dst[:0], strings.Fields(s)...)
			}
			break
		}
		if i >= len(s) {
			break
		}
		start := i
		for i < len(s) {
			c := s[i]
			if r2007IsASCIISpace(c) {
				break
			}
			if c >= 0x80 {
				return append(dst[:0], strings.Fields(s)...)
			}
			i++
		}
		out = append(out, s[start:i])
	}
	return out
}

func r2007TrimSpaceASCII(s string) string {
	start := 0
	for start < len(s) {
		c := s[start]
		if r2007IsASCIISpace(c) {
			start++
			continue
		}
		if c >= 0x80 {
			return strings.TrimSpace(s[start:])
		}
		break
	}
	end := len(s)
	for end > start {
		c := s[end-1]
		if r2007IsASCIISpace(c) {
			end--
			continue
		}
		if c >= 0x80 {
			return strings.TrimSpace(s[start:end])
		}
		break
	}
	return s[start:end]
}

func r2007LowerASCII(s string) string {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 {
			return strings.ToLower(s)
		}
		if c >= 'A' && c <= 'Z' {
			var stackBuf [64]byte
			var b []byte
			if len(s) <= len(stackBuf) {
				b = stackBuf[:len(s)]
			} else {
				b = make([]byte, len(s))
			}
			copy(b, s[:i])
			b[i] = c + ('a' - 'A')
			for j := i + 1; j < len(s); j++ {
				cj := s[j]
				if cj >= 0x80 {
					return strings.ToLower(s)
				}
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

// handleEnchantCommand 实现 /enchant [<目标>] <附魔> [等级]。
// 省略目标时作用于执行者主手；目标支持玩家名与 @p/@a/@r/@s。
func (s *Server) handleEnchantCommand(player *session, source commandSource, argument string) {
	if s == nil || player == nil {
		return
	}
	var fieldBuf [4]string
	fields := r2007FieldsASCII(argument, fieldBuf[:])
	if len(fields) < 1 || len(fields) > 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/enchant [<目标>] <附魔> [等级]"))
		return
	}
	for i := range fields {
		fields[i] = r2007LowerASCII(fields[i])
	}
	targets := []*session{player}
	offset := 0
	if len(fields) >= 2 && (strings.HasPrefix(fields[0], "@") || s.findJoinedPlayer(fields[0]) != nil) {
		resolved, err := s.resolveCommandTargetsFrom(player, source, fields[0])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		targets = resolved
		offset = 1
	}
	if len(fields)-offset < 1 || len(fields)-offset > 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/enchant [<目标>] <附魔> [等级]"))
		return
	}
	name := qualifyEntityName(fields[offset])
	enchantID, ok := registry.EnchantmentID(name)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("未知附魔：" + fields[offset]))
		return
	}
	level := int32(1)
	if len(fields)-offset == 2 {
		parsed, err := strconv.ParseInt(fields[offset+1], 10, 32)
		if err != nil || parsed < 1 || parsed > 255 {
			player.tryWrite(protocol.EncodeSystemChat("等级无效（1–255）。"))
			return
		}
		level = int32(parsed)
	}
	for _, target := range targets {
		if target == nil || target.isDead() || (target != player && !target.isJoined()) {
			continue
		}
		slot := target.selectedHotbarSlot()
		stack := target.inventory.Get(slot)
		if stack.IsEmpty() {
			player.tryWrite(protocol.EncodeSystemChat(target.name + " 主手没有物品。"))
			continue
		}
		if !registry.EnchantmentSupported(enchantID, stack.ItemID) {
			player.tryWrite(protocol.EncodeSystemChat("该附魔不能作用于 " + target.name + " 的主手物品。"))
			continue
		}
		stack = stack.WithEnchantment(enchantID, level)
		target.inventory.Set(slot, stack)
		target.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), stack.AppendSlot(nil)))
		var buf [192]byte
		b := append(buf[:0], "已为 "...)
		b = append(b, target.name...)
		b = append(b, " 的 "...)
		b = append(b, itemNameForChat(stack)...)
		b = append(b, " 附加 "...)
		b = append(b, name...)
		b = append(b, ' ')
		b = strconv.AppendInt(b, int64(level), 10)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
	}
}

// itemNameForChat 返回物品注册名（用于命令反馈）。
func itemNameForChat(stack item.Stack) string {
	if name, ok := registry.ItemName(stack.ItemID); ok {
		return name
	}
	return "物品"
}
