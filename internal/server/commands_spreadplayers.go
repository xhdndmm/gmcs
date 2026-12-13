//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// spreadplayersMaxAttempts 是每个落点寻找可行位置的最大随机尝试次数，
// 与原版 SpreadPlayersCommand 的 1000 次一致。
const spreadplayersMaxAttempts = 1000

// spreadPlayerGroup 是 /spreadplayers 共享同一落点的一组玩家。
type spreadPlayerGroup struct {
	players []*session
}

// spreadPlayerPlacement 是一个已选定的落点。
type spreadPlayerPlacement struct {
	x, y, z float64
}

// handleSpreadPlayersCommand 实现 /spreadplayers <x> <z> <spreadDistance>
// <maxRange> <respectTeams> <targets>。目标仅支持玩家；respectTeams 为 true
// 时同队玩家共享一个落点，未加入队伍的玩家仍各自独立。
func (s *Server) handleSpreadPlayersCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) != 6 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/spreadplayers <x> <z> <spreadDistance> <maxRange> <respectTeams> <targets>"))
		return
	}
	centerX, err := parseSpreadCoordinate(source.x, fields[0])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("中心坐标无效：" + err.Error()))
		return
	}
	centerZ, err := parseSpreadCoordinate(source.z, fields[1])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("中心坐标无效：" + err.Error()))
		return
	}
	spreadDistance, err := strconv.ParseFloat(fields[2], 64)
	if err != nil || math.IsNaN(spreadDistance) || math.IsInf(spreadDistance, 0) || spreadDistance < 0 {
		player.tryWrite(protocol.EncodeSystemChat("spreadDistance 必须是非负数。"))
		return
	}
	maxRange, err := strconv.ParseFloat(fields[3], 64)
	if err != nil || math.IsNaN(maxRange) || math.IsInf(maxRange, 0) {
		player.tryWrite(protocol.EncodeSystemChat("maxRange 必须是有限数。"))
		return
	}
	if maxRange < spreadDistance {
		player.tryWrite(protocol.EncodeSystemChat("maxRange 不能小于 spreadDistance。"))
		return
	}
	// Brigadier 的 BoolArgument 只接受字面量 true/false；ParseBool 还会接受
	// 1/t/TRUE，这里必须拒绝这些扩展写法。
	respectTeams := false
	switch fields[4] {
	case "true":
		respectTeams = true
	case "false":
		respectTeams = false
	default:
		player.tryWrite(protocol.EncodeSystemChat("respectTeams 必须是 true 或 false。"))
		return
	}
	targets, err := s.resolveCommandTargetsFrom(player, source, fields[5])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	if len(targets) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("没有匹配的玩家。"))
		return
	}
	groups := s.spreadPlayersGroups(targets, respectTeams)
	placed := make([]spreadPlayerPlacement, 0, len(groups))
	for range groups {
		placement, ok := s.findSpreadPlacement(source.dim, centerX, centerZ, maxRange, spreadDistance, placed)
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("无法为所有目标找到合适的分散位置。"))
			return
		}
		placed = append(placed, placement)
	}
	for i, group := range groups {
		for _, target := range group.players {
			if err := target.teleportTo(source.dim, placed[i].x, placed[i].y, placed[i].z, 0, 0); err != nil {
				player.tryWrite(protocol.EncodeSystemChat("传送失败。"))
				return
			}
		}
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已将 %d 个目标分散到 %d 个位置。", len(targets), len(groups))))
}

// parseSpreadCoordinate 解析单个水平坐标：绝对坐标或 ~ 相对坐标。
func parseSpreadCoordinate(base float64, text string) (float64, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, fmt.Errorf("空坐标")
	}
	if strings.HasPrefix(text, "^") {
		return 0, fmt.Errorf("不支持 ^ 局部坐标")
	}
	value := base
	if strings.HasPrefix(text, "~") {
		delta, err := parseCoordinateNumber(strings.TrimPrefix(text, "~"))
		if err != nil {
			return 0, err
		}
		value += delta
	} else {
		parsed, err := parseCoordinateNumber(text)
		if err != nil {
			return 0, err
		}
		value = parsed
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("坐标必须是有限数")
	}
	return value, nil
}

// spreadPlayersGroups 把目标按落点分组：respectTeams 为 false 时每人独立；
// 为 true 时同队共享一组，无队伍玩家各自独立。
func (s *Server) spreadPlayersGroups(targets []*session, respectTeams bool) []spreadPlayerGroup {
	if !respectTeams {
		groups := make([]spreadPlayerGroup, 0, len(targets))
		for _, target := range targets {
			groups = append(groups, spreadPlayerGroup{players: []*session{target}})
		}
		return groups
	}
	groups := make([]spreadPlayerGroup, 0, len(targets))
	for _, target := range targets {
		team := s.commandEntityTeam(target.name)
		joined := false
		if team != "" {
			for i := range groups {
				if s.commandEntityTeam(groups[i].players[0].name) == team {
					groups[i].players = append(groups[i].players, target)
					joined = true
					break
				}
			}
		}
		if !joined {
			groups = append(groups, spreadPlayerGroup{players: []*session{target}})
		}
	}
	return groups
}

// findSpreadPlacement 在中心周围 [-maxRange, maxRange] 内寻找一个与已选
// 落点水平距离均不小于 spreadDistance 的位置，并把 Y 对齐到该列可站立的
// 地面。找不到时返回 false。
func (s *Server) findSpreadPlacement(dim world.Dimension, centerX, centerZ, maxRange, spreadDistance float64, placed []spreadPlayerPlacement) (spreadPlayerPlacement, bool) {
	gameWorld := s.worldFor(dim)
	if gameWorld == nil {
		return spreadPlayerPlacement{}, false
	}
	for attempt := 0; attempt < spreadplayersMaxAttempts; attempt++ {
		x := centerX + s.spreadRandomOffset(maxRange)
		z := centerZ + s.spreadRandomOffset(maxRange)
		if math.Hypot(x-centerX, z-centerZ) > maxRange {
			continue
		}
		if !spreadPlayersFarEnough(x, z, placed, spreadDistance) {
			continue
		}
		y, ok := gameWorld.GroundY(int(math.Floor(x)), int(math.Floor(z)))
		if !ok {
			continue
		}
		return spreadPlayerPlacement{x: x, y: y, z: z}, true
	}
	return spreadPlayerPlacement{}, false
}

// spreadRandomOffset 返回 [-maxRange, maxRange] 内的确定性随机偏移。
func (s *Server) spreadRandomOffset(maxRange float64) float64 {
	const maxUint64 = ^uint64(0)
	return float64(s.nextRandom())/float64(maxUint64)*2*maxRange - maxRange
}

// spreadPlayersFarEnough 报告候选落点与全部已选落点的水平距离是否都
// 不小于 spreadDistance。
func spreadPlayersFarEnough(x, z float64, placed []spreadPlayerPlacement, spreadDistance float64) bool {
	for _, p := range placed {
		if math.Hypot(x-p.x, z-p.z) < spreadDistance {
			return false
		}
	}
	return true
}
