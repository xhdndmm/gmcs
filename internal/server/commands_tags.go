//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"slices"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

const (
	maxCommandTagLen = 128
	maxEntityTags    = 128
)

func isValidCommandTag(tag string) bool {
	if tag == "" || len(tag) > maxCommandTagLen || tag[0] == '!' || hasControlChar(tag) {
		return false
	}
	return true
}

// entityTagsOf 返回实体标签副本；标签随 command_state.json 持久化。
func (s *Server) entityTagsOf(uuid [16]byte) []string {
	if s == nil {
		return nil
	}
	s.tagMu.Lock()
	defer s.tagMu.Unlock()
	tags := s.entityTags[uuid]
	return append([]string(nil), tags...)
}

func (s *Server) setEntityTags(uuid [16]byte, tags []string) {
	if s == nil {
		return
	}
	s.tagMu.Lock()
	defer s.tagMu.Unlock()
	if s.entityTags == nil {
		s.entityTags = make(map[[16]byte][]string)
	}
	if len(tags) == 0 {
		delete(s.entityTags, uuid)
		return
	}
	if len(tags) > maxEntityTags {
		tags = tags[:maxEntityTags]
	}
	s.entityTags[uuid] = append([]string(nil), tags...)
}

func containsCommandTag(tags []string, wanted string) bool {
	for _, tag := range tags {
		if tag == wanted {
			return true
		}
	}
	return false
}

// commandTagMatches 支持 tag=foo 与 tag=!foo。
func commandTagMatches(tags []string, wanted string) bool {
	wanted = r1910TrimSpace(wanted)
	negate := len(wanted) > 0 && wanted[0] == '!'
	if negate {
		wanted = wanted[1:]
	}
	match := containsCommandTag(tags, wanted)
	if negate {
		return !match
	}
	return match
}

// handleTagCommand 实现 /tag <目标> add|remove|list [标签]。
func (s *Server) handleTagCommand(player *session, source commandSource, argument string) {
	if s == nil || player == nil {
		return
	}
	var fieldBuf [4]string
	fields := r1910Fields(argument, fieldBuf[:])
	if len(fields) < 2 || len(fields) > 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/tag <目标> add|remove <标签> | /tag <目标> list"))
		return
	}
	entities, err := s.resolveCommandEntitiesFrom(player, source, fields[0])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	action := fields[1]
	isList := r1910EqualFoldASCII(action, "list")
	isAdd := r1910EqualFoldASCII(action, "add")
	isRemove := r1910EqualFoldASCII(action, "remove")
	switch {
	case isList:
		if len(fields) != 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/tag <目标> list"))
			return
		}
		for _, entity := range entities {
			if len(entity.tags) == 0 {
				player.tryWrite(protocol.EncodeSystemChat(entity.name + " 没有标签。"))
				continue
			}
			tags := append([]string(nil), entity.tags...)
			slices.Sort(tags)
			player.tryWrite(protocol.EncodeSystemChat(entity.name + " 的标签：" + strings.Join(tags, ", ")))
		}
	case isAdd, isRemove:
		if len(fields) != 3 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/tag <目标> add|remove <标签>"))
			return
		}
		tag := fields[2]
		if tag == "" {
			player.tryWrite(protocol.EncodeSystemChat("标签不能为空。"))
			return
		}
		if isAdd && !isValidCommandTag(tag) {
			var buf [128]byte
			b := append(buf[:0], "标签无效（最长 "...)
			b = strconv.AppendInt(b, maxCommandTagLen, 10)
			b = append(b, " 字节，且不能包含控制字符或以 ! 开头）。"...)
			player.tryWrite(protocol.EncodeSystemChat(string(b)))
			return
		}
		changed := 0
		for _, entity := range entities {
			tags := append([]string(nil), entity.tags...)
			if isAdd {
				if !containsCommandTag(tags, tag) && len(tags) < maxEntityTags {
					tags = append(tags, tag)
					s.setEntityTags(entity.uuid, tags)
					changed++
				}
			} else {
				out := tags[:0]
				for _, existing := range tags {
					if existing != tag {
						out = append(out, existing)
					}
				}
				if len(out) != len(tags) {
					s.setEntityTags(entity.uuid, out)
					changed++
				}
			}
		}
		if changed == 0 {
			player.tryWrite(protocol.EncodeSystemChat("目标没有发生变化。"))
		} else {
			verb := "移除"
			if isAdd {
				verb = "添加"
			}
			var buf [192]byte
			b := append(buf[:0], "已为 "...)
			b = strconv.AppendInt(b, int64(changed), 10)
			b = append(b, " 个实体"...)
			b = append(b, verb...)
			b = append(b, "标签 "...)
			b = append(b, tag...)
			b = append(b, "。"...)
			player.tryWrite(protocol.EncodeSystemChat(string(b)))
		}
	default:
		player.tryWrite(protocol.EncodeSystemChat("未知标签操作：" + action))
	}
}
