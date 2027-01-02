//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

const waypointUsage = "用法：/waypoint list | /waypoint modify <目标> <color <颜色|hex <RRGGBB>|reset> | style <set <样式>|reset>>"

// waypointIconConfig 记录单个实体（按 UUID）的定位条路径点图标配置。
type waypointIconConfig struct {
	HasColor bool
	Color    int32  // 24-bit RGB (0xRRGGBB)
	Style    string // 规范化资源定位符，空表示 minecraft:default
}

var waypointNamedColors = map[string]int32{
	"black":        0x000000,
	"dark_blue":    0x0000AA,
	"dark_green":   0x00AA00,
	"dark_aqua":    0x00AAAA,
	"dark_red":     0xAA0000,
	"dark_purple":  0xAA00AA,
	"gold":         0xFFAA00,
	"gray":         0xAAAAAA,
	"dark_gray":    0x555555,
	"blue":         0x5555FF,
	"green":        0x55FF55,
	"aqua":         0x55FFFF,
	"red":          0xFF5555,
	"light_purple": 0xFF55FF,
	"yellow":       0xFFFF55,
	"white":        0xFFFFFF,
}

// waypointIconFor 读取指定 UUID 的路径点配置快照。
func (s *Server) waypointIconFor(uuid [16]byte) (waypointIconConfig, bool) {
	s.waypointMu.Lock()
	cfg, ok := s.waypointIcons[uuid]
	s.waypointMu.Unlock()
	return cfg, ok
}

// handleWaypointCommand 处理 /waypoint list 与 /waypoint modify <目标> color|style。
func (s *Server) handleWaypointCommand(player *session, source commandSource, argument string) commandResult {
	if player == nil {
		return commandFailure()
	}
	var fieldBuf [8]string
	fields := r1810FieldsASCII(argument, fieldBuf[:0])
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat(waypointUsage))
		return commandFailure()
	}
	switch {
	case r1810EqualFoldASCII(fields[0], "list"):
		if len(fields) != 1 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/waypoint list"))
			return commandFailure()
		}
		return s.handleWaypointList(player, source)
	case r1810EqualFoldASCII(fields[0], "modify"):
		return s.handleWaypointModify(player, source, fields[1:])
	default:
		player.tryWrite(protocol.EncodeSystemChat(waypointUsage))
		return commandFailure()
	}
}

func (s *Server) handleWaypointList(player *session, source commandSource) commandResult {
	players := s.playerSnapshot()
	names := make([]string, 0, len(players))
	s.waypointMu.Lock()
	iconCount := len(s.waypointIcons)
	s.waypointMu.Unlock()

	var seen map[[16]byte]struct{}
	if iconCount > 0 {
		seen = make(map[[16]byte]struct{}, len(players))
	}
	for _, p := range players {
		if p == nil || !p.isJoined() || p.isDead() || p.dimensionID() != source.dim {
			continue
		}
		if seen != nil {
			seen[p.uuid] = struct{}{}
		}
		names = append(names, p.name)
	}
	if iconCount > 0 {
		s.waypointMu.Lock()
		extraUUIDs := make(map[[16]byte]struct{}, len(s.waypointIcons))
		for id := range s.waypointIcons {
			if _, ok := seen[id]; !ok {
				extraUUIDs[id] = struct{}{}
			}
		}
		s.waypointMu.Unlock()
		if len(extraUUIDs) > 0 {
			var idBuf [24]byte
			s.entityMu.Lock()
			for _, m := range s.mobs {
				if m == nil || m.Dead || m.Dim != source.dim {
					continue
				}
				if _, ok := extraUUIDs[m.UUID]; ok {
					name := m.CustomName
					if name == "" {
						b := append(idBuf[:0], "entity#"...)
						b = strconv.AppendInt(b, int64(m.ID), 10)
						name = string(b)
					}
					names = append(names, name)
				}
			}
			s.entityMu.Unlock()
		}
	}
	if len(names) > 1 {
		slices.Sort(names)
	}
	if len(names) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("当前维度没有活跃的路径点"))
		return commandSuccess(0)
	}
	var joined string
	if len(names) == 1 {
		joined = names[0]
	} else {
		joined = strings.Join(names, ", ")
	}
	var buf [128]byte
	b := append(buf[:0], "当前维度共有 "...)
	b = strconv.AppendInt(b, int64(len(names)), 10)
	b = append(b, " 个路径点："...)
	b = append(b, joined...)
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
	return commandSuccess(len(names))
}

func (s *Server) handleWaypointModify(player *session, source commandSource, args []string) commandResult {
	if len(args) < 3 {
		player.tryWrite(protocol.EncodeSystemChat(waypointUsage))
		return commandFailure()
	}
	targetExpr := args[0]
	entities, err := s.resolveCommandEntitiesFrom(player, source, targetExpr)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return commandFailure()
	}
	if len(entities) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("没有匹配的目标：" + targetExpr))
		return commandFailure()
	}
	if len(entities) > 1 {
		player.tryWrite(protocol.EncodeSystemChat("路径点修改仅允许单个目标实体"))
		return commandFailure()
	}
	target := entities[0]
	prop := args[1]

	s.waypointMu.Lock()
	if s.waypointIcons == nil {
		s.waypointIcons = make(map[[16]byte]waypointIconConfig)
	}
	cfg := s.waypointIcons[target.uuid]

	switch {
	case r1810EqualFoldASCII(prop, "color"):
		mode := r1810ToLowerASCII(args[2])
		switch {
		case mode == "reset" && len(args) == 3:
			cfg.HasColor = false
			cfg.Color = 0
			s.saveWaypointConfigLocked(target.uuid, cfg)
			s.waypointMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("已重置 " + target.name + " 的路径点颜色"))
			return commandSuccess(1)
		case mode == "hex" && len(args) == 4:
			rgb, ok := parseWaypointHexColor(args[3])
			if !ok {
				s.waypointMu.Unlock()
				player.tryWrite(protocol.EncodeSystemChat("无效的十六进制颜色：" + args[3]))
				return commandFailure()
			}
			cfg.HasColor = true
			cfg.Color = rgb
			s.saveWaypointConfigLocked(target.uuid, cfg)
			s.waypointMu.Unlock()
			var buf [128]byte
			b := append(buf[:0], "已将 "...)
			b = append(b, target.name...)
			b = append(b, " 的路径点颜色设为 #"...)
			b = r1102AppendHex6Upper(b, rgb)
			player.tryWrite(protocol.EncodeSystemChat(string(b)))
			return commandSuccess(1)
		case len(args) == 3:
			rgb, ok := waypointNamedColors[mode]
			if !ok {
				s.waypointMu.Unlock()
				player.tryWrite(protocol.EncodeSystemChat("未知的路径点颜色：" + args[2]))
				return commandFailure()
			}
			cfg.HasColor = true
			cfg.Color = rgb
			s.saveWaypointConfigLocked(target.uuid, cfg)
			s.waypointMu.Unlock()
			var buf [128]byte
			b := append(buf[:0], "已将 "...)
			b = append(b, target.name...)
			b = append(b, " 的路径点颜色设为 "...)
			b = append(b, mode...)
			b = append(b, " (#"...)
			b = r1102AppendHex6Upper(b, rgb)
			b = append(b, ')')
			player.tryWrite(protocol.EncodeSystemChat(string(b)))
			return commandSuccess(1)
		default:
			s.waypointMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("用法：/waypoint modify <目标> color <颜色|hex <RRGGBB>|reset>"))
			return commandFailure()
		}

	case r1810EqualFoldASCII(prop, "style"):
		action := args[2]
		switch {
		case r1810EqualFoldASCII(action, "reset") && len(args) == 3:
			cfg.Style = ""
			s.saveWaypointConfigLocked(target.uuid, cfg)
			s.waypointMu.Unlock()
			if target.player != nil {
				s.broadcastPlayerWaypointUpdate(target.player, protocol.WaypointOpUpdate)
			}
			player.tryWrite(protocol.EncodeSystemChat("已重置 " + target.name + " 的路径点样式"))
			return commandSuccess(1)
		case r1810EqualFoldASCII(action, "set") && len(args) == 4:
			styleID, ok := normalizeStopwatchID(args[3])
			if !ok {
				s.waypointMu.Unlock()
				player.tryWrite(protocol.EncodeSystemChat("无效的路径点样式：" + args[3]))
				return commandFailure()
			}
			cfg.Style = styleID
			s.saveWaypointConfigLocked(target.uuid, cfg)
			s.waypointMu.Unlock()
			if target.player != nil {
				s.broadcastPlayerWaypointUpdate(target.player, protocol.WaypointOpUpdate)
			}
			player.tryWrite(protocol.EncodeSystemChat("已将 " + target.name + " 的路径点样式设为 " + styleID))
			return commandSuccess(1)
		default:
			s.waypointMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("用法：/waypoint modify <目标> style <set <样式>|reset>"))
			return commandFailure()
		}

	default:
		s.waypointMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat(waypointUsage))
		return commandFailure()
	}
}

const maxWaypointIcons = 4096

func (s *Server) saveWaypointConfigLocked(id [16]byte, cfg waypointIconConfig) {
	if !cfg.HasColor && cfg.Style == "" {
		delete(s.waypointIcons, id)
		return
	}
	if _, exists := s.waypointIcons[id]; !exists && len(s.waypointIcons) >= maxWaypointIcons {
		return
	}
	s.waypointIcons[id] = cfg
}

func parseWaypointHexColor(raw string) (int32, bool) {
	s := strings.TrimPrefix(r1810TrimSpaceASCII(raw), "#")
	if len(s) != 6 {
		return 0, false
	}
	var v int32
	for i := 0; i < 6; i++ {
		c := s[i]
		var nibble int32
		switch {
		case c >= '0' && c <= '9':
			nibble = int32(c - '0')
		case c >= 'a' && c <= 'f':
			nibble = int32(c - 'a' + 10)
		case c >= 'A' && c <= 'F':
			nibble = int32(c - 'A' + 10)
		default:
			return 0, false
		}
		v = (v << 4) | nibble
	}
	return v, true
}

const (
	// waypointVec3iMaxDist 与 waypointChunkMaxDist 对应原版 ServerWaypointManager 的
	// 距离分档（332 格内发 Vec3i，1024 格内发 Chunk，更远发 Azimuth 方位角）。
	waypointVec3iMaxDist = 332.0
	waypointChunkMaxDist = 1024.0
)

// waypointPacketForObserver 按目标的 waypoint_transmit_range 与观察者的
// waypoint_receive_range 计算应发送给 observer 的 ClientboundTrackedWaypointPacket。
// 若超出范围或任一范围 <= 0，op 为 Untrack 时返回 Untrack 包，否则返回 nil。
func (s *Server) waypointPacketForObserver(observer, target *session, op protocol.WaypointOperation) []byte {
	if observer == nil || target == nil || observer == target {
		return nil
	}
	if !observer.isJoined() || !target.isJoined() || target.isDead() || observer.dimensionID() != target.dimensionID() {
		return nil
	}
	cfg, _ := s.waypointIconFor(target.uuid)
	icon := protocol.WaypointIcon{Style: cfg.Style, HasColor: cfg.HasColor, Color: cfg.Color}
	if op == protocol.WaypointOpUntrack {
		return protocol.EncodeTrackedWaypoint(protocol.WaypointOpUntrack, protocol.TrackedWaypoint{
			UUID: target.uuid,
			Icon: icon,
			Type: protocol.WaypointTypeEmpty,
		})
	}
	txRange := target.attributeValue(attrWaypointTransmitRange)
	rxRange := observer.attributeValue(attrWaypointReceiveRange)
	if !finiteFloat(txRange) || !finiteFloat(rxRange) {
		return nil
	}
	maxRange := txRange
	if rxRange < maxRange {
		maxRange = rxRange
	}
	ox, _, oz, _, _ := observer.playerPosition()
	tx, ty, tz, _, _ := target.playerPosition()
	if !finiteFloat(ox) || !finiteFloat(oz) || !finiteFloat(tx) || !finiteFloat(ty) || !finiteFloat(tz) {
		return nil
	}
	dist := math.Hypot(tx-ox, tz-oz)
	if !finiteFloat(dist) || maxRange <= 0 || dist > maxRange {
		return nil
	}
	wp := protocol.TrackedWaypoint{
		UUID: target.uuid,
		Icon: icon,
	}
	switch {
	case dist <= waypointVec3iMaxDist:
		wp.Type = protocol.WaypointTypeVec3i
		wp.X = int32(math.Floor(tx))
		wp.Y = int32(math.Floor(ty))
		wp.Z = int32(math.Floor(tz))
	case dist <= waypointChunkMaxDist:
		wp.Type = protocol.WaypointTypeChunk
		wp.ChunkX = int32(math.Floor(tx)) >> 4
		wp.ChunkZ = int32(math.Floor(tz)) >> 4
	default:
		wp.Type = protocol.WaypointTypeAzimuth
		wp.Azimuth = float32(math.Atan2(tz-oz, tx-ox))
	}
	return protocol.EncodeTrackedWaypoint(op, wp)
}

// broadcastPlayerWaypointUpdate 向同维度内满足收发范围约束的其他玩家发送定位条更新包。
func (s *Server) broadcastPlayerWaypointUpdate(target *session, op protocol.WaypointOperation) {
	if target == nil || !target.isJoined() {
		return
	}
	for _, observer := range s.playerSnapshot() {
		if packet := s.waypointPacketForObserver(observer, target, op); packet != nil {
			observer.tryWrite(packet)
		}
	}
}
