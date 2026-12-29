package server

import (
	"fmt"
	"sort"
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
	fields := strings.Fields(argument)
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat(waypointUsage))
		return commandFailure()
	}
	switch strings.ToLower(fields[0]) {
	case "list":
		if len(fields) != 1 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/waypoint list"))
			return commandFailure()
		}
		return s.handleWaypointList(player, source)
	case "modify":
		return s.handleWaypointModify(player, source, fields[1:])
	default:
		player.tryWrite(protocol.EncodeSystemChat(waypointUsage))
		return commandFailure()
	}
}

func (s *Server) handleWaypointList(player *session, source commandSource) commandResult {
	names := make([]string, 0, 4)
	seen := make(map[[16]byte]struct{})
	for _, p := range s.playerSnapshot() {
		if p == nil || !p.isJoined() || p.isDead() || p.dimensionID() != source.dim {
			continue
		}
		seen[p.uuid] = struct{}{}
		names = append(names, p.name)
	}
	s.waypointMu.Lock()
	extraUUIDs := make(map[[16]byte]struct{}, len(s.waypointIcons))
	for id := range s.waypointIcons {
		if _, ok := seen[id]; !ok {
			extraUUIDs[id] = struct{}{}
		}
	}
	s.waypointMu.Unlock()
	if len(extraUUIDs) > 0 {
		s.entityMu.Lock()
		for _, m := range s.mobs {
			if m == nil || m.Dead || m.Dim != source.dim {
				continue
			}
			if _, ok := extraUUIDs[m.UUID]; ok {
				name := m.CustomName
				if name == "" {
					name = fmt.Sprintf("entity#%d", m.ID)
				}
				names = append(names, name)
			}
		}
		s.entityMu.Unlock()
	}
	sort.Strings(names)
	if len(names) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("当前维度没有活跃的路径点"))
		return commandSuccess(0)
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("当前维度共有 %d 个路径点：%s", len(names), strings.Join(names, ", "))))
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
	prop := strings.ToLower(args[1])

	s.waypointMu.Lock()
	if s.waypointIcons == nil {
		s.waypointIcons = make(map[[16]byte]waypointIconConfig)
	}
	cfg := s.waypointIcons[target.uuid]

	switch prop {
	case "color":
		mode := strings.ToLower(args[2])
		switch {
		case mode == "reset" && len(args) == 3:
			cfg.HasColor = false
			cfg.Color = 0
			s.saveWaypointConfigLocked(target.uuid, cfg)
			s.waypointMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已重置 %s 的路径点颜色", target.name)))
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
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已将 %s 的路径点颜色设为 #%06X", target.name, rgb)))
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
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已将 %s 的路径点颜色设为 %s (#%06X)", target.name, mode, rgb)))
			return commandSuccess(1)
		default:
			s.waypointMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("用法：/waypoint modify <目标> color <颜色|hex <RRGGBB>|reset>"))
			return commandFailure()
		}

	case "style":
		action := strings.ToLower(args[2])
		switch {
		case action == "reset" && len(args) == 3:
			cfg.Style = ""
			s.saveWaypointConfigLocked(target.uuid, cfg)
			s.waypointMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已重置 %s 的路径点样式", target.name)))
			return commandSuccess(1)
		case action == "set" && len(args) == 4:
			styleID, ok := normalizeStopwatchID(args[3])
			if !ok {
				s.waypointMu.Unlock()
				player.tryWrite(protocol.EncodeSystemChat("无效的路径点样式：" + args[3]))
				return commandFailure()
			}
			cfg.Style = styleID
			s.saveWaypointConfigLocked(target.uuid, cfg)
			s.waypointMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已将 %s 的路径点样式设为 %s", target.name, styleID)))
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

func (s *Server) saveWaypointConfigLocked(id [16]byte, cfg waypointIconConfig) {
	if !cfg.HasColor && cfg.Style == "" {
		delete(s.waypointIcons, id)
		return
	}
	s.waypointIcons[id] = cfg
}

func parseWaypointHexColor(raw string) (int32, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, false
	}
	return int32(v), true
}
