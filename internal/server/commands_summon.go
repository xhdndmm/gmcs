//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// handleSummonCommand 实现 /summon <entity> [x y z] [NBT]。
func (s *Server) handleSummonCommand(player *session, source commandSource, argument string) {
	fields, err := splitSummonFields(argument)
	if err != nil || len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/summon <实体> [x y z] [NBT]"))
		return
	}
	wanted := qualifyEntityName(fields[0])
	x, y, z := source.x, source.y, source.z
	nbt := ""
	if len(fields) >= 4 {
		if bx, by, bz, positionErr := commandBlockPositionFrom(source, fields[1], fields[2], fields[3]); positionErr == nil {
			x, y, z = float64(bx)+0.5, float64(by), float64(bz)+0.5
			if len(fields) > 4 {
				nbt = strings.Join(fields[4:], " ")
			}
		} else if len(fields) > 1 && strings.HasPrefix(strings.TrimSpace(fields[1]), "{") {
			nbt = strings.Join(fields[1:], " ")
		} else {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + positionErr.Error()))
			return
		}
	} else if len(fields) > 1 {
		if !strings.HasPrefix(strings.TrimSpace(fields[1]), "{") {
			player.tryWrite(protocol.EncodeSystemChat("用法：/summon <实体> [x y z] [NBT]"))
			return
		}
		nbt = strings.Join(fields[1:], " ")
	}
	if display, ok := displayKindFromName(wanted); ok {
		if _, ok := world.SectionIndex(int(y)); !ok {
			player.tryWrite(protocol.EncodeSystemChat("Y 坐标超出世界范围。"))
			return
		}
		spawned := s.spawnDisplay(source.dim, display, x, y, z)
		if spawned == nil {
			player.tryWrite(protocol.EncodeSystemChat("显示实体类型不可用。"))
			return
		}
		if nbt != "" {
			if err := s.applySummonNBT(commandEntity{
				kind: commandEntityDisplay, id: spawned.ID, uuid: spawned.UUID,
				name: displayTypeName(display), typeName: displayTypeName(display),
				dim: spawned.Dim, x: spawned.X, y: spawned.Y, z: spawned.Z,
				display: spawned,
			}, nbt); err != nil {
				s.removeSummonedDisplay(spawned)
				player.tryWrite(protocol.EncodeSystemChat("NBT 应用失败：" + err.Error()))
				return
			}
		}
		player.tryWrite(protocol.EncodeSystemChat("已生成 " + displayTypeName(display)))
		return
	}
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
	if _, ok := world.SectionIndex(int(y)); !ok {
		player.tryWrite(protocol.EncodeSystemChat("Y 坐标超出世界范围。"))
		return
	}
	m := s.addMob(source.dim, kind, x, y, z)
	if m == nil {
		player.tryWrite(protocol.EncodeSystemChat("生成实体失败。"))
		return
	}
	if nbt != "" {
		if err := s.applySummonNBT(commandEntity{
			kind: commandEntityMob, id: m.ID, uuid: m.UUID,
			name: mobKinds[kind].name, typeName: mobKinds[kind].name,
			dim: m.Dim, x: m.X, y: m.Y, z: m.Z, mob: m,
		}, nbt); err != nil {
			s.removeSummonedMob(m)
			player.tryWrite(protocol.EncodeSystemChat("NBT 应用失败：" + err.Error()))
			return
		}
	}
	player.tryWrite(protocol.EncodeSystemChat("已生成 " + mobKinds[kind].name))
}

func (s *Server) applySummonNBT(entity commandEntity, raw string) error {
	values, err := parseSimpleSNBT(raw)
	if err != nil {
		return err
	}
	for _, key := range orderedCommandEntityFields(values) {
		if err := s.setCommandEntityField(entity, key, values[key], "set"); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) removeSummonedDisplay(display *displayEntity) {
	if display == nil {
		return
	}
	s.entityMu.Lock()
	if current := s.displays[display.ID]; current == display {
		delete(s.displays, display.ID)
	}
	s.entityMu.Unlock()
	s.broadcastToNearby(display.Dim, protocol.EncodeRemoveEntities([]int32{display.ID}),
		display.X, display.Z, s.playerSnapshot())
}

func (s *Server) removeSummonedMob(m *mob) {
	if m == nil {
		return
	}
	s.entityMu.Lock()
	if current := s.mobs[m.ID]; current == m {
		delete(s.mobs, m.ID)
	}
	s.entityMu.Unlock()
	s.broadcastToNearby(m.Dim, protocol.EncodeRemoveEntities([]int32{m.ID}),
		m.X, m.Z, s.playerSnapshot())
}

// splitSummonFields 与普通命令词法不同：它保留 NBT 复合值中的引号，并只在
// 顶层空白处切分，允许 /summon <实体> {CustomName:"a b"} 这种写法。
func splitSummonFields(line string) ([]string, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil, nil
	}
	var fields []string
	start := -1
	var quote byte
	depth := 0
	escaped := false
	flush := func(end int) {
		if start >= 0 {
			fields = append(fields, line[start:end])
			start = -1
		}
	}
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if escaped {
			escaped = false
			if start < 0 {
				start = i
			}
			continue
		}
		if quote != 0 {
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"':
			quote = ch
			if start < 0 {
				start = i
			}
		case '{', '[':
			depth++
			if start < 0 {
				start = i
			}
		case '}', ']':
			if depth > 0 {
				depth--
			}
			if start < 0 {
				start = i
			}
		case ' ', '\t', '\r', '\n':
			if depth == 0 {
				flush(i)
			}
		default:
			if start < 0 {
				start = i
			}
		}
	}
	if quote != 0 {
		return nil, errUnclosedSummonQuote
	}
	if depth != 0 {
		return nil, errUnbalancedSummonNBT
	}
	flush(len(line))
	return fields, nil
}

var (
	errUnclosedSummonQuote = &summonParseError{"未闭合的引号"}
	errUnbalancedSummonNBT = &summonParseError{"NBT 括号不平衡"}
)

type summonParseError struct{ message string }

func (e *summonParseError) Error() string { return e.message }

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
