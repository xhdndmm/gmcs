//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"sort"
	"strings"

	"gmcs/internal/protocol"
)

// entityTagsOf 返回实体标签副本；标签随 command_state.json 持久化。
func (s *Server) entityTagsOf(uuid [16]byte) []string {
	s.tagMu.Lock()
	defer s.tagMu.Unlock()
	tags := s.entityTags[uuid]
	return append([]string(nil), tags...)
}

func (s *Server) setEntityTags(uuid [16]byte, tags []string) {
	s.tagMu.Lock()
	defer s.tagMu.Unlock()
	if s.entityTags == nil {
		s.entityTags = make(map[[16]byte][]string)
	}
	if len(tags) == 0 {
		delete(s.entityTags, uuid)
		return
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
	wanted = strings.TrimSpace(wanted)
	negate := strings.HasPrefix(wanted, "!")
	if negate {
		wanted = strings.TrimPrefix(wanted, "!")
	}
	match := containsCommandTag(tags, wanted)
	if negate {
		return !match
	}
	return match
}

// handleTagCommand 实现 /tag <目标> add|remove|list [标签]。
func (s *Server) handleTagCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) < 2 || len(fields) > 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/tag <目标> add|remove <标签> | /tag <目标> list"))
		return
	}
	entities, err := s.resolveCommandEntitiesFrom(player, source, fields[0])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	action := strings.ToLower(fields[1])
	switch action {
	case "list":
		if len(fields) != 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/tag <目标> list"))
			return
		}
		for _, entity := range entities {
			tags := append([]string(nil), entity.tags...)
			sort.Strings(tags)
			if len(tags) == 0 {
				player.tryWrite(protocol.EncodeSystemChat(entity.name + " 没有标签。"))
				continue
			}
			player.tryWrite(protocol.EncodeSystemChat(entity.name + " 的标签：" + strings.Join(tags, ", ")))
		}
	case "add", "remove":
		if len(fields) != 3 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/tag <目标> add|remove <标签>"))
			return
		}
		tag := fields[2]
		if tag == "" {
			player.tryWrite(protocol.EncodeSystemChat("标签不能为空。"))
			return
		}
		changed := 0
		for _, entity := range entities {
			tags := append([]string(nil), entity.tags...)
			if action == "add" {
				if !containsCommandTag(tags, tag) {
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
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已为 %d 个实体%s标签 %s。", changed, map[string]string{"add": "添加", "remove": "移除"}[action], tag)))
		}
	default:
		player.tryWrite(protocol.EncodeSystemChat("未知标签操作：" + fields[1]))
	}
}
