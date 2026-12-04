//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// handleSummonCommand 实现 /summon <entity> [x y z]。
func (s *Server) handleSummonCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) != 1 && len(fields) != 4 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/summon <实体> [x y z]"))
		return
	}
	wanted := qualifyEntityName(fields[0])
	var kind mobKind
	found := false
	for i := mobKind(0); i < mobKindCount; i++ {
		if mobKinds[i].name == wanted {
			kind = i
			found = true
			break
		}
	}
	if !found {
		player.tryWrite(protocol.EncodeSystemChat("不支持的实体：" + fields[0]))
		return
	}
	x, y, z := source.x, source.y, source.z
	if len(fields) == 4 {
		bx, by, bz, err := commandBlockPositionFrom(source, fields[1], fields[2], fields[3])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
		x, y, z = float64(bx)+0.5, float64(by), float64(bz)+0.5
	}
	if _, ok := world.SectionIndex(int(y)); !ok {
		player.tryWrite(protocol.EncodeSystemChat("Y 坐标超出世界范围。"))
		return
	}
	m := s.addMob(source.dim, kind, x, y, z)
	if m == nil {
		player.tryWrite(protocol.EncodeSystemChat("生成实体失败。"))
		return
	}
	player.tryWrite(protocol.EncodeSystemChat("已生成 " + mobKinds[kind].name))
}

// qualifyEntityName 补全默认命名空间并转小写。
func qualifyEntityName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return ""
	}
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	return name
}
