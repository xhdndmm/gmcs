//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"

	"errors"
	"math"
	"strconv"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// spreadplayersMaxAttempts 是每个落点寻找可行位置的最大随机尝试次数，
// 与原版 SpreadPlayersCommand 的 1000 次一致。
const (
	spreadplayersMaxAttempts   = 1000
	spreadplayersMaxRange      = 10000.0
	spreadplayersMaxCoord      = 30_000_000.0
	spreadplayersMaxGroups     = 256
	spreadplayersMaxChunkLoads = 128
)

var (
	spreadplayersMaxRangeMsg  = "maxRange 不能超过 10000。"
	spreadplayersMaxGroupsMsg = "分散目标组数超过上限 " + strconv.Itoa(spreadplayersMaxGroups) + "。"
	errR1202NoLocalCoord      = errors.New("不支持 ^ 局部坐标")
)

// spreadEntityGroup 是 /spreadplayers 共享同一落点的一组实体（玩家或非玩家）。
type spreadEntityGroup struct {
	entities []commandEntity
}

// spreadPlayerPlacement 是一个已选定的落点。
type spreadPlayerPlacement struct {
	x, y, z float64
}

// handleSpreadPlayersCommand 实现 /spreadplayers <x> <z> <spreadDistance>
// <maxRange> <respectTeams> <targets>。支持玩家与非玩家实体；respectTeams 为 true
// 时同队实体共享一个落点，未加入队伍的实体各自独立；每个落点运行完整 spawn_safety 校验。
func (s *Server) handleSpreadPlayersCommand(player *session, source commandSource, argument string) {
	var fieldBuf [8]string
	fields := r1202FieldsASCII(argument, fieldBuf[:0])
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
	if maxRange > spreadplayersMaxRange {
		player.tryWrite(protocol.EncodeSystemChat(spreadplayersMaxRangeMsg))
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
	targets, err := s.resolveCommandEntitiesFrom(player, source, fields[5])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	if len(targets) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("没有匹配的目标。"))
		return
	}
	groups := s.spreadEntitiesGroups(targets, respectTeams)
	if len(groups) > spreadplayersMaxGroups {
		player.tryWrite(protocol.EncodeSystemChat(spreadplayersMaxGroupsMsg))
		return
	}
	probedChunks := make(map[world.ChunkPos]struct{}, len(groups))
	placed := make([]spreadPlayerPlacement, 0, len(groups))
	for range groups {
		placement, ok := s.findSpreadPlacement(source.dim, centerX, centerZ, maxRange, spreadDistance, placed, probedChunks)
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("无法为所有目标找到合适的分散位置。"))
			return
		}
		placed = append(placed, placement)
	}
	for i, group := range groups {
		for _, target := range group.entities {
			if err := s.teleportCommandEntity(target, source.dim, placed[i].x, placed[i].y, placed[i].z, target.yaw, target.pitch); err != nil {
				player.tryWrite(protocol.EncodeSystemChat("传送失败：" + err.Error()))
				return
			}
		}
	}
	var buf [96]byte
	b := append(buf[:0], "已将 "...)
	b = strconv.AppendInt(b, int64(len(targets)), 10)
	b = append(b, " 个目标分散到 "...)
	b = strconv.AppendInt(b, int64(len(groups)), 10)
	b = append(b, " 个位置。"...)
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
}

// parseSpreadCoordinate 解析单个水平坐标：绝对坐标或 ~ 相对坐标。
func parseSpreadCoordinate(base float64, text string) (float64, error) {
	text = r1202TrimSpaceASCII(text)
	if text == "" {
		return 0, errR1202EmptyCoord
	}
	if text[0] == '^' {
		return 0, errR1202NoLocalCoord
	}
	value := base
	if text[0] == '~' {
		delta, err := parseCoordinateNumber(text[1:])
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
		return 0, errR1202NonFiniteCoord
	}
	if math.Abs(value) > spreadplayersMaxCoord {
		return 0, fmt.Errorf("坐标超出世界边界 ±%.0f", spreadplayersMaxCoord)
	}
	return value, nil
}

func spreadEntityTeamKey(entity commandEntity) string {
	if entity.kind == commandEntityPlayer {
		return entity.name
	}
	return formatScoreboardEntityUUID(entity.uuid)
}

// spreadEntitiesGroups 把目标按落点分组：respectTeams 为 false 时每个实体独立；
// 为 true 时同队实体共享一组，无队伍实体各自独立。
func (s *Server) spreadEntitiesGroups(targets []commandEntity, respectTeams bool) []spreadEntityGroup {
	if !respectTeams {
		groups := make([]spreadEntityGroup, len(targets))
		backing := make([]commandEntity, len(targets))
		copy(backing, targets)
		for i := range targets {
			groups[i].entities = backing[i : i+1 : i+1]
		}
		return groups
	}
	groups := make([]spreadEntityGroup, 0, len(targets))
	teamIndex := make(map[string]int, len(targets))
	for _, target := range targets {
		team := s.commandEntityTeam(spreadEntityTeamKey(target))
		if team != "" {
			if idx, ok := teamIndex[team]; ok {
				groups[idx].entities = append(groups[idx].entities, target)
				continue
			}
			teamIndex[team] = len(groups)
		}
		groups = append(groups, spreadEntityGroup{entities: []commandEntity{target}})
	}
	return groups
}

// isSpreadSurfaceSafe 校验落点脚下方块是否安全（原版 SpreadPlayersCommand 排除液体与火焰/危险方块）。
func (s *Server) isSpreadSurfaceSafe(w *world.World, x, y, z float64) bool {
	bx := int(math.Floor(x))
	by := int(math.Floor(y)) - 1
	bz := int(math.Floor(z))
	belowName, _ := s.blockNameOf(w.BlockAt(bx, by, bz))
	switch belowName {
	case "", "minecraft:air", "minecraft:cave_air", "minecraft:void_air",
		"minecraft:water", "minecraft:lava", "minecraft:fire", "minecraft:soul_fire",
		"minecraft:magma_block", "minecraft:cactus", "minecraft:sweet_berry_bush",
		"minecraft:powder_snow":
		return false
	}
	feetName, _ := s.blockNameOf(w.BlockAt(bx, by+1, bz))
	switch feetName {
	case "minecraft:water", "minecraft:lava", "minecraft:fire", "minecraft:soul_fire",
		"minecraft:powder_snow", "minecraft:cactus", "minecraft:sweet_berry_bush":
		return false
	}
	return true
}

// findSpreadPlacement 在中心周围 [-maxRange, maxRange] 内寻找一个与已选
// 落点水平距离均不小于 spreadDistance 且通过完整 spawn_safety（无卡方块、
// 非液体/火焰地面）的落点。找不到时返回 false。
func (s *Server) findSpreadPlacement(dim world.Dimension, centerX, centerZ, maxRange, spreadDistance float64, placed []spreadPlayerPlacement, probedChunks map[world.ChunkPos]struct{}) (spreadPlayerPlacement, bool) {
	if !isFiniteFloat64(centerX) || !isFiniteFloat64(centerZ) || !isFiniteFloat64(maxRange) || !isFiniteFloat64(spreadDistance) || maxRange < 0 || spreadDistance < 0 {
		return spreadPlayerPlacement{}, false
	}
	if math.Abs(centerX) > spreadplayersMaxCoord || math.Abs(centerZ) > spreadplayersMaxCoord {
		return spreadPlayerPlacement{}, false
	}
	gameWorld := s.worldFor(dim)
	if gameWorld == nil {
		return spreadPlayerPlacement{}, false
	}
	maxRangeSq := maxRange * maxRange
	spreadDistSq := spreadDistance * spreadDistance
	for attempt := 0; attempt < spreadplayersMaxAttempts; attempt++ {
		dx := s.spreadRandomOffset(maxRange)
		dz := s.spreadRandomOffset(maxRange)
		if dx*dx+dz*dz > maxRangeSq {
			continue
		}
		x := centerX + dx
		z := centerZ + dz
		if !spreadPlayersFarEnoughSq(x, z, placed, spreadDistSq) {
			continue
		}
		bx, bz := int(math.Floor(x)), int(math.Floor(z))
		cpos := world.ChunkPos{X: bx >> 4, Z: bz >> 4}
		if probedChunks != nil {
			if _, seen := probedChunks[cpos]; !seen {
				if len(probedChunks) >= spreadplayersMaxChunkLoads {
					return spreadPlayerPlacement{}, false
				}
				probedChunks[cpos] = struct{}{}
			}
		}
		y, ok := gameWorld.GroundY(bx, bz)
		if !ok {
			continue
		}
		nx, ny, nz, adjusted := unstickPlayerPosition(gameWorld, x, y, z)
		if !positionClear(gameWorld, nx, ny, nz) {
			continue
		}
		if !s.isSpreadSurfaceSafe(gameWorld, nx, ny, nz) {
			continue
		}
		if adjusted {
			adx := nx - centerX
			adz := nz - centerZ
			if adx*adx+adz*adz > maxRangeSq {
				continue
			}
			if !spreadPlayersFarEnoughSq(nx, nz, placed, spreadDistSq) {
				continue
			}
		}
		return spreadPlayerPlacement{x: nx, y: ny, z: nz}, true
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
	return spreadPlayersFarEnoughSq(x, z, placed, spreadDistance*spreadDistance)
}

func spreadPlayersFarEnoughSq(x, z float64, placed []spreadPlayerPlacement, spreadDistSq float64) bool {
	for _, p := range placed {
		dx := x - p.x
		dz := z - p.z
		if dx*dx+dz*dz < spreadDistSq {
			return false
		}
	}
	return true
}
